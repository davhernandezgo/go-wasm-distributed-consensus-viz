import {
  parseClusterSnapshot,
  parseProposalResponse,
  type ClusterSnapshot,
  type ProposalResponse
} from '../domain/RaftSnapshot.ts';

export interface IRaftEnginePort {
  initCluster(nodeCount: number, seed?: number): ClusterSnapshot;
  step(ticks: number): ClusterSnapshot;
  getSnapshot(): ClusterSnapshot;
  proposeCommand(command: string): ProposalResponse;
  crashNode(id: number): ClusterSnapshot;
  recoverNode(id: number): ClusterSnapshot;
  crashLeader(): ClusterSnapshot;
  triggerElection(id: number): ClusterSnapshot;
  createSplitBrain(): ClusterSnapshot;
  setPartition(isolatedIds: readonly number[]): ClusterSnapshot;
  healPartition(): ClusterSnapshot;
  setNetworkParams(baseLatencyTicks: number, jitterTicks: number, dropRate: number): ClusterSnapshot;
}

interface RawWasmBridge {
  initCluster(nodeCount: number, seed?: number): string;
  step(ticks: number): string;
  getSnapshot(): string;
  proposeCommand(command: string): string;
  crashNode(id: number): string;
  recoverNode(id: number): string;
  crashLeader(): string;
  triggerElection(id: number): string;
  createSplitBrain(): string;
  setPartition(isolatedJson: string): string;
  healPartition(): string;
  setNetworkParams(baseLatencyTicks: number, jitterTicks: number, dropRate: number): string;
}

declare global {
  interface Window {
    Go?: new () => {
      importObject: WebAssembly.Imports;
      run(instance: WebAssembly.Instance): Promise<void>;
    };
    RaftWasmEngine?: RawWasmBridge;
  }
}

function loadScript(src: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const existing = document.querySelector(`script[src="${src}"]`);
    if (existing) {
      resolve();
      return;
    }
    const script = document.createElement('script');
    script.src = src;
    script.async = true;
    script.onload = () => resolve();
    script.onerror = () => reject(new Error(`Failed to load ${src}`));
    document.head.appendChild(script);
  });
}

export class GoWasmAdapter implements IRaftEnginePort {
  private readonly bridge: RawWasmBridge;

  private constructor(bridge: RawWasmBridge) {
    this.bridge = bridge;
  }

  static async load(wasmUrl = '/raft.wasm', wasmExecUrl = '/wasm_exec.js'): Promise<GoWasmAdapter> {
    await loadScript(wasmExecUrl);
    if (!window.Go) {
      throw new Error('Go Wasm runtime (wasm_exec.js) did not initialize window.Go');
    }

    const go = new window.Go();
    let instance: WebAssembly.Instance;
    if (typeof WebAssembly.instantiateStreaming === 'function') {
      try {
        const result = await WebAssembly.instantiateStreaming(fetch(wasmUrl), go.importObject);
        instance = result.instance;
      } catch {
        const response = await fetch(wasmUrl);
        const bytes = await response.arrayBuffer();
        const result = await WebAssembly.instantiate(bytes, go.importObject);
        instance = result.instance;
      }
    } else {
      const response = await fetch(wasmUrl);
      const bytes = await response.arrayBuffer();
      const result = await WebAssembly.instantiate(bytes, go.importObject);
      instance = result.instance;
    }

    void go.run(instance);

    // Wait briefly for Go's main() to register window.RaftWasmEngine before select{}.
    for (let attempt = 0; attempt < 50; attempt++) {
      if (window.RaftWasmEngine) {
        return new GoWasmAdapter(window.RaftWasmEngine);
      }
      await new Promise((r) => setTimeout(r, 10));
    }
    throw new Error('Timed out waiting for Go Wasm bridge RaftWasmEngine');
  }

  initCluster(nodeCount: number, seed = 20260808): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.initCluster(nodeCount, seed));
  }

  step(ticks: number): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.step(ticks));
  }

  getSnapshot(): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.getSnapshot());
  }

  proposeCommand(command: string): ProposalResponse {
    return parseProposalResponse(this.bridge.proposeCommand(command));
  }

  crashNode(id: number): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.crashNode(id));
  }

  recoverNode(id: number): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.recoverNode(id));
  }

  crashLeader(): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.crashLeader());
  }

  triggerElection(id: number): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.triggerElection(id));
  }

  createSplitBrain(): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.createSplitBrain());
  }

  setPartition(isolatedIds: readonly number[]): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.setPartition(JSON.stringify(isolatedIds)));
  }

  healPartition(): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.healPartition());
  }

  setNetworkParams(baseLatencyTicks: number, jitterTicks: number, dropRate: number): ClusterSnapshot {
    return parseClusterSnapshot(this.bridge.setNetworkParams(baseLatencyTicks, jitterTicks, dropRate));
  }
}
