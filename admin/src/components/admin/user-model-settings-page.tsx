'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ApiOutlined,
  BgColorsOutlined,
  CheckCircleFilled,
  CloudServerOutlined,
  DatabaseOutlined,
  EyeInvisibleOutlined,
  LockOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  ThunderboltOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Col,
  Divider,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Row,
  Select,
  Slider,
  Space,
  Tabs,
  Tag,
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
type Provider = 'openai' | 'deepseek' | 'qwen' | 'jina' | 'cohere' | 'custom';

type ModelFormValues = {
  provider: Provider;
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
  provider: Provider;
  baseUrl: string;
  apiKey: string;
};

type ModelTypeDefinition = {
  key: ModelType;
  title: string;
  shortTag: string;
  subtitle: string;
  description: string;
  iconClass: string;
  icon: React.ReactNode;
  configured: number;
};

const modelTypes: ModelTypeDefinition[] = [
  {
    key: 'llm',
    title: '对话模型',
    shortTag: '对话模型',
    subtitle: '负责回答问题与思考推理',
    description: '用于日常知识问答、跨文档总结以及智能诊断分析。',
    iconClass: 'bg-blue-500/15 text-blue-600',
    icon: <ThunderboltOutlined />,
    configured: 2,
  },
  {
    key: 'embedding',
    title: '资料理解模型',
    shortTag: '资料理解模型',
    subtitle: '负责读懂文档与建立索引',
    description: '将你上传的资料和提问转换成语义特征；更换后需要重建资料库索引。',
    iconClass: 'bg-purple-500/15 text-purple-600',
    icon: <DatabaseOutlined />,
    configured: 1,
  },
  {
    key: 'rerank',
    title: '精准排序模型（可选）',
    shortTag: '精准排序模型',
    subtitle: '让最相关的原文排在前面',
    description: '对初筛出来的文档片段二次精选打分，进一步提升回答准确度。',
    iconClass: 'bg-amber-500/15 text-amber-600',
    icon: <SettingOutlined />,
    configured: 1,
  },
];

const providerOptions = [
  { label: 'OpenAI', value: 'openai' },
  { label: 'DeepSeek', value: 'deepseek' },
  { label: '通义千问 / 百炼', value: 'qwen' },
  { label: 'Jina AI', value: 'jina' },
  { label: 'Cohere', value: 'cohere' },
  { label: '自定义兼容接口', value: 'custom' },
];

const defaultsByType: Record<ModelType, Partial<ModelFormValues>> = {
  llm: {
    provider: 'deepseek',
    name: '日常对话模型',
    modelId: 'deepseek-chat',
    baseUrl: 'https://api.deepseek.com',
    temperature: 0.3,
    maxTokens: 4096,
  },
  embedding: {
    provider: 'openai',
    name: '默认资料理解模型',
    modelId: 'text-embedding-3-large',
    baseUrl: 'https://api.openai.com/v1',
    dimensions: 3072,
  },
  rerank: {
    provider: 'jina',
    name: '精准排序模型',
    modelId: 'jina-reranker-v2-base-multilingual',
    baseUrl: 'https://api.jina.ai/v1',
    topN: 10,
  },
};

const previewConfiguredModels = [
  {
    id: 2,
    type: 'llm' as const,
    name: '日常问答',
    model: 'deepseek-chat',
    provider: 'DeepSeek',
    status: '已测试',
    usages: ['对话问答'],
  },
  {
    id: 3,
    type: 'llm' as const,
    name: '深度推理',
    model: 'deepseek-reasoner',
    provider: 'DeepSeek',
    status: '备用',
    usages: ['深度研读'],
  },
  {
    id: 1,
    type: 'llm' as const,
    name: '诊断分析',
    model: 'mimo-v2.5-pro',
    provider: 'MiMo',
    status: '已测试',
    usages: ['检索诊断'],
  },
  {
    id: 4,
    type: 'embedding' as const,
    name: '资料理解主力',
    model: 'text-embedding-3-large',
    provider: 'OpenAI',
    status: '已测试',
    usages: ['文档整理', '语义检索'],
  },
  {
    id: 5,
    type: 'rerank' as const,
    name: '精准排序',
    model: 'jina-reranker-v2-base-multilingual',
    provider: 'Jina AI',
    status: '已测试',
    usages: ['结果精选排序'],
  },
];

