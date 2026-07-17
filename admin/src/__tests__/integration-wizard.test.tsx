import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ConnectionResult } from '@/components/integrations/connection-result';
import { IntegrationWizard } from '@/components/integrations/integration-wizard';
import { testIntegrationConnection } from '@/services/integrations/connection';
import {
  createIntegrationAPIKey,
  listIntegrationAPIKeys,
  rotateIntegrationAPIKey,
} from '@/services/integrations/keys';
import type { IntegrationAPIKeyRecord, IntegrationConnectionResult } from '@/types/integration';

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => ({
    bases: [
      { id: 1, name: '产品知识库' },
      { id: 2, name: '售后知识库' },
    ],
    selectedBase: null,
    isLoading: false,
    error: null,
    isPermissionDenied: false,
    refreshBases: vi.fn(),
    createBase: vi.fn(),
    deleteBase: vi.fn(),
    setSelectedBaseId: vi.fn(),
  }),
}));

vi.mock('@/services/integrations/keys', () => ({
  listIntegrationAPIKeys: vi.fn(),
  createIntegrationAPIKey: vi.fn(),
  rotateIntegrationAPIKey: vi.fn(),
}));

vi.mock('@/services/integrations/connection', () => ({
  testIntegrationConnection: vi.fn(),
}));

const existingKey: IntegrationAPIKeyRecord = {
  id: 9,
  name: '已有 Key',
  app_id: 'existing-agent',
  key_prefix: 'rag_old',
  permissions: ['retrieve'],
  kb_ids: [1],
  status: 'active',
  created_at: '2026-07-17T00:00:00Z',
};

const successResult: IntegrationConnectionResult = {
  success: true,
  status: 'success',
  request_id: 'request-123',
  accessible_kb_ids: [1],
  latency_ms: 18,
  error_code: '',
  error_message: '',
};

const mockedCreateKey = vi.mocked(createIntegrationAPIKey);
const mockedListKeys = vi.mocked(listIntegrationAPIKeys);
const mockedRotateKey = vi.mocked(rotateIntegrationAPIKey);
const mockedConnection = vi.mocked(testIntegrationConnection);

async function chooseMethodAndKnowledgeBase(method = 'HTTP') {
  const user = userEvent.setup();
  await user.click(screen.getByRole('radio', { name: new RegExp(`^${method}`) }));
  await user.click(screen.getByRole('button', { name: /下一步/ }));

  const selector = screen.getByRole('combobox', { name: '选择 Agent 可访问知识库' });
  fireEvent.mouseDown(selector);
  await user.click(
    await screen.findByText('产品知识库', { selector: '.ant-select-item-option-content' })
  );
  await user.click(screen.getByRole('button', { name: /下一步/ }));
}

async function createKeyAndOpenStepFour() {
  const user = userEvent.setup();
  await user.click(screen.getByRole('button', { name: /创建 scoped API Key/ }));
  await waitFor(() => expect(mockedCreateKey).toHaveBeenCalledTimes(1));
  await user.click(screen.getByRole('button', { name: /下一步/ }));
  await user.type(screen.getByLabelText('Public HTTP Base URL'), 'https://rag.example.com');
  await user.type(screen.getByLabelText('MCP URL'), 'https://mcp.example.com/mcp');
}

