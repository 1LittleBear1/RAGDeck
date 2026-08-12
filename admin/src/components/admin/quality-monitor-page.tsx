'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import dayjs from 'dayjs';
import { ArrowRightOutlined, ReloadOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Empty, List, Space, Statistic, Tag, Typography } from 'antd';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import type { EvalReport, EvalRun, ListResponse } from '@/types/kb';
import { ForbiddenState } from './forbidden-state';

const { Title, Paragraph, Text } = Typography;

type QualityFeedback = {
  id: number;
  source_type: string;
  run_id?: string;
  case_id?: string;
  trace_request_id?: string;
  category?: string;
  severity?: string;
  title: string;
  status: string;
  created_at: string;
};

function normalizeError(error: unknown, fallback: string): string {
  if (
    error &&
    typeof error === 'object' &&
    'message' in error &&
    typeof error.message === 'string'
  ) {
    return error.message;
  }

  return fallback;
}

function formatTime(value?: string): string {
  if (!value) {
    return '-';
  }
  const parsed = dayjs(value);
  return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : value;
}

function metricColor(value: number) {
  if (value > 0) {
    return '#16a34a';
  }
  if (value < 0) {
    return '#dc2626';
  }
  return undefined;
}

function OnlineSignalsCard({ items }: { items: QualityFeedback[] }) {
  return (
    <Card title="线上信号与问题入口">
      {items.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前租户暂无真实线上反馈" />
      ) : (
        <List
          dataSource={items.slice(0, 8)}
          renderItem={(item) => (
            <List.Item>
              <Space direction="vertical" size={4} className="w-full">
                <Space wrap>
                  <Text strong>{item.title}</Text>
                  <Tag>{item.severity || '未分级'}</Tag>
                  <Tag>{item.status}</Tag>
                </Space>
                <Text type="secondary">
                  {item.category || item.source_type} · {formatTime(item.created_at)}
                </Text>
                <Space wrap>
                  {item.run_id ? (
                    <Link href={`/evaluation/reports/${item.run_id}`}>Run</Link>
                  ) : null}
                  {item.run_id && item.case_id ? (
                    <Link
                      href={`/evaluation/reports/${item.run_id}?case_id=${encodeURIComponent(item.case_id)}`}
                    >
                      Case {item.case_id}
                    </Link>
                  ) : null}
                  {item.trace_request_id ? (
                    <Link
                      href={`/retrieval-lab/debug?request_id=${encodeURIComponent(item.trace_request_id)}`}
                    >
                      Trace
                    </Link>
                  ) : null}
                </Space>
              </Space>
            </List.Item>
          )}
        />
      )}
    </Card>
  );
}

