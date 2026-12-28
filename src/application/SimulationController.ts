import type { ClusterSnapshot, ProposalResponse } from '../domain/RaftSnapshot.ts';
import type { IRaftEnginePort } from '../infrastructure/GoWasmAdapter.ts';

export type SnapshotListener = (snapshot: ClusterSnapshot) => void;

export interface ControllerState {
  readonly running: boolean;
  readonly ticksPerSecond: number;
  readonly selectedNodeId: number | null;
  readonly snapshot: ClusterSnapshot;
}

export class SimulationController {
  private readonly engine: IRaftEnginePort;
  private readonly listeners = new Set<SnapshotListener>();
  private running = true;
  private ticksPerSecond = 24;
  private selectedNodeId: number | null = null;
  private latestSnapshot: ClusterSnapshot;
  private accumulatorMs = 0;
  private lastFrameTs: number | null = null;

  constructor(engine: IRaftEnginePort) {
    this.engine = engine;
    this.latestSnapshot = this.engine.initCluster(5);
  }

  subscribe(listener: SnapshotListener): () => void {
    this.listeners.add(listener);
    listener(this.latestSnapshot);
    return () => {
      this.listeners.delete(listener);
    };
  }

  getState(): ControllerState {
    return {
      running: this.running,
      ticksPerSecond: this.ticksPerSecond,
      selectedNodeId: this.selectedNodeId,
      snapshot: this.latestSnapshot
    };
  }

  setRunning(running: boolean): void {
    this.running = running;
    this.lastFrameTs = null;
    this.accumulatorMs = 0;
  }

  toggleRunning(): boolean {
    this.setRunning(!this.running);
    return this.running;
  }

  setTicksPerSecond(tps: number): void {
    this.ticksPerSecond = Math.min(90, Math.max(4, tps));
  }

  selectNode(nodeId: number | null): void {
    this.selectedNodeId = nodeId;
  }

  advanceFrame(timestampMs: number): boolean {
    if (!this.running) {
      this.lastFrameTs = timestampMs;
      return false;
    }
    if (this.lastFrameTs === null) {
      this.lastFrameTs = timestampMs;
      return false;
    }
    const deltaMs = Math.min(100, Math.max(0, timestampMs - this.lastFrameTs));
    this.lastFrameTs = timestampMs;
    this.accumulatorMs += deltaMs;

    const tickDurationMs = 1000 / this.ticksPerSecond;
    let stepped = false;
    const stepsDue = Math.floor(this.accumulatorMs / tickDurationMs);
    if (stepsDue > 0) {
      const clampedSteps = Math.min(6, stepsDue);
      this.accumulatorMs -= stepsDue * tickDurationMs;
      this.latestSnapshot = this.engine.step(clampedSteps);
      this.emit();
      stepped = true;
    }
    return stepped;
  }

  stepOnce(ticks = 1): ClusterSnapshot {
    this.latestSnapshot = this.engine.step(ticks);
    this.emit();
    return this.latestSnapshot;
  }

  resetCluster(nodeCount: number, seed?: number): ClusterSnapshot {
    this.selectedNodeId = null;
    this.latestSnapshot = this.engine.initCluster(nodeCount, seed);
    this.emit();
    return this.latestSnapshot;
  }

  proposeCommand(command: string): ProposalResponse {
    const response = this.engine.proposeCommand(command);
    this.latestSnapshot = response.snapshot;
    this.emit();
    return response;
  }

  toggleCrashNode(id: number): ClusterSnapshot {
    const node = this.latestSnapshot.nodes.find((n) => n.id === id);
    if (!node) {
      return this.latestSnapshot;
    }
    this.latestSnapshot =
      node.role === 'Crashed' ? this.engine.recoverNode(id) : this.engine.crashNode(id);
    this.emit();
    return this.latestSnapshot;
  }

  crashLeader(): ClusterSnapshot {
    this.latestSnapshot = this.engine.crashLeader();
    this.emit();
    return this.latestSnapshot;
  }

  triggerElection(id: number): ClusterSnapshot {
    this.latestSnapshot = this.engine.triggerElection(id);
    this.emit();
    return this.latestSnapshot;
  }

  createSplitBrain(): ClusterSnapshot {
    this.latestSnapshot = this.engine.createSplitBrain();
    this.emit();
    return this.latestSnapshot;
  }

  toggleNodePartition(id: number): ClusterSnapshot {
    const currentIsolated = this.latestSnapshot.nodes
      .filter((n) => n.partitionGroup === 1)
      .map((n) => n.id);
    const nextIsolated = currentIsolated.includes(id)
      ? currentIsolated.filter((x) => x !== id)
      : [...currentIsolated, id];
    this.latestSnapshot =
      nextIsolated.length === 0
        ? this.engine.healPartition()
        : this.engine.setPartition(nextIsolated);
    this.emit();
    return this.latestSnapshot;
  }

  healPartition(): ClusterSnapshot {
    this.latestSnapshot = this.engine.healPartition();
    this.emit();
    return this.latestSnapshot;
  }

  updateNetworkParams(baseLatencyTicks: number, jitterTicks: number, dropRate: number): ClusterSnapshot {
    this.latestSnapshot = this.engine.setNetworkParams(baseLatencyTicks, jitterTicks, dropRate);
    this.emit();
    return this.latestSnapshot;
  }

  private emit(): void {
    for (const listener of this.listeners) {
      listener(this.latestSnapshot);
    }
  }
}
