import { DashboardModePage } from '@/components/workspace/dashboard-mode-page';
import { WorkspaceHomeContainer } from '@/components/workspace/workspace-home-container';

export default function DashboardRoute() {
  return <DashboardModePage workspaceContent={<WorkspaceHomeContainer />} />;
}
