import { describe, expect, it } from "vitest";
import { nextForcedToolName } from "./index.ts";

describe("nextForcedToolName", () => {
	it("只在检索和报告尚未完成时强制对应工具", () => {
		expect(nextForcedToolName(undefined)).toBe("retrieve_knowledge");
		expect(nextForcedToolName({})).toBe("submit_rag_diagnosis");
		expect(nextForcedToolName({ citations: [] })).toBeUndefined();
	});
});
