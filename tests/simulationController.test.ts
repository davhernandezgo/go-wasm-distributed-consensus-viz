import { describe, expect, it } from 'vitest';
import { SimulationController } from '../src/application/SimulationController.ts';
import type { ClusterSnapshot, ProposalResponse } from '../src/domain/RaftSnapshot.ts';
import type { IRaftEnginePort } from '../src/infrastructure/GoWasmAdapter.ts';

class StubRaftEngine implements IRaftEnginePort {
  private tick = 0;
  private nodeCount = 5;
  private partitioned = false;
  private crashedIds = new Set<number>();

  private buildSnapshot(): ClusterSnapshot {
    return {
      tick: this.tick,
      config: {
        nodeCount: this.nodeCount,
        minElectionTicks: 48,
        maxElectionTicks: 88,
        heartbeatTicks: 12,
        baseLatencyTicks: 10,
        jitterTicks: 4,
        dropRate: 0,
        seed: 20260808
      },
      nodes: Array.from({ length: this.nodeCount }, (_, id) => ({
        id,
        role: this.crashedIds.has(id) ? 'Crashed' : id === 0 ? 'Leader' : 'Follower',
        term: 1,
        votedFor: 0,
        commitIndex: 1,
        lastApplied: 1,
        electionElapsed: 0,
        electionTimeout: 60,
        votesReceived: id === 0 ? 5 : 0,
        log: [{ index: 1, term: 1, command: 'SET a=1' }],
        appliedCommands: ['SET a=1'],
        partitionGroup: this.partitioned && id === 0 ? 1 : 0
      })),
      messages: [],
      events: [],
      metrics: {
        currentTerm: 1,
        leaderId: this.crashedIds.has(0) ? -1 : 0,
        committedCount: 1,
        totalSent: 10,
        totalDropped: 0,
        electionsCount: 1,
        healthyNodes: this.nodeCount - this.crashedIds.size,
        hasQuorum: this.nodeCount - this.crashedIds.size > this.nodeCount / 2,
        partitionActive: this.partitioned
      },
      invariants: {
        allPassed: true,
        checks: [{ name: 'Election Safety', passed: true, detail: 'At most 1 leader per term' }]
      }
    };
  }

  initCluster(nodeCount: number): ClusterSnapshot {
    this.nodeCount = nodeCount;
    this.tick = 0;
    this.partitioned = false;
    this.crashedIds.clear();
    return this.buildSnapshot();
  }

  step(ticks: number): ClusterSnapshot {
    this.tick += ticks;
    return this.buildSnapshot();
  }

  getSnapshot(): ClusterSnapshot {
    return this.buildSnapshot();
  }

  proposeCommand(command: string): ProposalResponse {
    return {
      result: {
        accepted: true,
        leaderId: 0,
        term: 1,
        index: 2,
        reason: `Accepted ${command}`
      },
      snapshot: this.buildSnapshot()
    };
  }

  crashNode(id: number): ClusterSnapshot {
    this.crashedIds.add(id);
    return this.buildSnapshot();
  }

  recoverNode(id: number): ClusterSnapshot {
    this.crashedIds.delete(id);
    return this.buildSnapshot();
  }

  crashLeader(): ClusterSnapshot {
    this.crashedIds.add(0);
    return this.buildSnapshot();
  }

  triggerElection(): ClusterSnapshot {
    return this.buildSnapshot();
  }

  createSplitBrain(): ClusterSnapshot {
    this.partitioned = true;
    return this.buildSnapshot();
  }

  setPartition(isolatedIds: readonly number[]): ClusterSnapshot {
    this.partitioned = isolatedIds.length > 0;
    return this.buildSnapshot();
  }

  healPartition(): ClusterSnapshot {
    this.partitioned = false;
    return this.buildSnapshot();
  }

  setNetworkParams(): ClusterSnapshot {
    return this.buildSnapshot();
  }
}

describe('SimulationController', () => {
  it('advances fixed-step simulation ticks from animation frames when running', () => {
    const controller = new SimulationController(new StubRaftEngine());
    controller.setTicksPerSecond(20); // 50ms per tick

    expect(controller.advanceFrame(0)).toBe(false);
    expect(controller.advanceFrame(100)).toBe(true);
    expect(controller.getState().snapshot.tick).toBe(2);

    controller.setRunning(false);
    expect(controller.advanceFrame(200)).toBe(false);
    expect(controller.getState().snapshot.tick).toBe(2);
  });

  it('toggles node crash, recovery, partition, and proposals cleanly', () => {
    const controller = new SimulationController(new StubRaftEngine());
    controller.toggleCrashNode(1);
    expect(controller.getState().snapshot.nodes[1]?.role).toBe('Crashed');

    controller.toggleCrashNode(1);
    expect(controller.getState().snapshot.nodes[1]?.role).toBe('Follower');

    controller.createSplitBrain();
    expect(controller.getState().snapshot.metrics.partitionActive).toBe(true);

    controller.healPartition();
    expect(controller.getState().snapshot.metrics.partitionActive).toBe(false);

    const proposal = controller.proposeCommand('SET x=42');
    expect(proposal.result.accepted).toBe(true);
  });

  it('supports subscriptions, single-step, node selection, partition toggles, and resets', () => {
    const controller = new SimulationController(new StubRaftEngine());
    const ticksSeen: number[] = [];
    const unsubscribe = controller.subscribe((snap) => ticksSeen.push(snap.tick));

    expect(controller.toggleRunning()).toBe(false);
    controller.stepOnce(3);
    expect(controller.getState().snapshot.tick).toBe(3);

    controller.selectNode(2);
    expect(controller.getState().selectedNodeId).toBe(2);

    controller.toggleNodePartition(0);
    expect(controller.getState().snapshot.metrics.partitionActive).toBe(true);
    controller.toggleNodePartition(0);
    expect(controller.getState().snapshot.metrics.partitionActive).toBe(false);

    controller.triggerElection(1);
    controller.updateNetworkParams(12, 2, 0.1);
    controller.crashLeader();
    expect(controller.getState().snapshot.metrics.leaderId).toBe(-1);

    controller.resetCluster(3);
    expect(controller.getState().snapshot.nodes).toHaveLength(3);
    expect(controller.getState().selectedNodeId).toBeNull();

    unsubscribe();
    controller.stepOnce(1);
    expect(ticksSeen[ticksSeen.length - 1]).toBe(0);
  });
});
