'use client';

import { useQuery } from '@tanstack/react-query';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import { workspaceKeys } from '@/services/knowledge-bases/keys';
import type { WorkspaceDashboardStats } from '@/types/workspace';

export function getWorkspaceDashboardStats(): Promise<WorkspaceDashboardStats> {
  return apiClient.get<WorkspaceDashboardStats, WorkspaceDashboardStats>(
    KB_ADMIN_API.DASHBOARD_STATS
  );
}

export function useWorkspaceDashboardStatsQuery() {
  return useQuery({
    queryKey: workspaceKeys.dashboardStats(),
    queryFn: getWorkspaceDashboardStats,
  });
}
