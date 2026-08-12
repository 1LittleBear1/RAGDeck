'use client';

import type { ReactNode } from 'react';
import { KnowledgeBaseDetailPage } from '@/components/admin/knowledge-base-detail-page';
import { useProductModeStore } from '@/services/workspace/mode-store';

type KnowledgeBaseDetailModePageProps = {
  kbId: number;
  workspaceContent?: ReactNode;
};

export function KnowledgeBaseDetailModePage({
  kbId,
  workspaceContent,
}: KnowledgeBaseDetailModePageProps) {
  const mode = useProductModeStore((state) => state.mode);

  if (mode === 'advanced') {
    return <KnowledgeBaseDetailPage kbId={kbId} />;
  }

  return <>{workspaceContent ?? null}</>;
}
