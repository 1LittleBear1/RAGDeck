'use client';

import { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import {
  CheckCircleOutlined,
  CloseCircleOutlined,
  ExperimentOutlined,
  LinkOutlined,
  LoadingOutlined,
  HistoryOutlined,
  DeleteOutlined,
  RedoOutlined,
  StopOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  Form,
  Input,
  InputNumber,
  List,
  Drawer,
  Popconfirm,
  Progress,
  Row,
  Select,
  Space,
  Statistic,
  Tag,
  Typography,
} from 'antd';
import { useAgentDiagnosisMutation } from '@/services/agent-diagnostics/client';
import {
  getAgentDiagnosisSnapshot,
  useAgentDiagnosisSnapshots,
  useDeleteAgentDiagnosisSnapshot,
  useSaveAgentDiagnosisSnapshot,
} from '@/services/agent-diagnostics/history';
import type {
  AgentDiagnosisDemoResult,
  AgentDiagnosisSnapshotSummary,
  AgentGenerationFinding,
  AgentReliability,
  AgentRetrievalFinding,
  RunAgentDiagnosisPayload,
} from '@/types/agent-diagnostics';
import { useKnowledgeBaseContext } from './knowledge-base-provider';
import { PageHeader } from './ui/page-header';

const { Paragraph, Text, Title } = Typography;
const { TextArea } = Input;

export const RELIABILITY_META: Record<
  AgentReliability,
  { label: string; color: string; description: string }
> = {
  reliable: {
    label: '可靠',
    color: 'success',
    description: '当前检索和引用没有发现阻断问题',
  },
  warning: {
    label: '需谨慎',
    color: 'warning',
    description: '诊断信息不完整或存在一般风险',
  },
  unreliable: {
    label: '不可靠',
    color: 'error',
    description: '存在严重检索降级或引用错误',
  },
  insufficient_evidence: {
    label: '证据不足',
    color: 'default',
    description: '知识库不足以支持当前回答',
  },
};

export const FINDING_EXPLANATIONS: Record<string, string> = {
  TRACE_INCOMPLETE: '检索成功，但本次 Trace 信息不完整，无法完成全部诊断。',
  TOPK_TRUNCATION_RISK: '相关候选可能在 TopK 边界被截断，建议调整后重新评测。',
  RERANK_DEMOTION: '相关切片在重排后名次下降，建议检查 Reranker。',
  PIPELINE_DEGRADED: '检索链路发生服务降级或回退，结果可靠性受到影响。',
  EVIDENCE_INSUFFICIENT: '当前知识库证据不足，Agent 应拒答或谨慎回答。',
  CITATION_INVALID: '模型提交了不属于本轮检索结果的引用，Pi 已将其删除。',
  ANSWER_INCOMPLETE: '模型判断当前答案未完整覆盖问题。',
  ANSWER_UNSUPPORTED: '模型判断答案中的部分结论缺少切片支持。',
  ANSWER_SPECULATIVE: '模型判断答案包含推测性表达。',
};

export type AgentExecutionStatus =
  'idle' | 'running' | 'success' | 'cancelled' | 'timeout' | 'unavailable' | 'error';

export function formatConfidence(value: number): string {
  return `${Math.round(value * 100)}%`;
}

export function buildTraceUrl(requestId: string): string {
  return `/trace-logs/retrieval?request_id=${encodeURIComponent(requestId)}`;
}

export function ExecutionStateAlert({
  status,
  error,
}: {
  status: AgentExecutionStatus;
  error?: string;
}) {
  if (status === 'idle') {
    return (
      <Alert
        type="info"
        showIcon
        message="等待提问"
        description="选择知识库并输入问题后开始诊断。"
      />
    );
  }
  if (status === 'running') {
    return (
      <Alert
        type="info"
        showIcon
        icon={<LoadingOutlined />}
        message="Pi Agent 正在执行"
        description="正在依次完成检索、诊断读取、答案生成和引用校验。"
      />
    );
  }
  if (status === 'success') {
    return <Alert type="success" showIcon message="Agent 诊断已完成" />;
  }
  if (status === 'cancelled') {
    return (
      <Alert
        type="warning"
        showIcon
        message="Agent 诊断已取消"
        description="取消已向上传播到 Pi Agent。"
      />
    );
  }
  if (status === 'timeout') {
    return <Alert type="error" showIcon message="Agent 诊断执行超时" description={error} />;
  }
  if (status === 'unavailable') {
    return <Alert type="error" showIcon message="Pi Agent 本地服务不可用" description={error} />;
  }
  return <Alert type="error" showIcon message="Agent 诊断执行失败" description={error} />;
}

function FindingCard({
  finding,
  source,
}: {
  finding: AgentRetrievalFinding | AgentGenerationFinding;
  source: 'retrieval' | 'generation';
}) {
  const retrieval = source === 'retrieval' ? (finding as AgentRetrievalFinding) : null;
  const generation = source === 'generation' ? (finding as AgentGenerationFinding) : null;
  return (
    <Card size="small">
      <Space direction="vertical" className="w-full" size={6}>
        <Space wrap>
          <Tag color={retrieval?.severity === 'critical' ? 'error' : 'warning'}>{finding.code}</Tag>
          {retrieval?.stage ? <Tag>{retrieval.stage}</Tag> : null}
          {retrieval?.severity ? <Tag>{retrieval.severity}</Tag> : null}
          {generation?.source ? (
            <Tag color="purple">
              {generation.source === 'agent_model_judgment' ? '模型判断' : 'Pi 规则'}
            </Tag>
          ) : null}
        </Space>
        <Text strong>{finding.summary}</Text>
        <Text type="secondary">
          {FINDING_EXPLANATIONS[finding.code] ?? '请结合证据核对本次请求。'}
        </Text>
        {retrieval?.evidence?.length ? (
          <List
            size="small"
            header={<Text strong>判断依据</Text>}
            dataSource={retrieval.evidence}
            renderItem={(item) => <List.Item>{item}</List.Item>}
          />
        ) : null}
        {retrieval?.suggestions?.length ? (
          <List
            size="small"
            header={<Text strong>该问题建议</Text>}
            dataSource={retrieval.suggestions}
            renderItem={(item) => <List.Item>{item}</List.Item>}
          />
        ) : null}
      </Space>
    </Card>
  );
}

export function AgentDiagnosisResultPanel({ result }: { result: AgentDiagnosisDemoResult }) {
  const reliability = RELIABILITY_META[result.report.reliability];
  const confidencePercent = Math.round(result.report.confidence * 100);
  const traceUrl = buildTraceUrl(result.requestId);

  return (
    <Space direction="vertical" size={16} className="w-full">
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={15}>
          <Card title="Agent 最终回答" className="h-full">
            <Paragraph className="whitespace-pre-wrap text-base" style={{ marginBottom: 0 }}>
              {result.report.answer}
            </Paragraph>
          </Card>
        </Col>
        <Col xs={24} lg={9}>
          <Card title="可靠性与置信度" className="h-full">
            <Space direction="vertical" className="w-full">
              <Space wrap>
                <Tag color={reliability.color}>{reliability.label}</Tag>
                <Text code>{result.report.reliability}</Text>
              </Space>
              <Text>{reliability.description}</Text>
              <Progress
                aria-label="最终报告置信度"
                percent={confidencePercent}
                status={result.report.reliability === 'unreliable' ? 'exception' : 'normal'}
              />
              <Text>
                最终报告置信度：{formatConfidence(result.report.confidence)}（原始值{' '}
                {result.report.confidence}）
              </Text>
              {result.report.reliability !== 'reliable' ? (
                <Text type="secondary">置信度已按可靠性等级限制</Text>
              ) : null}
            </Space>
          </Card>
        </Col>
      </Row>

      <Card title="引用校验">
        <Row gutter={[12, 12]} className="mb-4">
          <Col xs={12} md={6}>
            <Statistic title="原始引用" value={result.citationValidation.originalCount} />
          </Col>
          <Col xs={12} md={6}>
            <Statistic title="校验后保留" value={result.citationValidation.retainedCount} />
          </Col>
          <Col xs={12} md={6}>
            <Statistic title="删除非法引用" value={result.citationValidation.removedCount} />
          </Col>
          <Col xs={12} md={6}>
            <Statistic
              title="CITATION_INVALID"
              value={result.citationValidation.hasInvalidCitation ? '是' : '否'}
            />
          </Col>
        </Row>
        {result.citationValidation.items.length ? (
          <List
            dataSource={result.citationValidation.items}
            renderItem={(item) => (
              <List.Item>
                <Card size="small" className="w-full">
                  <Space direction="vertical" className="w-full" size={6}>
                    <Space wrap>
                      {item.matched ? (
                        <Tag color="success" icon={<CheckCircleOutlined />}>
                          与本轮切片精确匹配
                        </Tag>
                      ) : (
                        <Tag color="error" icon={<CloseCircleOutlined />}>
                          未匹配
                        </Tag>
                      )}
                      {typeof item.score === 'number' ? (
                        <Tag color="blue">相关度 {item.score.toFixed(4)}</Tag>
                      ) : null}
                    </Space>
                    <Descriptions size="small" column={{ xs: 1, md: 3 }}>
                      <Descriptions.Item label="chunkId">
                        <Text code>{item.chunkId}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label="documentId">{item.documentId}</Descriptions.Item>
                      <Descriptions.Item label="fileName">
                        {item.fileName || '未提供'}
                      </Descriptions.Item>
                    </Descriptions>
                    <Paragraph ellipsis={{ rows: 3, expandable: true, symbol: '展开切片摘要' }}>
                      {item.content || '未返回切片摘要'}
                    </Paragraph>
                  </Space>
                </Card>
              </List.Item>
            )}
          />
        ) : (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="本次最终报告没有保留有效引用" />
        )}
      </Card>

      <Row gutter={[16, 16]}>
        <Col xs={24} lg={12}>
          <Card title="检索问题发现" className="h-full">
            {result.report.retrievalFindings.length ? (
              <Space direction="vertical" className="w-full">
                {result.report.retrievalFindings.map((finding, index) => (
                  <FindingCard
                    key={`${finding.code}-${index}`}
                    finding={finding}
                    source="retrieval"
                  />
                ))}
              </Space>
            ) : (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="未发现检索问题" />
            )}
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card title="生成问题发现" className="h-full">
            {result.report.generationFindings.length ? (
              <Space direction="vertical" className="w-full">
                {result.report.generationFindings.map((finding, index) => (
                  <FindingCard
                    key={`${finding.code}-${index}`}
                    finding={finding}
                    source="generation"
                  />
                ))}
              </Space>
            ) : (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="未发现生成问题" />
            )}
          </Card>
        </Col>
      </Row>

      <Card title="优化建议">
        {result.report.suggestions.length ? (
          <List
            dataSource={result.report.suggestions}
            renderItem={(suggestion, index) => (
              <List.Item>
                <Text strong>{index + 1}.</Text>&nbsp;{suggestion}
              </List.Item>
            )}
          />
        ) : (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无建议" />
        )}
      </Card>

      <Card title="请求与 Trace">
        <Descriptions column={{ xs: 1, md: 2 }}>
          <Descriptions.Item label="request_id">
            <Text copyable code>
              {result.requestId}
            </Text>
          </Descriptions.Item>
          <Descriptions.Item label="执行耗时">{result.durationMs} ms</Descriptions.Item>
          <Descriptions.Item label="诊断可用">
            <Tag color={result.diagnosisAvailable ? 'success' : 'warning'}>
              {result.diagnosisAvailable ? '可用' : '不可用'}
            </Tag>
          </Descriptions.Item>
          <Descriptions.Item label="模型">
            {result.model.provider}/{result.model.id}
          </Descriptions.Item>
          <Descriptions.Item label="模型请求数">{result.modelCallCount}</Descriptions.Item>
          <Descriptions.Item label="诊断版本">
            {result.diagnosis.diagnosticVersion}
          </Descriptions.Item>
        </Descriptions>
        {result.diagnosisError ? (
          <Alert
            className="my-3"
            type="warning"
            showIcon
            message="检索成功，但 diagnosis 不可用"
            description={result.diagnosisError}
          />
        ) : null}
        <Space wrap>
          <Link href={traceUrl} target="_blank">
            <Button type="primary" icon={<LinkOutlined />}>
              查看 RAGDeck 检索链路
            </Button>
          </Link>
          {result.stages.map((stage) => (
            <Tag key={stage.name} color={stage.status === 'completed' ? 'success' : 'error'}>
              {stage.label} {stage.durationMs} ms
            </Tag>
          ))}
        </Space>
      </Card>
    </Space>
  );
}

function classifyFailure(message: string): AgentExecutionStatus {
  if (message.includes('超时')) return 'timeout';
  if (message.includes('不可用')) return 'unavailable';
  if (message.includes('取消')) return 'cancelled';
  return 'error';
}

export function AgentDiagnosticsPage() {
  const { bases, selectedBase, setSelectedBaseId } = useKnowledgeBaseContext();
  const mutation = useAgentDiagnosisMutation();
  const [form] = Form.useForm<RunAgentDiagnosisPayload>();
  const controllerRef = useRef<AbortController | null>(null);
  const [status, setStatus] = useState<AgentExecutionStatus>('idle');
  const [error, setError] = useState<string>();
  const [result, setResult] = useState<AgentDiagnosisDemoResult>();
  const [historyOpen, setHistoryOpen] = useState(false);
  const [restoringId, setRestoringId] = useState<number>();
  const history = useAgentDiagnosisSnapshots();
  const saveSnapshot = useSaveAgentDiagnosisSnapshot();
  const deleteSnapshot = useDeleteAgentDiagnosisSnapshot();

  useEffect(() => {
    if (selectedBase?.id) {
      form.setFieldValue('kbId', selectedBase.id);
    }
  }, [form, selectedBase?.id]);

  const run = async (values: RunAgentDiagnosisPayload) => {
    const controller = new AbortController();
    controllerRef.current = controller;
    setStatus('running');
    setError(undefined);
    setResult(undefined);
    setSelectedBaseId(values.kbId);
    try {
      const nextResult = await mutation.mutateAsync({ payload: values, signal: controller.signal });
      setResult(nextResult);
      setStatus('success');
      saveSnapshot.mutate(nextResult);
    } catch (runError: unknown) {
      const message = runError instanceof Error ? runError.message : 'Agent 诊断执行失败';
      setError(message);
      setStatus(controller.signal.aborted ? 'cancelled' : classifyFailure(message));
    } finally {
      controllerRef.current = null;
    }
  };

  const cancel = () => {
    controllerRef.current?.abort();
    setStatus('cancelled');
  };

  const restoreSnapshot = async (id: number) => {
    setRestoringId(id);
    try {
      const detail = await getAgentDiagnosisSnapshot(id);
      const snapshot = detail.snapshot;
      setResult(snapshot);
      setStatus('success');
      setError(undefined);
      setSelectedBaseId(snapshot.kbId);
      form.setFieldsValue({ question: snapshot.question, kbId: snapshot.kbId, topK: snapshot.topK });
      setHistoryOpen(false);
    } catch (restoreError: unknown) {
      setError(restoreError instanceof Error ? restoreError.message : '读取诊断历史失败');
      setStatus('error');
    } finally {
      setRestoringId(undefined);
    }
  };

  const rerunSnapshot = (snapshot: AgentDiagnosisDemoResult) => {
    const values = { question: snapshot.question, kbId: snapshot.kbId, topK: snapshot.topK };
    form.setFieldsValue(values);
    void run(values);
  };

  return (
    <Space direction="vertical" size={16} className="w-full">
      <PageHeader
        title="Agent 检索诊断"
        subtitle="由 Pi Agent 真实调用 RAGDeck 检索与诊断接口，并展示经过引用校验的最终报告。"
        extra={
          <Space>
            <Button icon={<HistoryOutlined />} onClick={() => setHistoryOpen(true)}>
              历史记录
            </Button>
          <Tag color="green" icon={<ExperimentOutlined />}>
            真实模式
          </Tag>
          </Space>
        }
      />

      <Alert
        type="info"
        showIcon
        message="当前为真实模式"
        description="页面不持有 RAGDeck API Key 或模型 Key；密钥仅由本机 Pi 服务端安全配置读取。"
      />

      <Card title="提问区">
        <Form<RunAgentDiagnosisPayload>
          form={form}
          layout="vertical"
          initialValues={{ kbId: selectedBase?.id, topK: 5 }}
          onFinish={(values) => void run(values)}
        >
          <Row gutter={16}>
            <Col xs={24} md={10}>
              <Form.Item
                name="kbId"
                label="知识库"
                rules={[{ required: true, message: '请选择知识库' }]}
              >
                <Select
                  placeholder="选择知识库"
                  options={bases.map((base) => ({ label: base.name, value: base.id }))}
                />
              </Form.Item>
            </Col>
            <Col xs={24} md={6}>
              <Form.Item name="topK" label="TopK" rules={[{ required: true }]}>
                <InputNumber min={1} max={100} className="w-full" />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item
            name="question"
            label="问题"
            rules={[{ required: true, whitespace: true, message: '请输入问题' }]}
          >
            <TextArea
              autoSize={{ minRows: 3, maxRows: 8 }}
              placeholder="请输入能够由当前知识库证据回答的问题"
              maxLength={2000}
              showCount
            />
          </Form.Item>
          <Space wrap>
            <Button
              type="primary"
              htmlType="submit"
              loading={status === 'running'}
              icon={<ExperimentOutlined />}
            >
              开始 Agent 诊断
            </Button>
            <Button danger icon={<StopOutlined />} disabled={status !== 'running'} onClick={cancel}>
              取消
            </Button>
            <Text type="secondary">执行上限：单次最多 2 次模型请求，不自动重试</Text>
          </Space>
        </Form>
      </Card>

      <ExecutionStateAlert status={status} error={error} />
      {saveSnapshot.isError ? (
        <Alert type="warning" showIcon message="诊断已完成，但结果快照保存失败" />
      ) : null}
      {result ? (
        <>
          <Card size="small">
            <Space wrap>
              <Text type="secondary">当前展示：{result.question}</Text>
              <Button icon={<RedoOutlined />} onClick={() => rerunSnapshot(result)} disabled={status === 'running'}>
                使用当前条件重新诊断
              </Button>
            </Space>
          </Card>
          <AgentDiagnosisResultPanel result={result} />
        </>
      ) : null}
      {!result && status === 'idle' ? (
        <Card>
          <Empty description="完成一次真实 Agent 诊断后，将在这里展示答案、引用、可靠性和 Trace。" />
        </Card>
      ) : null}
      <Drawer title="Agent 诊断历史" width={520} open={historyOpen} onClose={() => setHistoryOpen(false)}>
        <List
          loading={history.isLoading}
          locale={{ emptyText: '暂无已保存的诊断结果' }}
          dataSource={history.data ?? []}
          renderItem={(item: AgentDiagnosisSnapshotSummary) => (
            <List.Item
              actions={[
                <Button key="restore" type="link" loading={restoringId === item.id} onClick={() => void restoreSnapshot(item.id)}>还原</Button>,
                <Popconfirm key="delete" title="确认删除这条诊断历史？" onConfirm={() => deleteSnapshot.mutate(item.id)}>
                  <Button type="text" danger icon={<DeleteOutlined />} aria-label="删除诊断历史" />
                </Popconfirm>,
              ]}
            >
              <List.Item.Meta
                title={<Button type="link" className="p-0 text-left" onClick={() => void restoreSnapshot(item.id)}>{item.question}</Button>}
                description={
                  <Space direction="vertical" size={2}>
                    <Text type="secondary">{new Date(item.createdAt).toLocaleString()} · KB {item.kbId}</Text>
                    <Space><Tag color={RELIABILITY_META[item.reliability].color}>{RELIABILITY_META[item.reliability].label}</Tag><Text code>{item.requestId}</Text></Space>
                  </Space>
                }
              />
            </List.Item>
          )}
        />
      </Drawer>
    </Space>
  );
}
