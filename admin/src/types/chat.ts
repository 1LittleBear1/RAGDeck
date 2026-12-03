export type AnswerStatus = 'grounded' | 'insufficient_evidence';

export type ChatStatus =
  | 'idle'
  | 'submitting'
  | 'streaming'
  | 'grounded'
  | 'insufficient_evidence'
  | 'failed'
  | 'stopped';

/** 问答模式（对应后端 Domain Profile / strategy_profile）。 */
export type StrategyProfile = 'standard' | 'strict' | 'deep';

export type ChatErrorCode =
  | 'invalid_request'
  | 'unauthorized'
  | 'forbidden'
  | 'knowledge_base_not_found'
  | 'quota_exceeded'
  | 'rate_limited'
  | 'timeout'
  | 'generation_failed'
  | 'retrieval_failed'
  | 'service_unavailable'
  | 'invalid_response'
  | 'network_error';

export interface AnswerRequest {
  conversation_id?: string;
  query: string;
  kb_ids: number[];
  /** 可选回答策略模式：standard=标准问答 / strict=严谨条款 / deep=深度研读。 */
  strategy_profile?: StrategyProfile;
}

export interface Citation {
  kb_id: number;
  document_id: number;
  chunk_id: string;
  chunk_index: number;
  file_name: string;
  content: string;
  page_number?: number;
  section_title?: string;
  source_url?: string;
}

/** Agentic 检索与思考过程步骤。 */
export interface AnswerStep {
  id: string;
  title: string;
  detail?: string;
  status: 'running' | 'completed' | 'failed';
  durationMs?: number;
  toolName?: string;
}

interface AnswerEventIdentity {
  seq?: number;
  request_id: string;
  message_id: string;
}

export interface AnswerStartedData extends AnswerEventIdentity {
  conversation_id?: string;
}

export interface AnswerDeltaData extends AnswerEventIdentity {
  text: string;
}

export interface AnswerCitationsData extends AnswerEventIdentity {
  citations: Citation[];
}

export interface AnswerStepData extends AnswerEventIdentity {
  step_id?: string;
  title: string;
  detail?: string;
  status?: 'running' | 'completed' | 'failed';
  duration_ms?: number;
  tool_name?: string;
}

export interface AnswerCompletedData extends AnswerEventIdentity {
  finish_reason?: string;
  stop_reason?: string;
  retrieval_ms?: number;
  generation_ms?: number;
  total_ms?: number;
  static_prefix_est_tokens?: number;
  usage?: {
    prompt_tokens: number;
    completion_tokens: number;
    total_tokens: number;
    cached_tokens: number;
  };
  answer_status: AnswerStatus;
}

export interface AnswerErrorData extends AnswerEventIdentity {
  error_code: Exclude<ChatErrorCode, 'invalid_response' | 'network_error'>;
  message: string;
  retryable: boolean;
}

export type AnswerStreamEvent =
  | ({ type: 'answer.started' } & AnswerStartedData)
  | ({ type: 'meta'; strategy_profile: string; retrieval_mode: string } & AnswerEventIdentity)
  | ({ type: 'answer.step' } & AnswerStepData)
  | ({ type: 'answer.delta' } & AnswerDeltaData)
  | ({ type: 'answer.citations' } & AnswerCitationsData)
  | ({ type: 'answer.completed' } & AnswerCompletedData)
  | ({ type: 'answer.error' } & AnswerErrorData);

export type ChatMessageRole = 'user' | 'assistant';

export interface ChatMessage {
  id: string;
  role: ChatMessageRole;
  content: string;
  status?: ChatStatus;
  createdAt?: number;
  requestId?: string;
  conversationId?: string;
  citations?: Citation[];
  steps?: AnswerStep[];
  strategyProfile?: StrategyProfile;
}

/** 浏览器本地（及后续云端同步）持久化的对话会话记录。 */
export interface ChatSession {
  source?: 'local' | 'remote';
  id: string;
  title: string;
  kbIds: number[];
  strategyProfile: StrategyProfile;
  messages: ChatMessage[];
  citations: Citation[];
  createdAt: number;
  updatedAt: number;
}

export interface ChatError {
  code: ChatErrorCode;
  message: string;
  retryable: boolean;
  status?: number;
  requestId?: string;
}

export class AnswerStreamError extends Error implements ChatError {
  readonly code: ChatErrorCode;
  readonly status?: number;
  readonly retryable: boolean;
  readonly requestId?: string;

  constructor(
    message: string,
    code: ChatErrorCode,
    status?: number,
    retryable = false,
    requestId?: string
  ) {
    super(message);
    this.name = 'AnswerStreamError';
    this.code = code;
    this.status = status;
    this.retryable = retryable;
    this.requestId = requestId;
  }
}
