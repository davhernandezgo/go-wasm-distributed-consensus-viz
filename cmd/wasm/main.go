//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/davhernandezgo/go-wasm-distributed-consensus-viz/internal/application/simulator"
	"github.com/davhernandezgo/go-wasm-distributed-consensus-viz/internal/domain/raft"
)

var activeSim = simulator.NewClusterSimulator(raft.DefaultConfig(5))

func toJSONString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"json marshal failed"}`
	}
	return string(b)
}

func initCluster(_ js.Value, args []js.Value) any {
	nodeCount := 5
	seed := uint64(20260808)
	if len(args) >= 1 && args[0].Type() == js.TypeNumber {
		nodeCount = args[0].Int()
	}
	if len(args) >= 2 && args[1].Type() == js.TypeNumber {
		if s := args[1].Int(); s > 0 {
			seed = uint64(s)
		}
	}
	cfg := raft.DefaultConfig(nodeCount)
	cfg.Seed = seed
	activeSim = simulator.NewClusterSimulator(cfg)
	return toJSONString(activeSim.Snapshot())
}

func step(_ js.Value, args []js.Value) any {
	ticks := 1
	if len(args) >= 1 && args[0].Type() == js.TypeNumber {
		ticks = args[0].Int()
	}
	return toJSONString(activeSim.Step(ticks))
}

func getSnapshot(_ js.Value, _ []js.Value) any {
	return toJSONString(activeSim.Snapshot())
}

func proposeCommand(_ js.Value, args []js.Value) any {
	cmd := ""
	if len(args) >= 1 && args[0].Type() == js.TypeString {
		cmd = args[0].String()
	}
	res := activeSim.ProposeCommand(cmd)
	return toJSONString(struct {
		Result   simulator.ProposalResult  `json:"result"`
		Snapshot simulator.ClusterSnapshot `json:"snapshot"`
	}{
		Result:   res,
		Snapshot: activeSim.Snapshot(),
	})
}

func crashNode(_ js.Value, args []js.Value) any {
	if len(args) >= 1 && args[0].Type() == js.TypeNumber {
		activeSim.CrashNode(args[0].Int())
	}
	return toJSONString(activeSim.Snapshot())
}

func recoverNode(_ js.Value, args []js.Value) any {
	if len(args) >= 1 && args[0].Type() == js.TypeNumber {
		activeSim.RecoverNode(args[0].Int())
	}
	return toJSONString(activeSim.Snapshot())
}

func crashLeader(_ js.Value, _ []js.Value) any {
	activeSim.CrashLeader()
	return toJSONString(activeSim.Snapshot())
}

func triggerElection(_ js.Value, args []js.Value) any {
	if len(args) >= 1 && args[0].Type() == js.TypeNumber {
		activeSim.TriggerElection(args[0].Int())
	}
	return toJSONString(activeSim.Snapshot())
}

func createSplitBrain(_ js.Value, _ []js.Value) any {
	activeSim.CreateSplitBrainPartition()
	return toJSONString(activeSim.Snapshot())
}

func setPartition(_ js.Value, args []js.Value) any {
	var ids []int
	if len(args) >= 1 && args[0].Type() == js.TypeString {
		_ = json.Unmarshal([]byte(args[0].String()), &ids)
	}
	activeSim.SetPartition(ids)
	return toJSONString(activeSim.Snapshot())
}

func healPartition(_ js.Value, _ []js.Value) any {
	activeSim.HealPartition()
	return toJSONString(activeSim.Snapshot())
}

func setNetworkParams(_ js.Value, args []js.Value) any {
	latency := uint64(10)
	jitter := uint64(4)
	dropRate := 0.0
	if len(args) >= 1 && args[0].Type() == js.TypeNumber {
		if v := args[0].Int(); v >= 1 {
			latency = uint64(v)
		}
	}
	if len(args) >= 2 && args[1].Type() == js.TypeNumber {
		if v := args[1].Int(); v >= 0 {
			jitter = uint64(v)
		}
	}
	if len(args) >= 3 && args[2].Type() == js.TypeNumber {
		dropRate = args[2].Float()
	}
	activeSim.SetNetworkParams(latency, jitter, dropRate)
	return toJSONString(activeSim.Snapshot())
}

func main() {
	bridge := js.Global().Get("Object").New()
	bridge.Set("initCluster", js.FuncOf(initCluster))
	bridge.Set("step", js.FuncOf(step))
	bridge.Set("getSnapshot", js.FuncOf(getSnapshot))
	bridge.Set("proposeCommand", js.FuncOf(proposeCommand))
	bridge.Set("crashNode", js.FuncOf(crashNode))
	bridge.Set("recoverNode", js.FuncOf(recoverNode))
	bridge.Set("crashLeader", js.FuncOf(crashLeader))
	bridge.Set("triggerElection", js.FuncOf(triggerElection))
	bridge.Set("createSplitBrain", js.FuncOf(createSplitBrain))
	bridge.Set("setPartition", js.FuncOf(setPartition))
	bridge.Set("healPartition", js.FuncOf(healPartition))
	bridge.Set("setNetworkParams", js.FuncOf(setNetworkParams))

	js.Global().Set("RaftWasmEngine", bridge)
	select {}
}