export function QualityMonitorPage() {
  const [trend, setTrend] = useState<Array<{ run: EvalRun; report: EvalReport }>>([]);
  const [feedback, setFeedback] = useState<QualityFeedback[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [forbidden, setForbidden] = useState(false);

  const loadLatestReport = useCallback(async () => {
    try {
      setLoading(true);
      setError(null);
      setForbidden(false);

      const [runsResponse, feedbackResponse] = await Promise.all([
        apiClient.get(KB_ADMIN_API.LIST_EVAL_RUNS, {
          params: { status: 'succeeded', page: 1, page_size: 6 },
        }) as Promise<ListResponse<EvalRun>>,
        apiClient.get(KB_ADMIN_API.LIST_QUALITY_FEEDBACK) as Promise<{ items?: QualityFeedback[] }>,
      ]);

      const runs = runsResponse.items ?? [];
      const reports = await Promise.all(
        runs.map(async (run) => ({
          run,
          report: (await apiClient.get(KB_ADMIN_API.GET_EVAL_REPORT(run.run_id))) as EvalReport,
        }))
      );
      setTrend(reports);
      setFeedback(feedbackResponse.items ?? []);
    } catch (loadError) {
      setTrend([]);
      setFeedback([]);
      const status =
        typeof loadError === 'object' && loadError && 'status' in loadError
          ? Number(loadError.status)
          : 0;
      if (status === 403) {
        setForbidden(true);
      } else {
        setError(normalizeError(loadError, '加载质量监控摘要失败'));
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadLatestReport();
  }, [loadLatestReport]);

  const latestRun = trend[0]?.run ?? null;
  const latestReport = trend[0]?.report ?? null;
  const quickChecks = useMemo(() => latestReport?.gate.checks.slice(0, 4) ?? [], [latestReport]);
  const quickContribution = useMemo(
    () => latestReport?.contribution.slice(0, 3) ?? [],
    [latestReport]
  );

  if (forbidden) {
    return (
      <ForbiddenState
        title="无权访问质量工作台"
        description="当前账号无权读取评测趋势和租户质量反馈。"
      />
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <Title level={2} style={{ marginBottom: 8 }}>
            质量监控
          </Title>
          <Paragraph type="secondary" style={{ marginBottom: 0 }}>
            汇总真实离线评测趋势、线上反馈信号与问题下钻入口，不使用模拟指标。
          </Paragraph>
        </div>
        <Button icon={<ReloadOutlined />} onClick={() => void loadLatestReport()}>
          刷新
        </Button>
      </div>

      {error ? <Alert type="error" showIcon message={error} /> : null}

      {loading ? (
        <Card loading />
      ) : !latestRun || !latestReport ? (
        <div className="grid gap-4 xl:grid-cols-2">
          <Card>
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description="还没有成功完成的评测运行，暂时无法生成离线趋势。"
            >
              <Space wrap>
                <Link href="/evaluation/runs">
                  <Button type="primary">去创建评测运行</Button>
                </Link>
                <Link href="/evaluation/datasets">
                  <Button>先准备评测集</Button>
                </Link>
              </Space>
            </Empty>
          </Card>
          <OnlineSignalsCard items={feedback} />
        </div>
      ) : (
        <>
          <Card
            title="最近一次成功评测"
            extra={
              <Link href={`/evaluation/reports/${latestRun.run_id}`}>
                <Button type="primary" icon={<ArrowRightOutlined />}>
                  查看完整报告
                </Button>
              </Link>
            }
          >
            <Space direction="vertical" size="middle" className="w-full">
              <Space size="large" wrap>
                <div>
                  <Text type="secondary">运行 ID</Text>
                  <div>
                    <Text code>{latestRun.run_id}</Text>
                  </div>
                </div>
                <div>
                  <Text type="secondary">生成时间</Text>
                  <div>{formatTime(latestReport.generated_at)}</div>
                </div>
                <div>
                  <Text type="secondary">基线策略</Text>
                  <div>{latestReport.baseline}</div>
                </div>
                <div>
                  <Text type="secondary">候选策略</Text>
                  <div>{latestReport.candidate}</div>
                </div>
                <div>
                  <Text type="secondary">门禁结果</Text>
                  <div>
                    <Tag color={latestReport.gate.passed ? 'success' : 'error'}>
                      {latestReport.gate.passed ? '通过' : '未通过'}
                    </Tag>
                  </div>
                </div>
              </Space>
            </Space>
          </Card>

          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
            <Card>
              <Statistic
                title="Recall@K 变化"
                value={latestReport.comparison.recall_delta}
                precision={4}
                valueStyle={{ color: metricColor(latestReport.comparison.recall_delta) }}
              />
            </Card>
            <Card>
              <Statistic
                title="MRR 变化"
                value={latestReport.comparison.mrr_delta}
                precision={4}
                valueStyle={{ color: metricColor(latestReport.comparison.mrr_delta) }}
              />
            </Card>
            <Card>
              <Statistic
                title="nDCG 变化"
                value={latestReport.comparison.ndcg_delta}
                precision={4}
                valueStyle={{ color: metricColor(latestReport.comparison.ndcg_delta) }}
              />
            </Card>
            <Card>
              <Statistic
                title="Citation Target 召回率变化"
                value={latestReport.comparison.citation_accuracy_delta}
                precision={4}
                valueStyle={{ color: metricColor(latestReport.comparison.citation_accuracy_delta) }}
              />
            </Card>
            <Card>
              <Statistic
                title="P95 延迟变化"
                value={latestReport.comparison.p95_latency_delta_ms}
                precision={0}
                suffix="ms"
                valueStyle={{ color: metricColor(-latestReport.comparison.p95_latency_delta_ms) }}
              />
            </Card>
            <Card>
              <Statistic
                title="P95 延迟变化比例"
                value={latestReport.comparison.p95_latency_delta_ratio}
                precision={4}
                valueStyle={{
                  color: metricColor(-latestReport.comparison.p95_latency_delta_ratio),
                }}
              />
            </Card>
            <Card>
              <Statistic title="样本规模" value={latestReport.dataset_size} precision={0} />
            </Card>
            <Card>
              <Statistic title="门禁检查数" value={latestReport.gate.checks.length} precision={0} />
            </Card>
          </div>

          <div className="grid gap-4 xl:grid-cols-2">
            <Card title="离线趋势">
              <List
                locale={{ emptyText: '暂无可比较的历史评测' }}
                dataSource={trend}
                renderItem={({ run, report }) => (
                  <List.Item
                    actions={[
                      <Link key="run" href={`/evaluation/reports/${run.run_id}`}>
                        查看 Run
                      </Link>,
                    ]}
                  >
                    <List.Item.Meta
                      title={
                        <Space wrap>
                          <Text code>{run.run_id}</Text>
                          <Tag color={report.gate.passed ? 'success' : 'error'}>
                            {report.gate.passed ? '通过' : '未通过'}
                          </Tag>
                        </Space>
                      }
                      description={`Recall ${report.comparison.recall_delta.toFixed(4)} · MRR ${report.comparison.mrr_delta.toFixed(4)} · P95 ${report.comparison.p95_latency_delta_ms.toFixed(0)} ms`}
                    />
                  </List.Item>
                )}
              />
            </Card>

            <OnlineSignalsCard items={feedback} />

            <Card title="门禁摘要">
              {quickChecks.length === 0 ? (
                <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description="当前报告还没有门禁检查明细。"
                >
                  <Link href={`/evaluation/reports/${latestRun.run_id}`}>
                    <Button type="primary">查看完整报告</Button>
                  </Link>
                </Empty>
              ) : (
                <List
                  dataSource={quickChecks}
                  renderItem={(item) => (
                    <List.Item>
                      <Space direction="vertical" size={2}>
                        <Space>
                          <Text strong>{item.name}</Text>
                          <Tag color={item.passed ? 'success' : 'error'}>
                            {item.passed ? '通过' : '未通过'}
                          </Tag>
                        </Space>
                        <Text type="secondary">
                          实际值 {item.actual} / 阈值 {item.expected}
                        </Text>
                        <Text>{item.message}</Text>
                      </Space>
                    </List.Item>
                  )}
                />
              )}
            </Card>

            <Card title="贡献摘要">
              {quickContribution.length === 0 ? (
                <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description="当前报告还没有可展示的策略贡献分析。"
                >
                  <Link href={`/evaluation/reports/${latestRun.run_id}`}>
                    <Button type="primary">查看完整报告</Button>
                  </Link>
                </Empty>
              ) : (
                <List
                  dataSource={quickContribution}
                  renderItem={(item) => (
                    <List.Item>
                      <Space direction="vertical" size={2}>
                        <Text strong>
                          {item.strategy} vs {item.compared_to}
                        </Text>
                        <Space wrap>
                          <Text>Recall {item.recall_delta.toFixed(4)}</Text>
                          <Text>MRR {item.mrr_delta.toFixed(4)}</Text>
                          <Text>nDCG {item.ndcg_delta.toFixed(4)}</Text>
                          <Text>Target 召回 {item.citation_accuracy_delta.toFixed(4)}</Text>
                          <Text>P95 {item.p95_latency_delta_ms.toFixed(0)} ms</Text>
                        </Space>
                      </Space>
                    </List.Item>
                  )}
                />
              )}
            </Card>
          </div>
        </>
      )}
    </div>
  );
}
