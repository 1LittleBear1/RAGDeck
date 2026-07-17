import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { APIKeysPage, buildRetrieveCurlCommand } from '@/components/admin/api-keys-page';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}));

vi.mock('@/services/api/client', () => ({
  default: mocks,
}));

vi.mock('@/services/auth/store', () => ({
  useAuth: () => ({ user: { role: 'owner' } }),
}));

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  useKnowledgeBaseContext: () => ({
    bases: [{ id: 7, name: 'Go 知识库' }],
  }),
}));

describe('API Key 知识库范围', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.get.mockResolvedValue({
      items: [
        {
          id: 1,
          name: 'Agent Key',
          app_id: 'support-agent',
          key_prefix: 'rag_test',
          permissions: ['retrieve'],
          kb_ids: [7],
          status: 'active',
          last_used_at: '',
          expires_at: '',
          created_at: '2026-07-17T00:00:00Z',
        },
      ],
    });
  });

  it('列表和创建表单都明确展示知识库授权范围', async () => {
    const user = userEvent.setup();
    render(<APIKeysPage />);

    expect(await screen.findByText('Agent Key')).toBeInTheDocument();
    expect(screen.getByText('Go 知识库')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /创建 API Key/ }));
    expect(screen.getByText('可访问知识库')).toBeInTheDocument();
    expect(screen.getByText('选择 1 至 10 个知识库')).toBeInTheDocument();
  });

  it('cURL 示例只使用真实绑定的知识库 ID', () => {
    const command = buildRetrieveCurlCommand('rag_secret', [7, 8]);
    expect(command).toContain('"kb_ids": [7,8]');
    expect(command).not.toContain('"kb_ids": [1]');
  });
});
