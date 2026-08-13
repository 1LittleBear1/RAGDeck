import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { RetrievalTraceDiagnostics } from '@/components/admin/retrieval-trace-diagnostics';
import type { RetrievalDebugTrace } from '@/types/kb';

describe('RetrievalTraceDiagnostics', () => {
  it('展示阶段、耗时、异常原因并支持下钻原始字段', () => {
    const trace: RetrievalDebugTrace = {
      stage_durations: { rewrite: 12, rerank: 45 },
      route_hits: [{ route: 'dense', latency_ms: 30, error: 'Milvus timeout', hits: [] }],
    };

    render(<RetrievalTraceDiagnostics trace={trace} />);

    expect(screen.getByText('查询改写')).toBeInTheDocument();
    expect(screen.getByText('12 ms')).toBeInTheDocument();
    expect(screen.getByText('异常原因：Milvus timeout')).toBeInTheDocument();
    expect(screen.getByText('发现 1 个异常阶段')).toBeInTheDocument();

    fireEvent.click(screen.getAllByText('下钻原始字段')[2]);
    expect(screen.getByText(/"latency_ms": 30/)).toBeInTheDocument();
    expect(screen.getByText(/"error": "Milvus timeout"/)).toBeInTheDocument();
  });

  it('在无阶段耗时时明确展示空状态和降级摘要', () => {
    render(
      <RetrievalTraceDiagnostics
        trace={{ degradation: { enabled: true, reason: 'rerank timeout', fallback_strategy: 'skip rerank' } }}
      />
    );

    expect(screen.getByText('本次请求发生降级')).toBeInTheDocument();
    expect(screen.getByText('rerank timeout；skip rerank')).toBeInTheDocument();
    expect(screen.getByText(/暂未返回阶段耗时/)).toBeInTheDocument();
  });
});
