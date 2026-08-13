'use client';

import { useEffect, useMemo, useState } from 'react';
import {
  ApiOutlined,
  CheckCircleFilled,
  CloudServerOutlined,
  DatabaseOutlined,
  EyeInvisibleOutlined,
  LockOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  ThunderboltOutlined,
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
  Tag,
  Typography,
  message,
} from 'antd';
import { PageHeader } from '@/components/admin/ui/page-header';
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

type ModelTypeDefinition = {
  key: ModelType;
  title: string;
  subtitle: string;
  description: string;
  iconClass: string;
  icon: React.ReactNode;
  configured: number;
};

const modelTypes: ModelTypeDefinition[] = [
  {
    key: 'llm',
    title: 'LLM',
    subtitle: '对话与生成',
    description: '用于知识问答、Agent 推理、查询改写和摘要生成。',
    iconClass: 'bg-blue-50 text-blue-600',
    icon: <ThunderboltOutlined />,
    configured: 2,
  },
  {
    key: 'embedding',
    title: 'Embedding',
    subtitle: '文本向量化',
    description: '用于文档入库、查询向量化和语义缓存。维度必须与向量库一致。',
    iconClass: 'bg-purple-50 text-purple-600',
    icon: <DatabaseOutlined />,
    configured: 1,
  },
  {
    key: 'rerank',
    title: 'Rerank',
    subtitle: '结果重排',
    description: '对召回候选片段二次打分，提升最终证据排序质量。',
    iconClass: 'bg-amber-50 text-amber-600',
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
    name: '日常问答模型',
    modelId: 'deepseek-chat',
    baseUrl: 'https://api.deepseek.com',
    temperature: 0.3,
    maxTokens: 4096,
  },
  embedding: {
    provider: 'openai',
    name: '知识库向量模型',
    modelId: 'text-embedding-3-large',
    baseUrl: 'https://api.openai.com/v1',
    dimensions: 3072,
  },
  rerank: {
    provider: 'jina',
    name: '检索重排模型',
    modelId: 'jina-reranker-v2-base-multilingual',
    baseUrl: 'https://api.jina.ai/v1',
    topN: 10,
  },
};

const configuredModels = [
  {
    type: 'llm',
    name: '日常问答',
    model: 'deepseek-chat',
    provider: 'DeepSeek',
    status: '默认',
    usages: ['知识问答生成'],
  },
  {
    type: 'llm',
    name: '复杂推理',
    model: 'deepseek-reasoner',
    provider: 'DeepSeek',
    status: '备用',
    usages: ['可用于查询改写'],
  },
  {
    type: 'llm',
    name: 'Agent 诊断',
    model: 'mimo-v2.5-pro',
    provider: 'MiMo',
    status: 'Agent',
    usages: ['Pi Agent · 检索诊断'],
  },
  {
    type: 'embedding',
    name: '知识库向量',
    model: 'text-embedding-3-large',
    provider: 'OpenAI',
    status: '默认',
    usages: ['文档入库', '查询向量化'],
  },
  {
    type: 'rerank',
    name: '检索重排',
    model: 'jina-reranker-v2-base-multilingual',
    provider: 'Jina AI',
    status: '默认',
    usages: ['检索结果重排'],
  },
] as const;

