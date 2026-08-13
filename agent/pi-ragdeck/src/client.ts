import { parseDiagnosisResponse, parseRetrieveResponse, RagDeckContractError } from "./schemas.ts";
import type { RetrievalDiagnosis, RetrieveResult } from "./types.ts";

/** 409 TRACE_NOT_READY 的有限重试间隔（毫秒），最多重试 2 次。 */
export const DIAGNOSIS_RETRY_DELAYS_MS: readonly number[] = [100, 300];

export interface RagDeckClientOptions {
	baseUrl: string;
	apiKey: string;
	timeoutMs: number;
	/** 测试注入点，默认使用全局 fetch。 */
	fetchImpl?: typeof globalThis.fetch;
	/** 测试注入点，默认使用真实定时器。 */
	sleep?: (ms: number) => Promise<void>;
	retryDelaysMs?: readonly number[];
}

export interface RetrieveParams {
	query: string;
	kbIds: number[];
	topK: number | undefined;
}

/** RAGDeck 请求失败错误；消息只包含状态语义，不包含 API Key。 */
export class RagDeckRequestError extends Error {
	readonly status: number | undefined;

	constructor(message: string, status: number | undefined) {
		super(message);
		this.name = "RagDeckRequestError";
		this.status = status;
	}
}

/** 用户取消导致的中止；调用方不得把它降级为诊断不可用。 */
export class RagDeckCancelledError extends Error {
	constructor(message: string) {
		super(message);
		this.name = "RagDeckCancelledError";
	}
}

/** 调用范围，用于区分错误提示中的权限要求。 */
type RequestScope = "retrieve" | "diagnosis";

const SCOPE_LABEL: Record<RequestScope, string> = { retrieve: "检索", diagnosis: "诊断" };
const SCOPE_PERMISSION: Record<RequestScope, string> = {
	retrieve: "需要 retrieve 权限与对应 KB 读取范围",
	diagnosis: "需要 diagnosis:read 权限与对应 KB 读取范围",
};

function describeStatus(status: number, scope: RequestScope): string {
	const label = SCOPE_LABEL[scope];
	if (status === 400) return `RAGDeck ${label} 请求参数不合法（400 INVALID_REQUEST）`;
	if (status === 401) return `RAGDeck ${label} 认证失败（401，请检查 API Key 是否有效、未撤销且未过期）`;
	if (status === 403) return `RAGDeck ${label} 权限不足（403 PERMISSION_DENIED，${SCOPE_PERMISSION[scope]}）`;
	if (status === 404) return `RAGDeck ${label} 未找到对应请求（404 RETRIEVE_TRACE_NOT_FOUND）`;
	if (status === 409) return `RAGDeck ${label} Trace 尚未可读（409 TRACE_NOT_READY）`;
	if (status === 429) return `RAGDeck ${label} 超出调用配额（429 QUOTA_EXCEEDED）`;
	if (status >= 500) return `RAGDeck ${label} 服务异常（${status}）`;
	return `RAGDeck ${label} 请求失败（${status}）`;
}

function defaultSleep(ms: number): Promise<void> {
	return new Promise((resolve) => setTimeout(resolve, ms));
}

/** RAGDeck HTTP 客户端：负责超时、取消、状态码映射和 409 有限重试。 */
export class RagDeckClient {
	readonly #baseUrl: string;
	readonly #apiKey: string;
	readonly #timeoutMs: number;
	readonly #fetchImpl: typeof globalThis.fetch | undefined;
	readonly #sleep: (ms: number) => Promise<void>;
	readonly #retryDelaysMs: readonly number[];

	constructor(options: RagDeckClientOptions) {
		this.#baseUrl = options.baseUrl.replace(/\/$/, "");
		this.#apiKey = options.apiKey;
		this.#timeoutMs = options.timeoutMs;
		this.#fetchImpl = options.fetchImpl;
		this.#sleep = options.sleep ?? defaultSleep;
		this.#retryDelaysMs = options.retryDelaysMs ?? DIAGNOSIS_RETRY_DELAYS_MS;
	}

	async #request(
		path: string,
		init: { method: string; body?: string },
		scope: RequestScope,
		signal: AbortSignal | undefined,
	) {
		const label = SCOPE_LABEL[scope];
		const timeoutController = new AbortController();
		const timeout = setTimeout(() => timeoutController.abort(), this.#timeoutMs);
		const requestSignal = signal ? AbortSignal.any([signal, timeoutController.signal]) : timeoutController.signal;
		const fetchImpl = this.#fetchImpl ?? globalThis.fetch;
		try {
			const response = await fetchImpl(`${this.#baseUrl}${path}`, {
				method: init.method,
				headers: { Authorization: `Bearer ${this.#apiKey}`, "Content-Type": "application/json" },
				...(init.body === undefined ? {} : { body: init.body }),
				signal: requestSignal,
			});
			if (!response.ok) throw new RagDeckRequestError(describeStatus(response.status, scope), response.status);
			return (await response.json()) as unknown;
		} catch (error: unknown) {
			if (signal?.aborted) throw new RagDeckCancelledError(`RAGDeck ${label} 请求已取消`);
			if (timeoutController.signal.aborted) {
				throw new RagDeckRequestError(`RAGDeck ${label} 请求超时（${this.#timeoutMs}ms）`, undefined);
			}
			if (error instanceof RagDeckRequestError) throw error;
			if (error instanceof Error) throw error;
			throw new RagDeckRequestError(`RAGDeck ${label} 请求失败`, undefined);
		} finally {
			clearTimeout(timeout);
		}
	}

	/** 调用检索接口并严格解析响应。 */
	async retrieve(params: RetrieveParams, signal: AbortSignal | undefined): Promise<RetrieveResult> {
		const body = JSON.stringify({
			query: params.query,
			kb_ids: params.kbIds,
			...(params.topK === undefined ? {} : { top_k: params.topK }),
		});
		return parseRetrieveResponse(await this.#request("/v1/retrieve", { method: "POST", body }, "retrieve", signal));
	}

	/** 读取 compact 诊断；409 按固定间隔最多重试 2 次。 */
	async diagnose(requestId: string, signal: AbortSignal | undefined): Promise<RetrievalDiagnosis> {
		const path = `/v1/retrieve/${encodeURIComponent(requestId)}/diagnosis?detail=compact`;
		for (let attempt = 0; ; attempt++) {
			try {
				const diagnosis = parseDiagnosisResponse(await this.#request(path, { method: "GET" }, "diagnosis", signal));
				if (diagnosis.requestId !== requestId) {
					throw new RagDeckContractError(
						`RAGDeck 诊断响应的 request_id 与本轮请求不一致：期望 ${requestId}，实际 ${diagnosis.requestId}`,
					);
				}
				return diagnosis;
			} catch (error: unknown) {
				const retryable =
					error instanceof RagDeckRequestError && error.status === 409 && attempt < this.#retryDelaysMs.length;
				if (!retryable) throw error;
				await this.#sleep(this.#retryDelaysMs[attempt]);
			}
		}
	}
}
