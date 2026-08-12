import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KnowledgeBaseListModePage } from '@/components/workspace/knowledge-base-list-mode-page';
import { DEFAULT_PRODUCT_MODE, useProductModeStore } from '@/services/workspace/mode-store';

vi.mock('@/components/admin/knowledge-bases-page', () => ({
  KnowledgeBasesPage: () => <div>专业知识库管理</div>,
}));

describe('KnowledgeBaseListModePage', () => {
  beforeEach(() => {
    useProductModeStore.setState({ mode: DEFAULT_PRODUCT_MODE });
  });

  it('知识空间模式渲染注入的知识库列表', () => {
    render(<KnowledgeBaseListModePage workspaceContent={<div>知识空间知识库</div>} />);

    expect(screen.getByText('知识空间知识库')).toBeInTheDocument();
    expect(screen.queryByText('专业知识库管理')).not.toBeInTheDocument();
  });

  it('高级模式继续渲染现有专业知识库管理页', () => {
    useProductModeStore.setState({ mode: 'advanced' });

    render(<KnowledgeBaseListModePage workspaceContent={<div>知识空间知识库</div>} />);

    expect(screen.getByText('专业知识库管理')).toBeInTheDocument();
    expect(screen.queryByText('知识空间知识库')).not.toBeInTheDocument();
  });

  it('知识空间内容未接入时安全渲染空入口', () => {
    const { container } = render(<KnowledgeBaseListModePage />);

    expect(container).toBeEmptyDOMElement();
  });
});
