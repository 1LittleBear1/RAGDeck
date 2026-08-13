import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KnowledgeBaseDetailModePage } from '@/components/workspace/knowledge-base-detail-mode-page';
import { DEFAULT_PRODUCT_MODE, useProductModeStore } from '@/services/workspace/mode-store';

vi.mock('@/components/admin/knowledge-base-detail-page', () => ({
  KnowledgeBaseDetailPage: ({ kbId }: { kbId: number }) => <div>专业知识库详情 {kbId}</div>,
}));

describe('KnowledgeBaseDetailModePage', () => {
  beforeEach(() => {
    useProductModeStore.setState({ mode: DEFAULT_PRODUCT_MODE });
  });

  it('知识空间模式渲染注入的知识库详情', () => {
    render(
      <KnowledgeBaseDetailModePage kbId={7} workspaceContent={<div>知识空间知识库详情</div>} />
    );

    expect(screen.getByText('知识空间知识库详情')).toBeInTheDocument();
    expect(screen.queryByText('专业知识库详情 7')).not.toBeInTheDocument();
  });

  it('高级模式继续渲染现有专业知识库详情页并透传知识库编号', () => {
    useProductModeStore.setState({ mode: 'advanced' });

    render(
      <KnowledgeBaseDetailModePage kbId={7} workspaceContent={<div>知识空间知识库详情</div>} />
    );

    expect(screen.getByText('专业知识库详情 7')).toBeInTheDocument();
    expect(screen.queryByText('知识空间知识库详情')).not.toBeInTheDocument();
  });

  it('知识空间内容未接入时安全渲染空入口', () => {
    const { container } = render(<KnowledgeBaseDetailModePage kbId={7} />);

    expect(container).toBeEmptyDOMElement();
  });
});
