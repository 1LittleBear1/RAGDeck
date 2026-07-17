import { KnowledgeBaseListContainer } from '@/components/workspace/knowledge-base-list-container';
import { KnowledgeBaseListModePage } from '@/components/workspace/knowledge-base-list-mode-page';

export default function KnowledgeBasesRoute() {
  return <KnowledgeBaseListModePage workspaceContent={<KnowledgeBaseListContainer />} />;
}
