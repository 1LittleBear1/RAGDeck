import type { Citation, RetrievalDiagnosis, RetrievedChunk } from "./types.ts";

/** 单个 Session/Turn 的检索运行状态。 */
export interface RagDeckTurnState {
	sessionId: string;
	turnIndex: number;
	/** 用户原始问题（来自 RAGDeck 诊断摘要，不可用时回退为检索查询）。 */
	originalQuery: string;
	/** 模型实际发起的检索查询。 */
	retrievalQuery: string;
	requestId: string;
	items: RetrievedChunk[];
	/** 诊断结果；诊断接口失败时为 Pi 侧生成的 TRACE_INCOMPLETE 降级诊断。 */
	diagnosis: RetrievalDiagnosis;
	/** 是否取到 RAGDeck 真实诊断。 */
	diagnosisAvailable: boolean;
	/** 诊断失败原因，仅用于提示，不含 API Key。 */
	diagnosisError: string | undefined;
	/** submit_rag_diagnosis 校验后的最终引用。 */
	citations: Citation[] | undefined;
}

/**
 * 按 Session/Turn 隔离的运行状态存储。
 * 必须在扩展工厂内部实例化，禁止作为跨会话的模块级全局可变状态。
 */
export class RagDeckRunStateStore {
	readonly #turns = new Map<string, RagDeckTurnState>();

	static key(sessionId: string, turnIndex: number): string {
		return `${sessionId}#${turnIndex}`;
	}

	set(state: RagDeckTurnState): void {
		this.#turns.set(RagDeckRunStateStore.key(state.sessionId, state.turnIndex), state);
	}

	get(sessionId: string, turnIndex: number): RagDeckTurnState | undefined {
		return this.#turns.get(RagDeckRunStateStore.key(sessionId, turnIndex));
	}

	/** 会话结束时清理，避免状态在进程内长期驻留。 */
	clearSession(sessionId: string): void {
		for (const key of [...this.#turns.keys()]) {
			if (key.startsWith(`${sessionId}#`)) this.#turns.delete(key);
		}
	}

	size(): number {
		return this.#turns.size;
	}
}
