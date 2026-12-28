package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/davhernandezgo/go-wasm-distributed-consensus-viz/internal/application/simulator"
	"github.com/davhernandezgo/go-wasm-distributed-consensus-viz/internal/domain/raft"
)

func main() {
	nodes := flag.Int("nodes", 5, "Number of Raft nodes in the cluster (3..9)")
	ticks := flag.Int("ticks", 220, "Total simulation ticks to run")
	scenario := flag.String("scenario", "healthy", "Scenario preset: healthy | split-brain | failover")
	flag.Parse()

	sim := simulator.NewClusterSimulator(raft.DefaultConfig(*nodes))
	snap := sim.Step(100)
	fmt.Printf("[tick=%d] Initial election: leader=N%d term=%d invariants=%v\n",
		snap.Tick, snap.Metrics.LeaderID, snap.Metrics.CurrentTerm, snap.Invariants.AllPassed)

	res := sim.ProposeCommand("SET cluster=bootstrapped")
	fmt.Printf("[tick=%d] Proposal accepted=%v (%s)\n", snap.Tick, res.Accepted, res.Reason)

	switch *scenario {
	case "split-brain":
		isolated := sim.CreateSplitBrainPartition()
		fmt.Printf("[tick=%d] Split-brain partition isolated=%v\n", sim.Snapshot().Tick, isolated)
		snap = sim.Step(110)
		fmt.Printf("[tick=%d] Majority elected leader=N%d term=%d\n",
			snap.Tick, snap.Metrics.LeaderID, snap.Metrics.CurrentTerm)
		sim.ProposeCommand("SET partition_winner=majority")
		sim.Step(30)
		sim.HealPartition()
		snap = sim.Step(*ticks)
	case "failover":
		crashed := sim.CrashLeader()
		fmt.Printf("[tick=%d] Crashed leader=N%d\n", sim.Snapshot().Tick, crashed)
		snap = sim.Step(*ticks)
	default:
		snap = sim.Step(*ticks)
	}

	fmt.Printf("[tick=%d] Final state: leader=N%d term=%d committed=%d sent=%d dropped=%d invariants=%v\n",
		snap.Tick, snap.Metrics.LeaderID, snap.Metrics.CurrentTerm,
		snap.Metrics.CommittedCount, snap.Metrics.TotalSent, snap.Metrics.TotalDropped,
		snap.Invariants.AllPassed)

	if !snap.Invariants.AllPassed {
		os.Exit(1)
	}
}
