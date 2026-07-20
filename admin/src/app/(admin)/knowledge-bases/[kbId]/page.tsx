import { KnowledgeBaseDetailModePage } from '@/components/workspace/knowledge-base-detail-mode-page';
import { KnowledgeBaseDetailWorkspaceContainer } from '@/components/workspace/knowledge-base-detail-workspace-container';

export default function KnowledgeBaseDetailRoute({ params }: { params: { kbId: string } }) {
  const kbId = Number(params.kbId);

  return (
    <KnowledgeBaseDetailModePage
      kbId={kbId}
      workspaceContent={<KnowledgeBaseDetailWorkspaceContainer kbId={kbId} />}
    />
  );
}
