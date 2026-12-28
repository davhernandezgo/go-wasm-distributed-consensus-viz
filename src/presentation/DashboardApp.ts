import type { ClusterSnapshot, NodeView } from '../domain/RaftSnapshot.ts';
import { hitTestNode } from '../domain/ViewportGeometry.ts';
import type { SimulationController } from '../application/SimulationController.ts';
import { CanvasRenderer } from './CanvasRenderer.ts';

function escapeHtml(text: string): string {
  return text
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function roleBadgeClass(role: NodeView['role']): string {
  switch (role) {
    case 'Leader':
      return 'bg-emerald-500/20 text-emerald-300 border-emerald-500/40';
    case 'Candidate':
      return 'bg-amber-500/20 text-amber-300 border-amber-500/40';
    case 'Follower':
      return 'bg-sky-500/20 text-sky-300 border-sky-500/40';
    case 'Crashed':
      return 'bg-rose-500/20 text-rose-300 border-rose-500/40';
  }
}

export class DashboardApp {
  private readonly controller: SimulationController;
  private readonly renderer: CanvasRenderer;
  private readonly canvas: HTMLCanvasElement;
  private latestSnapshot: ClusterSnapshot;
  private commandCounter = 1;

  constructor(controller: SimulationController, canvas: HTMLCanvasElement) {
    this.controller = controller;
    this.canvas = canvas;
    this.renderer = new CanvasRenderer(canvas);
    this.latestSnapshot = controller.getState().snapshot;

    this.bindControls();
    this.controller.subscribe((snapshot) => {
      this.latestSnapshot = snapshot;
      this.renderTelemetry(snapshot);
    });

    window.addEventListener('resize', () => this.renderer.resize());
    this.startLoop();
  }

  private startLoop(): void {
    const frame = (ts: number) => {
      this.controller.advanceFrame(ts);
      this.renderer.render(
        this.latestSnapshot,
        this.controller.getState().selectedNodeId,
        ts
      );
      requestAnimationFrame(frame);
    };
    requestAnimationFrame(frame);
  }

  private bindControls(): void {
    const playPauseBtn = document.getElementById('btn-play-pause');
    const stepBtn = document.getElementById('btn-step');
    const resetBtn = document.getElementById('btn-reset');
    const clusterSizeSelect = document.getElementById('select-cluster-size') as HTMLSelectElement | null;
    const speedInput = document.getElementById('input-speed') as HTMLInputElement | null;
    const speedLabel = document.getElementById('label-speed');
    const latencyInput = document.getElementById('input-latency') as HTMLInputElement | null;
    const latencyLabel = document.getElementById('label-latency');
    const dropInput = document.getElementById('input-drop') as HTMLInputElement | null;
    const dropLabel = document.getElementById('label-drop');
    const proposeForm = document.getElementById('form-propose') as HTMLFormElement | null;
    const commandInput = document.getElementById('input-command') as HTMLInputElement | null;
    const proposalFeedback = document.getElementById('proposal-feedback');
    const splitBrainBtn = document.getElementById('btn-split-brain');
    const healBtn = document.getElementById('btn-heal');
    const crashLeaderBtn = document.getElementById('btn-crash-leader');

    playPauseBtn?.addEventListener('click', () => {
      const running = this.controller.toggleRunning();
      playPauseBtn.textContent = running ? 'Pause' : 'Resume';
    });

    stepBtn?.addEventListener('click', () => {
      this.controller.setRunning(false);
      if (playPauseBtn) {
        playPauseBtn.textContent = 'Resume';
      }
      this.controller.stepOnce(1);
    });

    resetBtn?.addEventListener('click', () => {
      const size = Number(clusterSizeSelect?.value ?? '5');
      this.controller.resetCluster(size, Date.now() & 0xfffffff);
      this.updateSelectedNodeInspector();
    });

    clusterSizeSelect?.addEventListener('change', () => {
      const size = Number(clusterSizeSelect.value);
      this.controller.resetCluster(size);
      this.updateSelectedNodeInspector();
    });

    speedInput?.addEventListener('input', () => {
      const tps = Number(speedInput.value);
      this.controller.setTicksPerSecond(tps);
      if (speedLabel) {
        speedLabel.textContent = `${tps} ticks/s`;
      }
    });

    const syncNetwork = () => {
      const lat = Number(latencyInput?.value ?? '10');
      const dropPct = Number(dropInput?.value ?? '0');
      if (latencyLabel) {
        latencyLabel.textContent = `${lat} ticks`;
      }
      if (dropLabel) {
        dropLabel.textContent = `${dropPct}%`;
      }
      this.controller.updateNetworkParams(lat, 4, dropPct / 100);
    };

    latencyInput?.addEventListener('input', syncNetwork);
    dropInput?.addEventListener('input', syncNetwork);

    proposeForm?.addEventListener('submit', (event) => {
      event.preventDefault();
      const raw = commandInput?.value.trim() || `SET key_${this.commandCounter}=${this.commandCounter * 10}`;
      const res = this.controller.proposeCommand(raw);
      if (res.result.accepted) {
        this.commandCounter++;
        if (commandInput) {
          commandInput.value = `SET key_${this.commandCounter}=${this.commandCounter * 10}`;
        }
      }
      if (proposalFeedback) {
        proposalFeedback.textContent = res.result.reason;
        proposalFeedback.className = res.result.accepted
          ? 'text-xs text-emerald-300 mt-2'
          : 'text-xs text-amber-300 mt-2';
      }
    });

    splitBrainBtn?.addEventListener('click', () => this.controller.createSplitBrain());
    healBtn?.addEventListener('click', () => this.controller.healPartition());
    crashLeaderBtn?.addEventListener('click', () => this.controller.crashLeader());

    this.canvas.addEventListener('click', (event) => {
      const rect = this.canvas.getBoundingClientRect();
      const hit = hitTestNode(this.renderer.getLayouts(), {
        x: event.clientX - rect.left,
        y: event.clientY - rect.top
      });
      this.controller.selectNode(hit);
      this.updateSelectedNodeInspector();
    });

    document.getElementById('btn-node-crash')?.addEventListener('click', () => {
      const id = this.controller.getState().selectedNodeId;
      if (id !== null) {
        this.controller.toggleCrashNode(id);
        this.updateSelectedNodeInspector();
      }
    });

    document.getElementById('btn-node-election')?.addEventListener('click', () => {
      const id = this.controller.getState().selectedNodeId;
      if (id !== null) {
        this.controller.triggerElection(id);
      }
    });

    document.getElementById('btn-node-partition')?.addEventListener('click', () => {
      const id = this.controller.getState().selectedNodeId;
      if (id !== null) {
        this.controller.toggleNodePartition(id);
        this.updateSelectedNodeInspector();
      }
    });
  }

  private renderTelemetry(snapshot: ClusterSnapshot): void {
    const setText = (id: string, value: string) => {
      const el = document.getElementById(id);
      if (el) {
        el.textContent = value;
      }
    };

    setText('metric-tick', String(snapshot.tick));
    setText('metric-term', `Term ${snapshot.metrics.currentTerm}`);
    setText(
      'metric-leader',
      snapshot.metrics.leaderId >= 0 ? `N${snapshot.metrics.leaderId}` : 'Electing...'
    );
    setText('metric-committed', String(snapshot.metrics.committedCount));
    setText(
      'metric-packets',
      `${snapshot.metrics.totalSent} / ${snapshot.metrics.totalDropped}`
    );

    const invariantsEl = document.getElementById('invariants-list');
    if (invariantsEl) {
      invariantsEl.innerHTML = snapshot.invariants.checks
        .map(
          (check) => `
          <div class="flex items-center justify-between rounded-lg border px-3 py-2 text-xs ${
            check.passed
              ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/15 text-rose-200'
          }">
            <div>
              <p class="font-semibold">${escapeHtml(check.name)}</p>
              <p class="text-[11px] opacity-80">${escapeHtml(check.detail)}</p>
            </div>
            <span class="rounded px-2 py-0.5 font-mono text-[10px] font-bold ${
              check.passed ? 'bg-emerald-500/30 text-emerald-100' : 'bg-rose-500/40 text-rose-100'
            }">${check.passed ? 'PASS' : 'FAIL'}</span>
          </div>`
        )
        .join('');
    }

    const logTableEl = document.getElementById('replicated-log-table');
    if (logTableEl) {
      logTableEl.innerHTML = snapshot.nodes
        .map((node) => {
          const entriesHtml =
            node.log.length === 0
              ? '<span class="text-slate-500 italic">empty</span>'
              : node.log
                  .slice(-8)
                  .map((e) => {
                    const committed = e.index <= node.commitIndex;
                    return `<span class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[10px] border ${
                      committed
                        ? 'bg-emerald-500/15 text-emerald-200 border-emerald-500/30'
                        : 'bg-amber-500/15 text-amber-200 border-amber-500/30'
                    }">#${e.index} T${e.term}: ${escapeHtml(e.command)}</span>`;
                  })
                  .join(' ');
          return `
            <tr class="border-b border-slate-800/80">
              <td class="py-2 pr-3 font-mono text-xs font-semibold text-slate-200">
                N${node.id}${node.partitionGroup === 1 ? ' <span class="text-rose-400">[ISO]</span>' : ''}
              </td>
              <td class="py-2 pr-3">
                <span class="inline-block rounded border px-2 py-0.5 text-[10px] font-semibold ${roleBadgeClass(node.role)}">${node.role}</span>
              </td>
              <td class="py-2 pr-3 font-mono text-xs text-slate-300">T${node.term}</td>
              <td class="py-2 pr-3 font-mono text-xs text-slate-300">${node.commitIndex}</td>
              <td class="py-2 flex flex-wrap gap-1">${entriesHtml}</td>
            </tr>`;
        })
        .join('');
    }

    const eventsEl = document.getElementById('event-trace-list');
    if (eventsEl) {
      const recent = [...snapshot.events].reverse().slice(0, 14);
      eventsEl.innerHTML = recent
        .map(
          (evt) => `
          <div class="flex items-start gap-2 border-b border-slate-800/60 py-1.5 text-xs">
            <span class="font-mono text-[10px] text-cyan-400 shrink-0">[${evt.tick}]</span>
            <span class="text-slate-300">${escapeHtml(evt.message)}</span>
          </div>`
        )
        .join('');
    }

    this.updateSelectedNodeInspector();
  }

  private updateSelectedNodeInspector(): void {
    const selectedId = this.controller.getState().selectedNodeId;
    const panel = document.getElementById('selected-node-panel');
    const title = document.getElementById('selected-node-title');
    const crashBtn = document.getElementById('btn-node-crash');
    const partBtn = document.getElementById('btn-node-partition');

    if (!panel || !title) {
      return;
    }
    if (selectedId === null) {
      panel.classList.add('opacity-60');
      title.textContent = 'Click any node on the Canvas to inspect or inject faults';
      return;
    }
    const node = this.latestSnapshot.nodes.find((n) => n.id === selectedId);
    if (!node) {
      return;
    }
    panel.classList.remove('opacity-60');
    title.textContent = `Selected: Node N${node.id} · ${node.role} · Term ${node.term} · VotedFor ${
      node.votedFor >= 0 ? `N${node.votedFor}` : 'None'
    }`;
    if (crashBtn) {
      crashBtn.textContent = node.role === 'Crashed' ? 'Recover Node' : 'Crash Node';
    }
    if (partBtn) {
      partBtn.textContent = node.partitionGroup === 1 ? 'Rejoin Mesh' : 'Isolate Node';
    }
  }
}
