'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import {
  InfoCircleOutlined,
  ReloadOutlined,
  RollbackOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Spin,
  Statistic,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { KB_ADMIN_API } from '@/config/api';
import apiClient from '@/services/api/client';
import type {
  ListResponse,
  MetricsRange,
  StrategyFlag,
  StrategyFlagStatus,
  StrategyGateSummary,
  StrategyImpact,
  StrategyOperationLog,
  StrategyRollbackRequest,
  StrategyRollbackResult,
  StrategyVersion,
} from '@/types/kb';
import { ActionEmpty } from './ui/action-empty';
import { MetricCard } from './ui/metric-card';
import { PageHeader } from './ui/page-header';

const { Title, Paragraph, Text } = Typography;

const impactRanges: MetricsRange[] = ['1h', '24h', '7d'];
const strategyStatuses: StrategyFlagStatus[] = [
  'enabled',
  'disabled',
  'shadow',
  'canary',
  'rolling_back',
  'error',
];

/** 单个底层检索策略的中文展示与人话说明元数据。 */
type StrategyDisplayMeta = {
  title: string;
  stage: string;
  stageColor: string;
  summary: string;
  onEffect: string;
  offFallback: string;
  rolloutNote: string;
  supportsRatioSampling?: boolean;
};

/** Phase 3 受管检索能力开关的中文语义与降级说明映射表。 */
const STRATEGY_FLAG_META: Record<string, StrategyDisplayMeta> = {
  RAG_ENABLE_PARENT_CHILD_RETRIEVAL: {
    title: '父子片上下文补全',
    stage: '召回后处理',
    stageColor: 'purple',
    summary: '命中细粒度子切片后自动回填所属父段落，避免回答断章取义。',
    onEffect: '用小块精准命中、大块完整交付给大模型，显著减少上下文截断问题。',
    offFallback: '直接返回命中的原始切片，不做父段落补全。',
    rolloutNote: '全局布尔即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  },
  RAG_ENABLE_STRATEGIC_TOPK: {
    title: '策略化动态 TopK',
    stage: '召回后处理',
    stageColor: 'purple',
    summary: '按问题复杂度与 Token 预算动态伸缩返回片段数，平衡效果与上下文成本。',
    onEffect: '在最小/最大 TopK 边界内按预算自适应截断，减少低相关噪声片段。',
    offFallback: '退回基础 TopK 截断逻辑，不启用策略化动态裁剪。',
    rolloutNote: '全局布尔即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  },
  RAG_ENABLE_EVIDENCE_REFUSAL: {
    title: '证据不足拒答门控',
    stage: '结果守门',
    stageColor: 'cyan',
    summary: '当相关性、证据密度或引用覆盖率不达标时直接拒答，降低模型幻觉风险。',
    onEffect: '证据不足时主动触发安全拒答，优先保障严谨场景下的回答可信度。',
    offFallback: '关闭全局拒答门控，即使证据偏弱也会交给下游继续生成回答。',
    rolloutNote: '全局布尔即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  },
  RAG_ENABLE_CITATION_CONSISTENCY: {
    title: '引用一致性校验',
    stage: '结果守门',
    stageColor: 'cyan',
    summary: '核验召回片段与问题、引用之间的一致性，过滤低支撑度的噪声证据。',
    onEffect: '输出前检查证据支撑度并过滤弱相关片段，提升回答可追溯性。',
    offFallback: '跳过引用一致性检查，直接透传重排后的候选片段。',
    rolloutNote: '全局布尔即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  },
  RAG_ENABLE_DOMAIN_TERMS: {
    title: '领域词典扩展',
    stage: '查询改写',
    stageColor: 'blue',
    summary: '检索前把行业缩写与同义词补全为标准检索词，提升专有名词召回率。',
    onEffect: '命中领域词表时自动补充标准术语与同义词，减少口语化提问漏召回。',
    offFallback: '仅按用户原始问法检索，不做领域词表扩展。',
    rolloutNote: '全局布尔即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  },
  RAG_ENABLE_ROUTE_SPECIFIC_REWRITE: {
    title: '分路差异化改写',
    stage: '查询改写',
    stageColor: 'blue',
    summary: '为向量检索与关键词检索分别生成更适配的查询语句，减少双路干扰。',
    onEffect: '向量路保留完整语义、关键词路突出核心词，提升混合召回稳定性。',
    offFallback: '向量与关键词两路共用同一条查询语句。',
    rolloutNote: '全局布尔即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  },
  RAG_ENABLE_MODEL_ASSISTED_REWRITE: {
    title: '模型辅助改写',
    stage: '查询改写',
    stageColor: 'blue',
    summary: '调用大模型重写复杂问句；属高风险能力，后端要求先走影子或灰度验证。',
    onEffect: '对长难句与隐含意图做语义重写，提升复杂问法召回，但会增加延迟与模型成本。',
    offFallback: '仅走规则与词典改写，不额外调用改写大模型。',
    rolloutNote: '支持按灰度比例控制影子/放量采样（实时热生效，重启后恢复配置文件默认值）。',
    supportsRatioSampling: true,
  },
};

/** 获取策略的人话展示元数据，未知策略按后端返回值兜底。 */
function getStrategyMeta(flag?: StrategyFlag | null): StrategyDisplayMeta {
  if (!flag) {
    return {
      title: '未选择策略',
      stage: '底层检索',
      stageColor: 'default',
      summary: '请在左侧选择一个底层检索能力开关查看详情。',
      onEffect: '启用后按当前配置参与线上检索链路。',
      offFallback: '关闭后跳过该增强步骤，退回基础检索链路。',
      rolloutNote: '全局即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
    };
  }
  const matched = STRATEGY_FLAG_META[flag.flag_key];
  if (matched) {
    return matched;
  }
  return {
    title: flag.label || flag.flag_key,
    stage: '底层检索',
    stageColor: 'default',
    summary: '控制对应底层检索增强能力的全局放行与应急回退。',
    onEffect: '启用后参与全局检索流水线。',
    offFallback: '关闭后跳过该增强步骤，退回基础检索链路。',
    rolloutNote: '全局即时热生效（仅保存在当前服务内存，重启后恢复配置文件默认值）。',
  };
}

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

function statusColor(status?: string): string {
  switch (status) {
    case 'enabled':
      return 'success';
    case 'shadow':
      return 'processing';
    case 'canary':
      return 'orange';
    case 'rolling_back':
      return 'warning';
    case 'error':
      return 'error';
    default:
      return 'default';
  }
}

function renderMetric(value?: number, digits = 3) {
  if (value === undefined || value === null) {
    return <Tag color="warning">字段暂缺</Tag>;
  }
  return value.toFixed(digits);
}

function renderValue(value?: string | number | boolean | null) {
  if (value === undefined || value === null || value === '') {
    return <Tag color="warning">字段暂缺</Tag>;
  }
  if (typeof value === 'boolean') {
    return value ? '是' : '否';
  }
  return String(value);
}

function formatStrategyStatus(status?: string): string {
  switch (status) {
    case 'enabled':
      return '已启用';
    case 'disabled':
      return '已停用';
    case 'shadow':
      return '影子模式';
    case 'canary':
      return '灰度中';
    case 'rolling_back':
      return '回退中';
    case 'error':
      return '异常';
    default:
      return '未知';
  }
}

function formatRiskLevel(riskLevel?: string): string {
  switch (riskLevel) {
    case 'high':
      return '高风险';
    case 'medium':
      return '中风险';
    case 'low':
      return '低风险';
    default:
      return '未知';
  }
}

function riskTagColor(riskLevel?: string): string {
  switch (riskLevel) {
    case 'high':
      return 'error';
    case 'medium':
      return 'warning';
    case 'low':
      return 'success';
    default:
      return 'default';
  }
}

function formatImpactRange(range: MetricsRange): string {
  switch (range) {
    case '1h':
      return '近 1 小时';
    case '7d':
      return '近 7 天';
    default:
      return '近 24 小时';
  }
}

type EditStrategyFormValues = {
  enabled: boolean;
  status: StrategyFlagStatus;
  rollout_percentage: number;
  reason: string;
};

type RollbackFormValues = {
  reason: string;
};

export function StrategyCenterPage() {
  const [messageApi, contextHolder] = message.useMessage();
  const [editForm] = Form.useForm<EditStrategyFormValues>();
  const [rollbackForm] = Form.useForm<RollbackFormValues>();

  const [flags, setFlags] = useState<StrategyFlag[]>([]);
  const [selectedFlagKey, setSelectedFlagKey] = useState<string>('');
  const [selectedRange, setSelectedRange] = useState<MetricsRange>('24h');

  const [flagsLoading, setFlagsLoading] = useState(true);
  const [flagsError, setFlagsError] = useState<string | null>(null);
  const [overviewOperations, setOverviewOperations] = useState<StrategyOperationLog[]>([]);

  const [impact, setImpact] = useState<StrategyImpact | null>(null);
  const [impactLoading, setImpactLoading] = useState(false);
  const [impactError, setImpactError] = useState<string | null>(null);

  const [gates, setGates] = useState<StrategyGateSummary | null>(null);
  const [gateLoading, setGateLoading] = useState(false);
  const [gateError, setGateError] = useState<string | null>(null);

  const [versions, setVersions] = useState<StrategyVersion[]>([]);
  const [versionsLoading, setVersionsLoading] = useState(false);
  const [versionsError, setVersionsError] = useState<string | null>(null);

  const [operations, setOperations] = useState<StrategyOperationLog[]>([]);
  const [operationsLoading, setOperationsLoading] = useState(false);
  const [operationsError, setOperationsError] = useState<string | null>(null);

  const [editOpen, setEditOpen] = useState(false);
  const [rollbackOpen, setRollbackOpen] = useState(false);
  const [rollbackAll, setRollbackAll] = useState(false);
  const [actionLoading, setActionLoading] = useState(false);
  const [lastRollbackResult, setLastRollbackResult] = useState<StrategyRollbackResult | null>(null);
  const [guideExpanded, setGuideExpanded] = useState(true);

  const watchedEnabled = Form.useWatch('enabled', editForm);
  const watchedStatus = Form.useWatch('status', editForm);

  const selectedFlag = useMemo(
    () => flags.find((item) => item.flag_key === selectedFlagKey) ?? null,
    [flags, selectedFlagKey]
  );

  const selectedFlagMeta = useMemo(() => getStrategyMeta(selectedFlag), [selectedFlag]);

  const enabledCount = useMemo(() => flags.filter((item) => item.enabled).length, [flags]);
  const canaryCount = useMemo(() => flags.filter((item) => item.status === 'canary').length, [flags]);
  const errorCount = useMemo(() => flags.filter((item) => item.status === 'error').length, [flags]);
  const rollbackCount = useMemo(
    () => overviewOperations.filter((item) => item.operation === 'rollback').length,
    [overviewOperations]
  );

  const flagColumns = useMemo<ColumnsType<StrategyFlag>>(
    () => [
      {
        title: '策略能力',
        dataIndex: 'label',
        key: 'label',
        width: 260,
        render: (_, record) => {
          const meta = getStrategyMeta(record);
          return (
            <Space direction="vertical" size={2} className="min-w-0">
              <Space size={6} wrap>
                <Text
                  strong
                  ellipsis={{ tooltip: `${meta.title}（${record.label || record.flag_key}）` }}
                  className="min-w-0 leading-tight"
                >
                  {meta.title}
                </Text>
                <Tag color={meta.stageColor} className="m-0">
                  {meta.stage}
                </Tag>
              </Space>
              <Text
                type="secondary"
                className="block text-xs leading-tight"
                ellipsis={{ tooltip: meta.summary }}
              >
                {meta.summary}
              </Text>
              <Text type="secondary" className="block text-[11px] leading-tight opacity-75" ellipsis>
                {record.label || record.flag_key}
              </Text>
            </Space>
          );
        },
      },
      {
        title: '状态',
        dataIndex: 'status',
        key: 'status',
        width: 100,
        render: (value?: string) => <Tag color={statusColor(value)}>{formatStrategyStatus(value)}</Tag>,
      },
      {
        title: '灰度',
        dataIndex: 'rollout_percentage',
        key: 'rollout_percentage',
        width: 80,
        render: (value?: number) => (value === undefined ? <Tag color="warning">字段暂缺</Tag> : `${value}%`),
      },
      {
        title: '风险',
        dataIndex: 'risk_level',
        key: 'risk_level',
        width: 85,
        render: (value?: string) => <Tag color={riskTagColor(value)}>{formatRiskLevel(value)}</Tag>,
      },
    ],
    []
  );

  const versionColumns = useMemo<ColumnsType<StrategyVersion>>(
    () => [
      { title: '版本 ID', dataIndex: 'version_id', key: 'version_id', ellipsis: true },
      { title: '创建人', dataIndex: 'created_by', key: 'created_by', width: 120 },
      {
        title: '门禁',
        dataIndex: 'gate_status',
        key: 'gate_status',
        width: 120,
        render: (value?: string) => <Tag color={statusColor(value)}>{value || 'pending'}</Tag>,
      },
      { title: '创建时间', dataIndex: 'created_at', key: 'created_at', width: 180 },
    ],
    []
  );

  const operationColumns = useMemo<ColumnsType<StrategyOperationLog>>(
    () => [
      {
        title: '操作类型',
        dataIndex: 'operation',
        key: 'operation',
        width: 120,
        render: (value?: string) => value || <Tag color="warning">字段暂缺</Tag>,
      },
      {
        title: '原状态',
        dataIndex: 'from_status',
        key: 'from_status',
        width: 110,
        render: (value?: string) => <Tag color={statusColor(value)}>{value ? formatStrategyStatus(value) : '无'}</Tag>,
      },
      {
        title: '目标状态',
        dataIndex: 'to_status',
        key: 'to_status',
        width: 110,
        render: (value?: string) => <Tag color={statusColor(value)}>{value ? formatStrategyStatus(value) : '无'}</Tag>,
      },
      {
        title: '原因',
        dataIndex: 'reason',
        key: 'reason',
        ellipsis: true,
      },
      {
        title: '时间',
        dataIndex: 'created_at',
        key: 'created_at',
        width: 180,
      },
    ],
    []
  );

  const loadFlags = useCallback(async () => {
    try {
      setFlagsLoading(true);
      setFlagsError(null);
      const [flagResponse, operationResponse] = await Promise.all([
        apiClient.get(KB_ADMIN_API.LIST_STRATEGY_FLAGS) as Promise<{ items?: StrategyFlag[] }>,
        apiClient.get(KB_ADMIN_API.LIST_STRATEGY_OPERATIONS, {
          params: { page: 1, page_size: 50 },
        }) as Promise<ListResponse<StrategyOperationLog>>,
      ]);

      const nextFlags = flagResponse.items ?? [];
      setFlags(nextFlags);
      setOverviewOperations(operationResponse.items ?? []);

      if (!selectedFlagKey && nextFlags[0]?.flag_key) {
        setSelectedFlagKey(nextFlags[0].flag_key);
      } else if (selectedFlagKey && !nextFlags.some((item) => item.flag_key === selectedFlagKey)) {
        setSelectedFlagKey(nextFlags[0]?.flag_key ?? '');
      }
    } catch (loadError) {
      setFlagsError(normalizeError(loadError, '加载策略开关失败'));
      setFlags([]);
      setOverviewOperations([]);
    } finally {
      setFlagsLoading(false);
    }
  }, [selectedFlagKey]);

  const loadDetail = useCallback(async (flagKey: string, range: MetricsRange) => {
    if (!flagKey) {
      setImpact(null);
      setGates(null);
      setVersions([]);
      setOperations([]);
      return;
    }

    setImpactLoading(true);
    setImpactError(null);
    setGateLoading(true);
    setGateError(null);
    setVersionsLoading(true);
    setVersionsError(null);
    setOperationsLoading(true);
    setOperationsError(null);

    const [impactResult, gateResult, versionResult, operationResult] = await Promise.allSettled([
      apiClient.get(KB_ADMIN_API.GET_STRATEGY_IMPACT, {
        params: { flag_key: flagKey, range },
      }) as Promise<StrategyImpact>,
      apiClient.get(KB_ADMIN_API.GET_STRATEGY_GATES, {
        params: { flag_key: flagKey },
      }) as Promise<StrategyGateSummary>,
      apiClient.get(KB_ADMIN_API.LIST_STRATEGY_VERSIONS, {
        params: { flag_key: flagKey, page: 1, page_size: 10 },
      }) as Promise<ListResponse<StrategyVersion>>,
      apiClient.get(KB_ADMIN_API.LIST_STRATEGY_OPERATIONS, {
        params: { flag_key: flagKey, page: 1, page_size: 10 },
      }) as Promise<ListResponse<StrategyOperationLog>>,
    ]);

    if (impactResult.status === 'fulfilled') {
      setImpact(impactResult.value);
    } else {
      setImpact(null);
      setImpactError(normalizeError(impactResult.reason, '加载 impact 失败'));
    }
    setImpactLoading(false);

    if (gateResult.status === 'fulfilled') {
      setGates(gateResult.value);
    } else {
      setGates(null);
      setGateError(normalizeError(gateResult.reason, '加载 gate 摘要失败'));
    }
    setGateLoading(false);

    if (versionResult.status === 'fulfilled') {
      setVersions(versionResult.value.items ?? []);
    } else {
      setVersions([]);
      setVersionsError(normalizeError(versionResult.reason, '加载版本列表失败'));
    }
    setVersionsLoading(false);

    if (operationResult.status === 'fulfilled') {
      setOperations(operationResult.value.items ?? []);
    } else {
      setOperations([]);
      setOperationsError(normalizeError(operationResult.reason, '加载操作日志失败'));
    }
    setOperationsLoading(false);
  }, []);

  useEffect(() => {
    void loadFlags();
  }, [loadFlags]);

  useEffect(() => {
    if (selectedFlagKey) {
      void loadDetail(selectedFlagKey, selectedRange);
    }
  }, [loadDetail, selectedFlagKey, selectedRange]);

  const openEditModal = () => {
    if (!selectedFlag) {
      return;
    }
    editForm.setFieldsValue({
      enabled: Boolean(selectedFlag.enabled),
      status: (selectedFlag.status || 'disabled') as StrategyFlagStatus,
      rollout_percentage: selectedFlag.rollout_percentage ?? 0,
      reason: '',
    });
    setEditOpen(true);
  };

  const submitEdit = async () => {
    if (!selectedFlag) {
      return;
    }
    try {
      const values = await editForm.validateFields();
      setActionLoading(true);
      await apiClient.patch(KB_ADMIN_API.UPDATE_STRATEGY_FLAG(selectedFlag.flag_key), {
        enabled: values.enabled,
        status: values.status,
        rollout_percentage: values.rollout_percentage,
        reason: values.reason.trim(),
      });
      messageApi.success('策略已更新');
      setEditOpen(false);
      await loadFlags();
      await loadDetail(selectedFlag.flag_key, selectedRange);
    } catch (submitError) {
      if (submitError instanceof Error && submitError.message) {
        messageApi.error(submitError.message);
      }
    } finally {
      setActionLoading(false);
    }
  };

  const openRollbackModal = (all: boolean) => {
    rollbackForm.resetFields();
    setRollbackAll(all);
    setRollbackOpen(true);
  };

  const submitRollback = async () => {
    if (!selectedFlag && !rollbackAll) {
      return;
    }
    try {
      const values = await rollbackForm.validateFields();
      setActionLoading(true);
      const payload: StrategyRollbackRequest = {
        target_version: 'phase2_baseline',
        flag_keys: rollbackAll ? undefined : [selectedFlag!.flag_key],
        reason: values.reason.trim(),
      };
      const result = (await apiClient.post(
        KB_ADMIN_API.ROLLBACK_STRATEGY,
        payload
      )) as StrategyRollbackResult;
      setLastRollbackResult(result);
      messageApi.success(`回滚完成：${result.rollback_id ?? 'rollback'}`);
      setRollbackOpen(false);
      await loadFlags();
      if (selectedFlagKey) {
        await loadDetail(selectedFlagKey, selectedRange);
      }
    } catch (rollbackError) {
      if (rollbackError instanceof Error && rollbackError.message) {
        messageApi.error(rollbackError.message);
      }
    } finally {
      setActionLoading(false);
    }
  };

  const highRiskDirectEnable =
    selectedFlag?.risk_level === 'high' &&
    !selectedFlag?.enabled &&
    Boolean(watchedEnabled) &&
    watchedStatus !== 'shadow' &&
    watchedStatus !== 'canary';

  return (
    <div className="admin-page">
      {contextHolder}

      <PageHeader
        title="全局检索能力开关与应急回退"
        subtitle="控制底层检索流水线的全局功能总闸、灰度放量与一键止血回退；不影响单次提问时的 Agent 动态路线规划。"
        extra={
          <>
            <Link href="/evaluation/runs">
              <Button>查看评测任务</Button>
            </Link>
            <Button
              danger
              icon={<RollbackOutlined />}
              disabled={flags.length === 0}
              onClick={() => openRollbackModal(true)}
            >
              一键回退稳定基线
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => void loadFlags()}>
              刷新
            </Button>
          </>
        }
      />

      <Card
        size="small"
        className="admin-section-card"
        title={
          <Space size={8}>
            <InfoCircleOutlined />
            <span>这个页面管什么？与 Agent 自动选策略有什么区别？</span>
          </Space>
        }
        extra={
          <Button type="link" size="small" onClick={() => setGuideExpanded((prev) => !prev)}>
            {guideExpanded ? '收起说明' : '展开说明'}
          </Button>
        }
      >
        {guideExpanded ? (
          <div className="grid gap-3 md:grid-cols-3">
            <div className="rounded-lg border border-slate-200/80 bg-slate-50/70 p-3">
              <Space size={6} className="mb-1">
                <Tag color="blue" className="m-0">
                  1. 全局总闸（本页）
                </Tag>
                <Text strong>运维电闸与熔断器</Text>
              </Space>
              <Paragraph type="secondary" className="!mb-0 text-xs leading-relaxed">
                控制底层 7 项检索增强能力全局允不允许通电；线上延迟飙升或误杀异常时，可在这里 1 秒关闸或一键退回稳定基线止血。
              </Paragraph>
            </div>
            <div className="rounded-lg border border-slate-200/80 bg-slate-50/70 p-3">
              <Space size={6} className="mb-1">
                <Tag color="purple" className="m-0">
                  2. 场景档位（Profile）
                </Tag>
                <Text strong>知识库默认参数</Text>
              </Space>
              <Paragraph type="secondary" className="!mb-0 text-xs leading-relaxed">
                按业务场景预设常规、严谨制度、深度研读三档配置，决定向量/关键词权重、TopK 范围、Token 预算与拒答门槛。
              </Paragraph>
            </div>
            <div className="rounded-lg border border-slate-200/80 bg-slate-50/70 p-3">
              <Space size={6} className="mb-1">
                <Tag color="green" className="m-0">
                  3. 单次提问（Agent）
                </Tag>
                <Text strong>临场路线规划</Text>
              </Space>
              <Paragraph type="secondary" className="!mb-0 text-xs leading-relaxed">
                针对当前这一问动态决定是否拆子问题、扩邻居窗口、走文档树导航或多跳重查；每次子检索底层依然受本页总闸约束。
              </Paragraph>
            </div>
          </div>
        ) : (
          <Text type="secondary" className="text-xs">
            本页负责底层检索增强能力的全局热开关与应急熔断，与单次提问时的 Agent 多跳路线规划属于上下层协作关系。
          </Text>
        )}
      </Card>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          label="已放行能力数"
          value={<Statistic value={enabledCount} prefix={<SettingOutlined />} />}
          helper="当前在全局检索流水线中已开启的增强能力总数"
        />
        <MetricCard
          label="小流量灰度能力数"
          value={<Statistic value={canaryCount} />}
          helper="正在小范围放量观察的底层能力数量"
        />
        <MetricCard
          label="异常告警能力数"
          value={<Statistic value={errorCount} />}
          helper="需要优先排查或关闸止血的能力数量"
        />
        <MetricCard
          label="最近回退次数"
          value={<Statistic value={rollbackCount} prefix={<RollbackOutlined />} />}
          helper="近期执行过的应急回退或基线恢复次数"
        />
      </div>

      {flagsError ? (
        <Alert
          type="error"
          showIcon
          message={flagsError}
          action={
            <Button size="small" onClick={() => void loadFlags()}>
              重试
            </Button>
          }
        />
      ) : null}

      <div className="grid gap-6 xl:grid-cols-[minmax(460px,560px)_minmax(0,1fr)]">
        <Card
          title="底层检索能力总闸"
          extra={<Text type="secondary" className="text-xs">点击行查看降级行为与影响</Text>}
          className="admin-section-card"
        >
          {flagsLoading ? (
            <div className="flex justify-center py-10">
              <Spin />
            </div>
          ) : flags.length === 0 ? (
            <ActionEmpty
              title="当前没有可展示的策略开关"
              description="请先确认后端是否已返回策略配置，或稍后刷新重试。"
              action={
                <Button type="primary" onClick={() => void loadFlags()}>
                  重新加载策略
                </Button>
              }
            />
          ) : (
            <Table<StrategyFlag>
              rowKey="flag_key"
              className="strategy-flags-table"
              size="small"
              columns={flagColumns}
              dataSource={flags}
              pagination={false}
              scroll={{ x: 560 }}
              rowSelection={{
                type: 'radio',
                selectedRowKeys: selectedFlagKey ? [selectedFlagKey] : [],
                onChange: (selectedKeys) => setSelectedFlagKey(String(selectedKeys[0] ?? '')),
              }}
              onRow={(record) => ({
                onClick: () => setSelectedFlagKey(record.flag_key),
                style: { cursor: 'pointer' },
              })}
            />
          )}
        </Card>

        <Space direction="vertical" size="large" className="w-full">
          {!selectedFlag ? (
            <Card className="admin-section-card">
              <ActionEmpty
                title="请选择一个策略查看详情"
                description="选择后可以查看该能力的作用与降级说明、影响分析、门禁摘要、版本记录和操作日志。"
                action={<Button onClick={() => void loadFlags()}>刷新策略列表</Button>}
              />
            </Card>
          ) : (
            <>
              <Card
                title={
                  <Space size={8} wrap>
                    <span>{selectedFlagMeta.title}</span>
                    <Tag color={selectedFlagMeta.stageColor} className="m-0">
                      {selectedFlagMeta.stage}
                    </Tag>
                  </Space>
                }
                extra={
                  <Space wrap>
                    <Select
                      value={selectedRange}
                      options={impactRanges.map((value) => ({ label: formatImpactRange(value), value }))}
                      onChange={(value) => setSelectedRange(value)}
                      style={{ width: 120 }}
                    />
                    <Button type="primary" onClick={openEditModal}>
                      调整开关与状态
                    </Button>
                    <Button onClick={() => openRollbackModal(false)}>回滚当前能力</Button>
                    <Button danger onClick={() => openRollbackModal(true)}>
                      回退到稳定检索策略
                    </Button>
                  </Space>
                }
                className="admin-section-card"
              >
                <Space direction="vertical" size="middle" className="w-full">
                  <div className="rounded-lg border border-slate-200/80 bg-slate-50/70 p-3">
                    <Space direction="vertical" size={6} className="w-full">
                      <Text strong>{selectedFlagMeta.summary}</Text>
                      <div className="grid gap-2 text-xs md:grid-cols-2">
                        <div>
                          <Text type="secondary">开启后效果：</Text>
                          <Text>{selectedFlagMeta.onEffect}</Text>
                        </div>
                        <div>
                          <Text type="secondary">关闭 / 回退后降级：</Text>
                          <Text>{selectedFlagMeta.offFallback}</Text>
                        </div>
                      </div>
                      <Text type="secondary" className="text-xs">
                        生效范围：{selectedFlagMeta.rolloutNote}
                      </Text>
                    </Space>
                  </div>

                  <Descriptions column={2} size="small" bordered>
                    <Descriptions.Item label="策略标识">{selectedFlag.flag_key}</Descriptions.Item>
                    <Descriptions.Item label="后端策略原名">{renderValue(selectedFlag.label)}</Descriptions.Item>
                    <Descriptions.Item label="当前状态">
                      <Tag color={statusColor(selectedFlag.status)}>
                        {formatStrategyStatus(selectedFlag.status)}
                      </Tag>
                    </Descriptions.Item>
                    <Descriptions.Item label="是否启用">{renderValue(selectedFlag.enabled)}</Descriptions.Item>
                    <Descriptions.Item label="灰度比例">
                      {selectedFlag.rollout_percentage === undefined
                        ? renderValue(selectedFlag.rollout_percentage)
                        : `${selectedFlag.rollout_percentage}%（${
                            selectedFlagMeta.supportsRatioSampling ? '流量采样' : '发布记录'
                          }）`}
                    </Descriptions.Item>
                    <Descriptions.Item label="策略版本">
                      {renderValue(selectedFlag.strategy_version)}
                    </Descriptions.Item>
                    <Descriptions.Item label="风险等级">
                      <Tag color={riskTagColor(selectedFlag.risk_level)}>
                        {formatRiskLevel(selectedFlag.risk_level)}
                      </Tag>
                    </Descriptions.Item>
                    <Descriptions.Item label="最近更新时间">
                      {renderValue(selectedFlag.updated_at)}
                    </Descriptions.Item>
                  </Descriptions>
                </Space>
              </Card>

              <div className="grid gap-4 xl:grid-cols-2">
                <Card title="影响分析">
                  {impactLoading ? (
                    <Spin />
                  ) : impactError ? (
                    <Alert type="error" showIcon message={impactError} />
                  ) : impact ? (
                    <Space direction="vertical" size="middle" className="w-full">
                      {impact.sample_size_too_small ? (
                        <Alert type="warning" showIcon message="样本量不足" />
                      ) : null}
                      {impact.contract_gaps?.length ? (
                        <Alert
                          type="warning"
                          showIcon
                          message="影响分析存在字段缺口"
                          description={impact.contract_gaps.join(', ')}
                        />
                      ) : null}
                      <Descriptions column={1} size="small" bordered>
                        <Descriptions.Item label="样本量">
                          {renderValue(impact.sample_size)}
                        </Descriptions.Item>
                        <Descriptions.Item label="父子召回补全收益">
                          {renderMetric(impact.parent_fill_gain)}
                        </Descriptions.Item>
                        <Descriptions.Item label="查询改写收益">
                          {renderMetric(impact.rewrite_gain)}
                        </Descriptions.Item>
                        <Descriptions.Item label="证据不足拒答率">
                          {renderMetric(impact.evidence_refusal_rate)}
                        </Descriptions.Item>
                        <Descriptions.Item label="拒答误判率">
                          {renderMetric(impact.refusal_false_positive_rate)}
                        </Descriptions.Item>
                        <Descriptions.Item label="引用支撑评分">
                          {renderMetric(impact.citation_support_score)}
                        </Descriptions.Item>
                        <Descriptions.Item label="P95 延迟变化（ms）">
                          {renderMetric(impact.p95_latency_delta_ms, 0)}
                        </Descriptions.Item>
                        <Descriptions.Item label="平均上下文 Token 变化">
                          {renderMetric(impact.avg_context_tokens_delta, 0)}
                        </Descriptions.Item>
                        <Descriptions.Item label="路由贡献">
                          {impact.route_contribution ? (
                            <Space direction="vertical" size="small">
                              <Text>稠密检索：{renderMetric(impact.route_contribution.dense)}</Text>
                              <Text>稀疏检索：{renderMetric(impact.route_contribution.sparse)}</Text>
                            </Space>
                          ) : (
                            <Tag color="warning">字段暂缺</Tag>
                          )}
                        </Descriptions.Item>
                      </Descriptions>
                    </Space>
                  ) : (
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前没有影响分析数据。" />
                  )}
                </Card>

                <Card title="门禁摘要">
                  {gateLoading ? (
                    <Spin />
                  ) : gateError ? (
                    <Alert type="error" showIcon message={gateError} />
                  ) : gates ? (
                    <Descriptions column={1} size="small" bordered>
                      <Descriptions.Item label="门禁状态">
                        <Tag color={gates.passed ? 'success' : 'warning'}>
                          {gates.gate_status || 'unknown'}
                        </Tag>
                      </Descriptions.Item>
                      <Descriptions.Item label="是否通过">
                        {gates.passed ? <Tag color="success">是</Tag> : <Tag color="error">否</Tag>}
                      </Descriptions.Item>
                      <Descriptions.Item label="未通过规则">
                        {gates.failed_rules?.length ? gates.failed_rules.join(', ') : <Tag color="default">无</Tag>}
                      </Descriptions.Item>
                      <Descriptions.Item label="基线报告 ID">
                        {renderValue(gates.baseline_report_id)}
                      </Descriptions.Item>
                      <Descriptions.Item label="候选报告 ID">
                        {renderValue(gates.candidate_report_id)}
                      </Descriptions.Item>
                      <Descriptions.Item label="最近评测运行 ID">
                        {renderValue(gates.last_eval_run_id)}
                      </Descriptions.Item>
                    </Descriptions>
                  ) : (
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前没有门禁摘要数据。" />
                  )}
                </Card>
              </div>

              <div className="grid gap-4 xl:grid-cols-2">
                <Card title="版本列表">
                  {versionsLoading ? (
                    <Spin />
                  ) : versionsError ? (
                    <Alert type="error" showIcon message={versionsError} />
                  ) : versions.length === 0 ? (
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前没有版本记录。" />
                  ) : (
                    <Table<StrategyVersion>
                      rowKey="version_id"
                      size="small"
                      columns={versionColumns}
                      dataSource={versions}
                      pagination={false}
                    />
                  )}
                </Card>

                <Card title="操作日志">
                  {operationsLoading ? (
                    <Spin />
                  ) : operationsError ? (
                    <Alert type="error" showIcon message={operationsError} />
                  ) : operations.length === 0 ? (
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前没有操作日志。" />
                  ) : (
                    <Table<StrategyOperationLog>
                      rowKey="id"
                      size="small"
                      columns={operationColumns}
                      dataSource={operations}
                      pagination={false}
                    />
                  )}
                </Card>
              </div>

              {lastRollbackResult ? (
                <Alert
                  type="success"
                  showIcon
                  message={`最近回滚：${lastRollbackResult.rollback_id || 'rollback'}`}
                  description={
                    lastRollbackResult.changed_flags?.length
                      ? `已变更策略：${lastRollbackResult.changed_flags
                          .map((item) => item.label || item.flag_key)
                          .join(', ')}`
                      : undefined
                  }
                />
              ) : null}
            </>
          )}
        </Space>
      </div>

      <Modal
        title={`调整策略：${selectedFlagMeta.title}`}
        open={editOpen}
        confirmLoading={actionLoading}
        onCancel={() => setEditOpen(false)}
        onOk={() => void submitEdit()}
      >
        <Space direction="vertical" size="middle" className="w-full">
          <Alert
            type="info"
            showIcon
            message="全局即时热生效说明"
            description={selectedFlagMeta.rolloutNote}
          />
          {selectedFlag?.risk_level === 'high' ? (
            <Alert
              type="warning"
              showIcon
              message="高风险策略"
              description="从停用直接切到启用前，后端强制要求先走影子模式或灰度发布，避免一次性全量放开。"
            />
          ) : null}
          {highRiskDirectEnable ? (
            <Alert
              type="error"
              showIcon
              message="当前选择会触发后端高风险校验"
              description="请优先选择影子模式或灰度发布，再逐步扩大灰度比例。"
            />
          ) : null}
          <Form form={editForm} layout="vertical">
            <Form.Item label="是否启用" name="enabled" rules={[{ required: true }]}>
              <Select
                options={[
                  { label: '是（允许参与全局检索）', value: true },
                  { label: '否（关闭并降级）', value: false },
                ]}
              />
            </Form.Item>
            <Form.Item label="发布状态" name="status" rules={[{ required: true }]}>
              <Select
                options={strategyStatuses.map((value) => ({
                  label: formatStrategyStatus(value),
                  value,
                }))}
              />
            </Form.Item>
            <Form.Item
              label="灰度比例（%）"
              name="rollout_percentage"
              rules={[{ required: true }]}
              extra={
                selectedFlagMeta.supportsRatioSampling
                  ? '控制模型辅助改写的影子/灰度采样比例（0-100%）。'
                  : '当前该能力按全局布尔开关热生效，此处比例仅用于发布阶段记录与审计追踪。'
              }
            >
              <InputNumber min={0} max={100} className="w-full" />
            </Form.Item>
            <Form.Item
              label="调整原因"
              name="reason"
              rules={[{ required: true, message: '请填写调整原因' }]}
            >
              <Input.TextArea rows={4} placeholder="说明这次策略调整的原因，例如延迟优化或灰测放量" />
            </Form.Item>
          </Form>
        </Space>
      </Modal>

      <Modal
        title={rollbackAll ? '一键回退到稳定检索基线' : `回滚当前能力：${selectedFlagMeta.title}`}
        open={rollbackOpen}
        confirmLoading={actionLoading}
        onCancel={() => setRollbackOpen(false)}
        onOk={() => void submitRollback()}
      >
        <Space direction="vertical" size="middle" className="w-full">
          <Alert
            type="warning"
            showIcon
            message={rollbackAll ? '将按后端安全顺序关闭全部高级增强开关' : '将仅关闭并回滚当前能力开关'}
            description={
              rollbackAll
                ? '影响范围：全部 7 项 Phase 3 高级检索开关，将立即回退到稳定的双路融合 + 重排基线链路，用于线上延迟飙升或质量异常时快速止血。'
                : `影响范围：${selectedFlagMeta.title}（${selectedFlag?.flag_key || '当前策略'}）。关闭后将降级为：${selectedFlagMeta.offFallback}`
            }
          />
          <Form form={rollbackForm} layout="vertical">
            <Form.Item
              label="回滚原因"
              name="reason"
              rules={[{ required: true, message: '请填写回滚原因' }]}
            >
              <Input.TextArea rows={4} placeholder="说明回滚原因，例如 P95 延迟飙升或拒答误杀异常" />
            </Form.Item>
          </Form>
        </Space>
      </Modal>
    </div>
  );
}
