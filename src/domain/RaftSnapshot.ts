export type RaftRole = 'Follower' | 'Candidate' | 'Leader' | 'Crashed';

export type MessageType =
  | 'RequestVote'
  | 'RequestVoteReply'
  | 'AppendEntries'
  | 'AppendEntriesReply';

export interface LogEntry {
  readonly index: number;
  readonly term: number;
  readonly command: string;
}

export interface RaftMessage {
  readonly id: number;
  readonly type: MessageType;
  readonly from: number;
  readonly to: number;
  readonly term: number;
  readonly sentTick: number;
  readonly arrivalTick: number;
  readonly dropped: boolean;
  readonly dropTick?: number;
  readonly voteGranted?: boolean;
  readonly success?: boolean;
  readonly entries?: readonly LogEntry[];
  readonly summary: string;
}

export interface NodeView {
  readonly id: number;
  readonly role: RaftRole;
  readonly term: number;
  readonly votedFor: number;
  readonly commitIndex: number;
  readonly lastApplied: number;
  readonly electionElapsed: number;
  readonly electionTimeout: number;
  readonly votesReceived: number;
  readonly log: readonly LogEntry[];
  readonly appliedCommands: readonly string[];
  readonly partitionGroup: number;
}

export interface RaftEvent {
  readonly tick: number;
  readonly kind: string;
  readonly nodeId: number;
  readonly term: number;
  readonly message: string;
}

export interface InvariantCheck {
  readonly name: string;
  readonly passed: boolean;
  readonly detail: string;
}

export interface SafetyReport {
  readonly allPassed: boolean;
  readonly checks: readonly InvariantCheck[];
}

export interface ClusterConfig {
  readonly nodeCount: number;
  readonly minElectionTicks: number;
  readonly maxElectionTicks: number;
  readonly heartbeatTicks: number;
  readonly baseLatencyTicks: number;
  readonly jitterTicks: number;
  readonly dropRate: number;
  readonly seed: number;
}

export interface ClusterMetrics {
  readonly currentTerm: number;
  readonly leaderId: number;
  readonly committedCount: number;
  readonly totalSent: number;
  readonly totalDropped: number;
  readonly electionsCount: number;
  readonly healthyNodes: number;
  readonly hasQuorum: boolean;
  readonly partitionActive: boolean;
}

export interface ClusterSnapshot {
  readonly tick: number;
  readonly config: ClusterConfig;
  readonly nodes: readonly NodeView[];
  readonly messages: readonly RaftMessage[];
  readonly events: readonly RaftEvent[];
  readonly metrics: ClusterMetrics;
  readonly invariants: SafetyReport;
}

export interface ProposalResult {
  readonly accepted: boolean;
  readonly leaderId: number;
  readonly term: number;
  readonly index: number;
  readonly reason: string;
}

export interface ProposalResponse {
  readonly result: ProposalResult;
  readonly snapshot: ClusterSnapshot;
}

export function parseClusterSnapshot(rawJson: string): ClusterSnapshot {
  const parsed: unknown = JSON.parse(rawJson);
  if (
    typeof parsed !== 'object' ||
    parsed === null ||
    !('tick' in parsed) ||
    !('nodes' in parsed) ||
    !Array.isArray((parsed as { nodes: unknown }).nodes)
  ) {
    throw new Error('Invalid ClusterSnapshot payload returned by Go Wasm runtime');
  }
  return parsed as ClusterSnapshot;
}

export function parseProposalResponse(rawJson: string): ProposalResponse {
  const parsed: unknown = JSON.parse(rawJson);
  if (
    typeof parsed !== 'object' ||
    parsed === null ||
    !('result' in parsed) ||
    !('snapshot' in parsed)
  ) {
    throw new Error('Invalid ProposalResponse payload returned by Go Wasm runtime');
  }
  return parsed as ProposalResponse;
}
