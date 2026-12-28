import type { ClusterSnapshot, NodeView, RaftMessage, RaftRole } from '../domain/RaftSnapshot.ts';
import {
  computeClusterLayout,
  computePacketProgress,
  computeQuadraticBezierPoint,
  type NodeLayout,
  type Point2D
} from '../domain/ViewportGeometry.ts';

const ROLE_COLORS: Record<RaftRole, { fill: string; stroke: string; badge: string; text: string }> = {
  Leader: {
    fill: '#0f2922',
    stroke: '#10b981',
    badge: '#059669',
    text: '#ecfdf5'
  },
  Candidate: {
    fill: '#2b1f0e',
    stroke: '#f59e0b',
    badge: '#d97706',
    text: '#fffbeb'
  },
  Follower: {
    fill: '#0f172a',
    stroke: '#38bdf8',
    badge: '#0284c7',
    text: '#e0f2fe'
  },
  Crashed: {
    fill: '#18181b',
    stroke: '#f43f5e',
    badge: '#e11d48',
    text: '#ffe4e6'
  }
};

function packetColor(msg: RaftMessage): string {
  if (msg.dropped) {
    return '#fb7185';
  }
  switch (msg.type) {
    case 'RequestVote':
      return '#a78bfa';
    case 'RequestVoteReply':
      return msg.voteGranted ? '#34d399' : '#fb7185';
    case 'AppendEntries':
      return msg.entries && msg.entries.length > 0 ? '#fbbf24' : '#22d3ee';
    case 'AppendEntriesReply':
      return msg.success ? '#38bdf8' : '#fb7185';
  }
}

export class CanvasRenderer {
  private readonly canvas: HTMLCanvasElement;
  private readonly ctx: CanvasRenderingContext2D;
  private cssWidth = 760;
  private cssHeight = 520;
  private layouts: readonly NodeLayout[] = [];

  constructor(canvas: HTMLCanvasElement) {
    const context = canvas.getContext('2d');
    if (!context) {
      throw new Error('HTML5 2D Canvas context is unavailable');
    }
    this.canvas = canvas;
    this.ctx = context;
    this.resize();
  }

