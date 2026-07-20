import { describe, expect, it } from 'vitest';

import {
  generateGoConfig,
  generateHTTPCurlConfig,
  generateIntegrationConfigs,
  generateMCPConfig,
  generatePythonConfig,
} from '@/services/integrations/config';

const input = {
  httpBaseURL: 'https://rag.example.com/api/',
  mcpURL: 'https://mcp.example.com/',
  apiKey: `rag_a'b"c`,
  kbIds: [3, 3, 7],
};

describe('integration config templates', () => {
  it('生成 MCP Streamable HTTP /mcp 配置和 Bearer Header', () => {
    const parsed = JSON.parse(generateMCPConfig(input)) as {
      mcpServers: {
        ragdeck: { type: string; url: string; headers: { Authorization: string } };
      };
    };

    expect(parsed.mcpServers.ragdeck).toEqual({
      type: 'streamable-http',
      url: 'https://mcp.example.com/mcp',
      headers: { Authorization: `Bearer ${input.apiKey}` },
    });
  });

  it('生成经过 shell 与 JSON 转义的 HTTP curl 模板', () => {
    const config = generateHTTPCurlConfig(input);

    expect(config).toContain("'https://rag.example.com/api/v1/retrieve'");
    expect(config).toContain(`rag_a'"'"'b"c`);
    expect(config).toContain(`'${JSON.stringify({ query: '连接测试', kb_ids: [3, 7] })}'`);
  });

  it('生成显式 URL、Key 和 KB 范围的 Go 模板', () => {
    const config = generateGoConfig(input);

    expect(config).toContain('http.NewRequestWithContext');
    expect(config).toContain('https://rag.example.com/api/v1/retrieve');
    expect(config).toContain('payload := struct');
    expect(config).not.toContain('map[string]interface{}');
    expect(config).toContain('[]uint64{3, 7}');
    expect(config).toContain(JSON.stringify(input.apiKey));
    expect(config).toContain('if err := resp.Body.Close(); err != nil');
  });

  it('生成带 timeout 的 Python requests 模板', () => {
    const config = generatePythonConfig(input);

    expect(config).toContain('requests.post');
    expect(config).toContain('https://rag.example.com/api/v1/retrieve');
    expect(config).toContain('"kb_ids": [3,7]');
    expect(config).toContain('timeout=120');
    expect(config).toContain(JSON.stringify(input.apiKey));
  });

  it('一次返回 MCP、HTTP、Go、Python 四种模板', () => {
    const templates = generateIntegrationConfigs(input);

    expect(Object.keys(templates)).toEqual(['mcp', 'http', 'go', 'python']);
    expect(templates.mcp).toBe(generateMCPConfig(input));
    expect(templates.http).toBe(generateHTTPCurlConfig(input));
    expect(templates.go).toBe(generateGoConfig(input));
    expect(templates.python).toBe(generatePythonConfig(input));
  });
});
