package raft

import "fmt"

// Node encapsulates a single Raft consensus state machine without external I/O.
type Node struct {
	id               NodeID
	totalNodes       int
	cfg              ClusterConfig
	rng              RandSource
	role             Role
	currentTerm      Term
	votedFor         NodeID
	log              []LogEntry
	commitIndex      LogIndex
	lastApplied      LogIndex
	electionElapsed  uint64
	electionTimeout  uint64
	heartbeatElapsed uint64
	votesReceived    map[NodeID]bool
	nextIndex        map[NodeID]LogIndex
	matchIndex       map[NodeID]LogIndex
}

// NodeView is an immutable read-only projection of a Raft node's state.
type NodeView struct {
	ID              NodeID     `json:"id"`
	Role            Role       `json:"role"`
	Term            Term       `json:"term"`
	VotedFor        NodeID     `json:"votedFor"`
	CommitIndex     LogIndex   `json:"commitIndex"`
	LastApplied     LogIndex   `json:"lastApplied"`
	ElectionElapsed uint64     `json:"electionElapsed"`
	ElectionTimeout uint64     `json:"electionTimeout"`
	VotesReceived   int        `json:"votesReceived"`
	Log             []LogEntry `json:"log"`
	AppliedCommands []string   `json:"appliedCommands"`
	PartitionGroup  int        `json:"partitionGroup"`
}

// NewNode constructs a follower node with randomized election timeout.
func NewNode(id NodeID, totalNodes int, cfg ClusterConfig, rng RandSource) *Node {
	n := &Node{
		id:            id,
		totalNodes:    totalNodes,
		cfg:           cfg,
		rng:           rng,
		role:          RoleFollower,
		currentTerm:   0,
		votedFor:      NoVote,
		log:           make([]LogEntry, 0, 16),
		votesReceived: make(map[NodeID]bool),
		nextIndex:     make(map[NodeID]LogIndex),
		matchIndex:    make(map[NodeID]LogIndex),
	}
	n.resetElectionTimer()
	return n
}

func (n *Node) ID() NodeID            { return n.id }
func (n *Node) Role() Role            { return n.role }
func (n *Node) Term() Term            { return n.currentTerm }
func (n *Node) CommitIndex() LogIndex { return n.commitIndex }
func (n *Node) LastLogIndex() LogIndex {
	return LogIndex(len(n.log))
}

func (n *Node) LastLogTerm() Term {
	if len(n.log) == 0 {
		return 0
	}
	return n.log[len(n.log)-1].Term
}

func (n *Node) termAt(idx LogIndex) Term {
	if idx == 0 || int(idx) > len(n.log) {
		return 0
	}
	return n.log[idx-1].Term
}

func (n *Node) EntryAt(idx LogIndex) (LogEntry, bool) {
	if idx == 0 || int(idx) > len(n.log) {
		return LogEntry{}, false
	}
	return n.log[idx-1], true
}

func (n *Node) resetElectionTimer() {
	n.electionElapsed = 0
	span := int(n.cfg.MaxElectionTicks - n.cfg.MinElectionTicks)
	if span <= 0 {
		n.electionTimeout = n.cfg.MinElectionTicks
		return
	}
	n.electionTimeout = n.cfg.MinElectionTicks + uint64(n.rng.Intn(span+1))
}

func (n *Node) stepDown(term Term) {
	n.currentTerm = term
	n.votedFor = NoVote
	n.role = RoleFollower
	clear(n.votesReceived)
	n.resetElectionTimer()
}

// Tick advances the node's logical clock by one simulation tick and returns outbound RPCs and events.
func (n *Node) Tick(tick uint64) ([]Message, []Event) {
	if n.role == RoleCrashed {
		return nil, nil
	}
	if n.role == RoleLeader {
		n.heartbeatElapsed++
		if n.heartbeatElapsed >= n.cfg.HeartbeatTicks {
			n.heartbeatElapsed = 0
			return n.broadcastAppendEntries(), nil
		}
		return nil, nil
	}

	n.electionElapsed++
	if n.electionElapsed >= n.electionTimeout {
		return n.StartElection(tick)
	}
	return nil, nil
}