  resize(): void {
    const rect = this.canvas.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    this.cssWidth = Math.max(340, rect.width || 760);
    this.cssHeight = Math.max(380, rect.height || 520);
    this.canvas.width = Math.round(this.cssWidth * dpr);
    this.canvas.height = Math.round(this.cssHeight * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  getLayouts(): readonly NodeLayout[] {
    return this.layouts;
  }

  render(snapshot: ClusterSnapshot, selectedNodeId: number | null, frameTimeMs: number): void {
    this.layouts = computeClusterLayout(snapshot.nodes.length, this.cssWidth, this.cssHeight);
    const ctx = this.ctx;

    ctx.clearRect(0, 0, this.cssWidth, this.cssHeight);
    this.drawBackgroundGrid(ctx);
    this.drawNetworkLinks(ctx, snapshot.nodes);
    this.drawPartitionZones(ctx, snapshot.nodes);
    this.drawMessages(ctx, snapshot.messages, snapshot.tick);
    this.drawNodes(ctx, snapshot.nodes, selectedNodeId, frameTimeMs);
  }

  private drawBackgroundGrid(ctx: CanvasRenderingContext2D): void {
    ctx.save();
    ctx.strokeStyle = 'rgba(148, 163, 184, 0.06)';
    ctx.lineWidth = 1;
    const step = 32;
    for (let x = 0; x < this.cssWidth; x += step) {
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x, this.cssHeight);
      ctx.stroke();
    }
    for (let y = 0; y < this.cssHeight; y += step) {
      ctx.beginPath();
      ctx.moveTo(0, y);
      ctx.lineTo(this.cssWidth, y);
      ctx.stroke();
    }
    ctx.restore();
  }

  private drawNetworkLinks(ctx: CanvasRenderingContext2D, nodes: readonly NodeView[]): void {
    ctx.save();
    for (let i = 0; i < nodes.length; i++) {
      for (let j = i + 1; j < nodes.length; j++) {
        const a = this.layouts[i];
        const b = this.layouts[j];
        const na = nodes[i];
        const nb = nodes[j];
        if (!a || !b || !na || !nb) {
          continue;
        }
        const partitioned = na.partitionGroup !== nb.partitionGroup;
        ctx.beginPath();
        ctx.moveTo(a.center.x, a.center.y);
        ctx.lineTo(b.center.x, b.center.y);
        if (partitioned) {
          ctx.setLineDash([4, 6]);
          ctx.strokeStyle = 'rgba(244, 63, 94, 0.25)';
          ctx.lineWidth = 1.2;
        } else {
          ctx.setLineDash([]);
          ctx.strokeStyle = 'rgba(56, 189, 248, 0.11)';
          ctx.lineWidth = 1;
        }
        ctx.stroke();
      }
    }
    ctx.restore();
  }

  private drawPartitionZones(ctx: CanvasRenderingContext2D, nodes: readonly NodeView[]): void {
    const isolatedNodes = nodes
      .map((n, idx) => ({ node: n, layout: this.layouts[idx] }))
      .filter((item): item is { node: NodeView; layout: NodeLayout } =>
        item.node.partitionGroup === 1 && item.layout !== undefined
      );

    if (isolatedNodes.length === 0) {
      return;
    }

    ctx.save();
    ctx.strokeStyle = 'rgba(244, 63, 94, 0.65)';
    ctx.fillStyle = 'rgba(244, 63, 94, 0.08)';
    ctx.setLineDash([6, 4]);
    ctx.lineWidth = 1.5;

    for (const item of isolatedNodes) {
      ctx.beginPath();
      ctx.arc(item.layout.center.x, item.layout.center.y, item.layout.radius + 16, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
    }
    ctx.restore();
  }

  private drawMessages(
    ctx: CanvasRenderingContext2D,
    messages: readonly RaftMessage[],
    currentTick: number
  ): void {
    ctx.save();
    for (const msg of messages) {
      const fromLayout = this.layouts[msg.from];
      const toLayout = this.layouts[msg.to];
      if (!fromLayout || !toLayout) {
        continue;
      }

      const t = computePacketProgress(msg, currentTick);
      const pos: Point2D = computeQuadraticBezierPoint(fromLayout.center, toLayout.center, t, 26);
      const color = packetColor(msg);

      if (msg.dropped) {
        ctx.strokeStyle = '#fb7185';
        ctx.lineWidth = 2;
        const size = 5;
        ctx.beginPath();
        ctx.moveTo(pos.x - size, pos.y - size);
        ctx.lineTo(pos.x + size, pos.y + size);
        ctx.moveTo(pos.x + size, pos.y - size);
        ctx.lineTo(pos.x - size, pos.y + size);
        ctx.stroke();
        continue;
      }

      ctx.shadowColor = color;
      ctx.shadowBlur = 10;
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.arc(pos.x, pos.y, msg.entries && msg.entries.length > 0 ? 5.5 : 4, 0, Math.PI * 2);
      ctx.fill();

      ctx.shadowBlur = 0;
      ctx.font = '600 10px ui-monospace, SFMono-Regular, Menlo, monospace';
      ctx.fillStyle = '#e2e8f0';
      ctx.textAlign = 'center';
      ctx.fillText(msg.summary, pos.x, pos.y - 9);
    }
    ctx.restore();
  }

  private drawNodes(
    ctx: CanvasRenderingContext2D,
    nodes: readonly NodeView[],
    selectedNodeId: number | null,
    frameTimeMs: number
  ): void {
    for (let i = 0; i < nodes.length; i++) {
      const node = nodes[i];
      const layout = this.layouts[i];
      if (!node || !layout) {
        continue;
      }
      const colors = ROLE_COLORS[node.role];
      const { x, y } = layout.center;
      const r = layout.radius;

      ctx.save();

      // Leader pulsing halo.
      if (node.role === 'Leader') {
        const pulse = 5 + Math.sin(frameTimeMs / 260) * 3;
        ctx.beginPath();
        ctx.arc(x, y, r + pulse, 0, Math.PI * 2);
        ctx.strokeStyle = 'rgba(16, 185, 129, 0.35)';
        ctx.lineWidth = 3;
        ctx.stroke();
      }

      // Selection ring.
      if (selectedNodeId === node.id) {
        ctx.beginPath();
        ctx.arc(x, y, r + 9, 0, Math.PI * 2);
        ctx.strokeStyle = '#f8fafc';
        ctx.setLineDash([4, 3]);
        ctx.lineWidth = 1.5;
        ctx.stroke();
        ctx.setLineDash([]);
      }

      // Node core circle.
      ctx.beginPath();
      ctx.arc(x, y, r, 0, Math.PI * 2);
      ctx.fillStyle = colors.fill;
      ctx.fill();
      ctx.lineWidth = 2.5;
      ctx.strokeStyle = colors.stroke;
      ctx.stroke();

      // Election timeout countdown ring for Followers & Candidates.
      if (node.role === 'Follower' || node.role === 'Candidate') {
        const ratio = Math.min(1, node.electionElapsed / Math.max(1, node.electionTimeout));
        const start = -Math.PI / 2;
        const end = start + Math.PI * 2 * (1 - ratio);
        ctx.beginPath();
        ctx.arc(x, y, r - 4, start, end);
        ctx.strokeStyle = node.role === 'Candidate' ? '#fbbf24' : 'rgba(56, 189, 248, 0.55)';
        ctx.lineWidth = 2.5;
        ctx.stroke();
      }

      // Node label & Term.
      ctx.fillStyle = colors.text;
      ctx.font = '700 14px ui-sans-serif, system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(`N${node.id}`, x, y - 5);

      ctx.font = '600 10px ui-monospace, SFMono-Regular, Menlo, monospace';
      ctx.fillStyle = '#94a3b8';
      ctx.fillText(`T${node.term} · C${node.commitIndex}`, x, y + 11);

      // Role pill below node.
      const pillW = 72;
      const pillH = 18;
      const pillY = y + r + 8;
      ctx.fillStyle = colors.badge;
      ctx.beginPath();
      ctx.roundRect(x - pillW / 2, pillY, pillW, pillH, 6);
      ctx.fill();

      ctx.fillStyle = '#ffffff';
      ctx.font = '700 9px ui-monospace, SFMono-Regular, Menlo, monospace';
      const label =
        node.role === 'Candidate'
          ? `CAND (${node.votesReceived})`
          : node.role.toUpperCase();
      ctx.fillText(label, x, pillY + 12);

      // Mini replicated log blocks beneath the role pill.
      const maxShown = 6;
      const logSlice = node.log.slice(-maxShown);
      const boxSize = 9;
      const gap = 2;
      const totalW = logSlice.length * boxSize + Math.max(0, logSlice.length - 1) * gap;
      let bx = x - totalW / 2;
      const by = pillY + 23;
      for (const entry of logSlice) {
        const committed = entry.index <= node.commitIndex;
        ctx.fillStyle = committed ? '#10b981' : '#f59e0b';
        ctx.fillRect(bx, by, boxSize, boxSize);
        ctx.strokeStyle = '#0f172a';
        ctx.lineWidth = 1;
        ctx.strokeRect(bx, by, boxSize, boxSize);
        bx += boxSize + gap;
      }

      ctx.restore();
    }
  }
}
