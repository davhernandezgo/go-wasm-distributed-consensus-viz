package simulator

import (
	"fmt"
	"strings"
	"sync"

	"github.com/davhernandezgo/go-wasm-distributed-consensus-viz/internal/domain/raft"
)

const maxEventHistory = 60

// ClusterMetrics summarizes simulation throughput and fault statistics.
type ClusterMetrics struct {
	CurrentTerm     raft.Term `json:"currentTerm"`
	LeaderID        int       `json:"leaderId"`
	CommittedCount  uint64    `json:"committedCount"`
	TotalSent       uint64    `json:"totalSent"`
	TotalDropped    uint64    `json:"totalDropped"`
	ElectionsCount  uint64    `json:"electionsCount"`
	HealthyNodes    int       `json:"healthyNodes"`
	HasQuorum       bool      `json:"hasQuorum"`
	PartitionActive bool      `json:"partitionActive"`
}

// ClusterSnapshot is the immutable JSON-serializable state projected to Canvas UI and CLI.
type ClusterSnapshot struct {
	Tick       uint64             `json:"tick"`
	Config     raft.ClusterConfig `json:"config"`
	Nodes      []raft.NodeView    `json:"nodes"`
	Messages   []raft.Message     `json:"messages"`
	Events     []raft.Event       `json:"events"`
	Metrics    ClusterMetrics     `json:"metrics"`
	Invariants raft.SafetyReport  `json:"invariants"`
}

// ProposalResult describes the outcome of submitting a client command to the cluster.
type ProposalResult struct {
	Accepted bool          `json:"accepted"`
	LeaderID int           `json:"leaderId"`
	Term     raft.Term     `json:"term"`
	Index    raft.LogIndex `json:"index"`
	Reason   string        `json:"reason"`
}

// ClusterSimulator orchestrates the Raft cluster, network fabric, and chaos scenarios.
type ClusterSimulator struct {
	mu             sync.RWMutex
	tick           uint64
	cfg            raft.ClusterConfig
	rng            raft.RandSource
	nodes          []*raft.Node
	network        *raft.Network
	events         []raft.Event
	electionsCount uint64
	partitioned    bool
}

// NewClusterSimulator initializes a fresh Raft cluster with the supplied configuration.
func NewClusterSimulator(cfg raft.ClusterConfig) *ClusterSimulator {
	if cfg.NodeCount < 3 {
		cfg = raft.DefaultConfig(5)
	}
	if cfg.MinElectionTicks == 0 {
		cfg.MinElectionTicks = 48
	}
	if cfg.MaxElectionTicks < cfg.MinElectionTicks {
		cfg.MaxElectionTicks = cfg.MinElectionTicks + 36
	}
	if cfg.HeartbeatTicks == 0 {
		cfg.HeartbeatTicks = 12
	}
	if cfg.BaseLatencyTicks == 0 {
		cfg.BaseLatencyTicks = 10
	}

	rng := raft.NewSplitMix64(cfg.Seed)
	net := raft.NewNetwork(cfg.NodeCount, cfg, rng)
	nodes := make([]*raft.Node, cfg.NodeCount)
	for i := 0; i < cfg.NodeCount; i++ {
		nodes[i] = raft.NewNode(raft.NodeID(i), cfg.NodeCount, cfg, rng)
	}

	return &ClusterSimulator{
		cfg:     cfg,
		rng:     rng,
		nodes:   nodes,
		network: net,
		events:  make([]raft.Event, 0, maxEventHistory),
	}
}

