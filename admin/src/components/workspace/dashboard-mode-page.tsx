'use client';

import type { ReactNode } from 'react';
import { DashboardPage } from '@/components/admin/dashboard-page';
import { useProductModeStore } from '@/services/workspace/mode-store';

type DashboardModePageProps = {
  workspaceContent?: ReactNode;
};

export function DashboardModePage({ workspaceContent }: DashboardModePageProps) {
  const mode = useProductModeStore((state) => state.mode);

  if (mode === 'advanced') {
    return <DashboardPage />;
  }

  return <>{workspaceContent ?? null}</>;
}
