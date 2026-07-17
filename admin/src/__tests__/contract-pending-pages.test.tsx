import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import ChatRoutePage from '@/app/(admin)/chat/page';
import IntegrationsRoutePage from '@/app/(admin)/integrations/page';

vi.mock('@/components/knowledge/chat-page', () => ({
  ChatPage: ({ initialKnowledgeBaseId }: { initialKnowledgeBaseId?: number }) => (
    <div data-testid="chat-page">KB: {initialKnowledgeBaseId ?? 'none'}</div>
  ),
}));

vi.mock('@/components/integrations/integration-wizard', () => ({
  IntegrationWizard: () => <div data-testid="integration-wizard">四步 Agent 接入向导</div>,
}));

describe('契约待冻结页面', () => {
  it('知识问答路由只解析并传递 kb_id', () => {
    const { rerender } = render(<ChatRoutePage searchParams={{ kb_id: '7' }} />);

    expect(screen.getByTestId('chat-page')).toHaveTextContent('KB: 7');
    rerender(<ChatRoutePage searchParams={{ kb_id: '-1' }} />);
    expect(screen.getByTestId('chat-page')).toHaveTextContent('KB: none');
    rerender(<ChatRoutePage searchParams={{ kb_id: ['8', '9'] }} />);
    expect(screen.getByTestId('chat-page')).toHaveTextContent('KB: 8');
  });

  it('Agent 接入路由加载四步向导', () => {
    render(<IntegrationsRoutePage />);

    expect(screen.getByTestId('integration-wizard')).toHaveTextContent('四步 Agent 接入向导');
  });
});
