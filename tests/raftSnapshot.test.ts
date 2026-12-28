import { describe, expect, it } from 'vitest';
import { parseClusterSnapshot, parseProposalResponse } from '../src/domain/RaftSnapshot.ts';

describe('RaftSnapshot parsers', () => {
  it('parses valid ClusterSnapshot JSON payloads', () => {
    const valid = JSON.stringify({
      tick: 12,
      config: { nodeCount: 5 },
      nodes: [],
      messages: [],
      events: [],
      metrics: { currentTerm: 1, leaderId: 0 },
      invariants: { allPassed: true, checks: [] }
    });
    const parsed = parseClusterSnapshot(valid);
    expect(parsed.tick).toBe(12);
    expect(parsed.nodes).toEqual([]);
  });

  it('rejects malformed ClusterSnapshot payloads', () => {
    expect(() => parseClusterSnapshot('{"tick":1}')).toThrow(/Invalid ClusterSnapshot/);
    expect(() => parseClusterSnapshot('null')).toThrow(/Invalid ClusterSnapshot/);
  });

  it('parses valid ProposalResponse and rejects invalid ones', () => {
    const valid = JSON.stringify({
      result: { accepted: true, leaderId: 0, term: 1, index: 1, reason: 'ok' },
      snapshot: { tick: 1, nodes: [] }
    });
    const parsed = parseProposalResponse(valid);
    expect(parsed.result.accepted).toBe(true);
    expect(() => parseProposalResponse('{"foo":1}')).toThrow(/Invalid ProposalResponse/);
  });
});
