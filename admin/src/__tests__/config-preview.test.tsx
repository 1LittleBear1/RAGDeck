import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ConfigPreview } from '@/components/integrations/config-preview';
import type { IntegrationMethod } from '@/components/integrations/integration.helpers';

describe('ConfigPreview', () => {
  beforeEach(() => {
    Object.assign(navigator, {
      clipboard: { writeText: vi.fn().mockResolvedValue(undefined) },
    });
  });

  it.each([
    ['mcp', 'streamable-http'],
    ['http', 'curl -X POST'],
    ['go', 'package main'],
    ['python', 'requests.post'],
  ] as const)('生成 %s 配置', (method, expectedText) => {
    render(
      <ConfigPreview
        method={method as IntegrationMethod}
        httpBaseURL="https://rag.example.com"
        mcpURL="https://mcp.example.com/mcp"
        apiKey="rag_memory_only"
        kbIds={[1, 2]}
      />
    );

    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent(expectedText);
    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent('rag_memory_only');
  });

  it('没有一次性明文 Key 时不生成配置', () => {
    render(
      <ConfigPreview
        method="http"
        httpBaseURL="https://rag.example.com"
        mcpURL="https://mcp.example.com/mcp"
        apiKey=""
        kbIds={[1]}
      />
    );

    expect(screen.getByText('当前没有一次性明文 Key')).toBeInTheDocument();
    expect(screen.queryByTestId('integration-config-preview')).not.toBeInTheDocument();
  });

  it('复制动作只在用户点击后调用 clipboard', async () => {
    render(
      <ConfigPreview
        method="http"
        httpBaseURL="https://rag.example.com"
        mcpURL="https://mcp.example.com/mcp"
        apiKey="rag_memory_only"
        kbIds={[1]}
      />
    );

    expect(navigator.clipboard.writeText).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: /复制配置/ }));
    await waitFor(() => expect(navigator.clipboard.writeText).toHaveBeenCalledTimes(1));
  });
});
