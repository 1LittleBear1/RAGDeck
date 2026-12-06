import { API_BASE_URL } from '@/config/api';
import apiClient from '@/services/api/client';
import { normalizeAPIError } from '@/services/api/errors';

/** 网页 URL 导入请求。 */
export interface ImportDocumentUrlInput {
  kbId: number;
  url: string;
  title?: string;
}

/** 网页 URL 导入返回。 */
export interface ImportDocumentUrlResult {
  document_id: number;
  job_id: number;
  status: string;
  title?: string;
}

/** 文档章节目录节点。 */
export interface DocumentOutlineNode {
  id: string;
  title: string;
  level: number;
  chunk_index?: number;
  page_number?: number;
  children?: DocumentOutlineNode[];
}

/** 文档目录响应。 */
export interface DocumentOutlineResponse {
  document_id: number;
  file_name?: string;
  sections: DocumentOutlineNode[];
}

/** 上下文段落片段。 */
export interface DocumentChunkWindowItem {
  chunk_id: string;
  chunk_index: number;
  content: string;
  page_number?: number;
  section_title?: string;
}

/** 段落扩读窗口响应。 */
export interface DocumentChunkWindowResponse {
  document_id: number;
  center_chunk_index: number;
  chunks: DocumentChunkWindowItem[];
  has_prev?: boolean;
  has_next?: boolean;
}

/** 知识库只读分享链接记录。 */
export interface KnowledgeBaseShareItem {
  id: string | number;
  kb_id: number;
  token: string;
  share_url?: string;
  has_password: boolean;
  expires_at?: string | null;
  daily_limit?: number | null;
  status: 'active' | 'revoked' | 'expired';
  created_at: string;
}

/** 创建只读分享链接入参。 */
export interface CreateKnowledgeBaseShareInput {
  kbId: number;
  password?: string;
  expires_in_days?: number;
  daily_limit?: number;
}

/** 公开分享访客元信息。 */
export interface PublicShareMeta {
  token: string;
  kb_name: string;
  kb_description?: string;
  requires_password: boolean;
  expires_at?: string | null;
  daily_limit?: number | null;
}

/** 公开分享问答结果。 */
export interface PublicShareAnswerResponse {
  answer: string;
  answer_status: 'grounded' | 'insufficient_evidence';
  citations: Array<{
    kb_id: number;
    document_id: number;
    chunk_id: string;
    chunk_index: number;
    file_name: string;
    content: string;
    page_number?: number;
    section_title?: string;
  }>;
}

/** 判断后端接口是否尚未实现（404 / 405 / 501），用于前端优雅降级提示。 */
export function isContractPendingError(error: unknown): boolean {
  const { status } = normalizeAPIError(error);
  return status === 404 || status === 405 || status === 501;
}

/** 粘贴网页 URL 导入到指定资料库。 */
export async function importDocumentByUrl(
  input: ImportDocumentUrlInput
): Promise<ImportDocumentUrlResult> {
  return apiClient.post<ImportDocumentUrlResult, ImportDocumentUrlResult>(
    `${API_BASE_URL}/admin/kb/${input.kbId}/docs/import-url`,
    {
      url: input.url.trim(),
      ...(input.title?.trim() ? { title: input.title.trim() } : {}),
    }
  );
}

/** 获取文档章节目录树。 */
export async function fetchDocumentOutline(docId: number): Promise<DocumentOutlineResponse> {
  return apiClient.get<DocumentOutlineResponse, DocumentOutlineResponse>(
    `${API_BASE_URL}/admin/kb/docs/${docId}/outline`
  );
}

/** 获取指定段落的前后相邻上下文窗口（用于“读上一段 / 读下一段”）。 */
export async function fetchDocumentChunkWindow(params: {
  docId: number;
  chunkIndex: number;
  before?: number;
  after?: number;
}): Promise<DocumentChunkWindowResponse> {
  const { docId, chunkIndex, before = 1, after = 1 } = params;
  return apiClient.get<DocumentChunkWindowResponse, DocumentChunkWindowResponse>(
    `${API_BASE_URL}/admin/kb/docs/${docId}/chunks/window`,
    {
      params: {
        chunk_index: chunkIndex,
        before,
        after,
      },
    }
  );
}

/** 将访客错误翻译为可直接采取行动的提示。 */
export function publicShareErrorMessage(error: unknown): string {
  const { status, response } = normalizeAPIError(error);
  const code = (response as { data?: { code?: string } } | undefined)?.data?.code;
  if (status === 403 && code === 'share_password_invalid') return '访问密码错误，请重新输入';
  if (status === 429 && code === 'share_password_locked') return '密码输错次数过多，请稍后再试';
  if (status === 429) return '今日提问次数已达上限或操作过于频繁';
  if (status === 410 || status === 404) return '分享链接已过期或已被撤销';
  return '分享服务暂不可用，请稍后重试';
}

/** 查询资料库已创建的只读分享链接。 */
export async function listKnowledgeBaseShares(kbId: number): Promise<KnowledgeBaseShareItem[]> {
  const data = (await apiClient.get(`${API_BASE_URL}/admin/kb/${kbId}/shares`)) as
    | KnowledgeBaseShareItem[]
    | { items?: KnowledgeBaseShareItem[] };
  return Array.isArray(data) ? data : (data?.items ?? []);
}

/** 创建资料库只读分享链接。 */
export async function createKnowledgeBaseShare(
  input: CreateKnowledgeBaseShareInput
): Promise<KnowledgeBaseShareItem> {
  return apiClient.post<KnowledgeBaseShareItem, KnowledgeBaseShareItem>(
    `${API_BASE_URL}/admin/kb/${input.kbId}/shares`,
    {
      ...(input.password?.trim() ? { password: input.password.trim() } : {}),
      ...(input.expires_in_days ? { expires_in_days: input.expires_in_days } : {}),
      ...(input.daily_limit != null ? { daily_limit: input.daily_limit } : {}),
    }
  );
}

/** 撤销资料库只读分享链接。 */
export async function revokeKnowledgeBaseShare(
  kbId: number,
  shareId: string | number
): Promise<void> {
  await apiClient.delete(`${API_BASE_URL}/admin/kb/${kbId}/shares/${shareId}`);
}

/** 获取公开只读分享页元信息（免登录访问）。 */
export async function fetchPublicShareMeta(token: string): Promise<PublicShareMeta> {
  return apiClient.get<PublicShareMeta, PublicShareMeta>(
    `${API_BASE_URL}/public/shares/${encodeURIComponent(token)}`
  );
}

/** 在公开只读分享页发起提问（免登录访问）。 */
export async function askPublicShareQuestion(params: {
  token: string;
  query: string;
  password?: string;
}): Promise<PublicShareAnswerResponse> {
  return apiClient.post<PublicShareAnswerResponse, PublicShareAnswerResponse>(
    `${API_BASE_URL}/public/shares/${encodeURIComponent(params.token)}/answer`,
    {
      query: params.query.trim(),
      ...(params.password?.trim() ? { password: params.password.trim() } : {}),
    }
  );
}
