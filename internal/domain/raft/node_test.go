package raft

import (
	"fmt"
	"testing"
)

func testClusterNodes(n int, seed uint64) ([]*Node, *Network, ClusterConfig) {
	cfg := DefaultConfig(n)
	cfg.MinElectionTicks = 15
	cfg.MaxElectionTicks = 28
	cfg.HeartbeatTicks = 4
	cfg.BaseLatencyTicks = 2
	cfg.JitterTicks = 0
	cfg.Seed = seed

	rng := NewSplitMix64(seed)
	net := NewNetwork(n, cfg, rng)
	nodes := make([]*Node, n)
	for i := 0; i < n; i++ {
		nodes[i] = NewNode(NodeID(i), n, cfg, rng)
	}
	return nodes, net, cfg
}

func runTicks(nodes []*Node, net *Network, startTick, count uint64) {
	for t := startTick; t < startTick+count; t++ {
		ready, _ := net.DeliverReady(t)
		for _, msg := range ready {
			out, _ := nodes[msg.To].HandleMessage(t, msg)
			for _, o := range out {
				net.Send(t, o)
			}
		}
		for _, node := range nodes {
			out, _ := node.Tick(t)
			for _, o := range out {
				net.Send(t, o)
			}
		}
		report := CheckInvariants(nodes)
		if !report.AllPassed {
			panic(fmt.Sprintf("safety invariant violated at tick %d: %+v", t, report))
		}
	}
}

func findLeader(nodes []*Node) *Node {
	for _, n := range nodes {
		if n.Role() == RoleLeader {
			return n
		}
	}
	return nil
}

func TestLeaderElectionConvergesAndPreservesSafety(t *testing.T) {
	nodes, net, _ := testClusterNodes(5, 42)
	runTicks(nodes, net, 1, 120)

	leaders := 0
	var leader *Node
	for _, n := range nodes {
		if n.Role() == RoleLeader {
			leaders++
			leader = n
		}
	}
	if leaders != 1 || leader == nil {
		t.Fatalf("expected exactly 1 leader, got %d", leaders)
	}
	if leader.Term() == 0 {
		t.Fatalf("expected leader term >= 1, got %d", leader.Term())
	}
	if report := CheckInvariants(nodes); !report.AllPassed {
		t.Fatalf("expected all safety invariants to pass, got %+v", report)
	}
}

func TestLogReplicationAndQuorumCommit(t *testing.T) {
	nodes, net, _ := testClusterNodes(5, 99)
	runTicks(nodes, net, 1, 80)

	leader := findLeader(nodes)
	if leader == nil {
		t.Fatal("expected leader to be elected")
	}

	for i := 1; i <= 3; i++ {
		_, msgs, _, ok := leader.ProposeCommand(81, fmt.Sprintf("SET k%d=%d", i, i*10))
		if !ok {
			t.Fatalf("leader proposal %d failed", i)
		}
		for _, m := range msgs {
			net.Send(81, m)
		}
	}

	runTicks(nodes, net, 82, 40)

	for _, n := range nodes {
		if n.CommitIndex() != 3 {
			t.Fatalf("node %d commitIndex = %d, want 3", n.ID(), n.CommitIndex())
		}
		if n.LastLogIndex() != 3 {
			t.Fatalf("node %d lastLogIndex = %d, want 3", n.ID(), n.LastLogIndex())
		}
	}
}

func TestStaleCandidateVoteRejectedByMoreUpToDateLog(t *testing.T) {
	cfg := DefaultConfig(3)
	rng := NewSplitMix64(7)
	voter := NewNode(1, 3, cfg, rng)
	voter.currentTerm = 2
	voter.log = []LogEntry{
		{Index: 1, Term: 1, Command: "SET a=1"},
		{Index: 2, Term: 2, Command: "SET b=2"},
	}

	// Candidate has higher term 3, but stale log (lastLogTerm=1 < voter's 2).
	replies := voter.handleRequestVote(Message{
		Type:         MsgRequestVote,
		From:         0,
		To:           1,
		Term:         3,
		LastLogIndex: 1,
		LastLogTerm:  1,
	})
	if len(replies) != 1 {
		t.Fatalf("expected 1 reply, got %d", len(replies))
	}
	if replies[0].VoteGranted {
		t.Fatal("expected vote to be denied to candidate with less up-to-date log (§5.4.1)")
	}
	if voter.Term() != 3 {
		t.Fatalf("expected voter to update term to 3, got %d", voter.Term())
	}
}

