export type AnswerStatus = 'grounded' | 'insufficient_evidence';

export type ChatStatus =
  'idle' | 'submitting' | 'streaming' | 'grounded' | 'insufficient_evidence' | 'failed' | 'stopped';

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

interface AnswerEventIdentity {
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

export interface AnswerCompletedData extends AnswerEventIdentity {
  answer_status: AnswerStatus;
}

export interface AnswerErrorData extends AnswerEventIdentity {
  error_code: Exclude<ChatErrorCode, 'invalid_response' | 'network_error'>;
  message: string;
  retryable: boolean;
}

export type AnswerStreamEvent =
  | ({ type: 'answer.started' } & AnswerStartedData)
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
