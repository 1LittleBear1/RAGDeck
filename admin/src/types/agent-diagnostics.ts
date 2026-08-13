export type AgentReliability = 'reliable' | 'warning' | 'unreliable' | 'insufficient_evidence';

export type RetrievalFindingCode =
  | 'TRACE_INCOMPLETE'
  | 'PIPELINE_DEGRADED'
  | 'RERANK_DEMOTION'
  | 'TOPK_TRUNCATION_RISK'
  | 'EVIDENCE_INSUFFICIENT';

export type GenerationFindingCode =
  'ANSWER_INCOMPLETE' | 'ANSWER_UNSUPPORTED' | 'ANSWER_SPECULATIVE' | 'CITATION_INVALID';

export interface AgentRetrievalFinding {
  code: RetrievalFindingCode;
  stage: string;
  severity: 'info' | 'warning' | 'critical';
  summary: string;
  evidence: string[];
  suggestions: string[];
  confidence: number;
}

export interface AgentGenerationFinding {
  code: GenerationFindingCode;
  summary: string;
  source: 'agent_model_judgment' | 'pi_extension_rule';
}

export interface AgentDiagnosticReport {
  requestId: string;
  answer: string;
  citations: Array<{
    chunkId: string;
    documentId: number;
    fileName: string;
  }>;
  reliability: AgentReliability;
  retrievalFindings: AgentRetrievalFinding[];
  generationFindings: AgentGenerationFinding[];
  suggestions: string[];
  confidence: number;
}

export interface AgentRetrievedItem {
  chunkId: string;
  documentId: number;
  fileName: string;
  content: string;
  score?: number;
}

export interface AgentRetrievalDiagnosis {
  requestId: string;
  traceVersion: string;
  diagnosticVersion: 'retrieval-diagnosis-v1';
  status: 'healthy' | 'warning' | 'critical' | 'insufficient_trace';
  confidence: number;
  findings: AgentRetrievalFinding[];
  summary: {
    originalQuery: string;
    rewrittenQuery: string;
    candidateTopK: number;
    finalTopK: number;
    evidenceGateResult: 'pass' | 'refused' | 'disabled' | 'degraded_pass' | '';
    degraded: boolean;
    stageDurationsMs: Record<string, number>;
  };
}

export interface AgentDiagnosisDemoResult {
  mode: 'real';
  question: string;
  kbId: number;
  topK: number;
  model: { provider: string; id: string };
  modelCallCount: number;
  requestId: string;
  retrievedItems: AgentRetrievedItem[];
  diagnosis: AgentRetrievalDiagnosis;
  diagnosisAvailable: boolean;
  diagnosisError?: string;
  report: AgentDiagnosticReport;
  citationValidation: {
    originalCount: number;
    retainedCount: number;
    removedCount: number;
    hasInvalidCitation: boolean;
    items: Array<{
      chunkId: string;
      documentId: number;
      fileName: string;
      matched: boolean;
      content: string;
      score?: number;
    }>;
  };
  durationMs: number;
  stages: Array<{
    name: 'agent' | 'retrieve_knowledge' | 'submit_rag_diagnosis';
    label: string;
    status: 'completed' | 'failed';
    durationMs: number;
  }>;
}

export interface RunAgentDiagnosisPayload {
  question: string;
  kbId: number;
  topK: number;
}

export interface AgentDiagnosisSnapshotSummary {
  id: number;
  kbId: number;
  requestId: string;
  question: string;
  reliability: AgentReliability;
  snapshotVersion: 'agent-diagnosis-snapshot-v1';
  createdAt: string;
}

export interface AgentDiagnosisSnapshotDetail {
  id: number;
  snapshotVersion: 'agent-diagnosis-snapshot-v1';
  createdAt: string;
  snapshot: AgentDiagnosisDemoResult;
}