// Step advances the simulation by N logical ticks and returns the latest snapshot.
func (s *ClusterSimulator) Step(ticks int) ClusterSnapshot {
	if ticks < 1 {
		ticks = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := 0; i < ticks; i++ {
		s.tickOneLocked()
	}
	return s.snapshotLocked()
}

func (s *ClusterSimulator) tickOneLocked() {
	s.tick++
	ready, dropEvents := s.network.DeliverReady(s.tick)
	s.appendEventsLocked(dropEvents)

	for _, msg := range ready {
		if int(msg.To) >= 0 && int(msg.To) < len(s.nodes) {
			out, evts := s.nodes[msg.To].HandleMessage(s.tick, msg)
			s.dispatchLocked(out)
			s.appendEventsLocked(evts)
		}
	}

	for _, node := range s.nodes {
		out, evts := node.Tick(s.tick)
		s.dispatchLocked(out)
		s.appendEventsLocked(evts)
	}
}

func (s *ClusterSimulator) dispatchLocked(msgs []raft.Message) {
	for _, m := range msgs {
		s.network.Send(s.tick, m)
	}
}

func (s *ClusterSimulator) appendEventsLocked(evts []raft.Event) {
	for _, e := range evts {
		if e.Kind == raft.EventElectionStarted {
			s.electionsCount++
		}
		s.events = append(s.events, e)
	}
	if len(s.events) > maxEventHistory {
		s.events = append([]raft.Event(nil), s.events[len(s.events)-maxEventHistory:]...)
	}
}

// ProposeCommand routes a client command to an active Leader (if any).
// If a split-brain partition created a stale minority leader and a newer majority leader,
// it targets the highest-term active leader (or the sole leader).
func (s *ClusterSimulator) ProposeCommand(command string) ProposalResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ProposalResult{Accepted: false, LeaderID: -1, Reason: "Command cannot be empty"}
	}

	leader := s.highestTermLeaderLocked()
	if leader == nil {
		return ProposalResult{
			Accepted: false,
			LeaderID: -1,
			Reason:   "No active leader elected; cluster is currently in election or lacks quorum",
		}
	}

	entry, msgs, evts, ok := leader.ProposeCommand(s.tick, trimmed)
	if !ok {
		return ProposalResult{Accepted: false, LeaderID: -1, Reason: "Target node is no longer leader"}
	}
	s.dispatchLocked(msgs)
	s.appendEventsLocked(evts)
	return ProposalResult{
		Accepted: true,
		LeaderID: int(leader.ID()),
		Term:     entry.Term,
		Index:    entry.Index,
		Reason:   fmt.Sprintf("Appended to Leader N%d log at index %d (Term %d)", leader.ID(), entry.Index, entry.Term),
	}
}

func (s *ClusterSimulator) highestTermLeaderLocked() *raft.Node {
	var best *raft.Node
	for _, n := range s.nodes {
		if n.Role() == raft.RoleLeader {
			if best == nil || n.Term() > best.Term() {
				best = n
			}
		}
	}
	return best
}

// CrashNode halts the specified node while preserving its durable log and term.
func (s *ClusterSimulator) CrashNode(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 0 || id >= len(s.nodes) {
		return false
	}
	evts := s.nodes[id].Crash(s.tick)
	s.appendEventsLocked(evts)
	return len(evts) > 0
}

// RecoverNode restarts a crashed node as a Follower.
func (s *ClusterSimulator) RecoverNode(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 0 || id >= len(s.nodes) {
		return false
	}
	evts := s.nodes[id].Recover(s.tick)
	s.appendEventsLocked(evts)
	return len(evts) > 0
}

// TriggerElection forces an election timeout on the specified healthy node.
func (s *ClusterSimulator) TriggerElection(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 0 || id >= len(s.nodes) {
		return false
	}
	msgs, evts := s.nodes[id].StartElection(s.tick)
	s.dispatchLocked(msgs)
	s.appendEventsLocked(evts)
	return len(evts) > 0
}

// SetPartition isolates a subset of nodes into PartitionGroup 1 while keeping remaining nodes in Group 0.
func (s *ClusterSimulator) SetPartition(isolatedIDs []int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	isolated := make(map[int]bool, len(isolatedIDs))
	for _, id := range isolatedIDs {
		isolated[id] = true
	}

	groups := make(map[raft.NodeID]int, len(s.nodes))
	for i := range s.nodes {
		if isolated[i] {
			groups[raft.NodeID(i)] = 1
		} else {
			groups[raft.NodeID(i)] = 0
		}
	}
	s.network.SetPartitions(groups)
	s.partitioned = len(isolated) > 0 && len(isolated) < len(s.nodes)
	s.appendEventsLocked([]raft.Event{{
		Tick:    s.tick,
		Kind:    raft.EventPartitioned,
		NodeID:  -1,
		Message: fmt.Sprintf("Network partitioned: isolated nodes %v from majority", isolatedIDs),
	}})
}

