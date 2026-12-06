import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { MarkdownContent } from '@/components/knowledge/markdown-content';
import type { ChatCitation } from '@/components/knowledge/citation.helpers';

const sampleCitations: ChatCitation[] = [
  {
    number: 1,
    kb_id: 7,
    document_id: 40,
    file_name: '大疆官方商城退换货与售后服务政策.md',
    chunk_id: 'chunk-1',
    content: '航拍无人机签收次日起 7 天内可申请退货，30 天内可申请换货。',
    score: 0.82,
  },
];

describe('MarkdownContent', () => {
  it('正确渲染加粗、列表、表格及可点击的行内引用角标', async () => {
    const user = userEvent.setup();
    const onCitationClick = vi.fn();
    const citationByNumber = new Map(sampleCitations.map((item) => [item.number, item]));

    const content = [
      '### 核心结论',
      '',
      '航拍无人机支持 **7 天退货** 与 **30 天换货** [1]。',
      '',
      '- **退货时效**：签收次日起 7 天内 [1]',
      '- **运费承担**：非质量问题由客户承担',
      '',
      '| 型号 | 最大抗风速度 |',
      '| :--- | :--- |',
      '| Mini 4 Pro | 10.7 m/s [1] |',
    ].join('\n');

    const { container } = render(
      <MarkdownContent
        citationByNumber={citationByNumber}
        content={content}
        numberedCitations={sampleCitations}
        onCitationClick={onCitationClick}
      />
    );

    // 不再露出原始 ** 星号，正确渲染 <strong> 与 <table>
    expect(container.textContent).not.toContain('**');
    expect(screen.getByText('7 天退货').closest('strong')).not.toBeNull();
    expect(container.querySelector('table')).not.toBeNull();
    expect(screen.getByText('Mini 4 Pro')).toBeInTheDocument();

    const buttons = screen.getAllByRole('button', { name: '查看引用 1' });
    expect(buttons.length).toBeGreaterThanOrEqual(3);
    await user.click(buttons[0]);
    expect(onCitationClick).toHaveBeenCalledWith(1, sampleCitations);
  });
});
