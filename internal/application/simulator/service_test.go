package simulator

import (
	"testing"

	"github.com/davhernandezgo/go-wasm-distributed-consensus-viz/internal/domain/raft"
)

func TestSplitBrainPartitionAndHealMaintainsSafety(t *testing.T) {
	sim := NewClusterSimulator(raft.DefaultConfig(5))
	snap := sim.Step(120)
	if snap.Metrics.LeaderID < 0 {
		t.Fatalf("expected elected leader after 120 ticks, got %+v", snap.Metrics)
	}
	initialLeader := snap.Metrics.LeaderID

	// Propose initial entry and let majority commit it.
	res := sim.ProposeCommand("SET balance=100")
	if !res.Accepted {
		t.Fatalf("expected initial proposal accepted, got %+v", res)
	}
	snap = sim.Step(40)
	if snap.Metrics.CommittedCount < 1 {
		t.Fatalf("expected committedCount >= 1 before partition, got %d", snap.Metrics.CommittedCount)
	}

	// Isolate old leader + 1 follower into minority partition; majority of 3 remains connected.
	isolated := sim.CreateSplitBrainPartition()
	if len(isolated) != 2 {
		t.Fatalf("expected 2 isolated nodes in 5-node split-brain, got %v", isolated)
	}

	// Submit a command directly to the isolated minority leader — it must NOT commit without quorum!
	minorityLeader := sim.nodes[initialLeader]
	minorityEntry, msgs, _, ok := minorityLeader.ProposeCommand(sim.Snapshot().Tick, "SET stale=999")
	if !ok {
		t.Fatalf("expected isolated old leader to still think it is leader initially")
	}
	_ = minorityEntry
	sim.mu.Lock()
	sim.dispatchLocked(msgs)
	sim.mu.Unlock()

	// Advance simulation so majority elects a new leader in a higher term (allowing for 1-2 election rounds).
	snap = sim.Step(240)
	if !snap.Invariants.AllPassed {
		t.Fatalf("safety invariants violated during split-brain: %+v", snap.Invariants)
	}
	if snap.Metrics.LeaderID == -1 || snap.Metrics.LeaderID == initialLeader {
		t.Fatalf("expected majority to elect a new leader != %d, got %d (nodes=%+v)", initialLeader, snap.Metrics.LeaderID, snap.Nodes)
	}

	// Commit a canonical command on the new majority leader.
	res2 := sim.ProposeCommand("SET balance=250")
	if !res2.Accepted || res2.LeaderID == initialLeader {
		t.Fatalf("expected proposal accepted by new majority leader, got %+v", res2)
	}
	snap = sim.Step(50)
	if snap.Metrics.CommittedCount < 2 {
		t.Fatalf("expected majority to commit index 2, got %d", snap.Metrics.CommittedCount)
	}

	// Heal network and verify old minority leader steps down and overwrites uncommitted entry!
	sim.HealPartition()
	snap = sim.Step(60)
	if !snap.Invariants.AllPassed {
		t.Fatalf("safety invariants violated after healing partition: %+v", snap.Invariants)
	}
	oldNode := snap.Nodes[initialLeader]
	if oldNode.Role != raft.RoleFollower {
		t.Fatalf("expected former minority leader N%d to step down to Follower, got %s", initialLeader, oldNode.Role)
	}
	if len(oldNode.Log) < 2 || oldNode.Log[1].Command != "SET balance=250" {
		t.Fatalf("expected N%d conflicting minority entry to be overwritten by canonical log, got %+v", initialLeader, oldNode.Log)
	}
}

func TestLeaderCrashAndFailoverRecovery(t *testing.T) {
	sim := NewClusterSimulator(raft.DefaultConfig(5))
	snap := sim.Step(120)
	firstLeader := snap.Metrics.LeaderID
	if firstLeader < 0 {
		t.Fatal("expected initial leader")
	}

	crashed := sim.CrashLeader()
	if crashed != firstLeader {
		t.Fatalf("expected crashed=%d, got %d", firstLeader, crashed)
	}

	snap = sim.Step(140)
	if snap.Metrics.LeaderID < 0 || snap.Metrics.LeaderID == firstLeader {
		t.Fatalf("expected failover leader != %d, got %d", firstLeader, snap.Metrics.LeaderID)
	}
	if snap.Metrics.HealthyNodes != 4 || !snap.Metrics.HasQuorum {
		t.Fatalf("expected 4 healthy nodes with quorum, got %+v", snap.Metrics)
	}

	if !sim.RecoverNode(firstLeader) {
		t.Fatalf("expected RecoverNode(%d) to succeed", firstLeader)
	}
	snap = sim.Step(40)
	if snap.Nodes[firstLeader].Role != raft.RoleFollower {
		t.Fatalf("expected recovered node %d to be Follower, got %s", firstLeader, snap.Nodes[firstLeader].Role)
	}
	if !snap.Invariants.AllPassed {
		t.Fatalf("invariants failed after recovery: %+v", snap.Invariants)
	}
}

func TestSimulatorControlsNetworkParamsAndManualElection(t *testing.T) {
	sim := NewClusterSimulator(raft.DefaultConfig(3))
	sim.SetNetworkParams(4, 1, 0.15)
	if !sim.TriggerElection(1) {
		t.Fatal("expected TriggerElection(1) to succeed")
	}
	snap := sim.Step(80)
	if snap.Metrics.ElectionsCount == 0 {
		t.Fatal("expected ElectionsCount > 0 after manual election")
	}
	if res := sim.ProposeCommand("   "); res.Accepted {
		t.Fatal("expected empty command to be rejected")
	}
	if res := sim.ProposeCommand("SET ok=1"); !res.Accepted {
		t.Fatalf("expected valid command to be accepted, got %+v", res)
	}
}