// StartElection transitions the node to Candidate, increments term, votes for self, and broadcasts RequestVote.
func (n *Node) StartElection(tick uint64) ([]Message, []Event) {
	if n.role == RoleCrashed {
		return nil, nil
	}
	n.currentTerm++
	n.role = RoleCandidate
	n.votedFor = n.id
	clear(n.votesReceived)
	n.votesReceived[n.id] = true
	n.resetElectionTimer()

	lastIdx := n.LastLogIndex()
	lastTerm := n.LastLogTerm()
	msgs := make([]Message, 0, n.totalNodes-1)
	for peer := NodeID(0); int(peer) < n.totalNodes; peer++ {
		if peer == n.id {
			continue
		}
		msgs = append(msgs, Message{
			Type:         MsgRequestVote,
			From:         n.id,
			To:           peer,
			Term:         n.currentTerm,
			LastLogIndex: lastIdx,
			LastLogTerm:  lastTerm,
			Summary:      fmt.Sprintf("RV T%d", n.currentTerm),
		})
	}
	events := []Event{{
		Tick:    tick,
		Kind:    EventElectionStarted,
		NodeID:  n.id,
		Term:    n.currentTerm,
		Message: fmt.Sprintf("Node %d started election for Term %d", n.id, n.currentTerm),
	}}
	return msgs, events
}

// ProposeCommand appends a client command to the leader's log and triggers replication RPCs.
func (n *Node) ProposeCommand(tick uint64, command string) (LogEntry, []Message, []Event, bool) {
	if n.role != RoleLeader {
		return LogEntry{}, nil, nil, false
	}
	entry := LogEntry{
		Index:   n.LastLogIndex() + 1,
		Term:    n.currentTerm,
		Command: command,
	}
	n.log = append(n.log, entry)
	n.matchIndex[n.id] = entry.Index
	n.nextIndex[n.id] = entry.Index + 1
	n.heartbeatElapsed = 0

	msgs := n.broadcastAppendEntries()
	events := []Event{{
		Tick:    tick,
		Kind:    EventCommandProposed,
		NodeID:  n.id,
		Term:    n.currentTerm,
		Message: fmt.Sprintf("Leader %d appended idx=%d (%s) at Term %d", n.id, entry.Index, command, n.currentTerm),
	}}
	return entry, msgs, events, true
}

// Crash halts the node while preserving durable Raft state (term, votedFor, log).
func (n *Node) Crash(tick uint64) []Event {
	if n.role == RoleCrashed {
		return nil
	}
	n.role = RoleCrashed
	clear(n.votesReceived)
	return []Event{{
		Tick:    tick,
		Kind:    EventNodeCrashed,
		NodeID:  n.id,
		Term:    n.currentTerm,
		Message: fmt.Sprintf("Node %d crashed at Term %d", n.id, n.currentTerm),
	}}
}

// Recover restarts a crashed node as a Follower with its durable log/term intact.
func (n *Node) Recover(tick uint64) []Event {
	if n.role != RoleCrashed {
		return nil
	}
	n.role = RoleFollower
	n.resetElectionTimer()
	return []Event{{
		Tick:    tick,
		Kind:    EventNodeRecovered,
		NodeID:  n.id,
		Term:    n.currentTerm,
		Message: fmt.Sprintf("Node %d recovered as Follower at Term %d", n.id, n.currentTerm),
	}}
}

// HandleMessage routes an incoming Raft RPC according to the state machine rules.
func (n *Node) HandleMessage(tick uint64, msg Message) ([]Message, []Event) {
	if n.role == RoleCrashed {
		return nil, nil
	}
	switch msg.Type {
	case MsgRequestVote:
		return n.handleRequestVote(msg), nil
	case MsgRequestVoteReply:
		return n.handleRequestVoteReply(tick, msg)
	case MsgAppendEntries:
		return n.handleAppendEntries(tick, msg)
	case MsgAppendEntriesReply:
		return n.handleAppendEntriesReply(tick, msg)
	default:
		return nil, nil
	}
}

func (n *Node) handleRequestVote(req Message) []Message {
	if req.Term > n.currentTerm {
		n.stepDown(req.Term)
	}
	reply := Message{
		Type:        MsgRequestVoteReply,
		From:        n.id,
		To:          req.From,
		Term:        n.currentTerm,
		VoteGranted: false,
		Summary:     fmt.Sprintf("RV- T%d", n.currentTerm),
	}
	if req.Term < n.currentTerm {
		return []Message{reply}
	}

	canVote := n.votedFor == NoVote || n.votedFor == req.From
	myLastTerm := n.LastLogTerm()
	myLastIdx := n.LastLogIndex()
	upToDate := req.LastLogTerm > myLastTerm ||
		(req.LastLogTerm == myLastTerm && req.LastLogIndex >= myLastIdx)

	if canVote && upToDate {
		n.votedFor = req.From
		n.resetElectionTimer()
		reply.VoteGranted = true
		reply.Summary = fmt.Sprintf("RV+ T%d", n.currentTerm)
	}
	return []Message{reply}
}

