'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ApiOutlined,
  BgColorsOutlined,
  CheckCircleFilled,
  CloudServerOutlined,
  DatabaseOutlined,
  DeleteOutlined,
  EditOutlined,
  EyeInvisibleOutlined,
  KeyOutlined,
  LockOutlined,
  PlusOutlined,
  ReloadOutlined,
  SlidersOutlined,
  ThunderboltOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Col,
  Collapse,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Row,
  Segmented,
  Select,
  Slider,
  Space,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd';
import { AccountSecurityPanel } from '@/components/settings/account-security-panel';
import { AppearanceSettingsPanel } from '@/components/settings/appearance-settings-panel';
import {
  createModelProvider,
  createUserModel,
  deleteUserModel,
  listModelBindings,
  listModelProviders,
  listUserModels,
  saveModelBinding,
  testUserModel,
  updateUserModel,
} from '@/services/model-center';
import type { ModelBinding, ModelProviderConnection, UserModelItem } from '@/types/model-center';

const { Paragraph, Text, Title } = Typography;

type ModelType = 'llm' | 'embedding' | 'rerank';
type ModelFilterType = 'all' | ModelType;
type ProviderKey = 'deepseek' | 'siliconflow' | 'openai' | 'qwen' | 'jina' | 'cohere' | 'custom';
type ProviderSourceMode = 'existing' | 'new';

type ModelFormValues = {
  type: ModelType;
  providerSource: ProviderSourceMode;
  existingProviderId?: number;
  provider: ProviderKey;
  providerName?: string;
  name: string;
  modelId: string;
  baseUrl: string;
  apiKey: string;
  temperature?: number;
  maxTokens?: number;
  dimensions?: number;
  topN?: number;
};

type ProviderFormValues = {
  name: string;
  provider: ProviderKey;
  baseUrl: string;
  apiKey: string;
};

type ModelTypeMeta = {
  key: ModelType;
  label: string;
  shortLabel: string;
  scene: 'knowledge_answer' | 'knowledge_embedding' | 'knowledge_rerank';
  subtitle: string;
  hint?: string;
  optional?: boolean;
  tagColor: string;
  iconClass: string;
  icon: React.ReactNode;
};

const MODEL_TYPE_META: Record<ModelType, ModelTypeMeta> = {
  llm: {
    key: 'llm',
    label: '对话模型 (LLM)',
    shortLabel: '对话 LLM',
    scene: 'knowledge_answer',
    subtitle: '负责问答生成与推理总结',
    tagColor: 'blue',
    iconClass: 'bg-blue-500/12 text-blue-600',
    icon: <ThunderboltOutlined />,
  },
  embedding: {
    key: 'embedding',
    label: '向量模型 (Embedding)',
    shortLabel: '向量 Embedding',
    scene: 'knowledge_embedding',
    subtitle: '负责文档切片编码与语义索引',
    hint: '更换向量模型后需重建知识库索引',
    tagColor: 'purple',
    iconClass: 'bg-purple-500/12 text-purple-600',
    icon: <DatabaseOutlined />,
  },
  rerank: {
    key: 'rerank',
    label: '重排模型 (Rerank)',
    shortLabel: '重排 Rerank',
    scene: 'knowledge_rerank',
    subtitle: '对召回候选二次精排（可选）',
    optional: true,
    tagColor: 'gold',
    iconClass: 'bg-amber-500/12 text-amber-600',
    icon: <SlidersOutlined />,
  },
};

const MODEL_TYPE_ORDER: ModelType[] = ['llm', 'embedding', 'rerank'];

const PROVIDER_PRESETS: Record<
  ProviderKey,
  {
    label: string;
    baseUrl: string;
    recommendedModels: Partial<Record<ModelType, { modelId: string; dimensions?: number }>>;
  }
> = {
  deepseek: {
    label: 'DeepSeek',
    baseUrl: 'https://api.deepseek.com/v1',
    recommendedModels: {
      llm: { modelId: 'deepseek-flash' },
    },
  },
  siliconflow: {
    label: '硅基流动 (SiliconFlow)',
    baseUrl: 'https://api.siliconflow.cn/v1',
    recommendedModels: {
      llm: { modelId: 'deepseek-ai/DeepSeek-V3' },
      embedding: { modelId: 'BAAI/bge-m3', dimensions: 1024 },
      rerank: { modelId: 'BAAI/bge-reranker-v2-m3' },
    },
  },
  openai: {
    label: 'OpenAI',
    baseUrl: 'https://api.openai.com/v1',
    recommendedModels: {
      llm: { modelId: 'gpt-4o-mini' },
      embedding: { modelId: 'text-embedding-3-small', dimensions: 1536 },
    },
  },
  qwen: {
    label: '通义千问 / 百炼',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    recommendedModels: {
      llm: { modelId: 'qwen-plus' },
      embedding: { modelId: 'text-embedding-v3', dimensions: 1024 },
    },
  },
  jina: {
    label: 'Jina AI',
    baseUrl: 'https://api.jina.ai/v1',
    recommendedModels: {
      embedding: { modelId: 'jina-embeddings-v3', dimensions: 1024 },
      rerank: { modelId: 'jina-reranker-v2-base-multilingual' },
    },
  },
  cohere: {
    label: 'Cohere',
    baseUrl: 'https://api.cohere.ai/v1',
    recommendedModels: {
      rerank: { modelId: 'rerank-multilingual-v3.0' },
    },
  },
  custom: {
    label: '自定义 OpenAI 兼容接口',
    baseUrl: '',
    recommendedModels: {},
  },
};