export function UserModelSettingsPage({ previewMode = true }: { previewMode?: boolean }) {
  const [form] = Form.useForm<ModelFormValues>();
  const [selectedType, setSelectedType] = useState<ModelType>('llm');
  const [modalOpen, setModalOpen] = useState(false);
  const [testing, setTesting] = useState(false);
  const [agentExecutionMode, setAgentExecutionMode] = useState<'fixed' | 'guided'>('fixed');
  const [ruleHelpOpen, setRuleHelpOpen] = useState(false);
  const [providers, setProviders] = useState<ModelProviderConnection[]>([]);
  const [models, setModels] = useState<UserModelItem[]>([]);
  const [bindings, setBindings] = useState<ModelBinding[]>([]);
  const [primaryAgentModelID, setPrimaryAgentModelID] = useState<number>();
  const [fallbackAgentModelID, setFallbackAgentModelID] = useState<number>();
  const [knowledgeAnswerModelID, setKnowledgeAnswerModelID] = useState<number>();
  const [knowledgeEmbeddingModelID, setKnowledgeEmbeddingModelID] = useState<number>();
  const [knowledgeRerankModelID, setKnowledgeRerankModelID] = useState<number>();
  const [testingModelID, setTestingModelID] = useState<number>();
  const [editingModel, setEditingModel] = useState<UserModelItem>();
  const temperature = Form.useWatch('temperature', form) ?? 0.3;

  const selectedDefinition = useMemo(
    () => modelTypes.find((item) => item.key === selectedType) ?? modelTypes[0],
    [selectedType]
  );

  const loadRealData = async () => {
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
      setPrimaryAgentModelID(agentBinding?.primary_model_id);
      setFallbackAgentModelID(agentBinding?.fallback_model_id ?? undefined);
      setKnowledgeAnswerModelID(
        nextBindings.find((item) => item.scene === 'knowledge_answer')?.primary_model_id
      );
      setKnowledgeEmbeddingModelID(
        nextBindings.find((item) => item.scene === 'knowledge_embedding')?.primary_model_id
      );
      setKnowledgeRerankModelID(
        nextBindings.find((item) => item.scene === 'knowledge_rerank')?.primary_model_id
      );
    } catch {
      message.error('模型配置加载失败，请确认后端服务和加密密钥已配置');
    }
  };

  useEffect(() => {
    void loadRealData();
  }, [previewMode]);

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
      message.info('请先保存模型，再在“已配置模型”中执行真实连接测试');
      return;
    }
    setTesting(true);
    window.setTimeout(() => {
      setTesting(false);
      message.success('原型演示：接口和模型测试通过');
    }, 500);
  };

  const handleSave = async () => {
    try {
      await form.validateFields();
    } catch {
      return;
    }
    if (previewMode) {
      setModalOpen(false);
      message.success(`原型演示：${selectedDefinition.title} 模型已添加`);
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
      message.success('模型已更新，请重新测试连接');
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
    message.success('已保存到我的模型，尚未影响任何功能');
  };

  const llmOptions = previewMode
    ? [
        { label: 'MiMo V2.5 Pro（当前）', value: 1 },
        { label: 'DeepSeek Chat', value: 2 },
        { label: 'DeepSeek Reasoner', value: 3 },
      ]
    : models
        .filter((item) => item.type === 'llm' && item.status === 'active')
        .map((item) => ({
          label: `${item.display_name} · ${item.model_id}`,
          value: item.id,
        }));

  const saveAgentSettings = async () => {
    if (previewMode) {
      message.success('原型演示：Pi Agent 设置已保存');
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
    message.success('Pi Agent 模型设置已生效');
  };

  const saveKnowledgeSettings = async () => {
    if (previewMode) {
      message.success('原型演示：知识问答模型设置已保存');
      return;
    }
    if (!knowledgeAnswerModelID && !knowledgeEmbeddingModelID && !knowledgeRerankModelID) {
      message.warning('请至少选择一个运行模型');
      return;
    }
    const saves: Promise<ModelBinding>[] = [];
    if (knowledgeAnswerModelID) {
      saves.push(saveModelBinding({
        scene: 'knowledge_answer',
        primary_model_id: knowledgeAnswerModelID,
        settings: {},
      }));
    }
    if (knowledgeEmbeddingModelID) {
      saves.push(saveModelBinding({
        scene: 'knowledge_embedding',
        primary_model_id: knowledgeEmbeddingModelID,
        settings: { activation: 'requires_reindex' },
      }));
    }
    if (knowledgeRerankModelID) {
      saves.push(saveModelBinding({
        scene: 'knowledge_rerank',
        primary_model_id: knowledgeRerankModelID,
        settings: {},
      }));
    }
    await Promise.all(saves);
    await loadRealData();
    message.success('知识问答运行模型已保存');
  };

  const handleSavedModelTest = async (id: number) => {
    setTestingModelID(id);
    try {
      await testUserModel(id);
      await loadRealData();
      message.success('连接测试通过');
    } catch {
      message.error('连接测试失败，请检查 API 地址、密钥和模型标识');
    } finally {
      setTestingModelID(undefined);
    }
  };

  const handleDeleteModel = (item: UserModelItem) => {
    Modal.confirm({
      title: `删除“${item.display_name}”？`,
      content: '删除后不会影响供应商连接；如果模型正被业务场景使用，需要先更换绑定。',
      okText: '删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      async onOk() {
        try {
          await deleteUserModel(item.id);
          await loadRealData();
          message.success('模型已删除');
        } catch {
          message.error('删除失败：模型可能正在被业务场景使用');
          throw new Error('模型删除失败');
        }
      },
    });
  };

  return (
    <div className="space-y-6" data-testid="user-model-settings-page">
      <PageHeader
        title="我的模型"
        subtitle="像模型平台一样统一接入供应商，并分别管理 LLM、Embedding 和 Rerank 能力。"
        extra={
          <Button type="primary" icon={<PlusOutlined />} onClick={() => openModelModal('llm')}>
            添加模型
          </Button>
        }
      />

      <Alert
        type="info"
        showIcon
        message="供应商凭据与模型配置分离"
        description={`同一个供应商连接可复用 API 地址和密钥；每个模型再声明自己的类型、模型标识和专属参数。${previewMode ? '当前为交互预览。' : '保存后可测试连接，再绑定到具体业务场景。'}`}
      />

      <section aria-labelledby="model-type-heading">
        <div className="mb-4">
          <Title id="model-type-heading" level={4} style={{ marginBottom: 4 }}>
            按模型类型配置
          </Title>
          <Text type="secondary">不同类型进入不同运行链路，参数与测试方式也不同。</Text>
        </div>
        <Row gutter={[16, 16]}>
          {modelTypes.map((item) => (
            <Col xs={24} md={8} key={item.key}>
              <Card
                hoverable
                className="h-full border-slate-200 shadow-sm"
                onClick={() => openModelModal(item.key)}
              >
                <div className="mb-5 flex items-start justify-between">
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
                <Title level={4} style={{ marginBottom: 2 }}>
                  {item.title}
                </Title>
                <Text strong>{item.subtitle}</Text>
                <Paragraph type="secondary" className="mt-3" style={{ minHeight: 44 }}>
                  {item.description}
                </Paragraph>
                <Button type="link" className="!px-0" onClick={() => openModelModal(item.key)}>
                  添加 {item.title} 模型
                </Button>
              </Card>
            </Col>
          ))}
        </Row>
      </section>

      <Card
        title="知识问答运行模型"
        extra={
          <Button type="primary" onClick={() => void saveKnowledgeSettings()}>
            保存并应用
          </Button>
        }
      >
        <Alert
          className="mb-5"
          type="warning"
          showIcon
          message="Embedding 切换需要重建知识库索引"
          description="回答模型和 Rerank 会在下一次请求生效；Embedding 必须与文档入库时使用的模型和向量维度一致，系统会在索引重建完成后启用。"
        />
        <Row gutter={[16, 16]}>
          <Col xs={24} lg={8}>
            <Text strong>回答 LLM</Text>
            <Select
              className="mt-2 w-full"
              aria-label="知识问答回答模型"
              value={knowledgeAnswerModelID}
              onChange={setKnowledgeAnswerModelID}
              options={models
                .filter((item) => item.type === 'llm' && item.status === 'active')
                .map((item) => ({ label: `${item.display_name} · ${item.model_id}`, value: item.id }))}
              placeholder="选择 LLM"
            />
          </Col>
          <Col xs={24} lg={8}>
            <Text strong>Embedding</Text>
            <Select
              className="mt-2 w-full"
              aria-label="知识问答 Embedding 模型"
              value={knowledgeEmbeddingModelID}
              onChange={setKnowledgeEmbeddingModelID}
              options={models
                .filter((item) => item.type === 'embedding' && item.status === 'active')
                .map((item) => ({ label: `${item.display_name} · ${item.model_id}`, value: item.id }))}
              placeholder="选择 Embedding"
            />
          </Col>
          <Col xs={24} lg={8}>
            <Text strong>Rerank</Text>
            <Select
              className="mt-2 w-full"
              aria-label="知识问答 Rerank 模型"
              value={knowledgeRerankModelID}
              onChange={setKnowledgeRerankModelID}
              options={models
                .filter((item) => item.type === 'rerank' && item.status === 'active')
                .map((item) => ({ label: `${item.display_name} · ${item.model_id}`, value: item.id }))}
              placeholder="选择 Rerank"
            />
          </Col>
        </Row>
      </Card>

      <Card
        className="border-blue-200 bg-blue-50/40 shadow-sm"
        title={
          <Space>
            <SafetyCertificateOutlined className="text-blue-600" />
            <span>Pi Agent · 检索诊断设置</span>
          </Space>
        }
        extra={
          <Button type="primary" onClick={() => void saveAgentSettings()}>
            保存此设置
          </Button>
        }
      >
        <Alert
          className="mb-5"
          type="info"
          showIcon
          message="它会先检索知识库，再分析召回、排序和引用是否存在问题"
          description="这里选择的是负责思考和写诊断报告的 LLM；知识库使用的 Embedding 和 Rerank 仍在各自类型中配置。"
        />
        <Row gutter={[20, 18]}>
          <Col xs={24} lg={12}>
            <Card size="small" title="1. 选择回答模型" className="h-full bg-white">
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <div className="mb-2">
                    <Text strong>主模型</Text>
                  </div>
                  <Select
                    className="w-full"
                    aria-label="Pi Agent 主模型"
                    value={primaryAgentModelID ?? (previewMode ? 1 : undefined)}
                    onChange={setPrimaryAgentModelID}
                    options={llmOptions}
                  />
                  <Text type="secondary">正常情况下用它分析并生成报告。</Text>
                </Col>
                <Col xs={24} md={12}>
                  <div className="mb-2">
                    <Text strong>备用模型</Text>
                  </div>
                  <Select
                    className="w-full"
                    aria-label="Pi Agent 备用模型"
                    value={fallbackAgentModelID ?? (previewMode ? 3 : undefined)}
                    onChange={setFallbackAgentModelID}
                    allowClear
                    placeholder="不自动切换"
                    options={llmOptions.filter((item) => item.value !== primaryAgentModelID)}
                  />
                  <Text type="secondary">主模型超时或不可用时自动切换。</Text>
                </Col>
              </Row>
            </Card>
          </Col>

          <Col xs={24} lg={12}>
            <Card size="small" title="2. 选择执行方式" className="h-full bg-white">
              <Radio.Group
                aria-label="Pi Agent 执行方式"
                value={agentExecutionMode}
                onChange={(event) => setAgentExecutionMode(event.target.value)}
              >
                <Space direction="vertical">
                  <Radio value="fixed">
                    <Text strong>固定两步（推荐）</Text>
                    <div>
                      <Text type="secondary">检索一次，再生成诊断报告，结果稳定且费用可控。</Text>
                    </div>
                  </Radio>
                  <Radio value="guided">
                    <Text strong>允许多轮分析</Text>
                    <div>
                      <Text type="secondary">发现信息不足时可再次检索，适合复杂问题。</Text>
                    </div>
                  </Radio>
                </Space>
              </Radio.Group>
              {agentExecutionMode === 'guided' ? (
                <div className="mt-4 rounded-lg bg-amber-50 p-3">
                  <Space wrap>
                    <Text>最多分析轮数</Text>
                    <InputNumber aria-label="最多分析轮数" min={2} max={10} defaultValue={6} />
                    <Text type="secondary">仍保留上限，避免重复检索和费用失控。</Text>
                  </Space>
                </div>
              ) : null}
            </Card>
          </Col>

          <Col xs={24}>
            <Card size="small" title="3. 选择回答规则" className="bg-white">
              <Row gutter={[16, 12]} align="middle">
                <Col xs={24} lg={10}>
                  <Select
                    className="w-full"
                    aria-label="Pi Agent 回答规则"
                    defaultValue="standard-v1"
                    options={[
                      { label: '标准检索诊断（推荐）', value: 'standard-v1' },
                      { label: '严格证据模式', value: 'strict-evidence-v1' },
                    ]}
                  />
                </Col>
                <Col xs={24} lg={14}>
                  <Space wrap>
                    <Text type="secondary">
                      回答规则决定 Agent 怎么检索、什么时候拒答、如何引用证据。
                    </Text>
                    <Button
                      type="link"
                      className="!px-0"
                      onClick={() => setRuleHelpOpen((value) => !value)}
                    >
                      {ruleHelpOpen ? '收起说明' : '这是什么？'}
                    </Button>
                  </Space>
                </Col>
              </Row>
              {ruleHelpOpen ? (
                <Alert
                  className="mt-3"
                  type="success"
                  showIcon
                  message="回答规则就是给 Agent 的工作说明书"
                  description="例如：必须先检索再回答、只能引用本轮真实切片、证据不足要明确说不知道。系统会记录规则版本，方便比较效果和出现问题时回退；普通用户不需要自己编写提示词。"
                />
              ) : null}
            </Card>
          </Col>
        </Row>
      </Card>

      <Row gutter={[20, 20]}>
        <Col xs={24} xl={17}>
          <Card
            className="border-slate-200 shadow-sm"
            title="已配置模型"
            extra={<Text type="secondary">按场景设置默认与备用模型</Text>}
          >
            <div className="space-y-3">
              {(previewMode
                ? configuredModels
                : models.map((item) => ({
                    type: item.type,
                    id: item.id,
                    name: item.display_name,
                    model: item.model_id,
                    provider: item.provider?.name ?? '供应商',
                    status: item.test_status === 'passed' ? '已测试' : '未测试',
                    usages: bindings
                      .filter(
                        (binding) =>
                          binding.primary_model_id === item.id ||
                          binding.fallback_model_id === item.id
                      )
                      .map((binding) => binding.scene),
                  }))
              ).map((item) => (
                <div
                  key={`${item.type}-${item.model}`}
                  className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-slate-200 px-4 py-4"
                >
                  <Space size={14}>
                    <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-slate-100 text-blue-600">
                      <CloudServerOutlined />
                    </div>
                    <div>
                      <Space wrap>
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
                            ? 'LLM'
                            : item.type === 'embedding'
                              ? 'Embedding'
                              : 'Rerank'}
                        </Tag>
                        <Tag color={item.status === '默认' ? 'success' : 'default'}>
                          {item.status}
                        </Tag>
                      </Space>
                      <div>
                        <Text type="secondary">
                          {item.provider} · {item.model}
                        </Text>
                      </div>
                      <div className="mt-1">
                        <Text type="secondary">使用位置：</Text>
                        {item.usages.map((usage) => (
                          <Tag
                            key={usage}
                            bordered={false}
                            color={item.type === 'llm' ? 'blue' : 'default'}
                          >
                            {usage}
                          </Tag>
                        ))}
                      </div>
                    </div>
                  </Space>
                  <Space>
                    <Button
                      size="small"
                      loading={
                        !previewMode && testingModelID === ('id' in item ? item.id : undefined)
                      }
                      onClick={() => {
                        if (previewMode || !('id' in item)) {
                          message.success('原型演示：连接测试通过');
                          return;
                        }
                        void handleSavedModelTest(item.id);
                      }}
                    >
                      测试
                    </Button>
                    {!previewMode && 'id' in item ? (
                      <>
                        <Button
                          size="small"
                          onClick={() =>
                            openEditModal(models.find((model) => model.id === item.id)!)
                          }
                        >
                          编辑
                        </Button>
                        <Button
                          danger
                          size="small"
                          onClick={() =>
                            handleDeleteModel(models.find((model) => model.id === item.id)!)
                          }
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
          <Space direction="vertical" size={20} className="w-full">
            <Card className="border-slate-200 shadow-sm" title="供应商连接">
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
                      <CheckCircleFilled className="text-green-500" />
                      <div>
                        <Text strong>{provider.name}</Text>
                        <div>
                          <Text type="secondary">{provider.count} · Key 已配置</Text>
                        </div>
                      </div>
                    </Space>
                    <Button size="small" type="text">
                      管理
                    </Button>
                  </div>
                ))}
                <Button block icon={<PlusOutlined />}>
                  添加供应商连接
                </Button>
              </Space>
            </Card>

            <Card className="border-slate-200 shadow-sm" title="配置原则">
              <Space direction="vertical" size={12}>
                <Space align="start">
                  <SafetyCertificateOutlined className="mt-1 text-green-600" />
                  <Text>凭据按用户隔离，读取时不返回明文。</Text>
                </Space>
                <Space align="start">
                  <DatabaseOutlined className="mt-1 text-purple-600" />
                  <Text>Embedding 维度变更需要新建向量索引，不能直接热切换。</Text>
                </Space>
                <Space align="start">
                  <ThunderboltOutlined className="mt-1 text-amber-500" />
                  <Text>LLM 与 Rerank 可独立设置默认和备用模型。</Text>
                </Space>
              </Space>
            </Card>
          </Space>
        </Col>
      </Row>

      <Modal
        title={`${editingModel ? '编辑' : '添加'} ${selectedDefinition.title} 模型`}
        open={modalOpen}
        width={720}
        okText="保存模型"
        cancelText="取消"
        onOk={() => void handleSave()}
        onCancel={() => setModalOpen(false)}
        footer={(_, { CancelBtn, OkBtn }) => (
          <Space>
            <Button loading={testing} onClick={() => void handleTest()}>
              测试接口与模型
            </Button>
            <CancelBtn />
            <OkBtn />
          </Space>
        )}
      >
        <Alert className="mb-5" type="info" showIcon message={selectedDefinition.description} />
        <Form<ModelFormValues> form={form} layout="vertical" requiredMark="optional">
          <Row gutter={16}>
            <Col xs={24} md={12}>
              <Form.Item
                label="配置名称"
                name="name"
                rules={[{ required: true, message: '请输入配置名称' }]}
              >
                <Input placeholder="例如：知识库默认向量模型" />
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
              label="API 地址"
              name="baseUrl"
              rules={[{ required: true, type: 'url', message: '请输入有效 API 地址' }]}
            >
              <Input prefix={<ApiOutlined />} placeholder="https://api.example.com/v1" />
            </Form.Item>
          ) : null}
          {!editingModel ? (
            <Form.Item
              label="API Key"
              name="apiKey"
              rules={[{ required: true, message: '请输入 API Key' }]}
              extra="正式实现中可选择复用已保存的供应商凭据，无需重复输入。"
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
            label="模型标识"
            name="modelId"
            rules={[{ required: true, message: '请输入模型标识' }]}
          >
            <Input placeholder="例如：text-embedding-3-large" />
          </Form.Item>

          <Divider orientation="left">{selectedDefinition.title} 专属参数</Divider>
          {selectedType === 'llm' ? (
            <Row gutter={24}>
              <Col xs={24} md={14}>
                <Form.Item label={`Temperature · ${temperature}`} name="temperature">
                  <Slider min={0} max={2} step={0.1} marks={{ 0: '稳定', 1: '均衡', 2: '创意' }} />
                </Form.Item>
              </Col>
              <Col xs={24} md={10}>
                <Form.Item label="最大输出 Token" name="maxTokens">
                  <InputNumber className="w-full" min={256} max={32768} step={256} />
                </Form.Item>
              </Col>
            </Row>
          ) : selectedType === 'embedding' ? (
            <Form.Item
              label="向量维度"
              name="dimensions"
              rules={[{ required: true, message: '请输入向量维度' }]}
              extra="维度必须与目标 Milvus Collection Schema 一致。"
            >
              <InputNumber className="w-full" min={1} max={65536} />
            </Form.Item>
          ) : (
            <Form.Item
              label="默认返回数量 Top N"
              name="topN"
              rules={[{ required: true, message: '请输入 Top N' }]}
            >
              <InputNumber className="w-full" min={1} max={100} />
            </Form.Item>
          )}
        </Form>
      </Modal>
    </div>
  );
}