func (n *Node) handleRequestVoteReply(tick uint64, reply Message) ([]Message, []Event) {
	if reply.Term > n.currentTerm {
		n.stepDown(reply.Term)
		return nil, nil
	}
	if n.role != RoleCandidate || reply.Term != n.currentTerm || !reply.VoteGranted {
		return nil, nil
	}

	n.votesReceived[reply.From] = true
	if len(n.votesReceived) > n.totalNodes/2 {
		n.role = RoleLeader
		n.heartbeatElapsed = 0
		lastIdx := n.LastLogIndex()
		for peer := NodeID(0); int(peer) < n.totalNodes; peer++ {
			n.nextIndex[peer] = lastIdx + 1
			n.matchIndex[peer] = 0
		}
		n.matchIndex[n.id] = lastIdx

		events := []Event{{
			Tick:    tick,
			Kind:    EventLeaderElected,
			NodeID:  n.id,
			Term:    n.currentTerm,
			Message: fmt.Sprintf("Node %d elected Leader for Term %d (%d/%d votes)", n.id, n.currentTerm, len(n.votesReceived), n.totalNodes),
		}}
		return n.broadcastAppendEntries(), events
	}
	return nil, nil
}

func (n *Node) handleAppendEntries(tick uint64, req Message) ([]Message, []Event) {
	if req.Term > n.currentTerm {
		n.stepDown(req.Term)
	}
	reply := Message{
		Type:    MsgAppendEntriesReply,
		From:    n.id,
		To:      req.From,
		Term:    n.currentTerm,
		Success: false,
		Summary: fmt.Sprintf("AE- T%d", n.currentTerm),
	}
	if req.Term < n.currentTerm {
		return []Message{reply}, nil
	}

	if n.role == RoleCandidate {
		n.role = RoleFollower
		clear(n.votesReceived)
	}
	n.resetElectionTimer()

	// §5.3 Log consistency check at PrevLogIndex / PrevLogTerm.
	if req.PrevLogIndex > 0 {
		if req.PrevLogIndex > n.LastLogIndex() {
			reply.ConflictIdx = n.LastLogIndex() + 1
			reply.ConflictTerm = 0
			return []Message{reply}, nil
		}
		actualTerm := n.termAt(req.PrevLogIndex)
		if actualTerm != req.PrevLogTerm {
			reply.ConflictTerm = actualTerm
			firstOfTerm := req.PrevLogIndex
			for firstOfTerm > 1 && n.termAt(firstOfTerm-1) == actualTerm {
				firstOfTerm--
			}
			reply.ConflictIdx = firstOfTerm
			return []Message{reply}, nil
		}
	}

	// Merge entries and truncate conflicting suffix if needed (§5.3 step 3-4).
	for i, incoming := range req.Entries {
		idx := req.PrevLogIndex + LogIndex(i+1)
		if int(idx) <= len(n.log) {
			if n.log[idx-1].Term != incoming.Term {
				n.log = append([]LogEntry(nil), n.log[:idx-1]...)
				n.log = append(n.log, req.Entries[i:]...)
				break
			}
		} else {
			n.log = append(n.log, req.Entries[i:]...)
			break
		}
	}

	var events []Event
	lastNewIndex := req.PrevLogIndex + LogIndex(len(req.Entries))
	if req.LeaderCommit > n.commitIndex {
		newCommit := req.LeaderCommit
		if lastNewIndex < newCommit {
			newCommit = lastNewIndex
		}
		if newCommit > n.commitIndex {
			n.commitIndex = newCommit
			n.lastApplied = n.commitIndex
			events = append(events, Event{
				Tick:    tick,
				Kind:    EventEntryCommitted,
				NodeID:  n.id,
				Term:    n.currentTerm,
				Message: fmt.Sprintf("Follower %d committed up to idx=%d", n.id, n.commitIndex),
			})
		}
	}

	reply.Success = true
	reply.MatchIndex = lastNewIndex
	if len(req.Entries) > 0 {
		reply.Summary = fmt.Sprintf("AE+ #%d", reply.MatchIndex)
	} else {
		reply.Summary = fmt.Sprintf("HB+ T%d", n.currentTerm)
	}
	return []Message{reply}, events
}

