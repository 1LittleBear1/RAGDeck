import { describe, expect, it, vi } from "vitest";
import { fetchAgentRuntimeConfig } from "./runtime-model-config.ts";

describe("fetchAgentRuntimeConfig", () => {
	it("携带内部凭证并读取主模型", async () => {
		const fetchImpl = vi.fn(async () => new Response(JSON.stringify({ data: { primary: {
			provider_id: 3, base_url: "https://model.example/v1", api_key: "secret",
			model_id: "chat-model", name: "诊断模型", parameters: { max_tokens: 2048 },
		} } }), { status: 200, headers: { "Content-Type": "application/json" } }));
		const result = await fetchAgentRuntimeConfig("short-token", { baseUrl: "http://backend/", fetchImpl });
		expect(result.primary.model_id).toBe("chat-model");
		expect(fetchImpl).toHaveBeenCalledWith("http://backend/v1/internal/agent-model", expect.objectContaining({
			headers: { Authorization: "Bearer short-token" },
		}));
	});

	it("后端拒绝时返回可理解的配置错误", async () => {
		const fetchImpl = vi.fn(async () => new Response(JSON.stringify({ message: "尚未绑定模型" }), {
			status: 404, headers: { "Content-Type": "application/json" },
		}));
		await expect(fetchAgentRuntimeConfig("short-token", { fetchImpl })).rejects.toThrow("尚未绑定模型");
	});
});