func TestAppendEntriesTruncatesConflictingSuffix(t *testing.T) {
	cfg := DefaultConfig(3)
	rng := NewSplitMix64(11)
	follower := NewNode(1, 3, cfg, rng)
	follower.currentTerm = 3
	follower.log = []LogEntry{
		{Index: 1, Term: 1, Command: "SET x=1"},
		{Index: 2, Term: 2, Command: "SET x=stale"},
		{Index: 3, Term: 2, Command: "SET x=orphan"},
	}

	replies, _ := follower.handleAppendEntries(10, Message{
		Type:         MsgAppendEntries,
		From:         0,
		To:           1,
		Term:         3,
		PrevLogIndex: 1,
		PrevLogTerm:  1,
		Entries: []LogEntry{
			{Index: 2, Term: 3, Command: "SET x=canonical"},
		},
		LeaderCommit: 2,
	})
	if len(replies) != 1 || !replies[0].Success {
		t.Fatalf("expected AppendEntries success, got %+v", replies)
	}
	if follower.LastLogIndex() != 2 {
		t.Fatalf("expected conflicting suffix truncated to len 2, got %d", follower.LastLogIndex())
	}
	entry, ok := follower.EntryAt(2)
	if !ok || entry.Command != "SET x=canonical" || entry.Term != 3 {
		t.Fatalf("unexpected entry at index 2: %+v", entry)
	}
	if follower.CommitIndex() != 2 {
		t.Fatalf("expected commitIndex=2, got %d", follower.CommitIndex())
	}
}

func TestLeaderDoesNotCommitPreviousTermEntryAlone(t *testing.T) {
	// Verifies §5.4.2: a new leader only commits prior-term entries indirectly by committing a current-term entry.
	cfg := DefaultConfig(3)
	rng := NewSplitMix64(19)
	leader := NewNode(0, 3, cfg, rng)
	leader.role = RoleLeader
	leader.currentTerm = 3
	leader.log = []LogEntry{{Index: 1, Term: 2, Command: "SET old=1"}}
	leader.nextIndex = map[NodeID]LogIndex{0: 2, 1: 2, 2: 2}
	leader.matchIndex = map[NodeID]LogIndex{0: 1, 1: 0, 2: 0}

	// Peer 1 acknowledges index 1 from term 2 while leader is in term 3.
	leader.handleAppendEntriesReply(20, Message{
		Type:       MsgAppendEntriesReply,
		From:       1,
		To:         0,
		Term:       3,
		Success:    true,
		MatchIndex: 1,
	})
	if leader.CommitIndex() != 0 {
		t.Fatalf("leader violated §5.4.2 by committing previous-term entry directly: commitIndex=%d", leader.CommitIndex())
	}

	// Now leader appends a term-3 entry and peer 1 replicates index 2 -> both commit!
	leader.ProposeCommand(21, "SET new=3")
	leader.handleAppendEntriesReply(22, Message{
		Type:       MsgAppendEntriesReply,
		From:       1,
		To:         0,
		Term:       3,
		Success:    true,
		MatchIndex: 2,
	})
	if leader.CommitIndex() != 2 {
		t.Fatalf("expected commitIndex to advance to 2 via current-term quorum, got %d", leader.CommitIndex())
	}
}

func TestCheckInvariantsDetectsDualLeaders(t *testing.T) {
	cfg := DefaultConfig(3)
	rng := NewSplitMix64(5)
	n0 := NewNode(0, 3, cfg, rng)
	n1 := NewNode(1, 3, cfg, rng)
	n0.role, n0.currentTerm = RoleLeader, 2
	n1.role, n1.currentTerm = RoleLeader, 2

	report := CheckInvariants([]*Node{n0, n1})
	if report.AllPassed {
		t.Fatal("expected CheckInvariants to detect dual leaders in the same term")
	}
}