describe('IntegrationWizard', () => {
  beforeEach(() => {
    mockedCreateKey.mockReset();
    mockedListKeys.mockReset();
    mockedRotateKey.mockReset();
    mockedConnection.mockReset();
    mockedListKeys.mockResolvedValue([existingKey]);
    mockedCreateKey.mockResolvedValue({
      ...existingKey,
      id: 10,
      name: 'ragdeck-agent',
      app_id: 'ragdeck-agent',
      key: 'rag_memory_secret',
      key_prefix: 'rag_new',
    });
    mockedRotateKey.mockResolvedValue({
      id: 9,
      key: 'rag_rotated_secret',
      key_prefix: 'rag_rotated',
      created_at: '2026-07-17T00:00:00Z',
    });
    mockedConnection.mockResolvedValue(successResult);
  });

  it('未选择方式或知识库时不允许前进', async () => {
    const user = userEvent.setup();
    render(<IntegrationWizard />);

    await user.click(screen.getByRole('button', { name: /下一步/ }));
    expect(screen.getByText('1. 选择接入方式')).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: /^MCP/ }));
    await user.click(screen.getByRole('button', { name: /下一步/ }));
    expect(screen.getByText('2. 选择可访问知识库')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /下一步/ }));
    expect(screen.getByText('2. 选择可访问知识库')).toBeInTheDocument();
  });

  it('创建 scoped Key 只执行一次，返回上一步不会二次创建', async () => {
    const user = userEvent.setup();
    render(<IntegrationWizard />);
    await chooseMethodAndKnowledgeBase();

    await user.click(screen.getByRole('button', { name: /创建 scoped API Key/ }));
    await waitFor(() => expect(mockedCreateKey).toHaveBeenCalledTimes(1));
    expect(mockedCreateKey).toHaveBeenCalledWith({
      name: 'ragdeck-agent',
      app_id: 'ragdeck-agent',
      permissions: ['retrieve'],
      kb_ids: [1],
      expires_in: 2592000,
    });

    await user.click(screen.getByRole('button', { name: /下一步/ }));
    await user.click(screen.getByRole('button', { name: /上一步/ }));
    expect(screen.getByText('已取得一次性完整 API Key')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /创建 scoped API Key/ })).not.toBeInTheDocument();
    expect(mockedCreateKey).toHaveBeenCalledTimes(1);
  });

  it('已有 Key 只有确认失效提示后才执行轮换', async () => {
    const user = userEvent.setup();
    render(<IntegrationWizard />);
    await chooseMethodAndKnowledgeBase();
    await waitFor(() => expect(mockedListKeys).toHaveBeenCalled());

    fireEvent.mouseDown(screen.getByRole('combobox', { name: '选择已有 API Key' }));
    await user.click(
      await screen.findByText(/已有 Key（rag_old）/, {
        selector: '.ant-select-item-option-content',
      })
    );
    await user.click(screen.getByRole('button', { name: /轮换并获取一次性明文/ }));

    expect(screen.getByText(/轮换会立即使旧 Key 失效/)).toBeInTheDocument();
    expect(mockedRotateKey).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: '确认轮换' }));
    await waitFor(() => expect(mockedRotateKey).toHaveBeenCalledWith(9));
    expect(screen.getByText('已取得一次性完整 API Key')).toBeInTheDocument();
  });

  it('完整 Key 不写入 storage 或 URL，重置后配置和结果消失', async () => {
    const user = userEvent.setup();
    const storageSpy = vi.spyOn(Storage.prototype, 'setItem');
    render(<IntegrationWizard />);
    await chooseMethodAndKnowledgeBase();
    await createKeyAndOpenStepFour();

    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent('rag_memory_secret');
    expect(storageSpy).not.toHaveBeenCalled();
    expect(window.location.href).not.toContain('rag_memory_secret');

    await user.click(screen.getByRole('button', { name: '执行真实连通测试' }));
    await screen.findByTestId('connection-result');
    await user.click(screen.getByRole('button', { name: '重置并清除 Key' }));

    expect(screen.getByText('1. 选择接入方式')).toBeInTheDocument();
    expect(screen.queryByText('rag_memory_secret')).not.toBeInTheDocument();
    expect(screen.queryByTestId('connection-result')).not.toBeInTheDocument();
  });

  it('真实测试展示 request_id、可访问 KB 和 Trace 深链', async () => {
    const user = userEvent.setup();
    render(<IntegrationWizard />);
    await chooseMethodAndKnowledgeBase('Python');
    await createKeyAndOpenStepFour();

    await user.click(screen.getByRole('button', { name: '执行真实连通测试' }));
    const result = await screen.findByTestId('connection-result');
    expect(within(result).getByText('request-123')).toBeInTheDocument();
    expect(within(result).getByText('1')).toBeInTheDocument();
    expect(within(result).getByRole('link', { name: '查看本次检索 Trace' })).toHaveAttribute(
      'href',
      '/retrieval-lab/debug?request_id=request-123'
    );
    expect(mockedConnection).toHaveBeenCalledWith(
      expect.objectContaining({ key: 'rag_memory_secret', kbIds: [1], query: '连接测试' })
    );
  });
});

describe('ConnectionResult', () => {
  it.each([
    ['success', '连接成功'],
    ['invalid', 'API Key 无效'],
    ['revoked', 'API Key 已吊销'],
    ['expired', 'API Key 已过期'],
    ['forbidden', '知识库越权'],
    ['quota', '配额或频率受限'],
    ['timeout', '连接超时'],
    ['service_error', '服务暂不可用'],
  ] as const)('展示 %s 状态', (status, title) => {
    render(
      <ConnectionResult
        result={{
          ...successResult,
          success: status === 'success',
          status,
          request_id: status === 'success' ? 'request-123' : '',
          accessible_kb_ids: status === 'success' ? [1] : [],
          error_code: status === 'success' ? '' : status,
          error_message: '',
        }}
      />
    );

    expect(screen.getByText(title)).toBeInTheDocument();
  });
});
