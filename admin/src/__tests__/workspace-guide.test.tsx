import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { WorkspaceGuide } from '@/components/workspace/workspace-guide';
import { DashboardModePage } from '@/components/workspace/dashboard-mode-page';
import { useProductModeStore } from '@/services/workspace/mode-store';
import {
  WORKSPACE_GUIDE_STORAGE_KEY,
  WORKSPACE_GUIDE_VERSION,
  useWorkspaceGuide,
} from '@/services/workspace/use-workspace-guide';

vi.mock('@/components/admin/dashboard-page', () => ({
  DashboardPage: () => <div>高级控制台</div>,
}));

function GuideHarness() {
  const guide = useWorkspaceGuide();
  return (
    <WorkspaceGuide
      open={guide.open}
      onComplete={guide.completeGuide}
      onDismiss={guide.dismissGuide}
      onOpen={guide.openGuide}
    />
  );
}

describe('WorkspaceGuide', () => {
  beforeEach(() => {
    window.localStorage.clear();
    useProductModeStore.setState({ mode: 'workspace' });
  });

  it('首次进入 workspace 自动显示非阻断引导及完整步骤', async () => {
    render(<GuideHarness />);

    const dialog = await screen.findByRole('dialog', { name: 'RAGDeck 新手引导' });
    expect(dialog).toHaveTextContent('创建知识库');
    expect(dialog).toHaveTextContent('上传资料');
    expect(dialog).toHaveTextContent('等待资料可用');
    expect(dialog).toHaveTextContent('问答并核对引用');
    expect(dialog).toHaveTextContent('接入 Agent');
    expect(document.querySelector('.ant-drawer-mask')).not.toBeInTheDocument();
  });

  it('跳过后关闭引导并只保存 dismissed 与 version', async () => {
    render(<GuideHarness />);
    fireEvent.click(await screen.findByRole('button', { name: '跳过引导' }));

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'RAGDeck 新手引导' })).not.toBeInTheDocument();
    });
    const raw = window.localStorage.getItem(WORKSPACE_GUIDE_STORAGE_KEY);
    expect(raw).not.toBeNull();
    expect(JSON.parse(raw ?? '{}')).toEqual({
      dismissed: true,
      version: WORKSPACE_GUIDE_VERSION,
    });
    expect(raw).not.toMatch(/key|token|kb_id|document|query/i);
  });

  it('跳过后仍可通过始终可见的按钮重新打开', async () => {
    window.localStorage.setItem(
      WORKSPACE_GUIDE_STORAGE_KEY,
      JSON.stringify({ dismissed: true, version: WORKSPACE_GUIDE_VERSION })
    );
    render(<GuideHarness />);

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'RAGDeck 新手引导' })).not.toBeInTheDocument();
    });
    fireEvent.click(screen.getByRole('button', { name: /新手引导/ }));
    expect(await screen.findByRole('dialog', { name: 'RAGDeck 新手引导' })).toBeInTheDocument();
  });

  it('旧版本 dismissed 不阻止新版引导自动显示', async () => {
    window.localStorage.setItem(
      WORKSPACE_GUIDE_STORAGE_KEY,
      JSON.stringify({ dismissed: true, version: WORKSPACE_GUIDE_VERSION - 1 })
    );
    render(<GuideHarness />);

    expect(await screen.findByRole('dialog', { name: 'RAGDeck 新手引导' })).toBeInTheDocument();
  });

  it('完成全部步骤后记录完成并可用键盘重新打开', async () => {
    render(<GuideHarness />);
    await screen.findByRole('dialog', { name: 'RAGDeck 新手引导' });

    for (let index = 0; index < 4; index += 1) {
      fireEvent.click(screen.getByRole('button', { name: '下一步' }));
    }
    fireEvent.click(screen.getByRole('button', { name: '完成引导' }));

    const reopenButton = screen.getByRole('button', { name: /新手引导/ });
    reopenButton.focus();
    fireEvent.keyDown(reopenButton, { key: 'Enter', code: 'Enter' });
    fireEvent.click(reopenButton);
    expect(await screen.findByRole('dialog', { name: 'RAGDeck 新手引导' })).toBeInTheDocument();
  });

  it('advanced 模式不挂载 workspace 引导', async () => {
    useProductModeStore.setState({ mode: 'advanced' });
    render(<DashboardModePage workspaceContent={<GuideHarness />} />);

    expect(screen.getByText('高级控制台')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /新手引导/ })).not.toBeInTheDocument();
    expect(window.localStorage.getItem(WORKSPACE_GUIDE_STORAGE_KEY)).toBeNull();
  });
});
