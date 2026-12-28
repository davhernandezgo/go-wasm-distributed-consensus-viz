package raft

// NodeID uniquely identifies a node within a Raft cluster.
type NodeID int

// Term represents a monotonically increasing Raft election term.
type Term uint64

// LogIndex represents a 1-based position in a Raft replicated log (0 means empty).
type LogIndex uint64

// NoVote indicates a node has not voted for any candidate in its current term.
const NoVote NodeID = -1

// Role represents the current state of a Raft state machine.
type Role string

const (
	RoleFollower  Role = "Follower"
	RoleCandidate Role = "Candidate"
	RoleLeader    Role = "Leader"
	RoleCrashed   Role = "Crashed"
)

// MessageType enumerates Raft RPC requests and responses.
type MessageType string

const (
	MsgRequestVote        MessageType = "RequestVote"
	MsgRequestVoteReply   MessageType = "RequestVoteReply"
	MsgAppendEntries      MessageType = "AppendEntries"
	MsgAppendEntriesReply MessageType = "AppendEntriesReply"
)

// LogEntry is a single replicated state machine command in a node's log.
type LogEntry struct {
	Index   LogIndex `json:"index"`
	Term    Term     `json:"term"`
	Command string   `json:"command"`
}

// Message models an in-flight Raft RPC packet traversing the simulated network.
type Message struct {
	ID           uint64      `json:"id"`
	Type         MessageType `json:"type"`
	From         NodeID      `json:"from"`
	To           NodeID      `json:"to"`
	Term         Term        `json:"term"`
	SentTick     uint64      `json:"sentTick"`
	ArrivalTick  uint64      `json:"arrivalTick"`
	Dropped      bool        `json:"dropped"`
	DropTick     uint64      `json:"dropTick,omitempty"`
	LastLogIndex LogIndex    `json:"lastLogIndex,omitempty"`
	LastLogTerm  Term        `json:"lastLogTerm,omitempty"`
	VoteGranted  bool        `json:"voteGranted,omitempty"`
	PrevLogIndex LogIndex    `json:"prevLogIndex,omitempty"`
	PrevLogTerm  Term        `json:"prevLogTerm,omitempty"`
	Entries      []LogEntry  `json:"entries,omitempty"`
	LeaderCommit LogIndex    `json:"leaderCommit,omitempty"`
	Success      bool        `json:"success,omitempty"`
	MatchIndex   LogIndex    `json:"matchIndex,omitempty"`
	ConflictIdx  LogIndex    `json:"conflictIdx,omitempty"`
	ConflictTerm Term        `json:"conflictTerm,omitempty"`
	Summary      string      `json:"summary"`
}

// ClusterConfig configures Raft timing and network simulation parameters.
type ClusterConfig struct {
	NodeCount        int     `json:"nodeCount"`
	MinElectionTicks uint64  `json:"minElectionTicks"`
	MaxElectionTicks uint64  `json:"maxElectionTicks"`
	HeartbeatTicks   uint64  `json:"heartbeatTicks"`
	BaseLatencyTicks uint64  `json:"baseLatencyTicks"`
	JitterTicks      uint64  `json:"jitterTicks"`
	DropRate         float64 `json:"dropRate"`
	Seed             uint64  `json:"seed"`
}

// DefaultConfig returns balanced defaults tuned for 30 ticks/sec Canvas visualization.
func DefaultConfig(nodeCount int) ClusterConfig {
	if nodeCount < 3 {
		nodeCount = 5
	}
	if nodeCount > 9 {
		nodeCount = 9
	}
	return ClusterConfig{
		NodeCount:        nodeCount,
		MinElectionTicks: 48,
		MaxElectionTicks: 88,
		HeartbeatTicks:   12,
		BaseLatencyTicks: 10,
		JitterTicks:      4,
		DropRate:         0.0,
		Seed:             20260808,
	}
}

// EventKind categorizes observable cluster events for the telemetry trace.
type EventKind string

const (
	EventElectionStarted EventKind = "election_started"
	EventLeaderElected   EventKind = "leader_elected"
	EventCommandProposed EventKind = "command_proposed"
	EventEntryCommitted  EventKind = "entry_committed"
	EventNodeCrashed     EventKind = "node_crashed"
	EventNodeRecovered   EventKind = "node_recovered"
	EventPartitioned     EventKind = "partition_updated"
	EventPacketDropped   EventKind = "packet_dropped"
)

// Event represents a domain event recorded by the cluster simulator.
type Event struct {
	Tick    uint64    `json:"tick"`
	Kind    EventKind `json:"kind"`
	NodeID  NodeID    `json:"nodeId"`
	Term    Term      `json:"term"`
	Message string    `json:"message"`
}

// InvariantCheck captures the verification result of a single Raft safety property.
type InvariantCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// SafetyReport aggregates all formal Raft safety invariants checked on each tick.
type SafetyReport struct {
	AllPassed bool             `json:"allPassed"`
	Checks    []InvariantCheck `json:"checks"`
}
