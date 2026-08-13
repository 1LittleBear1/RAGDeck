import { render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QualityMonitorPage } from '@/components/admin/quality-monitor-page';
import apiClient from '@/services/api/client';

vi.mock('@/services/api/client', () => ({ default: { get: vi.fn() } }));
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));

const getMock = vi.mocked(apiClient.get);

const run = { run_id: 'run-11', status: 'succeeded' };
const report = {
  run_id: 'run-11',
  generated_at: '2026-07-25T00:00:00Z',
  baseline: 'base',
  candidate: 'candidate',
  dataset_size: 100,
  comparison: {
    recall_delta: 0.1,
    mrr_delta: 0.02,
    ndcg_delta: 0.01,
    citation_accuracy_delta: 0.03,
    p95_latency_delta_ms: 5,
    p95_latency_delta_ratio: 0.1,
  },
  gate: {
    passed: true,
    checks: [{ name: 'recall', actual: 0.1, expected: 0.08, passed: true, message: 'ok' }],
  },
  contribution: [],
  results: [],
};
const feedback = {
  id: 1,
  source_type: 'trace',
  run_id: 'run-11',
  case_id: 'case-2',
  trace_request_id: 'req-3',
  title: '引用缺失',
  status: 'received',
  severity: 'high',
  created_at: '2026-07-25T00:00:00Z',
};

function mockSuccess() {
  getMock.mockImplementation(async (rawUrl) => {
    const url = String(rawUrl ?? '');
    if (url.includes('/quality/feedback')) return { items: [feedback] } as never;
    if (url.includes('/report')) return report as never;
    return { items: [run] } as never;
  });
}

describe('QualityMonitorPage', () => {
  beforeEach(() => getMock.mockReset());

  it('在响应式工作台展示真实趋势及 Run、Case、Trace 下钻', async () => {
    mockSuccess();
    const { container } = render(<QualityMonitorPage />);
    expect(await screen.findByText('离线趋势')).toBeInTheDocument();
    expect(screen.getByText('线上信号与问题入口')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Case case-2' })).toHaveAttribute(
      'href',
      '/evaluation/reports/run-11?case_id=case-2'
    );
    expect(screen.getByRole('link', { name: 'Trace' })).toHaveAttribute(
      'href',
      '/retrieval-lab/debug?request_id=req-3'
    );
    expect(container.querySelector('.md\\:grid-cols-2')).toBeTruthy();
    expect(container.querySelector('.xl\\:grid-cols-2')).toBeTruthy();
  });

  it('无运行和反馈时展示双空态', async () => {
    getMock.mockResolvedValue({ items: [] } as never);
    render(<QualityMonitorPage />);
    expect(
      await screen.findByText('还没有成功完成的评测运行，暂时无法生成离线趋势。')
    ).toBeInTheDocument();
    expect(screen.getByText('当前租户暂无真实线上反馈')).toBeInTheDocument();
  });

  it('请求失败时展示错误态', async () => {
    getMock
      .mockRejectedValueOnce(new Error('网络不可用'))
      .mockResolvedValue({ items: [] } as never);
    render(<QualityMonitorPage />);
    expect(await screen.findByText('网络不可用')).toBeInTheDocument();
  });

  it('403 时展示无权限态', async () => {
    getMock
      .mockRejectedValueOnce({ status: 403, message: 'forbidden' })
      .mockResolvedValue({ items: [] } as never);
    render(<QualityMonitorPage />);
    expect(await screen.findByText('无权访问质量工作台')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText('403 Forbidden')).toBeInTheDocument());
  });
});
