import { describe, expect, it } from 'vitest';
import {
  computeClusterLayout,
  computePacketProgress,
  computeQuadraticBezierPoint,
  hitTestNode
} from '../src/domain/ViewportGeometry.ts';
import type { RaftMessage } from '../src/domain/RaftSnapshot.ts';

describe('ViewportGeometry', () => {
  it('distributes nodes evenly on a ring around the canvas center', () => {
    const layouts = computeClusterLayout(5, 800, 600);
    expect(layouts).toHaveLength(5);
    expect(layouts[0]?.center.x).toBeCloseTo(400, 4);
    expect((layouts[0]?.center.y ?? 999) < 300).toBe(true);

    const pointer = layouts[2]!.center;
    expect(hitTestNode(layouts, pointer)).toBe(2);
    expect(hitTestNode(layouts, { x: 0, y: 0 })).toBeNull();
  });

  it('computes normalized packet progress for active and dropped RPCs', () => {
    const activeMsg: RaftMessage = {
      id: 1,
      type: 'AppendEntries',
      from: 0,
      to: 1,
      term: 1,
      sentTick: 10,
      arrivalTick: 20,
      dropped: false,
      summary: 'HB T1'
    };
    expect(computePacketProgress(activeMsg, 10)).toBe(0);
    expect(computePacketProgress(activeMsg, 15)).toBeCloseTo(0.5, 4);
    expect(computePacketProgress(activeMsg, 25)).toBe(1);

    const droppedMsg: RaftMessage = {
      ...activeMsg,
      dropped: true,
      dropTick: 14
    };
    expect(computePacketProgress(droppedMsg, 12)).toBeCloseTo(0.5, 4);
    expect(computePacketProgress(droppedMsg, 18)).toBe(1);
  });

  it('evaluates curved quadratic Bezier trajectories cleanly', () => {
    const start = { x: 100, y: 100 };
    const end = { x: 300, y: 100 };
    const mid = computeQuadraticBezierPoint(start, end, 0.5, 40);
    expect(mid.x).toBeCloseTo(200, 4);
    expect(mid.y).toBeCloseTo(120, 4);
  });
});
