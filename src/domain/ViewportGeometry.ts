import type { RaftMessage } from './RaftSnapshot.ts';

export interface Point2D {
  readonly x: number;
  readonly y: number;
}

export interface NodeLayout {
  readonly id: number;
  readonly center: Point2D;
  readonly radius: number;
}

export function computeClusterLayout(
  nodeCount: number,
  width: number,
  height: number
): readonly NodeLayout[] {
  if (nodeCount <= 0) {
    return [];
  }
  const cx = width / 2;
  const cy = height / 2;
  const minDim = Math.min(width, height);
  const orbitRadius = Math.max(84, minDim * 0.34);
  const nodeRadius = nodeCount >= 7 ? 32 : 38;

  const layouts: NodeLayout[] = [];
  const startAngle = -Math.PI / 2;
  for (let i = 0; i < nodeCount; i++) {
    const angle = startAngle + (i * Math.PI * 2) / nodeCount;
    layouts.push({
      id: i,
      center: {
        x: cx + orbitRadius * Math.cos(angle),
        y: cy + orbitRadius * Math.sin(angle)
      },
      radius: nodeRadius
    });
  }
  return layouts;
}

export function computePacketProgress(msg: RaftMessage, currentTick: number): number {
  if (msg.dropped) {
    const dropTick = msg.dropTick ?? msg.arrivalTick;
    const total = Math.max(1, dropTick - msg.sentTick);
    const ratio = (currentTick - msg.sentTick) / total;
    return Math.min(1, Math.max(0, ratio));
  }
  const span = Math.max(1, msg.arrivalTick - msg.sentTick);
  const ratio = (currentTick - msg.sentTick) / span;
  return Math.min(1, Math.max(0, ratio));
}

export function computeQuadraticBezierPoint(
  from: Point2D,
  to: Point2D,
  t: number,
  curveOffset = 28
): Point2D {
  const clamped = Math.min(1, Math.max(0, t));
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const len = Math.hypot(dx, dy) || 1;
  // Perpendicular normal so bidirectional RPCs never overlap on the same chord.
  const nx = -dy / len;
  const ny = dx / len;

  const ctrlX = (from.x + to.x) / 2 + nx * curveOffset;
  const ctrlY = (from.y + to.y) / 2 + ny * curveOffset;

  const inv = 1 - clamped;
  return {
    x: inv * inv * from.x + 2 * inv * clamped * ctrlX + clamped * clamped * to.x,
    y: inv * inv * from.y + 2 * inv * clamped * ctrlY + clamped * clamped * to.y
  };
}

export function hitTestNode(
  layouts: readonly NodeLayout[],
  pointer: Point2D
): number | null {
  for (const node of layouts) {
    const dist = Math.hypot(pointer.x - node.center.x, pointer.y - node.center.y);
    if (dist <= node.radius + 6) {
      return node.id;
    }
  }
  return null;
}
