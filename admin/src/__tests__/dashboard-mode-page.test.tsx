import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { DashboardModePage } from '@/components/workspace/dashboard-mode-page';
import { DEFAULT_PRODUCT_MODE, useProductModeStore } from '@/services/workspace/mode-store';

vi.mock('@/components/admin/dashboard-page', () => ({
  DashboardPage: () => <div>专业 Dashboard</div>,
}));

describe('DashboardModePage', () => {
  beforeEach(() => {
    useProductModeStore.setState({ mode: DEFAULT_PRODUCT_MODE });
  });

  it('知识空间模式渲染注入的 Home 入口', () => {
    render(<DashboardModePage workspaceContent={<div>知识空间 Home</div>} />);

    expect(screen.getByText('知识空间 Home')).toBeInTheDocument();
    expect(screen.queryByText('专业 Dashboard')).not.toBeInTheDocument();
  });

  it('高级模式继续渲染现有专业 Dashboard', () => {
    useProductModeStore.setState({ mode: 'advanced' });

    render(<DashboardModePage workspaceContent={<div>知识空间 Home</div>} />);

    expect(screen.getByText('专业 Dashboard')).toBeInTheDocument();
    expect(screen.queryByText('知识空间 Home')).not.toBeInTheDocument();
  });

  it('知识空间内容未接入时安全渲染空入口', () => {
    const { container } = render(<DashboardModePage />);

    expect(container).toBeEmptyDOMElement();
  });
});