const PROVIDER_OPTIONS = (Object.keys(PROVIDER_PRESETS) as ProviderKey[]).map((key) => ({
  label: PROVIDER_PRESETS[key].label,
  value: key,
}));

const DEFAULT_PROVIDER_BY_TYPE: Record<ModelType, ProviderKey> = {
  llm: 'deepseek',
  embedding: 'siliconflow',
  rerank: 'siliconflow',
};

const PREVIEW_PROVIDERS: ModelProviderConnection[] = [
  {
    id: 1,
    name: 'DeepSeek 主账号',
    provider: 'deepseek',
    base_url: 'https://api.deepseek.com/v1',
    key_mask: 'sk-••••8f12',
    status: 'active',
  },
  {
    id: 2,
    name: '硅基流动',
    provider: 'siliconflow',
    base_url: 'https://api.siliconflow.cn/v1',
    key_mask: 'sk-••••a92c',
    status: 'active',
  },
];

const PREVIEW_MODELS: UserModelItem[] = [
  {
    id: 1,
    provider_id: 1,
    type: 'llm',
    display_name: 'DeepSeek 日常对话',
    model_id: 'deepseek-flash',
    parameters: { temperature: 0.3, max_tokens: 4096 },
    status: 'active',
    test_status: 'passed',
    provider: PREVIEW_PROVIDERS[0],
  },
  {
    id: 2,
    provider_id: 2,
    type: 'embedding',
    display_name: 'BGE-M3 向量主力',
    model_id: 'BAAI/bge-m3',
    parameters: { dimensions: 1024 },
    status: 'active',
    test_status: 'passed',
    provider: PREVIEW_PROVIDERS[1],
  },
  {
    id: 3,
    provider_id: 2,
    type: 'rerank',
    display_name: 'BGE 重排精排',
    model_id: 'BAAI/bge-reranker-v2-m3',
    parameters: { top_n: 10 },
    status: 'active',
    test_status: 'passed',
    provider: PREVIEW_PROVIDERS[1],
  },
];

function buildModelOptionsForType(
  models: UserModelItem[],
  type: ModelType,
  selectedId?: number
): Array<{ label: string; value: number }> {
  return models
    .filter((item) => item.type === type && (item.status === 'active' || item.id === selectedId))
    .map((item) => {
      const statusSuffix =
        item.test_status === 'passed' ? '' : item.status !== 'active' ? '（未启用）' : '（待测试）';
      return {
        label: `${item.display_name} · ${item.model_id}${statusSuffix}`,
        value: item.id,
      };
    });
}

function formatParameterSummary(item: UserModelItem): string {
  const params = item.parameters ?? {};
  if (item.type === 'embedding') {
    const dim = Number(params.dimensions ?? 0);
    return dim > 0 ? `${dim} 维` : '';
  }
  if (item.type === 'rerank') {
    const topN = Number(params.top_n ?? 0);
    return topN > 0 ? `Top ${topN}` : '';
  }
  const parts: string[] = [];
  if (params.temperature !== undefined) {
    parts.push(`T=${params.temperature}`);
  }
  if (params.max_tokens !== undefined) {
    parts.push(`Max ${params.max_tokens}`);
  }
  return parts.join(' · ');
}

function getDefaultFormValues(
  type: ModelType,
  providers: ModelProviderConnection[]
): ModelFormValues {
  const providerKey = DEFAULT_PROVIDER_BY_TYPE[type];
  const preset = PROVIDER_PRESETS[providerKey];
  const rec = preset.recommendedModels[type];
  const matchedExisting = providers.find((item) => item.provider === providerKey) ?? providers[0];
  return {
    type,
    providerSource: matchedExisting ? 'existing' : 'new',
    existingProviderId: matchedExisting?.id,
    provider: providerKey,
    providerName: preset.label,
    name: type === 'llm' ? '日常对话模型' : type === 'embedding' ? '默认向量模型' : '默认重排模型',
    modelId: rec?.modelId ?? '',
    baseUrl: preset.baseUrl,
    apiKey: '',
    temperature: 0.3,
    maxTokens: 4096,
    dimensions: rec?.dimensions ?? 1024,
    topN: 10,
  };
}

