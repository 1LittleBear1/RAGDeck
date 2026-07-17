'use client';

import type { ReactNode } from 'react';
import { KnowledgeBasesPage } from '@/components/admin/knowledge-bases-page';
import { useProductModeStore } from '@/services/workspace/mode-store';

type KnowledgeBaseListModePageProps = {
  workspaceContent?: ReactNode;
};

export function KnowledgeBaseListModePage({ workspaceContent }: KnowledgeBaseListModePageProps) {
  const mode = useProductModeStore((state) => state.mode);

  if (mode === 'advanced') {
    return <KnowledgeBasesPage />;
  }

  return <>{workspaceContent ?? null}</>;
}
