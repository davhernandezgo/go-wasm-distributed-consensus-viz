package raft

import "fmt"

// Network simulates an asynchronous, unreliable, partitionable message fabric.
type Network struct {
	rng           RandSource
	cfg           ClusterConfig
	nextMsgID     uint64
	partitions    map[NodeID]int
	inFlight      []Message
	droppedRecent []Message
	totalSent     uint64
	totalDropped  uint64
}

// NewNetwork constructs a healthy fully-connected network fabric.
func NewNetwork(nodeCount int, cfg ClusterConfig, rng RandSource) *Network {
	partitions := make(map[NodeID]int, nodeCount)
	for i := 0; i < nodeCount; i++ {
		partitions[NodeID(i)] = 0
	}
	return &Network{
		rng:           rng,
		cfg:           cfg,
		nextMsgID:     1,
		partitions:    partitions,
		inFlight:      make([]Message, 0, 32),
		droppedRecent: make([]Message, 0, 16),
	}
}

func (net *Network) UpdateConfig(cfg ClusterConfig) {
	net.cfg.BaseLatencyTicks = cfg.BaseLatencyTicks
	net.cfg.JitterTicks = cfg.JitterTicks
	net.cfg.DropRate = cfg.DropRate
}

// SetPartitions assigns partition group IDs per node; nodes in different groups cannot communicate.
func (net *Network) SetPartitions(groups map[NodeID]int) {
	for id, g := range groups {
		net.partitions[id] = g
	}
}

// HealPartitions restores full connectivity across all nodes.
func (net *Network) HealPartitions() {
	for id := range net.partitions {
		net.partitions[id] = 0
	}
}

func (net *Network) PartitionGroupOf(id NodeID) int {
	return net.partitions[id]
}

func (net *Network) CanCommunicate(from, to NodeID) bool {
	return net.partitions[from] == net.partitions[to]
}

// Send schedules an RPC packet onto the simulated wire, modeling partitions, packet loss, and jitter.
func (net *Network) Send(tick uint64, msg Message) (enqueued bool, dropped bool) {
	net.totalSent++
	msg.ID = net.nextMsgID
	net.nextMsgID++
	msg.SentTick = tick

	latency := net.cfg.BaseLatencyTicks
	if latency == 0 {
		latency = 1
	}
	if net.cfg.JitterTicks > 0 {
		latency += uint64(net.rng.Intn(int(net.cfg.JitterTicks) + 1))
	}
	msg.ArrivalTick = tick + latency

	partitionBlocked := !net.CanCommunicate(msg.From, msg.To)
	randomLoss := net.cfg.DropRate > 0 && net.rng.Float64() < net.cfg.DropRate
	if partitionBlocked || randomLoss {
		msg.Dropped = true
		msg.DropTick = tick + maxUint64(1, latency/2)
		net.totalDropped++
		net.droppedRecent = append(net.droppedRecent, msg)
		if len(net.droppedRecent) > 24 {
			net.droppedRecent = net.droppedRecent[len(net.droppedRecent)-24:]
		}
		return false, true
	}

	net.inFlight = append(net.inFlight, msg)
	return true, false
}

// DeliverReady pops all packets whose arrival tick <= current tick (or drops them if a partition occurred mid-flight).
func (net *Network) DeliverReady(tick uint64) (ready []Message, droppedEvents []Event) {
	remaining := net.inFlight[:0]
	for _, msg := range net.inFlight {
		if msg.ArrivalTick <= tick {
			if !net.CanCommunicate(msg.From, msg.To) {
				net.totalDropped++
				msg.Dropped = true
				msg.DropTick = tick
				net.droppedRecent = append(net.droppedRecent, msg)
				droppedEvents = append(droppedEvents, Event{
					Tick:    tick,
					Kind:    EventPacketDropped,
					NodeID:  msg.From,
					Term:    msg.Term,
					Message: fmt.Sprintf("Dropped %s (%d→%d) across partition", msg.Type, msg.From, msg.To),
				})
				continue
			}
			ready = append(ready, msg)
		} else {
			remaining = append(remaining, msg)
		}
	}
	net.inFlight = remaining

	// Expire visual dropped-packet flashes after 10 ticks.
	keptDrops := net.droppedRecent[:0]
	for _, d := range net.droppedRecent {
		if tick <= d.DropTick+10 {
			keptDrops = append(keptDrops, d)
		}
	}
	net.droppedRecent = keptDrops
	return ready, droppedEvents
}

// VisibleMessages returns both active in-flight packets and recent dropped flashes for Canvas rendering.
func (net *Network) VisibleMessages() []Message {
	out := make([]Message, 0, len(net.inFlight)+len(net.droppedRecent))
	out = append(out, net.inFlight...)
	out = append(out, net.droppedRecent...)
	return out
}

func (net *Network) Stats() (sent uint64, dropped uint64) {
	return net.totalSent, net.totalDropped
}

func maxUint64(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}
