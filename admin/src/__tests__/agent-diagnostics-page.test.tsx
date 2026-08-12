import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import {
  AgentDiagnosisResultPanel,
  buildTraceUrl,
  ExecutionStateAlert,
  formatConfidence,
  RELIABILITY_META,
} from '@/components/admin/agent-diagnostics-page';
import type { AgentDiagnosisDemoResult, AgentReliability } from '@/types/agent-diagnostics';

function createResult(
  reliability: AgentReliability = 'reliable',
  confidence = 0.8
): AgentDiagnosisDemoResult {
  return {
    mode: 'real',
    question: 'RAGDeck-Pi 联调需要核对什么？',
    kbId: 9,
    topK: 3,
    model: { provider: 'openai', id: 'test-model' },
    modelCallCount: 2,
    requestId: 'req /中文?1',
    retrievedItems: [
      {
        chunkId: 'chunk-1',
        documentId: 7,
        fileName: '联调说明.md',
        content: '需要核对 request_id、引用和 Trace。',
        score: 0.8765,
      },
    ],
    diagnosis: {
      requestId: 'req /中文?1',
      traceVersion: 'trace-v2',
      diagnosticVersion: 'retrieval-diagnosis-v1',
      status: 'warning',
      confidence: 0.8,
      findings: [],
      summary: {
        originalQuery: 'RAGDeck-Pi 联调需要核对什么？',
        rewrittenQuery: 'RAGDeck Pi 联调核对项',
        candidateTopK: 10,
        finalTopK: 3,
        evidenceGateResult: 'pass',
        degraded: false,
        stageDurationsMs: { retrieval: 40 },
      },
    },
    diagnosisAvailable: true,
    report: {
      requestId: 'req /中文?1',
      answer: '需要核对 request_id、引用和 Trace。',
      citations: [{ chunkId: 'chunk-1', documentId: 7, fileName: '联调说明.md' }],
      reliability,
      retrievalFindings: [],
      generationFindings: [],
      suggestions: [],
      confidence,
    },
    citationValidation: {
      originalCount: 1,
      retainedCount: 1,
      removedCount: 0,
      hasInvalidCitation: false,
      items: [
        {
          chunkId: 'chunk-1',
          documentId: 7,
          fileName: '联调说明.md',
          matched: true,
          content: '需要核对 request_id、引用和 Trace。',
          score: 0.8765,
        },
      ],
    },
    durationMs: 320,
    stages: [
      {
        name: 'retrieve_knowledge',
        label: '检索知识并读取 RAGDeck 诊断',
        status: 'completed',
        durationMs: 120,
      },
      {
        name: 'submit_rag_diagnosis',
        label: '校验引用并生成最终报告',
        status: 'completed',
        durationMs: 20,
      },
    ],
  };
}

describe('Agent 检索诊断页面结果', () => {
  it.each([
    ['reliable', '可靠', 'success'],
    ['warning', '需谨慎', 'warning'],
    ['unreliable', '不可靠', 'error'],
    ['insufficient_evidence', '证据不足', 'default'],
  ] as const)('展示 %s 的中文名称和颜色状态', (value, label, color) => {
    expect(RELIABILITY_META[value]).toMatchObject({ label, color });
  });

  it('展示置信度、引用匹配和编码后的 Trace 链接', () => {
    render(<AgentDiagnosisResultPanel result={createResult()} />);

    expect(screen.getByText('最终报告置信度：80%（原始值 0.8）')).toBeInTheDocument();
    expect(screen.getByText('与本轮切片精确匹配')).toBeInTheDocument();
    expect(screen.getByText('相关度 0.8765')).toBeInTheDocument();
    expect(screen.getByText('未发现检索问题')).toBeInTheDocument();
    expect(screen.getByText('未发现生成问题')).toBeInTheDocument();
    expect(screen.getByText('暂无建议')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /查看 RAGDeck 检索链路/ })).toHaveAttribute(
      'href',
      '/trace-logs/retrieval?request_id=req%20%2F%E4%B8%AD%E6%96%87%3F1'
    );
  });

  it('正确渲染 findings、suggestions 和非法引用统计', () => {
    const result = createResult('unreliable', 0.3);
    result.report.retrievalFindings = [
      {
        code: 'TOPK_TRUNCATION_RISK',
        stage: 'topk',
        severity: 'warning',
        summary: '候选在边界被截断',
        evidence: ['第 3 与第 4 名分差很小'],
        suggestions: ['调整 TopK 后重新评测'],
        confidence: 0.8,
      },
    ];
    result.report.generationFindings = [
      {
        code: 'CITATION_INVALID',
        summary: '非法引用已移除',
        source: 'pi_extension_rule',
      },
    ];
    result.report.suggestions = ['检查 Reranker 服务'];
    result.citationValidation = {
      ...result.citationValidation,
      originalCount: 2,
      removedCount: 1,
      hasInvalidCitation: true,
    };

    render(<AgentDiagnosisResultPanel result={result} />);

    expect(screen.getByText('TOPK_TRUNCATION_RISK')).toBeInTheDocument();
    expect(screen.getByText('第 3 与第 4 名分差很小')).toBeInTheDocument();
    expect(screen.getAllByText('CITATION_INVALID')).toHaveLength(2);
    expect(screen.getByText('检查 Reranker 服务')).toBeInTheDocument();
    expect(screen.getByText('置信度已按可靠性等级限制')).toBeInTheDocument();
    expect(screen.getByText('是')).toBeInTheDocument();
  });

  it('空 citations 可以正常展示', () => {
    const result = createResult('insufficient_evidence', 0.2);
    result.report.citations = [];
    result.citationValidation = {
      originalCount: 0,
      retainedCount: 0,
      removedCount: 0,
      hasInvalidCitation: false,
      items: [],
    };

    render(<AgentDiagnosisResultPanel result={result} />);

    expect(screen.getByText('本次最终报告没有保留有效引用')).toBeInTheDocument();
  });

  it('展示 loading、取消、超时和后端不可用状态', () => {
    const { rerender } = render(<ExecutionStateAlert status="running" />);
    expect(screen.getByText('Pi Agent 正在执行')).toBeInTheDocument();

    rerender(<ExecutionStateAlert status="cancelled" />);
    expect(screen.getByText('Agent 诊断已取消')).toBeInTheDocument();

    rerender(<ExecutionStateAlert status="timeout" error="超过 120 秒" />);
    expect(screen.getByText('Agent 诊断执行超时')).toBeInTheDocument();

    rerender(<ExecutionStateAlert status="unavailable" error="连接失败" />);
    expect(screen.getByText('Pi Agent 本地服务不可用')).toBeInTheDocument();
  });

  it('格式化函数保持报告原值语义并正确编码 request_id', () => {
    expect(formatConfidence(0.376)).toBe('38%');
    expect(buildTraceUrl('a/b ?')).toBe('/trace-logs/retrieval?request_id=a%2Fb%20%3F');
  });
});