// CreateSplitBrainPartition isolates the current leader (plus one follower if N>=5) to demonstrate minority vs majority quorum behavior.
func (s *ClusterSimulator) CreateSplitBrainPartition() []int {
	s.mu.Lock()
	leader := s.highestTermLeaderLocked()
	n := len(s.nodes)
	s.mu.Unlock()

	var isolated []int
	if leader != nil {
		lid := int(leader.ID())
		isolated = append(isolated, lid)
		if n >= 5 {
			isolated = append(isolated, (lid+1)%n)
		}
	} else {
		isolated = append(isolated, 0)
		if n >= 5 {
			isolated = append(isolated, 1)
		}
	}
	s.SetPartition(isolated)
	return isolated
}

// HealPartition restores full network connectivity across all cluster nodes.
func (s *ClusterSimulator) HealPartition() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.network.HealPartitions()
	s.partitioned = false
	s.appendEventsLocked([]raft.Event{{
		Tick:    s.tick,
		Kind:    raft.EventPartitioned,
		NodeID:  -1,
		Message: "Network partition healed: full cluster mesh restored",
	}})
}

// SetNetworkParams updates latency, jitter, and packet drop probability live.
func (s *ClusterSimulator) SetNetworkParams(baseLatencyTicks, jitterTicks uint64, dropRate float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if baseLatencyTicks < 1 {
		baseLatencyTicks = 1
	}
	if dropRate < 0 {
		dropRate = 0
	}
	if dropRate > 0.85 {
		dropRate = 0.85
	}
	s.cfg.BaseLatencyTicks = baseLatencyTicks
	s.cfg.JitterTicks = jitterTicks
	s.cfg.DropRate = dropRate
	s.network.UpdateConfig(s.cfg)
}

// CrashLeader crashes the active highest-term leader if one exists.
func (s *ClusterSimulator) CrashLeader() int {
	s.mu.Lock()
	leader := s.highestTermLeaderLocked()
	s.mu.Unlock()
	if leader == nil {
		return -1
	}
	s.CrashNode(int(leader.ID()))
	return int(leader.ID())
}

// Snapshot returns the full read-only cluster snapshot.
func (s *ClusterSimulator) Snapshot() ClusterSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked()
}

func (s *ClusterSimulator) snapshotLocked() ClusterSnapshot {
	nodeViews := make([]raft.NodeView, len(s.nodes))
	var highestTerm raft.Term
	var maxCommit raft.LogIndex
	healthy := 0

	for i, n := range s.nodes {
		group := s.network.PartitionGroupOf(n.ID())
		nodeViews[i] = n.View(group)
		if n.Term() > highestTerm {
			highestTerm = n.Term()
		}
		if n.CommitIndex() > maxCommit {
			maxCommit = n.CommitIndex()
		}
		if n.Role() != raft.RoleCrashed {
			healthy++
		}
	}

	leaderID := -1
	if leader := s.highestTermLeaderLocked(); leader != nil {
		leaderID = int(leader.ID())
	}

	sent, dropped := s.network.Stats()
	eventsCopy := make([]raft.Event, len(s.events))
	copy(eventsCopy, s.events)

	return ClusterSnapshot{
		Tick:     s.tick,
		Config:   s.cfg,
		Nodes:    nodeViews,
		Messages: s.network.VisibleMessages(),
		Events:   eventsCopy,
		Metrics: ClusterMetrics{
			CurrentTerm:     highestTerm,
			LeaderID:        leaderID,
			CommittedCount:  uint64(maxCommit),
			TotalSent:       sent,
			TotalDropped:    dropped,
			ElectionsCount:  s.electionsCount,
			HealthyNodes:    healthy,
			HasQuorum:       healthy > len(s.nodes)/2,
			PartitionActive: s.partitioned,
		},
		Invariants: raft.CheckInvariants(s.nodes),
	}
}
