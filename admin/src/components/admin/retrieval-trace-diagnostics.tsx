import { Alert, Card, Collapse, Empty, Space, Tag, Timeline, Typography } from 'antd';
import type { RetrievalDebugTrace } from '@/types/kb';

const { Text } = Typography;

type TraceStage = {
  key: string;
  label: string;
  duration?: number;
  error?: string;
  raw: unknown;
};

const stageLabels: Record<string, string> = {
  rewrite: '查询改写',
  embedding: '向量化',
  dense: '稠密召回',
  sparse: '稀疏召回',
  retrieval: '检索召回',
  fusion: '结果融合',
  dedupe: '结果去重',
  rerank: '重排序',
  filter: '结果过滤',
  parent_child: '上下文补全',
  topk: 'TopK 决策',
  evidence_gate: '证据检查',
  citation_check: '引用检查',
  postprocess: '后处理',
};

function stageLabel(key: string) {
  return stageLabels[key] ?? key;
}

function buildStages(trace: RetrievalDebugTrace): TraceStage[] {
  const durations = trace.stage_durations ?? {};
  const routeStages = (trace.route_hits ?? []).map((route) => ({
    key: route.route || 'retrieval',
    label: stageLabel(route.route || 'retrieval'),
    duration: route.latency_ms,
    error: route.error,
    raw: route,
  }));
  const routeKeys = new Set(routeStages.map((stage) => stage.key));
  const durationStages = Object.entries(durations)
    .filter(([key]) => !routeKeys.has(key))
    .map(([key, duration]) => ({
      key,
      label: stageLabel(key),
      duration,
      raw: { duration_ms: duration },
    }));

  return [...durationStages, ...routeStages];
}

function diagnosis(trace: RetrievalDebugTrace, stages: TraceStage[]) {
  const stageErrors = stages.filter((stage) => stage.error);
  if (stageErrors.length) {
    return {
      type: 'error' as const,
      message: `发现 ${stageErrors.length} 个异常阶段`,
      description: stageErrors.map((stage) => `${stage.label}：${stage.error}`).join('；'),
    };
  }
  if (trace.degradation?.enabled) {
    return {
      type: 'warning' as const,
      message: '本次请求发生降级',
      description: [trace.degradation.reason, trace.degradation.fallback_strategy]
        .filter(Boolean)
        .join('；') || '服务已启用回退策略，请下钻原始字段确认原因。',
    };
  }
  if (trace.contract_gaps?.length) {
    return {
      type: 'warning' as const,
      message: 'Trace 信息不完整',
      description: `缺失字段：${trace.contract_gaps.join('、')}`,
    };
  }
  return {
    type: 'success' as const,
    message: '未发现链路异常',
    description: '已返回的阶段均未报告异常或降级。',
  };
}

export function RetrievalTraceDiagnostics({ trace }: { trace: RetrievalDebugTrace }) {
  const stages = buildStages(trace);
  const summary = diagnosis(trace, stages);

  return (
    <Card title="Trace 时间线与诊断摘要" className="admin-section-card">
      <Space direction="vertical" size="large" className="w-full">
        <Alert showIcon {...summary} />
        {!stages.length ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂未返回阶段耗时，仍可查看下方业务明细" />
        ) : (
          <Timeline
            items={stages.map((stage) => ({
              color: stage.error ? 'red' : 'green',
              children: (
                <Space direction="vertical" size="small" className="w-full">
                  <Space wrap>
                    <Text strong>{stage.label}</Text>
                    {stage.duration === undefined ? (
                      <Tag color="warning">耗时暂未返回</Tag>
                    ) : (
                      <Tag color="blue">{stage.duration} ms</Tag>
                    )}
                    {stage.error ? <Tag color="error">异常</Tag> : <Tag color="success">正常</Tag>}
                  </Space>
                  {stage.error ? <Text type="danger">异常原因：{stage.error}</Text> : null}
                  <Collapse
                    ghost
                    size="small"
                    items={[{
                      key: `${stage.key}-raw`,
                      label: '下钻原始字段',
                      children: <pre className="overflow-auto whitespace-pre-wrap">{JSON.stringify(stage.raw, null, 2)}</pre>,
                    }]}
                  />
                </Space>
              ),
            }))}
          />
        )}
      </Space>
    </Card>
  );
}
