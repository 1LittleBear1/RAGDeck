import type { IntegrationConfigInput, IntegrationConfigTemplates } from '@/types/integration';

function trimTrailingSlash(value: string): string {
  return value.trim().replace(/\/+$/, '');
}

function normalizeMCPURL(value: string): string {
  const normalized = trimTrailingSlash(value);
  return normalized.endsWith('/mcp') ? normalized : `${normalized}/mcp`;
}

function shellSingleQuote(value: string): string {
  return `'${value.replace(/'/g, `'"'"'`)}'`;
}

function jsonString(value: string): string {
  return JSON.stringify(value);
}

function normalizeConfigInput(input: IntegrationConfigInput): IntegrationConfigInput {
  return {
    httpBaseURL: trimTrailingSlash(input.httpBaseURL),
    mcpURL: normalizeMCPURL(input.mcpURL),
    apiKey: input.apiKey,
    kbIds: Array.from(new Set(input.kbIds.filter((id) => Number.isInteger(id) && id > 0))),
  };
}

export function generateMCPConfig(input: IntegrationConfigInput): string {
  const normalized = normalizeConfigInput(input);
  return JSON.stringify(
    {
      mcpServers: {
        ragdeck: {
          type: 'streamable-http',
          url: normalized.mcpURL,
          headers: {
            Authorization: `Bearer ${normalized.apiKey}`,
          },
        },
      },
    },
    null,
    2
  );
}

export function generateHTTPCurlConfig(input: IntegrationConfigInput): string {
  const normalized = normalizeConfigInput(input);
  const endpoint = `${normalized.httpBaseURL}/v1/retrieve`;
  const body = JSON.stringify({ query: '连接测试', kb_ids: normalized.kbIds });

  return [
    `curl -X POST ${shellSingleQuote(endpoint)} \\`,
    `  -H ${shellSingleQuote('Content-Type: application/json')} \\`,
    `  -H ${shellSingleQuote(`Authorization: Bearer ${normalized.apiKey}`)} \\`,
    `  --data ${shellSingleQuote(body)}`,
  ].join('\n');
}

export function generateGoConfig(input: IntegrationConfigInput): string {
  const normalized = normalizeConfigInput(input);
  const endpoint = `${normalized.httpBaseURL}/v1/retrieve`;
  const kbIDs = normalized.kbIds.join(', ');

  return `package main

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "net/http"
)

func main() {
    payload := struct {
        Query string ${'`'}json:"query"${'`'}
        KBIDs []uint64 ${'`'}json:"kb_ids"${'`'}
    }{
        Query: "连接测试",
        KBIDs: []uint64{${kbIDs}},
    }
    body, err := json.Marshal(payload)
    if err != nil {
        panic(err)
    }

    req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, ${jsonString(endpoint)}, bytes.NewReader(body))
    if err != nil {
        panic(err)
    }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Authorization", "Bearer "+${jsonString(normalized.apiKey)})

    resp, err := http.DefaultClient.Do(req)
    if err != nil {
        panic(err)
    }
    fmt.Println(resp.Status)
    if err := resp.Body.Close(); err != nil {
        panic(err)
    }
}`;
}

export function generatePythonConfig(input: IntegrationConfigInput): string {
  const normalized = normalizeConfigInput(input);
  const endpoint = `${normalized.httpBaseURL}/v1/retrieve`;

  return `import requests

response = requests.post(
    ${jsonString(endpoint)},
    headers={
        "Content-Type": "application/json",
        "Authorization": "Bearer " + ${jsonString(normalized.apiKey)},
    },
    json={"query": "连接测试", "kb_ids": ${JSON.stringify(normalized.kbIds)}},
    timeout=120,
)
response.raise_for_status()
print(response.json())`;
}

export function generateIntegrationConfigs(
  input: IntegrationConfigInput
): IntegrationConfigTemplates {
  return {
    mcp: generateMCPConfig(input),
    http: generateHTTPCurlConfig(input),
    go: generateGoConfig(input),
    python: generatePythonConfig(input),
  };
}