const SCENE_DISPLAY_LABELS: Record<string, string> = {
  knowledge_answer: '对话问答',
  knowledge_embedding: '资料理解',
  knowledge_rerank: '精准排序',
  pi_agent_diagnosis: '智能诊断',
};

function buildModelOptionsForType(
  models: UserModelItem[],
  type: ModelType,
  selectedId?: number
): Array<{ label: string; value: number }> {
  // 始终保留当前已绑定的模型，彻底解决默认模型未激活或状态不同导致下拉框无法回显名称的问题。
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

/**
 * 「模型与偏好设置」一体化设置页：
 * 整合「我的模型」「外观与背景图库」「账号与安全」三大板块。
 */
export function UserModelSettingsPage({ previewMode = true }: { previewMode?: boolean }) {
  const [form] = Form.useForm<ModelFormValues>();
  const [providerForm] = Form.useForm<ProviderFormValues>();
  const [selectedType, setSelectedType] = useState<ModelType>('llm');
  const [modalOpen, setModalOpen] = useState(false);
  const [providerModalOpen, setProviderModalOpen] = useState(false);
  const [testing, setTesting] = useState(false);
  const [savingProvider, setSavingProvider] = useState(false);
  const [agentExecutionMode, setAgentExecutionMode] = useState<'fixed' | 'guided'>('fixed');
  const [ruleHelpOpen, setRuleHelpOpen] = useState(false);
  const [providers, setProviders] = useState<ModelProviderConnection[]>([]);
  const [models, setModels] = useState<UserModelItem[]>([]);
  const [bindings, setBindings] = useState<ModelBinding[]>([]);
  const [primaryAgentModelID, setPrimaryAgentModelID] = useState<number | undefined>(
    previewMode ? 1 : undefined
  );
  const [fallbackAgentModelID, setFallbackAgentModelID] = useState<number | undefined>(
    previewMode ? 3 : undefined
  );
  const [knowledgeAnswerModelID, setKnowledgeAnswerModelID] = useState<number | undefined>(
    previewMode ? 2 : undefined
  );
  const [knowledgeEmbeddingModelID, setKnowledgeEmbeddingModelID] = useState<number | undefined>(
    previewMode ? 4 : undefined
  );
  const [knowledgeRerankModelID, setKnowledgeRerankModelID] = useState<number | undefined>(
    previewMode ? 5 : undefined
  );
  const [testingModelID, setTestingModelID] = useState<number>();
  const [editingModel, setEditingModel] = useState<UserModelItem>();
  const temperature = Form.useWatch('temperature', form) ?? 0.3;

  const selectedDefinition = useMemo(
    () => modelTypes.find((item) => item.key === selectedType) ?? modelTypes[0],
    [selectedType]
  );

  const loadRealData = useCallback(async () => {
    if (previewMode) return;
    try {
      const [nextProviders, nextModels, nextBindings] = await Promise.all([
        listModelProviders(),
        listUserModels(),
        listModelBindings(),
      ]);
      setProviders(nextProviders);
      setModels(nextModels);
      setBindings(nextBindings);

      const agentBinding = nextBindings.find((item) => item.scene === 'pi_agent_diagnosis');
      const answerBinding = nextBindings.find((item) => item.scene === 'knowledge_answer');
      const embeddingBinding = nextBindings.find((item) => item.scene === 'knowledge_embedding');
      const rerankBinding = nextBindings.find((item) => item.scene === 'knowledge_rerank');

      setPrimaryAgentModelID(agentBinding?.primary_model_id);
      setFallbackAgentModelID(agentBinding?.fallback_model_id ?? undefined);
      setKnowledgeAnswerModelID(
        answerBinding?.primary_model_id ??
          nextModels.find((item) => item.type === 'llm' && item.status === 'active')?.id
      );
      setKnowledgeEmbeddingModelID(
        embeddingBinding?.primary_model_id ??
          nextModels.find((item) => item.type === 'embedding' && item.status === 'active')?.id
      );
      setKnowledgeRerankModelID(
        rerankBinding?.primary_model_id ??
          nextModels.find((item) => item.type === 'rerank' && item.status === 'active')?.id
      );
    } catch {
      message.error('模型配置加载失败，请确认后端服务正常运行');
    }
  }, [previewMode]);

  useEffect(() => {
    void loadRealData();
  }, [loadRealData]);

  const openModelModal = (type: ModelType) => {
    setEditingModel(undefined);
    setSelectedType(type);
    form.resetFields();
    form.setFieldsValue({ ...defaultsByType[type], apiKey: '' } as ModelFormValues);
    setModalOpen(true);
  };

  const openEditModal = (item: UserModelItem) => {
    setEditingModel(item);
    setSelectedType(item.type);
    form.setFieldsValue({
      provider: (item.provider?.provider ?? 'custom') as Provider,
      name: item.display_name,
      modelId: item.model_id,
      baseUrl: item.provider?.base_url ?? '',
      apiKey: 'saved-credential',
      temperature: Number(item.parameters.temperature ?? 0.3),
      maxTokens: Number(item.parameters.max_tokens ?? 4096),
      dimensions: Number(item.parameters.dimensions ?? 1024),
      topN: Number(item.parameters.top_n ?? 10),
    });
    setModalOpen(true);
  };

  const handleTest = async () => {
    try {
      await form.validateFields(['provider', 'modelId', 'baseUrl', 'apiKey']);
    } catch {
      return;
    }
    if (!previewMode) {
      message.info('请先保存模型，再点击列表中的「测试连通」验证可用性');
      return;
    }
    setTesting(true);
    window.setTimeout(() => {
      setTesting(false);
      message.success('预览测试：接口和模型连通正常');
    }, 300);
  };

  const handleSave = async () => {
    try {
      await form.validateFields();
    } catch {
      return;
    }
    if (previewMode) {
      setModalOpen(false);
      message.success(`预览模式：${selectedDefinition.title}已添加`);
      return;
    }
    const values = form.getFieldsValue();
    const parameters =
      selectedType === 'llm'
        ? { temperature: values.temperature, max_tokens: values.maxTokens }
        : selectedType === 'embedding'
          ? { dimensions: values.dimensions }
          : { top_n: values.topN };
    if (editingModel) {
      await updateUserModel(editingModel.id, {
        display_name: values.name,
        model_id: values.modelId,
        parameters,
      });
      setModalOpen(false);
      setEditingModel(undefined);
      await loadRealData();
      message.success('模型已更新，建议重新测试连通');
      return;
    }
    let providerConnection = providers.find(
      (item) => item.provider === values.provider && item.base_url === values.baseUrl
    );
    if (!providerConnection) {
      providerConnection = await createModelProvider({
        name: `${values.provider}-${Date.now()}`,
        provider: values.provider,
        base_url: values.baseUrl,
        api_key: values.apiKey,
      });
    }
    await createUserModel({
      provider_id: providerConnection.id,
      type: selectedType,
      display_name: values.name,
      model_id: values.modelId,
      parameters,
    });
    setModalOpen(false);
    await loadRealData();
    message.success('模型已保存，可在下方测试连通并设为默认');
  };

  const handleSaveProvider = async () => {
    const values = await providerForm.validateFields();
    if (previewMode) {
      setProviderModalOpen(false);
      providerForm.resetFields();
      message.success('预览模式：供应商连接已添加');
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
      message.success('供应商连接已保存');
    } catch {
      message.error('保存供应商失败，请检查地址和密钥');
    } finally {
      setSavingProvider(false);
    }
  };

  const llmOptions = useMemo(
    () =>
      previewMode
        ? previewConfiguredModels
            .filter((item) => item.type === 'llm')
            .map((item) => ({ label: `${item.name} · ${item.model}`, value: item.id }))
        : buildModelOptionsForType(models, 'llm', knowledgeAnswerModelID),
    [knowledgeAnswerModelID, models, previewMode]
  );

  const agentLlmOptions = useMemo(
    () => (previewMode ? llmOptions : buildModelOptionsForType(models, 'llm', primaryAgentModelID)),
    [llmOptions, models, previewMode, primaryAgentModelID]
  );

  const embeddingOptions = useMemo(
    () =>
      previewMode
        ? previewConfiguredModels
            .filter((item) => item.type === 'embedding')
            .map((item) => ({ label: `${item.name} · ${item.model}`, value: item.id }))
        : buildModelOptionsForType(models, 'embedding', knowledgeEmbeddingModelID),
    [knowledgeEmbeddingModelID, models, previewMode]
  );

  const rerankOptions = useMemo(
    () =>
      previewMode
        ? previewConfiguredModels
            .filter((item) => item.type === 'rerank')
            .map((item) => ({ label: `${item.name} · ${item.model}`, value: item.id }))
        : buildModelOptionsForType(models, 'rerank', knowledgeRerankModelID),
    [knowledgeRerankModelID, models, previewMode]
  );

  const saveAgentSettings = async () => {
    if (previewMode) {
      message.success('预览模式：诊断模型设置已保存');
      return;
    }
    if (!primaryAgentModelID) {
      message.warning('请先选择主模型');
      return;
    }
    await saveModelBinding({
      scene: 'pi_agent_diagnosis',
      primary_model_id: primaryAgentModelID,
      fallback_model_id: fallbackAgentModelID ?? null,
      settings: { execution_mode: agentExecutionMode, answer_rule: 'standard-v1' },
    });
    await loadRealData();
    message.success('智能诊断模型设置已生效');
  };

  const saveKnowledgeSettings = async () => {
    if (previewMode) {
      message.success('预览模式：默认模型设置已保存');
      return;
    }
    if (!knowledgeAnswerModelID && !knowledgeEmbeddingModelID && !knowledgeRerankModelID) {
      message.warning('请至少选择一个运行模型');
      return;
    }
    const saves: Promise<ModelBinding>[] = [];
    if (knowledgeAnswerModelID) {
      saves.push(
        saveModelBinding({
          scene: 'knowledge_answer',
          primary_model_id: knowledgeAnswerModelID,
          settings: {},
        })
      );
    }
    if (knowledgeEmbeddingModelID) {
      saves.push(
        saveModelBinding({
          scene: 'knowledge_embedding',
          primary_model_id: knowledgeEmbeddingModelID,
          settings: { activation: 'requires_reindex' },
        })
      );
    }
    if (knowledgeRerankModelID) {
      saves.push(
        saveModelBinding({
          scene: 'knowledge_rerank',
          primary_model_id: knowledgeRerankModelID,
          settings: {},
        })
      );
    }
    await Promise.all(saves);
    await loadRealData();
    message.success('默认运行模型已保存并生效');
  };

  const handleSavedModelTest = async (id: number) => {
    setTestingModelID(id);
    try {
      await testUserModel(id);
      await loadRealData();
      message.success('连通测试通过');
    } catch {
      message.error('连通测试失败，请检查接口地址、密钥和模型名称');
    } finally {
      setTestingModelID(undefined);
    }
  };

  const handleDeleteModel = (item: UserModelItem) => {
    Modal.confirm({
      title: `删除「${item.display_name}」？`,
      content: '删除后不会影响供应商密钥；若该模型正被设为默认，请先切换为其他模型。',
      okText: '删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      async onOk() {
        try {
          await deleteUserModel(item.id);
          await loadRealData();
          message.success('模型已删除');
        } catch {
          message.error('删除失败：该模型可能正作为默认模型使用');
          throw new Error('模型删除失败');
        }
      },
    });
  };

  const modelsTabContent = (
    <Space direction="vertical" size={20} className="w-full">
      {/* 三大通俗模型分类卡片 */}
      <section aria-labelledby="model-type-heading">
        <div className="mb-3">
          <Title id="model-type-heading" level={4} className="!mb-1">
            按用途添加模型
          </Title>
          <Text type="secondary" className="text-sm">
            对话模型负责写回答，资料理解模型负责读文档，精准排序模型可选开启。
          </Text>
        </div>
        <Row gutter={[16, 16]}>
          {modelTypes.map((item) => (
            <Col xs={24} md={8} key={item.key}>
              <Card
                hoverable
                className="workspace-glass workspace-glass--standard h-full rounded-2xl"
                onClick={() => openModelModal(item.key)}
              >
                <div className="mb-4 flex items-start justify-between">
                  <div
                    className={`flex h-11 w-11 items-center justify-center rounded-xl text-xl ${item.iconClass}`}
                  >
                    {item.icon}
                  </div>
                  <Tag>
                    {previewMode
                      ? item.configured
                      : models.filter((model) => model.type === item.key).length}{' '}
                    个已配置
                  </Tag>
                </div>
                <Title level={4} className="!mb-1">
                  {item.title}
                </Title>
                <Text strong className="text-sm">
                  {item.subtitle}
                </Text>
                <Paragraph type="secondary" className="mt-2 min-h-[44px] text-xs leading-5">
                  {item.description}
                </Paragraph>
                <Button type="link" className="!px-0" onClick={() => openModelModal(item.key)}>
                  添加{item.shortTag}
                </Button>
              </Card>
            </Col>
          ))}
        </Row>
      </section>

      {/* 默认模型绑定（修复默认回显） */}
      <Card
        className="workspace-glass workspace-glass--standard rounded-2xl"
        title="日常问答默认模型"
        extra={
          <Button type="primary" onClick={() => void saveKnowledgeSettings()}>
            保存默认设置
          </Button>
        }
      >
        <Alert
          className="mb-4"
          type="info"
          showIcon
          message="对话模型和精准排序模型保存后立即生效；更换资料理解模型需要重建索引以保持一致。"
        />
        <Row gutter={[16, 16]}>
          <Col xs={24} lg={8}>
            <div className="mb-1.5 flex items-center justify-between">
              <Text strong>对话模型（回答问题）</Text>
              {knowledgeAnswerModelID ? <Tag color="success">已选定</Tag> : <Tag>未设置</Tag>}
            </div>
            <Select
              className="w-full"
              aria-label="知识问答回答模型"
              value={knowledgeAnswerModelID}
              onChange={setKnowledgeAnswerModelID}
              options={llmOptions}
              placeholder="选择默认对话模型"
            />
          </Col>
          <Col xs={24} lg={8}>
            <div className="mb-1.5 flex items-center justify-between">
              <Text strong>资料理解模型（读懂资料）</Text>
              {knowledgeEmbeddingModelID ? <Tag color="success">已选定</Tag> : <Tag>未设置</Tag>}
            </div>
            <Select
              className="w-full"
              aria-label="知识问答 Embedding 模型"
              value={knowledgeEmbeddingModelID}
              onChange={setKnowledgeEmbeddingModelID}
              options={embeddingOptions}
              placeholder="选择默认资料理解模型"
            />
          </Col>
          <Col xs={24} lg={8}>
            <div className="mb-1.5 flex items-center justify-between">
              <Text strong>精准排序模型（可选）</Text>
              {knowledgeRerankModelID ? <Tag color="success">已选定</Tag> : <Tag>可选</Tag>}
            </div>
            <Select
              allowClear
              className="w-full"
              aria-label="知识问答 Rerank 模型"
              value={knowledgeRerankModelID}
              onChange={setKnowledgeRerankModelID}
              options={rerankOptions}
              placeholder="选择精准排序模型（可选）"
            />
          </Col>
        </Row>
      </Card>

      {/* 已配置模型列表 + 供应商密钥管理 */}
      <Row gutter={[20, 20]}>
        <Col xs={24} xl={17}>
          <Card
            className="workspace-glass workspace-glass--standard rounded-2xl"
            title="已配置模型"
            extra={<Text type="secondary">支持单模型一键测试连通</Text>}
          >
            <div className="space-y-3">
              {(previewMode
                ? previewConfiguredModels
                : models.map((item) => ({
                    type: item.type,
                    id: item.id,
                    name: item.display_name,
                    model: item.model_id,
                    provider: item.provider?.name ?? '供应商',
                    status: item.test_status === 'passed' ? '连通正常' : '未测试',
                    usages: bindings
                      .filter(
                        (binding) =>
                          binding.primary_model_id === item.id ||
                          binding.fallback_model_id === item.id
                      )
                      .map((binding) => SCENE_DISPLAY_LABELS[binding.scene] ?? binding.scene),
                  }))
              ).map((item) => (
                <div
                  key={`${item.type}-${item.id}-${item.model}`}
                  className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-slate-300/45 px-4 py-3.5"
                >
                  <Space size={14}>
                    <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-blue-500/10 text-blue-600">
                      <CloudServerOutlined />
                    </div>
                    <div>
                      <Space wrap size={6}>
                        <Text strong>{item.name}</Text>
                        <Tag
                          color={
                            item.type === 'llm'
                              ? 'blue'
                              : item.type === 'embedding'
                                ? 'purple'
                                : 'gold'
                          }
                        >
                          {item.type === 'llm'
                            ? '对话模型'
                            : item.type === 'embedding'
                              ? '资料理解模型'
                              : '精准排序模型'}
                        </Tag>
                        <Tag
                          color={
                            item.status === '连通正常' || item.status === '已测试'
                              ? 'success'
                              : 'default'
                          }
                        >
                          {item.status}
                        </Tag>
                      </Space>
                      <div>
                        <Text type="secondary" className="text-xs">
                          {item.provider} · {item.model}
                        </Text>
                      </div>
                      {item.usages.length > 0 ? (
                        <div className="mt-1">
                          <Text type="secondary" className="text-xs">
                            当前用于：
                          </Text>
                          {item.usages.map((usage) => (
                            <Tag key={usage} bordered={false} color="blue" className="text-xs">
                              {usage}
                            </Tag>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  </Space>
                  <Space>
                    <Button
                      size="small"
                      loading={!previewMode && testingModelID === item.id}
                      onClick={() => {
                        if (previewMode) {
                          message.success('预览模式：连通测试通过');
                          return;
                        }
                        void handleSavedModelTest(item.id);
                      }}
                    >
                      测试连通
                    </Button>
                    {!previewMode ? (
                      <>
                        <Button
                          size="small"
                          onClick={() => {
                            const found = models.find((model) => model.id === item.id);
                            if (found) openEditModal(found);
                          }}
                        >
                          编辑
                        </Button>
                        <Button
                          danger
                          size="small"
                          onClick={() => {
                            const found = models.find((model) => model.id === item.id);
                            if (found) handleDeleteModel(found);
                          }}
                        >
                          删除
                        </Button>
                      </>
                    ) : null}
                  </Space>
                </div>
              ))}
            </div>
          </Card>
        </Col>

        <Col xs={24} xl={7}>
          <Space direction="vertical" size={16} className="w-full">
            <Card
              className="workspace-glass workspace-glass--standard rounded-2xl"
              title="供应商密钥管理"
            >
              <Space direction="vertical" size={14} className="w-full">
                {(previewMode
                  ? [
                      { id: 1, name: 'DeepSeek', count: '2 个模型' },
                      { id: 2, name: 'OpenAI', count: '1 个模型' },
                      { id: 3, name: 'Jina AI', count: '1 个模型' },
                    ]
                  : providers.map((provider) => ({
                      id: provider.id,
                      name: provider.name,
                      count: `${models.filter((model) => model.provider_id === provider.id).length} 个模型`,
                    }))
                ).map((provider) => (
                  <div key={provider.id} className="flex items-center justify-between">
                    <Space>
                      <CheckCircleFilled className="text-emerald-500" />
                      <div>
                        <Text strong>{provider.name}</Text>
                        <div>
                          <Text type="secondary" className="text-xs">
                            {provider.count} · Key 已加密保存
                          </Text>
                        </div>
                      </div>
                    </Space>
                  </div>
                ))}
                <Button
                  block
                  icon={<PlusOutlined />}
                  onClick={() => {
                    providerForm.resetFields();
                    setProviderModalOpen(true);
                  }}
                >
                  添加供应商连接
                </Button>
              </Space>
            </Card>
          </Space>
        </Col>
      </Row>

      {/* 进阶：智能检索诊断设置 */}
      <Card
        className="workspace-glass workspace-glass--standard rounded-2xl"
        title={
          <Space>
            <SafetyCertificateOutlined className="text-blue-600" />
            <span>智能检索诊断设置</span>
          </Space>
        }
        extra={
          <Button type="primary" onClick={() => void saveAgentSettings()}>
            保存诊断设置
          </Button>
        }
      >
        <Row gutter={[16, 16]}>
          <Col xs={24} lg={12}>
            <div className="space-y-3 rounded-xl border border-slate-300/45 p-4">
              <Text strong>1. 选择诊断对话模型</Text>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Text type="secondary" className="mb-1 block text-xs">
                    主模型
                  </Text>
                  <Select
                    className="w-full"
                    aria-label="Pi Agent 主模型"
                    value={primaryAgentModelID}
                    onChange={setPrimaryAgentModelID}
                    options={agentLlmOptions}
                    placeholder="选择主模型"
                  />
                </Col>
                <Col xs={24} md={12}>
                  <Text type="secondary" className="mb-1 block text-xs">
                    备用模型
                  </Text>
                  <Select
                    className="w-full"
                    aria-label="Pi Agent 备用模型"
                    value={fallbackAgentModelID}
                    onChange={setFallbackAgentModelID}
                    allowClear
                    placeholder="不自动切换"
                    options={agentLlmOptions.filter((item) => item.value !== primaryAgentModelID)}
                  />
                </Col>
              </Row>
            </div>
          </Col>

          <Col xs={24} lg={12}>
            <div className="space-y-2 rounded-xl border border-slate-300/45 p-4">
              <Text strong>2. 分析步数与回答规则</Text>
              <Radio.Group
                aria-label="Pi Agent 执行方式"
                value={agentExecutionMode}
                onChange={(event) => setAgentExecutionMode(event.target.value)}
              >
                <Space direction="vertical" size={4}>
                  <Radio value="fixed">固定两步（推荐，稳定省费用）</Radio>
                  <Radio value="guided">允许多轮分析（适合复杂排障）</Radio>
                </Space>
              </Radio.Group>
              {agentExecutionMode === 'guided' ? (
                <div className="mt-2 flex items-center gap-2">
                  <Text className="text-xs">最多分析轮数</Text>
                  <InputNumber
                    aria-label="最多分析轮数"
                    size="small"
                    min={2}
                    max={10}
                    defaultValue={6}
                  />
                </div>
              ) : null}
              <div className="pt-1">
                <Button
                  type="link"
                  size="small"
                  className="!px-0"
                  onClick={() => setRuleHelpOpen((prev) => !prev)}
                >
                  {ruleHelpOpen ? '收起说明' : '什么是回答规则？'}
                </Button>
                {ruleHelpOpen ? (
                  <Alert
                    className="mt-2"
                    type="success"
                    showIcon
                    message="回答规则就是给诊断助手的工作说明书"
                    description="例如必须先查资料再给结论、只能引用本轮命中的原文片段、证据不足必须坦诚告知。"
                  />
                ) : null}
              </div>
            </div>
          </Col>
        </Row>
      </Card>
    </Space>
  );

  return (
    <div className="mx-auto max-w-7xl space-y-5 pb-6" data-testid="user-model-settings-page">
      <header className="workspace-glass workspace-glass--light flex flex-wrap items-center justify-between gap-4 rounded-2xl px-5 py-4">
        <div>
          <Title level={3} className="!mb-1">
            模型与偏好设置
          </Title>
          <Paragraph type="secondary" className="!mb-0 text-sm">
            管理你的 AI 模型、个性化主题写真图库与账号安全。
          </Paragraph>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => openModelModal('llm')}>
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

      {/* 添加/编辑模型弹窗 */}
      <Modal
        title={`${editingModel ? '编辑' : '添加'}${selectedDefinition.shortTag}`}
        open={modalOpen}
        width={680}
        okText="保存模型"
        cancelText="取消"
        onOk={() => void handleSave()}
        onCancel={() => setModalOpen(false)}
        footer={(_, { CancelBtn, OkBtn }) => (
          <Space>
            <Button loading={testing} onClick={() => void handleTest()}>
              测试连通
            </Button>
            <CancelBtn />
            <OkBtn />
          </Space>
        )}
      >
        <Alert className="mb-4" type="info" showIcon message={selectedDefinition.description} />
        <Form<ModelFormValues> form={form} layout="vertical" requiredMark="optional">
          <Row gutter={16}>
            <Col xs={24} md={12}>
              <Form.Item
                label="显示名称"
                name="name"
                rules={[{ required: true, message: '请输入显示名称' }]}
              >
                <Input placeholder="例如：我的主力对话模型" />
              </Form.Item>
            </Col>
            <Col xs={24} md={12}>
              <Form.Item label="模型供应商" name="provider" rules={[{ required: true }]}>
                <Select
                  disabled={Boolean(editingModel)}
                  aria-label="选择模型供应商"
                  options={providerOptions}
                />
              </Form.Item>
            </Col>
          </Row>
          {!editingModel ? (
            <Form.Item
              label="接口地址（Base URL）"
              name="baseUrl"
              rules={[{ required: true, type: 'url', message: '请输入有效接口地址' }]}
            >
              <Input prefix={<ApiOutlined />} placeholder="https://api.example.com/v1" />
            </Form.Item>
          ) : null}
          {!editingModel ? (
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
          ) : null}
          <Form.Item
            label="模型标识（Model ID）"
            name="modelId"
            rules={[{ required: true, message: '请输入模型标识' }]}
          >
            <Input placeholder="例如：deepseek-chat / text-embedding-3-large" />
          </Form.Item>

          <Divider orientation="left">模型参数</Divider>
          {selectedType === 'llm' ? (
            <Row gutter={24}>
              <Col xs={24} md={14}>
                <Form.Item label={`创意度（Temperature）· ${temperature}`} name="temperature">
                  <Slider min={0} max={2} step={0.1} marks={{ 0: '严谨', 1: '均衡', 2: '发散' }} />
                </Form.Item>
              </Col>
              <Col xs={24} md={10}>
                <Form.Item label="单次最大字数上限" name="maxTokens">
                  <InputNumber className="w-full" min={256} max={32768} step={256} />
                </Form.Item>
              </Col>
            </Row>
          ) : selectedType === 'embedding' ? (
            <Form.Item
              label="向量维度"
              name="dimensions"
              rules={[{ required: true, message: '请输入向量维度' }]}
              extra="维度需与向量库索引保持一致。"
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
          )}
        </Form>
      </Modal>

      {/* 添加供应商连接弹窗 */}
      <Modal
        title="添加供应商连接"
        open={providerModalOpen}
        okText="保存连接"
        cancelText="取消"
        confirmLoading={savingProvider}
        onOk={() => void handleSaveProvider()}
        onCancel={() => setProviderModalOpen(false)}
      >
        <Form<ProviderFormValues> form={providerForm} layout="vertical">
          <Form.Item
            label="连接名称"
            name="name"
            rules={[{ required: true, message: '请输入连接名称' }]}
          >
            <Input placeholder="例如：我的 DeepSeek 账号" />
          </Form.Item>
          <Form.Item
            label="供应商类型"
            name="provider"
            rules={[{ required: true, message: '请选择供应商' }]}
          >
            <Select options={providerOptions} />
          </Form.Item>
          <Form.Item
            label="接口地址"
            name="baseUrl"
            rules={[{ required: true, type: 'url', message: '请输入有效地址' }]}
          >
            <Input placeholder="https://api.deepseek.com" />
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