func (n *Node) handleAppendEntriesReply(tick uint64, reply Message) ([]Message, []Event) {
	if reply.Term > n.currentTerm {
		n.stepDown(reply.Term)
		return nil, nil
	}
	if n.role != RoleLeader || reply.Term != n.currentTerm {
		return nil, nil
	}

	if !reply.Success {
		if reply.ConflictIdx > 0 {
			n.nextIndex[reply.From] = reply.ConflictIdx
		} else if n.nextIndex[reply.From] > 1 {
			n.nextIndex[reply.From]--
		}
		return []Message{n.buildAppendEntriesFor(reply.From)}, nil
	}

	if reply.MatchIndex > n.matchIndex[reply.From] {
		n.matchIndex[reply.From] = reply.MatchIndex
	}
	if next := n.matchIndex[reply.From] + 1; next > n.nextIndex[reply.From] {
		n.nextIndex[reply.From] = next
	}

	// §5.3 & §5.4.2: Advance commitIndex only for entries from currentTerm replicated on a majority.
	var events []Event
	for idx := n.LastLogIndex(); idx > n.commitIndex; idx-- {
		if n.termAt(idx) != n.currentTerm {
			continue
		}
		replicated := 1 // leader itself
		for peer := NodeID(0); int(peer) < n.totalNodes; peer++ {
			if peer != n.id && n.matchIndex[peer] >= idx {
				replicated++
			}
		}
		if replicated > n.totalNodes/2 {
			n.commitIndex = idx
			n.lastApplied = idx
			events = append(events, Event{
				Tick:    tick,
				Kind:    EventEntryCommitted,
				NodeID:  n.id,
				Term:    n.currentTerm,
				Message: fmt.Sprintf("Leader %d committed quorum idx=%d at Term %d", n.id, idx, n.currentTerm),
			})
			break
		}
	}

	// If peer still lags behind, pipeline next chunk immediately.
	if n.nextIndex[reply.From] <= n.LastLogIndex() {
		return []Message{n.buildAppendEntriesFor(reply.From)}, events
	}
	return nil, events
}

func (n *Node) broadcastAppendEntries() []Message {
	msgs := make([]Message, 0, n.totalNodes-1)
	for peer := NodeID(0); int(peer) < n.totalNodes; peer++ {
		if peer == n.id {
			continue
		}
		msgs = append(msgs, n.buildAppendEntriesFor(peer))
	}
	return msgs
}

func (n *Node) buildAppendEntriesFor(peer NodeID) Message {
	nextIdx := n.nextIndex[peer]
	if nextIdx == 0 {
		nextIdx = 1
	}
	prevIdx := nextIdx - 1
	prevTerm := n.termAt(prevIdx)

	var entries []LogEntry
	if int(nextIdx) <= len(n.log) {
		slice := n.log[nextIdx-1:]
		entries = make([]LogEntry, len(slice))
		copy(entries, slice)
	}
	summary := fmt.Sprintf("HB T%d", n.currentTerm)
	if len(entries) > 0 {
		summary = fmt.Sprintf("AE #%d..%d", entries[0].Index, entries[len(entries)-1].Index)
	}
	return Message{
		Type:         MsgAppendEntries,
		From:         n.id,
		To:           peer,
		Term:         n.currentTerm,
		PrevLogIndex: prevIdx,
		PrevLogTerm:  prevTerm,
		Entries:      entries,
		LeaderCommit: n.commitIndex,
		Summary:      summary,
	}
}

// View returns an immutable snapshot projection of the node suitable for UI rendering.
func (n *Node) View(partitionGroup int) NodeView {
	logCopy := make([]LogEntry, len(n.log))
	copy(logCopy, n.log)

	appliedLimit := int(n.lastApplied)
	if appliedLimit > len(n.log) {
		appliedLimit = len(n.log)
	}
	applied := make([]string, 0, appliedLimit)
	for i := 0; i < appliedLimit; i++ {
		applied = append(applied, n.log[i].Command)
	}

	return NodeView{
		ID:              n.id,
		Role:            n.role,
		Term:            n.currentTerm,
		VotedFor:        n.votedFor,
		CommitIndex:     n.commitIndex,
		LastApplied:     n.lastApplied,
		ElectionElapsed: n.electionElapsed,
		ElectionTimeout: n.electionTimeout,
		VotesReceived:   len(n.votesReceived),
		Log:             logCopy,
		AppliedCommands: applied,
		PartitionGroup:  partitionGroup,
	}
}