/**
 * 「模型与偏好设置」一体化设置页：
 * 极简聚焦三大核心模型（LLM / Embedding / Rerank）配置，并整合外观与账号安全。
 */
export function UserModelSettingsPage({ previewMode = true }: { previewMode?: boolean }) {
  const [form] = Form.useForm<ModelFormValues>();
  const [providerForm] = Form.useForm<ProviderFormValues>();

  const [providers, setProviders] = useState<ModelProviderConnection[]>(
    previewMode ? PREVIEW_PROVIDERS : []
  );
  const [models, setModels] = useState<UserModelItem[]>(previewMode ? PREVIEW_MODELS : []);
  const [activeModelIDs, setActiveModelIDs] = useState<Partial<Record<ModelType, number>>>(
    previewMode ? { llm: 1, embedding: 2, rerank: 3 } : {}
  );
  const [filterType, setFilterType] = useState<ModelFilterType>('all');
  const [loading, setLoading] = useState(false);
  const [savingSlot, setSavingSlot] = useState<ModelType>();
  const [testingModelID, setTestingModelID] = useState<number>();

  // 添加/编辑模型弹窗状态
  const [modalOpen, setModalOpen] = useState(false);
  const [editingModel, setEditingModel] = useState<UserModelItem>();
  const [submittingModel, setSubmittingModel] = useState(false);
  const [submittingAction, setSubmittingAction] = useState<'save' | 'save-and-test'>('save');

  // 供应商密钥管理抽屉状态
  const [providerDrawerOpen, setProviderDrawerOpen] = useState(false);
  const [providerModalOpen, setProviderModalOpen] = useState(false);
  const [savingProvider, setSavingProvider] = useState(false);

  const watchedType = (Form.useWatch('type', form) as ModelType | undefined) ?? 'llm';
  const watchedProviderSource =
    (Form.useWatch('providerSource', form) as ProviderSourceMode | undefined) ?? 'new';
  const watchedTemperature = Form.useWatch('temperature', form) ?? 0.3;

  const loadRealData = useCallback(async () => {
    if (previewMode) return;
    setLoading(true);
    try {
      const [nextProviders, nextModels, nextBindings] = await Promise.all([
        listModelProviders(),
        listUserModels(),
        listModelBindings(),
      ]);
      setProviders(nextProviders);
      setModels(nextModels);

      const answerBinding = nextBindings.find((item) => item.scene === 'knowledge_answer');
      const embeddingBinding = nextBindings.find((item) => item.scene === 'knowledge_embedding');
      const rerankBinding = nextBindings.find((item) => item.scene === 'knowledge_rerank');

      setActiveModelIDs({
        llm: answerBinding?.primary_model_id,
        embedding: embeddingBinding?.primary_model_id,
        rerank: rerankBinding?.primary_model_id,
      });
    } catch {
      message.error('模型配置加载失败，请确认后端服务正常运行');
    } finally {
      setLoading(false);
    }
  }, [previewMode]);

  useEffect(() => {
    void loadRealData();
  }, [loadRealData]);

  // 切换或设为默认模型（即时保存生效，免去重复点击“保存默认设置”）
  const handleSelectActiveModel = async (type: ModelType, modelId?: number) => {
    if (!modelId) return;
    setActiveModelIDs((prev) => ({ ...prev, [type]: modelId }));
    if (previewMode) {
      message.success(`预览模式：已切换默认${MODEL_TYPE_META[type].shortLabel}`);
      return;
    }
    setSavingSlot(type);
    try {
      await saveModelBinding({
        scene: MODEL_TYPE_META[type].scene,
        primary_model_id: modelId,
        settings: type === 'embedding' ? { activation: 'requires_reindex' } : {},
      });
      await loadRealData();
      message.success(
        type === 'embedding'
          ? '默认向量模型已更新（更换后需重建知识库索引）'
          : `默认${MODEL_TYPE_META[type].shortLabel}已生效`
      );
    } catch {
      await loadRealData();
      message.error('保存默认模型失败，请确认该模型处于已启用状态');
    } finally {
      setSavingSlot(undefined);
    }
  };

  const openCreateModal = (initialType: ModelType) => {
    setEditingModel(undefined);
    form.resetFields();
    form.setFieldsValue(getDefaultFormValues(initialType, providers));
    setModalOpen(true);
  };

  const openEditModal = (item: UserModelItem) => {
    setEditingModel(item);
    form.resetFields();
    form.setFieldsValue({
      type: item.type,
      providerSource: 'existing',
      existingProviderId: item.provider_id,
      provider: (item.provider?.provider ?? 'custom') as ProviderKey,
      name: item.display_name,
      modelId: item.model_id,
      baseUrl: item.provider?.base_url ?? '',
      apiKey: '',
      temperature: Number(item.parameters?.temperature ?? 0.3),
      maxTokens: Number(item.parameters?.max_tokens ?? 4096),
      dimensions: Number(item.parameters?.dimensions ?? 1024),
      topN: Number(item.parameters?.top_n ?? 10),
    });
    setModalOpen(true);
  };

  const handleModelTypeChangeInForm = (nextType: ModelType) => {
    const currentProvider = (form.getFieldValue('provider') as ProviderKey | undefined) ?? 'custom';
    const currentSource = form.getFieldValue('providerSource') as ProviderSourceMode | undefined;
    const presetProvider =
      currentSource === 'new' ? currentProvider : DEFAULT_PROVIDER_BY_TYPE[nextType];
    const preset = PROVIDER_PRESETS[presetProvider];
    const rec = preset?.recommendedModels[nextType];

    form.setFieldsValue({
      type: nextType,
      name:
        nextType === 'llm'
          ? '日常对话模型'
          : nextType === 'embedding'
            ? '默认向量模型'
            : '默认重排模型',
      ...(rec?.modelId ? { modelId: rec.modelId } : {}),
      ...(rec?.dimensions ? { dimensions: rec.dimensions } : {}),
    });
  };

  const handleProviderPresetChange = (providerKey: ProviderKey) => {
    const preset = PROVIDER_PRESETS[providerKey];
    const currentType = (form.getFieldValue('type') as ModelType | undefined) ?? 'llm';
    const rec = preset.recommendedModels[currentType];
    form.setFieldsValue({
      providerName: preset.label,
      baseUrl: preset.baseUrl,
      ...(rec?.modelId ? { modelId: rec.modelId } : {}),
      ...(rec?.dimensions ? { dimensions: rec.dimensions } : {}),
    });
  };

  const handleSaveModel = async (andTest: boolean) => {
    let values: ModelFormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }

    const type = values.type;
    const parameters: Record<string, unknown> =
      type === 'llm'
        ? { temperature: values.temperature ?? 0.3, max_tokens: values.maxTokens ?? 4096 }
        : type === 'embedding'
          ? { dimensions: values.dimensions ?? 1024 }
          : { top_n: values.topN ?? 10 };

    if (previewMode) {
      setModalOpen(false);
      message.success(
        andTest ? `预览模式：${values.name}已保存且连通测试通过` : `预览模式：${values.name}已保存`
      );
      return;
    }

    setSubmittingAction(andTest ? 'save-and-test' : 'save');
    setSubmittingModel(true);
    try {
      let saved: UserModelItem;
      if (editingModel) {
        saved = await updateUserModel(editingModel.id, {
          display_name: values.name.trim(),
          model_id: values.modelId.trim(),
          parameters,
        });
      } else {
        let providerId = values.existingProviderId;
        if (values.providerSource === 'new' || !providerId) {
          const createdProvider = await createModelProvider({
            name: (values.providerName || PROVIDER_PRESETS[values.provider].label).trim(),
            provider: values.provider,
            base_url: values.baseUrl.trim(),
            api_key: values.apiKey.trim(),
          });
          providerId = createdProvider.id;
        }
        saved = await createUserModel({
          provider_id: providerId,
          type,
          display_name: values.name.trim(),
          model_id: values.modelId.trim(),
          parameters,
        });
      }

      if (andTest) {
        try {
          await testUserModel(saved.id);
          message.success('模型已保存，连通测试通过');
        } catch {
          message.warning('模型已保存，但连通测试未通过，请核对地址、密钥或 Model ID');
        }
      } else {
        message.success(editingModel ? '模型已更新' : '模型已保存');
      }

      setModalOpen(false);
      setEditingModel(undefined);
      await loadRealData();
    } catch {
      message.error('保存模型失败，请检查表单输入与后端状态');
    } finally {
      setSubmittingModel(false);
    }
  };

  const handleSavedModelTest = async (id: number) => {
    if (previewMode) {
      message.success('预览模式：连通测试通过');
      return;
    }
    setTestingModelID(id);
    try {
      await testUserModel(id);
      await loadRealData();
      message.success('连通测试通过');
    } catch {
      message.error('连通测试失败，请检查接口地址、密钥和 Model ID');
    } finally {
      setTestingModelID(undefined);
    }
  };

  const handleDeleteModel = (item: UserModelItem) => {
    Modal.confirm({
      title: `删除「${item.display_name}」？`,
      content: '删除模型不会移除已保存的供应商密钥；若该模型正在使用中，请先切换为其他模型。',
      okText: '确认删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      async onOk() {
        if (previewMode) {
          setModels((prev) => prev.filter((m) => m.id !== item.id));
          message.success('预览模式：模型已删除');
          return;
        }
        try {
          await deleteUserModel(item.id);
          await loadRealData();
          message.success('模型已删除');
        } catch {
          message.error('删除失败：该模型可能正被设为当前默认模型');
          throw new Error('模型删除失败');
        }
      },
    });
  };

  const handleSaveProvider = async () => {
    const values = await providerForm.validateFields();
    if (previewMode) {
      setProviderModalOpen(false);
      providerForm.resetFields();
      message.success('预览模式：供应商连接已保存');
      return;
    }
    setSavingProvider(true);
    try {
      await createModelProvider({
        name: values.name.trim(),
        provider: values.provider,
        base_url: values.baseUrl.trim(),
        api_key: values.apiKey.trim(),
      });
      setProviderModalOpen(false);
      providerForm.resetFields();
      await loadRealData();
      message.success('供应商连接已保存，添加模型时可直接复用');
    } catch {
      message.error('保存供应商失败，请检查接口地址和密钥');
    } finally {
      setSavingProvider(false);
    }
  };

  const filteredModels = useMemo(
    () => (filterType === 'all' ? models : models.filter((item) => item.type === filterType)),
    [filterType, models]
  );

  const countsByType = useMemo(
    () => ({
      all: models.length,
      llm: models.filter((m) => m.type === 'llm').length,
      embedding: models.filter((m) => m.type === 'embedding').length,
      rerank: models.filter((m) => m.type === 'rerank').length,
    }),
    [models]
  );

  const modelsTabContent = (
    <Space direction="vertical" size={20} className="w-full">
      {/* 区域 1：三大核心模型当前生效槽位（选中即保存） */}
      <section aria-labelledby="active-models-heading">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div>
            <Title id="active-models-heading" level={5} className="!mb-0.5">
              当前生效模型
            </Title>
            <Text type="secondary" className="text-xs">
              下拉切换后立即保存生效；未单独指定时，系统自动沿用服务端环境变量默认配置。
            </Text>
          </div>
          {!previewMode ? (
            <Button
              size="small"
              icon={<ReloadOutlined />}
              loading={loading}
              onClick={() => void loadRealData()}
            >
              刷新
            </Button>
          ) : null}
        </div>

        <Row gutter={[16, 16]}>
          {MODEL_TYPE_ORDER.map((typeKey) => {
            const meta = MODEL_TYPE_META[typeKey];
            const selectedId = activeModelIDs[typeKey];
            const options = buildModelOptionsForType(models, typeKey, selectedId);
            const selectedModel = models.find((m) => m.id === selectedId);
            const isSaving = savingSlot === typeKey;

            return (
              <Col xs={24} lg={8} key={typeKey}>
                <Card
                  size="small"
                  className="workspace-glass workspace-glass--standard h-full rounded-2xl"
                  styles={{ body: { padding: '16px 18px' } }}
                >
                  <div className="mb-3 flex items-start justify-between gap-2">
                    <Space size={10} align="start">
                      <div
                        className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-base ${meta.iconClass}`}
                      >
                        {meta.icon}
                      </div>
                      <div>
                        <Text strong className="block text-sm leading-5">
                          {meta.label}
                        </Text>
                        <Text type="secondary" className="text-xs">
                          {meta.subtitle}
                        </Text>
                      </div>
                    </Space>
                    {selectedModel ? (
                      <Tag color="success" bordered={false} className="!mr-0">
                        已指定
                      </Tag>
                    ) : (
                      <Tag bordered={false} className="!mr-0">
                        {meta.optional ? '系统默认 / 可选' : '系统默认'}
                      </Tag>
                    )}
                  </div>

                  {options.length > 0 ? (
                    <Select
                      className="w-full"
                      aria-label={`选择默认${meta.label}`}
                      loading={isSaving}
                      value={selectedId}
                      onChange={(value) => void handleSelectActiveModel(typeKey, value)}
                      options={options}
                      placeholder={`沿用系统默认 · 点击切换${meta.shortLabel}`}
                    />
                  ) : (
                    <div className="flex items-center justify-between rounded-lg border border-dashed border-slate-300/60 px-3 py-2">
                      <Text type="secondary" className="text-xs">
                        尚未添加自定义{meta.shortLabel}
                      </Text>
                      <Button
                        type="link"
                        size="small"
                        className="!px-0"
                        onClick={() => openCreateModal(typeKey)}
                      >
                        去添加
                      </Button>
                    </div>
                  )}

                  {meta.hint ? (
                    <Text type="secondary" className="mt-2 block text-[11px]">
                      {meta.hint}
                    </Text>
                  ) : null}
                </Card>
              </Col>
            );
          })}
        </Row>
      </section>

      {/* 区域 2：全宽模型库（按类型筛选 + 供应商密钥抽屉） */}
      <Card
        className="workspace-glass workspace-glass--standard rounded-2xl"
        styles={{ body: { padding: '16px 20px' } }}
      >
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <Segmented
            value={filterType}
            onChange={(val) => setFilterType(val as ModelFilterType)}
            options={[
              { label: `全部 (${countsByType.all})`, value: 'all' },
              { label: `对话 LLM (${countsByType.llm})`, value: 'llm' },
              { label: `向量 Embedding (${countsByType.embedding})`, value: 'embedding' },
              { label: `重排 Rerank (${countsByType.rerank})`, value: 'rerank' },
            ]}
          />

          <Space wrap>
            <Button icon={<KeyOutlined />} onClick={() => setProviderDrawerOpen(true)}>
              供应商密钥 ({providers.length})
            </Button>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => openCreateModal(filterType === 'all' ? 'llm' : filterType)}
            >
              添加模型
            </Button>
          </Space>
        </div>

        {filteredModels.length === 0 ? (
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description={
              <span className="text-xs text-slate-500">
                当前分类暂无自定义模型；未添加时将使用系统环境变量中的默认配置。
              </span>
            }
          >
            <Button
              type="primary"
              ghost
              icon={<PlusOutlined />}
              onClick={() => openCreateModal(filterType === 'all' ? 'llm' : filterType)}
            >
              添加{filterType === 'all' ? '第一个模型' : MODEL_TYPE_META[filterType].shortLabel}
            </Button>
          </Empty>
        ) : (
          <div className="divide-y divide-slate-200/60">
            {filteredModels.map((item) => {
              const meta = MODEL_TYPE_META[item.type];
              const isCurrent = activeModelIDs[item.type] === item.id;
              const paramSummary = formatParameterSummary(item);
              const passed = item.test_status === 'passed';

              return (
                <div
                  key={item.id}
                  className="flex flex-wrap items-center justify-between gap-4 py-3.5 first:pt-1 last:pb-1"
                >
                  <Space size={12} align="center">
                    <div
                      className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-base ${meta.iconClass}`}
                    >
                      {meta.icon}
                    </div>
                    <div>
                      <Space wrap size={6}>
                        <Text strong>{item.display_name}</Text>
                        <Tag color={meta.tagColor} bordered={false} className="!mr-0">
                          {meta.shortLabel}
                        </Tag>
                        {isCurrent ? (
                          <Tag color="success" bordered={false} className="!mr-0">
                            当前生效
                          </Tag>
                        ) : null}
                        <Tag color={passed ? 'green' : 'default'} className="!mr-0">
                          {passed ? '连通正常' : '待测试'}
                        </Tag>
                      </Space>
                      <div className="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs text-slate-500">
                        <span>{item.provider?.name ?? '供应商'}</span>
                        <span>·</span>
                        <span className="font-mono">{item.model_id}</span>
                        {paramSummary ? (
                          <>
                            <span>·</span>
                            <span>{paramSummary}</span>
                          </>
                        ) : null}
                      </div>
                    </div>
                  </Space>

                  <Space size={6} wrap>
                    {!isCurrent ? (
                      <Button
                        size="small"
                        type="primary"
                        ghost
                        loading={savingSlot === item.type}
                        onClick={() => void handleSelectActiveModel(item.type, item.id)}
                      >
                        设为默认
                      </Button>
                    ) : null}
                    <Button
                      size="small"
                      loading={!previewMode && testingModelID === item.id}
                      onClick={() => void handleSavedModelTest(item.id)}
                    >
                      测试连通
                    </Button>
                    <Tooltip title="编辑模型">
                      <Button
                        size="small"
                        aria-label={`编辑 ${item.display_name}`}
                        icon={<EditOutlined />}
                        onClick={() => openEditModal(item)}
                      />
                    </Tooltip>
                    <Tooltip title="删除模型">
                      <Button
                        size="small"
                        danger
                        aria-label={`删除 ${item.display_name}`}
                        icon={<DeleteOutlined />}
                        onClick={() => handleDeleteModel(item)}
                      />
                    </Tooltip>
                  </Space>
                </div>
              );
            })}
          </div>
        )}
      </Card>
    </Space>
  );

  return (
    <div className="mx-auto max-w-6xl space-y-5 pb-6" data-testid="user-model-settings-page">
      <header className="workspace-glass workspace-glass--light flex flex-wrap items-center justify-between gap-4 rounded-2xl px-5 py-4">
        <div>
          <Title level={3} className="!mb-1">
            模型与偏好设置
          </Title>
          <Paragraph type="secondary" className="!mb-0 text-sm">
            管理对话 (LLM)、向量 (Embedding) 与重排 (Rerank) 模型，以及界面外观与账号安全。
          </Paragraph>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => openCreateModal('llm')}>
          添加模型
        </Button>
      </header>

      <Tabs
        size="large"
        items={[
          {
            key: 'models',
            label: (
              <Space size={6}>
                <CloudServerOutlined />
                <span>我的模型</span>
              </Space>
            ),
            children: modelsTabContent,
          },
          {
            key: 'appearance',
            label: (
              <Space size={6}>
                <BgColorsOutlined />
                <span>外观与背景图库</span>
              </Space>
            ),
            children: <AppearanceSettingsPanel />,
          },
          {
            key: 'account',
            label: (
              <Space size={6}>
                <UserOutlined />
                <span>账号与安全</span>
              </Space>
            ),
            children: <AccountSecurityPanel />,
          },
        ]}
      />

      {/* 添加 / 编辑模型弹窗 */}
      <Modal
        title={editingModel ? `编辑模型 · ${editingModel.display_name}` : '添加模型'}
        open={modalOpen}
        width={600}
        onCancel={() => setModalOpen(false)}
        footer={
          <Space>
            <Button onClick={() => setModalOpen(false)}>取消</Button>
            <Button
              loading={submittingModel && submittingAction === 'save'}
              onClick={() => void handleSaveModel(false)}
            >
              仅保存
            </Button>
            <Button
              type="primary"
              loading={submittingModel && submittingAction === 'save-and-test'}
              onClick={() => void handleSaveModel(true)}
            >
              保存并测试连通
            </Button>
          </Space>
        }
      >
        <Form<ModelFormValues>
          form={form}
          layout="vertical"
          requiredMark="optional"
          className="mt-2"
        >
          <Form.Item label="模型类型" name="type" rules={[{ required: true }]}>
            <Radio.Group
              disabled={Boolean(editingModel)}
              optionType="button"
              buttonStyle="solid"
              onChange={(e) => handleModelTypeChangeInForm(e.target.value as ModelType)}
              options={[
                { label: '对话模型 (LLM)', value: 'llm' },
                { label: '向量模型 (Embedding)', value: 'embedding' },
                { label: '重排模型 (Rerank)', value: 'rerank' },
              ]}
            />
          </Form.Item>

          {!editingModel && providers.length > 0 ? (
            <Form.Item label="供应商来源" name="providerSource">
              <Radio.Group
                options={[
                  { label: '复用已有供应商', value: 'existing' },
                  { label: '新建供应商连接', value: 'new' },
                ]}
              />
            </Form.Item>
          ) : null}

          {!editingModel && providers.length > 0 && watchedProviderSource === 'existing' ? (
            <Form.Item
              label="选择已有供应商"
              name="existingProviderId"
              rules={[{ required: true, message: '请选择供应商连接' }]}
            >
              <Select
                aria-label="选择已有供应商"
                options={providers.map((p) => ({
                  label: `${p.name} (${p.key_mask}) · ${p.base_url}`,
                  value: p.id,
                }))}
              />
            </Form.Item>
          ) : null}

          {!editingModel && (providers.length === 0 || watchedProviderSource === 'new') ? (
            <>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item label="模型供应商" name="provider" rules={[{ required: true }]}>
                    <Select
                      aria-label="选择模型供应商"
                      options={PROVIDER_OPTIONS}
                      onChange={(val) => handleProviderPresetChange(val as ProviderKey)}
                    />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item
                    label="供应商备注名"
                    name="providerName"
                    rules={[{ required: true, message: '请输入供应商备注名' }]}
                  >
                    <Input placeholder="例如：硅基流动 / DeepSeek" />
                  </Form.Item>
                </Col>
              </Row>
              <Form.Item
                label="接口地址（Base URL）"
                name="baseUrl"
                rules={[{ required: true, type: 'url', message: '请输入有效接口地址' }]}
              >
                <Input prefix={<ApiOutlined />} placeholder="https://api.siliconflow.cn/v1" />
              </Form.Item>
              <Form.Item
                label="API Key"
                name="apiKey"
                rules={[{ required: true, message: '请输入 API Key' }]}
              >
                <Input.Password
                  prefix={<LockOutlined />}
                  iconRender={() => <EyeInvisibleOutlined />}
                  placeholder="sk-••••••••••••••••"
                  autoComplete="new-password"
                />
              </Form.Item>
            </>
          ) : null}

          <Row gutter={12}>
            <Col xs={24} md={12}>
              <Form.Item
                label="显示名称"
                name="name"
                rules={[{ required: true, message: '请输入显示名称' }]}
              >
                <Input placeholder="例如：主力对话 / BGE-M3" />
              </Form.Item>
            </Col>
            <Col xs={24} md={12}>
              <Form.Item
                label="模型标识（Model ID）"
                name="modelId"
                rules={[{ required: true, message: '请输入模型标识' }]}
              >
                <Input placeholder="例如：deepseek-flash / BAAI/bge-m3" />
              </Form.Item>
            </Col>
          </Row>

          {/* 高级参数默认折叠，降低日常配置复杂度 */}
          <Collapse
            ghost
            size="small"
            items={[
              {
                key: 'advanced',
                label: <Text type="secondary">高级参数（可选，已填推荐默认值）</Text>,
                children:
                  watchedType === 'llm' ? (
                    <Row gutter={20}>
                      <Col xs={24} md={14}>
                        <Form.Item
                          label={`创意度（Temperature）· ${watchedTemperature}`}
                          name="temperature"
                        >
                          <Slider
                            min={0}
                            max={2}
                            step={0.1}
                            marks={{ 0: '严谨', 1: '均衡', 2: '发散' }}
                          />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={10}>
                        <Form.Item label="单次最大输出 Token" name="maxTokens">
                          <InputNumber className="w-full" min={256} max={32768} step={256} />
                        </Form.Item>
                      </Col>
                    </Row>
                  ) : watchedType === 'embedding' ? (
                    <Form.Item
                      label="向量维度"
                      name="dimensions"
                      rules={[{ required: true, message: '请输入向量维度' }]}
                      extra="维度需与向量库索引保持一致（如 BGE-M3 为 1024）。"
                    >
                      <InputNumber className="w-full" min={1} max={65536} />
                    </Form.Item>
                  ) : (
                    <Form.Item
                      label="默认保留条数（Top N）"
                      name="topN"
                      rules={[{ required: true, message: '请输入 Top N' }]}
                    >
                      <InputNumber className="w-full" min={1} max={100} />
                    </Form.Item>
                  ),
              },
            ]}
          />
        </Form>
      </Modal>

      {/* 供应商密钥管理抽屉 */}
      <Drawer
        title="供应商密钥管理"
        open={providerDrawerOpen}
        width={420}
        onClose={() => setProviderDrawerOpen(false)}
        extra={
          <Button
            type="primary"
            size="small"
            icon={<PlusOutlined />}
            onClick={() => {
              providerForm.resetFields();
              providerForm.setFieldsValue({
                provider: 'siliconflow',
                name: '硅基流动',
                baseUrl: PROVIDER_PRESETS.siliconflow.baseUrl,
              });
              setProviderModalOpen(true);
            }}
          >
            新增连接
          </Button>
        }
      >
        <Alert
          className="mb-4"
          type="info"
          showIcon
          message="API Key 使用服务端 AES-GCM 加密存储，同一供应商连接可被多个模型复用。"
        />
        {providers.length === 0 ? (
          <Empty description="暂无已保存的供应商连接" image={Empty.PRESENTED_IMAGE_SIMPLE} />
        ) : (
          <Space direction="vertical" size={12} className="w-full">
            {providers.map((provider) => {
              const relatedCount = models.filter((m) => m.provider_id === provider.id).length;
              return (
                <Card key={provider.id} size="small" className="rounded-xl">
                  <div className="flex items-start justify-between gap-2">
                    <Space align="start">
                      <CheckCircleFilled className="mt-1 text-emerald-500" />
                      <div>
                        <Text strong>{provider.name}</Text>
                        <div className="mt-0.5 font-mono text-xs text-slate-500">
                          {provider.base_url}
                        </div>
                        <div className="mt-1 flex items-center gap-2 text-xs text-slate-500">
                          <Tag bordered={false} className="!mr-0">
                            {provider.key_mask}
                          </Tag>
                          <span>{relatedCount} 个关联模型</span>
                        </div>
                      </div>
                    </Space>
                  </div>
                </Card>
              );
            })}
          </Space>
        )}
      </Drawer>

      {/* 添加供应商连接弹窗 */}
      <Modal
        title="新增供应商连接"
        open={providerModalOpen}
        okText="保存连接"
        cancelText="取消"
        confirmLoading={savingProvider}
        onOk={() => void handleSaveProvider()}
        onCancel={() => setProviderModalOpen(false)}
      >
        <Form<ProviderFormValues> form={providerForm} layout="vertical" className="mt-2">
          <Form.Item
            label="供应商类型"
            name="provider"
            rules={[{ required: true, message: '请选择供应商' }]}
          >
            <Select
              options={PROVIDER_OPTIONS}
              onChange={(val) => {
                const preset = PROVIDER_PRESETS[val as ProviderKey];
                providerForm.setFieldsValue({
                  name: preset.label,
                  baseUrl: preset.baseUrl,
                });
              }}
            />
          </Form.Item>
          <Form.Item
            label="连接名称"
            name="name"
            rules={[{ required: true, message: '请输入连接名称' }]}
          >
            <Input placeholder="例如：硅基流动 / DeepSeek" />
          </Form.Item>
          <Form.Item
            label="接口地址（Base URL）"
            name="baseUrl"
            rules={[{ required: true, type: 'url', message: '请输入有效地址' }]}
          >
            <Input placeholder="https://api.siliconflow.cn/v1" />
          </Form.Item>
          <Form.Item
            label="API Key"
            name="apiKey"
            rules={[{ required: true, message: '请输入 API Key' }]}
          >
            <Input.Password autoComplete="new-password" placeholder="sk-••••••••••••••••" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
