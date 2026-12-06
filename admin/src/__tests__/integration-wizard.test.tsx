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

async function selectFirstKnowledgeBase() {
  const user = userEvent.setup();
  const selector = screen.getByRole('combobox', { name: '选择 Agent 可访问知识库' });
  fireEvent.mouseDown(selector);
  await user.click(
    await screen.findByText('产品知识库', { selector: '.ant-select-item-option-content' })
  );
  return user;
}

describe('IntegrationWizard 一屏式外部 AI 接入台', () => {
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

  it('未选择资料库时禁用生成密钥，并一屏展示 5 个标准 MCP 工具卡片与多客户端 Tab', () => {
    render(<IntegrationWizard />);

    expect(screen.getByRole('heading', { name: '连接外部 AI' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /生成专属密钥/ })).toBeDisabled();
    expect(screen.getByText('list_knowledge_bases')).toBeInTheDocument();
    expect(screen.getByText('retrieve_knowledge')).toBeInTheDocument();
    expect(screen.getByText('get_document_outline')).toBeInTheDocument();
    expect(screen.getByText('read_chunk_context')).toBeInTheDocument();
    expect(screen.getByText('ingest_note_or_url')).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Cursor' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Claude Desktop' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Cherry Studio' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'HTTP API (curl)' })).toBeInTheDocument();
  });

  it('选择资料库后生成专属密钥，自动填充右侧配置且不会重复创建', async () => {
    render(<IntegrationWizard />);
    const user = await selectFirstKnowledgeBase();

    await user.click(screen.getByRole('button', { name: /生成专属密钥/ }));
    await waitFor(() => expect(mockedCreateKey).toHaveBeenCalledTimes(1));
    expect(mockedCreateKey).toHaveBeenCalledWith({
      name: 'ragdeck-agent',
      app_id: 'ragdeck-agent',
      permissions: ['retrieve'],
      kb_ids: [1],
      expires_in: 2592000,
    });

    expect(await screen.findByText('专属密钥已生成，右侧配置已自动填入')).toBeInTheDocument();
    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent('rag_memory_secret');
    expect(screen.queryByRole('button', { name: /生成专属密钥/ })).not.toBeInTheDocument();
  });

  it('已有 Key 只有确认失效提示后才执行轮换', async () => {
    render(<IntegrationWizard />);
    const user = await selectFirstKnowledgeBase();
    await waitFor(() => expect(mockedListKeys).toHaveBeenCalled());

    fireEvent.mouseDown(screen.getByRole('combobox', { name: '选择已有 API Key' }));
    await user.click(
      await screen.findByText(/已有 Key（rag_old）/, {
        selector: '.ant-select-item-option-content',
      })
    );
    await user.click(screen.getByRole('button', { name: /轮换密钥/ }));

    expect(screen.getByText(/轮换会立即使旧 Key 失效/)).toBeInTheDocument();
    expect(mockedRotateKey).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: '确认轮换' }));
    await waitFor(() => expect(mockedRotateKey).toHaveBeenCalledWith(9));
    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent(
      'rag_rotated_secret'
    );
  });

  it('完整 Key 不写入 storage 或 URL，重置后配置和结果消失', async () => {
    const storageSpy = vi.spyOn(Storage.prototype, 'setItem');
    render(<IntegrationWizard />);
    const user = await selectFirstKnowledgeBase();

    await user.click(screen.getByRole('button', { name: /生成专属密钥/ }));
    await waitFor(() => expect(mockedCreateKey).toHaveBeenCalledTimes(1));

    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent('rag_memory_secret');
    expect(storageSpy).not.toHaveBeenCalled();
    expect(window.location.href).not.toContain('rag_memory_secret');

    await user.click(screen.getByRole('button', { name: /测试连通/ }));
    await screen.findByTestId('connection-result');
    await user.click(screen.getByRole('button', { name: '重置并清除 Key' }));

    expect(screen.queryByText('rag_memory_secret')).not.toBeInTheDocument();
    expect(screen.queryByTestId('connection-result')).not.toBeInTheDocument();
  });

  it('支持切换多客户端配置 Tab 并执行真实连通测试展示 request_id 和 Trace 深链', async () => {
    render(<IntegrationWizard initialKnowledgeBaseId={1} />);
    const user = userEvent.setup();

    await waitFor(() =>
      expect(screen.getByRole('button', { name: /生成专属密钥/ })).not.toBeDisabled()
    );
    await user.click(screen.getByRole('button', { name: /生成专属密钥/ }));
    await waitFor(() => expect(mockedCreateKey).toHaveBeenCalledTimes(1));

    await user.click(screen.getByRole('tab', { name: 'Cherry Studio' }));
    expect(screen.getByTestId('integration-config-preview')).toHaveTextContent('streamableHttp');

    await user.click(screen.getByRole('button', { name: /测试连通/ }));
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
