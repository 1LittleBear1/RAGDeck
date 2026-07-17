import type { ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import { workspaceKeys } from '@/services/knowledge-bases/keys';
import {
  getWorkspaceDashboardStats,
  useWorkspaceDashboardStatsQuery,
} from '@/services/workspace/queries';
import type { WorkspaceDashboardStats } from '@/types/workspace';

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn(),
  },
}));

const mockedGet = vi.mocked(apiClient.get);

function createWrapper(queryClient: QueryClient) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };
}

const stats: WorkspaceDashboardStats = {
  kb_count: 3,
  document_count: 42,
  processing_job_count: 2,
  failed_job_count: 1,
};

describe('workspace queries', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('使用真实工作台统计 endpoint', async () => {
    mockedGet.mockResolvedValue(stats);

    await expect(getWorkspaceDashboardStats()).resolves.toEqual(stats);

    expect(mockedGet).toHaveBeenCalledWith(KB_ADMIN_API.DASHBOARD_STATS);
  });

  it('将统计查询隔离在稳定的 workspace query key 下', async () => {
    mockedGet.mockResolvedValue(stats);
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });

    const { result } = renderHook(() => useWorkspaceDashboardStatsQuery(), {
      wrapper: createWrapper(queryClient),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));

    expect(result.current.data).toEqual(stats);
    expect(queryClient.getQueryData(workspaceKeys.dashboardStats())).toEqual(stats);
    expect(workspaceKeys.dashboardStats()).toEqual(['workspace', 'dashboard-stats']);
  });

  it('保留 apiClient 的原始错误供页面处理', async () => {
    const requestError = new Error('dashboard stats unavailable');
    mockedGet.mockRejectedValue(requestError);

    await expect(getWorkspaceDashboardStats()).rejects.toBe(requestError);
  });
});
