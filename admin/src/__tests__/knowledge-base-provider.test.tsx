import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  KnowledgeBaseProvider,
  useKnowledgeBaseContext,
} from '@/components/admin/knowledge-base-provider';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import type { KnowledgeBase } from '@/types/kb';

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    delete: vi.fn(),
  },
}));

vi.mock('antd', async () => {
  const actual = await vi.importActual<typeof import('antd')>('antd');
  return {
    ...actual,
    message: {
      error: vi.fn(),
      success: vi.fn(),
    },
  };
});

const bases: KnowledgeBase[] = [
  {
    id: 1,
    name: '产品知识库',
    status: 'active',
    created_at: '2026-07-16T00:00:00Z',
    updated_at: '2026-07-16T00:00:00Z',
  },
  {
    id: 2,
    name: '研发知识库',
    status: 'active',
    created_at: '2026-07-16T00:00:00Z',
    updated_at: '2026-07-16T00:00:00Z',
  },
];

const mockedGet = vi.mocked(apiClient.get);
const mockedPost = vi.mocked(apiClient.post);

function ContextConsumer() {
  const { bases: items, selectedBase, createBase } = useKnowledgeBaseContext();

  return (
    <div>
      <span data-testid="base-count">{items.length}</span>
      <span data-testid="selected-base">{selectedBase?.name ?? '未选择'}</span>
      <button type="button" onClick={() => void createBase({ name: '客服知识库' })}>
        创建
      </button>
    </div>
  );
}

function renderProvider() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <KnowledgeBaseProvider>
        <ContextConsumer />
      </KnowledgeBaseProvider>
    </QueryClientProvider>
  );
}

describe('KnowledgeBaseProvider Query 兼容层', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.localStorage.clear();
    mockedGet.mockResolvedValue({ items: bases, total: bases.length, page: 1, page_size: 100 });
  });

  it('通过统一 Query 服务加载列表并恢复当前知识库', async () => {
    window.localStorage.setItem('admin.selectedKnowledgeBaseId', '2');

    renderProvider();

    await waitFor(() => expect(screen.getByTestId('base-count')).toHaveTextContent('2'));
    await waitFor(() =>
      expect(screen.getByTestId('selected-base')).toHaveTextContent('研发知识库')
    );
    expect(mockedGet).toHaveBeenCalledWith(KB_ADMIN_API.LIST_BASES, {
      params: { page: 1, page_size: 100 },
    });
  });

  it('创建成功后刷新列表并选择新知识库', async () => {
    const created: KnowledgeBase = {
      ...bases[0],
      id: 3,
      name: '客服知识库',
    };
    mockedPost.mockResolvedValue(created);
    mockedGet
      .mockResolvedValueOnce({ items: bases, total: bases.length, page: 1, page_size: 100 })
      .mockResolvedValue({ items: [...bases, created], total: 3, page: 1, page_size: 100 });

    renderProvider();
    await screen.findByText('产品知识库');
    fireEvent.click(screen.getByRole('button', { name: '创建' }));

    await waitFor(() =>
      expect(screen.getByTestId('selected-base')).toHaveTextContent('客服知识库')
    );
    expect(mockedPost).toHaveBeenCalledWith(KB_ADMIN_API.CREATE_BASE, { name: '客服知识库' });
    expect(window.localStorage.getItem('admin.selectedKnowledgeBaseId')).toBe('3');
  });
});
