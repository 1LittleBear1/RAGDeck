export type RuntimeModel = {
	provider_id: number;
	base_url: string;
	api_key: string;
	model_id: string;
	name: string;
	parameters: Record<string, unknown>;
};

type RuntimeConfigResponse = {
	data?: { primary?: RuntimeModel };
	message?: string;
};

// 内部模型配置仅通过短期 Agent 凭证读取，浏览器不会接触模型明文密钥。
export async function fetchAgentRuntimeConfig(
	internalToken: string,
	options: { baseUrl?: string; fetchImpl?: typeof fetch } = {},
): Promise<{ primary: RuntimeModel }> {
	const baseUrl = (options.baseUrl ?? process.env.RAGDECK_BASE_URL ?? "http://localhost:8899").replace(/\/$/, "");
	const fetchImpl = options.fetchImpl ?? fetch;
	const response = await fetchImpl(`${baseUrl}/v1/internal/agent-model`, {
		headers: { Authorization: `Bearer ${internalToken}` },
		signal: AbortSignal.timeout(15000),
	});
	const body = await response.json() as RuntimeConfigResponse;
	if (!response.ok || !body.data?.primary) {
		throw new Error(body.message ?? "当前用户尚未配置 Pi Agent 模型");
	}
	return { primary: body.data.primary };
}
