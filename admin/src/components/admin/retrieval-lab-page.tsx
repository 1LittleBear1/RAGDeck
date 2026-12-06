'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { CopyOutlined, PlusOutlined, SaveOutlined, SearchOutlined } from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import type { StrategyProfile } from '@/types/chat';
import type { EvalDataset, ListResponse, RetrieveItem, RetrieveResponse } from '@/types/kb';
import { useKnowledgeBaseContext } from './knowledge-base-provider';
import { ActionEmpty } from './ui/action-empty';
import { PageHeader } from './ui/page-header';

const { Text } = Typography;

type RetrieveFormValues = {
  kb_id: number;
  query: string;
  top_k: number;
  strategy_profile?: StrategyProfile;
};

type SaveCaseFormValues = {
  dataset_id: number;
  case_key: string;
  query: string;
  top_k: number;
  query_type?: string;
  tags_text?: string;
  relevant_ids_text?: string;
  notes?: string;
  collection?: string;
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

function parseStringList(raw?: string): string[] {
  if (!raw) {
    return [];
  }

  return raw
    .split(/[\r\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean);
}

function buildRelevantIdDraft(items: RetrieveItem[]): string {
  const seen = new Set<string>();
  const chunkIds = items
    .map((item) => item.citation?.chunk_id)
    .filter((value): value is string => Boolean(value))
    .filter((value) => {
      if (seen.has(value)) {
        return false;
      }
      seen.add(value);
      return true;
    });

  return chunkIds.join('\n');
}

function buildDefaultCaseKey() {
  const stamp = new Date()
    .toISOString()
    .replace(/[-:TZ.]/g, '')
    .slice(0, 14);
  return `retrieval-lab-${stamp}`;
}

/**
 * 专业控制台 · 检索实验室：
 * 聚焦真实召回验证、策略对比、链路排障与评测样本沉淀（已移除内部验收告警表）。
 */
export function RetrievalLabPage() {
  const router = useRouter();
  const { selectedBase, setSelectedBaseId, bases } = useKnowledgeBaseContext();
  const [messageApi, contextHolder] = message.useMessage();

  const [retrieveForm] = Form.useForm<RetrieveFormValues>();
  const [saveCaseForm] = Form.useForm<SaveCaseFormValues>();

  const [result, setResult] = useState<RetrieveResponse | null>(null);
  const [lastRetrieveValues, setLastRetrieveValues] = useState<RetrieveFormValues | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [datasets, setDatasets] = useState<EvalDataset[]>([]);
  const [datasetsLoading, setDatasetsLoading] = useState(false);
  const [datasetsError, setDatasetsError] = useState<string | null>(null);
  const [saveOpen, setSaveOpen] = useState(false);
  const [saveSubmitting, setSaveSubmitting] = useState(false);

  useEffect(() => {
    if (selectedBase?.id) {
      retrieveForm.setFieldsValue({ kb_id: selectedBase.id });
    }
  }, [retrieveForm, selectedBase?.id]);

  const loadDatasets = useCallback(async () => {
    try {
      setDatasetsLoading(true);
      setDatasetsError(null);

      const response = (await apiClient.get(KB_ADMIN_API.LIST_EVAL_DATASETS, {
        params: { page: 1, page_size: 100 },
      })) as ListResponse<EvalDataset>;

      setDatasets(response.items ?? []);
      return response.items ?? [];
    } catch (loadError) {
      setDatasets([]);
      const nextError = normalizeError(loadError, '加载评测集失败');
      setDatasetsError(nextError);
      return [];
    } finally {
      setDatasetsLoading(false);
    }
  }, []);

  const handleRetrieve = async (values: RetrieveFormValues) => {
    try {
      setLoading(true);
      setError(null);
      setSelectedBaseId(values.kb_id);

      const payload = {
        kb_id: values.kb_id,
        query: values.query,
        top_k: values.top_k,
        ...(values.strategy_profile && values.strategy_profile !== 'standard'
          ? { strategy_profile: values.strategy_profile }
          : {}),
      };
      const response = (await apiClient.post(KB_ADMIN_API.RETRIEVE, payload)) as RetrieveResponse;
      setResult(response);
      setLastRetrieveValues(values);
    } catch (err) {
      setError(normalizeError(err, '检索请求失败'));
      setResult(null);
      setLastRetrieveValues(null);
    } finally {
      setLoading(false);
    }
  };

  const openSaveModal = async () => {
    if (!result || !lastRetrieveValues) {
      return;
    }

    const items = datasets.length ? datasets : await loadDatasets();
    const firstCollection = result.items.find((item) => item.source?.collection)?.source.collection;

    saveCaseForm.setFieldsValue({
      dataset_id: items[0]?.id,
      case_key: buildDefaultCaseKey(),
      query: lastRetrieveValues.query,
      top_k: lastRetrieveValues.top_k,
      query_type: undefined,
      tags_text: undefined,
      relevant_ids_text: undefined,
      notes: undefined,
      collection: firstCollection,
    });
    setSaveOpen(true);
  };

  const handleSaveCase = async () => {
    try {
      const values = await saveCaseForm.validateFields();
      setSaveSubmitting(true);

      await apiClient.post(KB_ADMIN_API.CREATE_EVAL_CASE(values.dataset_id), {
        case_key: values.case_key.trim(),
        query: values.query.trim(),
        top_k: values.top_k,
        query_type: values.query_type?.trim() || undefined,
        tags: parseStringList(values.tags_text),
        relevant_ids: parseStringList(values.relevant_ids_text),
        collection: values.collection?.trim() || undefined,
        notes: values.notes?.trim() || undefined,
      });

      setSaveOpen(false);
      saveCaseForm.resetFields();
      messageApi.success('样本已保存，可前往质量评测中心继续校验。');
    } catch (submitError) {
      messageApi.error(normalizeError(submitError, '保存评测样本失败'));
    } finally {
      setSaveSubmitting(false);
    }
  };

  return (
    <div className="admin-page">
      {contextHolder}

      <PageHeader
        title="检索实验室"
        subtitle="输入真实问题对比不同策略的召回结果与相关度分数，一键下钻链路分析或沉淀为评测样本。"
      />

      <Card className="admin-section-card">
        <Form
          form={retrieveForm}
          layout="vertical"
          initialValues={{ kb_id: selectedBase?.id, top_k: 5, strategy_profile: 'standard' }}
          onFinish={(values) => void handleRetrieve(values)}
        >
          <div className="grid grid-cols-1 gap-x-4 md:grid-cols-3">
            <Form.Item
              label="目标资料库"
              name="kb_id"
              rules={[{ required: true, message: '请选择资料库' }]}
            >
              <Select
                options={bases.map((base) => ({ label: base.name, value: base.id }))}
                placeholder="选择资料库"
              />
            </Form.Item>
            <Form.Item label="召回数量（Top K）" name="top_k">
              <Select
                options={[
                  { label: 'Top 3', value: 3 },
                  { label: 'Top 5', value: 5 },
                  { label: 'Top 10', value: 10 },
                ]}
              />
            </Form.Item>
            <Form.Item label="检索策略档位" name="strategy_profile">
              <Select
                options={[
                  { label: '标准混合', value: 'standard' },
                  { label: '严谨条款', value: 'strict' },
                  { label: '深度研读', value: 'deep' },
                ]}
              />
            </Form.Item>
          </div>
          <Form.Item
            label="查询问题"
            name="query"
            rules={[{ required: true, message: '请输入检索查询内容' }]}
          >
            <Input.TextArea rows={3} placeholder="输入需要验证召回效果的问题" />
          </Form.Item>
          <Button type="primary" htmlType="submit" icon={<SearchOutlined />} loading={loading}>
            开始检索验证
          </Button>
        </Form>
      </Card>

      {error ? <Alert type="error" showIcon message={error} /> : null}

      {!result ? (
        <Card className="admin-section-card">
          <ActionEmpty
            title={
              selectedBase
                ? `开始验证「${selectedBase.name}」的检索效果`
                : '请选择资料库并开始检索验证'
            }
            description={
              selectedBase
                ? '输入一个真实问题，查看召回分数、来源段落和链路编号。'
                : '先选择资料库，再输入问题查看召回结果。'
            }
          />
        </Card>
      ) : (
        <Space direction="vertical" size="large" className="w-full">
          <Card className="admin-section-card">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Space direction="vertical" size={4}>
                <Text strong>本次请求编号</Text>
                <Text code>{result.request_id || '暂未返回请求编号'}</Text>
              </Space>
              <Space wrap>
                <Button
                  icon={<CopyOutlined />}
                  onClick={async () => {
                    if (!result.request_id) {
                      messageApi.warning('当前结果暂未返回请求编号');
                      return;
                    }
                    await navigator.clipboard.writeText(result.request_id);
                    messageApi.success('请求编号已复制');
                  }}
                >
                  复制编号
                </Button>
                <Button
                  disabled={!result.request_id}
                  onClick={() => {
                    if (!result.request_id) {
                      return;
                    }
                    router.push(
                      `/trace-logs/retrieval?request_id=${encodeURIComponent(result.request_id)}`
                    );
                  }}
                >
                  查看链路日志
                </Button>
                <Button
                  disabled={!result.request_id}
                  onClick={() => {
                    if (!result.request_id) {
                      return;
                    }
                    router.push(
                      `/retrieval-lab/debug?request_id=${encodeURIComponent(result.request_id)}`
                    );
                  }}
                >
                  深度链路分析
                </Button>
                <Button type="primary" icon={<SaveOutlined />} onClick={() => void openSaveModal()}>
                  保存为评测样本
                </Button>
              </Space>
            </div>
          </Card>

          {result.items.length === 0 ? (
            <Card className="admin-section-card">
              <ActionEmpty
                title="本次未命中相关内容"
                description="可以尝试换一种问法、调大 Top K，或先确认资料库内文档已完成整理。"
              />
            </Card>
          ) : (
            result.items.map((item, index) => (
              <Card
                key={`${item.citation?.chunk_id ?? 'row'}-${index}`}
                className="admin-section-card"
              >
                <Space direction="vertical" size={12} className="w-full">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <Tag color="blue">召回 #{index + 1}</Tag>
                    <Text strong>
                      相关度分数：{item.score !== undefined ? item.score.toFixed(4) : '-'}
                    </Text>
                  </div>
                  <Text className="whitespace-pre-wrap leading-6">{item.content}</Text>
                  <Space wrap>
                    {item.citation?.file_name ? <Tag>来源：{item.citation.file_name}</Tag> : null}
                    {item.citation?.chunk_index !== undefined ? (
                      <Tag>段落：#{item.citation.chunk_index}</Tag>
                    ) : null}
                    {item.source?.route ? (
                      <Tag color="geekblue">路线：{item.source.route}</Tag>
                    ) : null}
                    {item.source?.collection ? <Tag>集合：{item.source.collection}</Tag> : null}
                    {item.source?.retriever_version ? (
                      <Tag>版本：{item.source.retriever_version}</Tag>
                    ) : null}
                  </Space>
                </Space>
              </Card>
            ))
          )}
        </Space>
      )}

      <Modal
        title="保存为评测样本"
        open={saveOpen}
        width={720}
        destroyOnHidden
        confirmLoading={saveSubmitting}
        onCancel={() => {
          setSaveOpen(false);
          saveCaseForm.resetFields();
        }}
        onOk={() => void handleSaveCase()}
      >
        <Space direction="vertical" size="large" className="w-full">
          {datasetsError ? <Alert type="error" showIcon message={datasetsError} /> : null}
          {datasets.length === 0 && !datasetsLoading ? (
            <Alert
              type="warning"
              showIcon
              message="还没有可用评测集"
              description={
                <Space>
                  <Text>请先创建评测集，再把检索结果沉淀为样本。</Text>
                  <Link href="/evaluation/datasets">
                    <Button size="small" type="link" icon={<PlusOutlined />}>
                      去创建评测集
                    </Button>
                  </Link>
                </Space>
              }
            />
          ) : null}

          <Form form={saveCaseForm} layout="vertical" preserve={false}>
            <Form.Item
              label="评测集"
              name="dataset_id"
              rules={[{ required: true, message: '请选择评测集' }]}
            >
              <Select
                showSearch
                loading={datasetsLoading}
                optionFilterProp="label"
                placeholder="选择要保存到的评测集"
                options={datasets.map((dataset) => ({
                  label: `${dataset.name} (#${dataset.id}) - ${dataset.status}`,
                  value: dataset.id,
                }))}
              />
            </Form.Item>

            <div className="grid gap-4 md:grid-cols-2">
              <Form.Item
                label="样本编号"
                name="case_key"
                rules={[{ required: true, message: '请输入样本编号' }]}
              >
                <Input placeholder="例如 retrieval-lab-20261124183000" />
              </Form.Item>
              <Form.Item
                label="Top K"
                name="top_k"
                rules={[{ required: true, message: '请输入 top_k' }]}
              >
                <InputNumber min={1} precision={0} className="w-full" />
              </Form.Item>
            </div>

            <Form.Item
              label="测试问题"
              name="query"
              rules={[{ required: true, message: '请输入问题' }]}
            >
              <Input.TextArea rows={3} />
            </Form.Item>

            <div className="grid gap-4 md:grid-cols-2">
              <Form.Item label="问题类型" name="query_type">
                <Input placeholder="例如 factual / multi-hop" />
              </Form.Item>
              <Form.Item label="数据集合" name="collection">
                <Input placeholder="可选，默认取当前检索结果的 collection" />
              </Form.Item>
            </div>

            <Form.Item label="标签" name="tags_text">
              <Input.TextArea rows={2} placeholder="逗号或换行分隔标签" />
            </Form.Item>

            <Form.Item label="参考段落 ID（草稿）" name="relevant_ids_text">
              <Input.TextArea rows={4} placeholder="可留空，人工确认后再作为评测标准答案使用。" />
            </Form.Item>

            <Button
              className="mb-4"
              onClick={() => {
                if (!result) {
                  return;
                }
                saveCaseForm.setFieldValue('relevant_ids_text', buildRelevantIdDraft(result.items));
                messageApi.success('已填入当前命中段落的 chunk_id');
              }}
            >
              一键填入当前命中段落 ID
            </Button>

            <Form.Item label="备注" name="notes">
              <Input.TextArea rows={3} placeholder="记录排查背景或预期效果" />
            </Form.Item>
          </Form>
        </Space>
      </Modal>
    </div>
  );
}
