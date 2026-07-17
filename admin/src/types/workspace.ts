export type PageStatus = 'initial' | 'loading' | 'empty' | 'partial' | 'error' | 'forbidden';

export type KnowledgeBaseAvailability = 'empty' | 'processing' | 'ready' | 'needs_attention';

export type DocumentLifecycleStatus = 'pending' | 'processing' | 'ready' | 'failed' | 'canceled';

export type ActionableErrorCategory =
  | 'invalid_request'
  | 'unauthorized'
  | 'forbidden'
  | 'not_found'
  | 'conflict'
  | 'quota_exceeded'
  | 'rate_limited'
  | 'server_error'
  | 'timeout'
  | 'network'
  | 'unknown';

export interface ActionableError {
  category: ActionableErrorCategory;
  title: string;
  message: string;
  actionLabel?: string;
  retryable: boolean;
  status?: number;
  requestId?: string;
}

export interface DocumentStatusFact {
  status: string;
  chunkCount: number;
}

export interface KnowledgeBaseAvailabilityInput {
  serverAvailability?: KnowledgeBaseAvailability;
  documents: readonly DocumentStatusFact[];
  jobStatuses: readonly string[];
}

export interface DocumentLifecycleInput {
  documentStatus: string;
  chunkCount: number;
  jobStatus?: string;
}

export type WorkspaceNextAction =
  | 'create_knowledge_base'
  | 'upload_document'
  | 'resolve_failed_job'
  | 'view_processing'
  | 'start_question'
  | 'connect_agent'
  | 'continue_knowledge_base';

export interface WorkspaceProgressFacts {
  knowledgeBaseCount: number;
  documentCount: number;
  failedJobCount: number;
  activeJobCount: number;
  readyDocumentCount: number;
  chatAvailable: boolean;
  hasCompletedQuestion: boolean;
  hasAgentKey: boolean;
}

/** 工作台开始页所需的真实聚合统计。 */
export interface WorkspaceDashboardStats {
  kb_count: number;
  document_count: number;
  processing_job_count: number;
  failed_job_count: number;
}
