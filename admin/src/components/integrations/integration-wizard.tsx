'use client';

import {
  ApiOutlined,
  CheckCircleOutlined,
  CopyOutlined,
  FileTextOutlined,
  KeyOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Collapse,
  Form,
  Input,
  InputNumber,
  Popconfirm,
  Segmented,
  Select,
  Space,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import {
  generateClientIntegrationConfig,
  type ClientConfigTab,
} from '@/services/integrations/config';
import { testIntegrationConnection } from '@/services/integrations/connection';
import {
  createIntegrationAPIKey,
  listIntegrationAPIKeys,
  rotateIntegrationAPIKey,
} from '@/services/integrations/keys';
import type { StrategyProfile } from '@/types/chat';
import type { IntegrationAPIKeyRecord, IntegrationConnectionResult } from '@/types/integration';

import { ConnectionResult } from './connection-result';
import {
  filterReusableIntegrationKeys,
  isExplicitHTTPURL,
  normalizeKnowledgeBaseIDs,
} from './integration.helpers';

const { Paragraph, Text, Title } = Typography;

export interface IntegrationWizardProps {
  initialKnowledgeBaseId?: number;
}

interface KeyFormValues {
  name: string;
  app_id: string;
  expires_in: number;
}

const defaultKeyForm: KeyFormValues = {
  name: 'ragdeck-agent',
  app_id: 'ragdeck-agent',
  expires_in: 2592000,
};

const defaultHTTPBaseURL = process.env.NEXT_PUBLIC_RAG_PUBLIC_BASE_URL?.trim() ?? '';
const defaultMCPURL = process.env.NEXT_PUBLIC_MCP_PUBLIC_URL?.trim() ?? '';
const connectionTestTimeoutMs = 15000;

/** RAGDeck 对外暴露的 5 个标准 MCP 工具能力清单。 */
const MCP_TOOL_CARDS: ReadonlyArray<{
  name: string;
  title: string;
  desc: string;
  access: 'read' | 'write';
}> = [
  {
    name: 'list_knowledge_bases',
    title: '列出已授权资料库',
    desc: '让外部 AI 先了解当前密钥允许查阅哪些资料库及简介。',
    access: 'read',
  },
  {
    name: 'retrieve_knowledge',
    title: '精准检索知识证据',
    desc: '按问题召回高相关原文片段、来源文档与出处信息。',
    access: 'read',
  },
  {
    name: 'get_document_outline',
    title: '读取文档章节目录',
    desc: '先浏览长文档结构大纲，再按章节精确定位细节。',
    access: 'read',
  },
  {
    name: 'read_chunk_context',
    title: '上下文段落扩读',
    desc: '围绕命中片段读取前后相邻段落，避免断章取义。',
    access: 'read',
  },
  {
    name: 'ingest_note_or_url',
    title: '写入笔记或网页',
    desc: '在外部 AI 对话中直接把总结笔记或网页存入资料库（需写入权限）。',
    access: 'write',
  },
];

const CLIENT_TABS: ReadonlyArray<{ key: ClientConfigTab; label: string; hint: string }> = [
  { key: 'cursor', label: 'Cursor', hint: '粘贴到项目或全局 .cursor/mcp.json 中即可使用' },
  {
    key: 'claude',
    label: 'Claude Desktop',
    hint: '粘贴到 claude_desktop_config.json 的 mcpServers 字段',
  },
  {
    key: 'cherry',
    label: 'Cherry Studio',
    hint: '在设置 → MCP 服务器中选择 Streamable HTTP 填入对应地址与请求头',
  },
  { key: 'http', label: 'HTTP API (curl)', hint: '在终端直接验证 HTTP 检索接口' },
  { key: 'python', label: 'Python', hint: '使用 requests 在脚本或 Agent 中调用检索接口' },
  { key: 'go', label: 'Go', hint: '使用标准库 net/http 在 Go 服务中调用' },
];

/**
 * 一屏式「连接外部 AI」左右分栏配置台：
 * 左栏完成范围选择、权限策略、一次性密钥生成/轮换与 5 个 MCP 工具能力总览；
 * 右栏实时生成多客户端配置，提供一键复制与真实连通测试。
 */
export function IntegrationWizard({ initialKnowledgeBaseId }: IntegrationWizardProps) {
  const { bases, isLoading, isPermissionDenied } = useKnowledgeBaseContext();
  const [form] = Form.useForm<KeyFormValues>();

  const [selectedKBIds, setSelectedKBIds] = useState<number[]>([]);
  const [accessLevel, setAccessLevel] = useState<'readonly' | 'readwrite'>('readonly');
  const [defaultStrategy, setDefaultStrategy] = useState<StrategyProfile>('standard');
  const [activeClientTab, setActiveClientTab] = useState<ClientConfigTab>('cursor');

  const [keys, setKeys] = useState<IntegrationAPIKeyRecord[]>([]);
  const [keysLoading, setKeysLoading] = useState(false);
  const [keyActionLoading, setKeyActionLoading] = useState(false);
  const [selectedExistingKeyID, setSelectedExistingKeyID] = useState<number>();
  const [memoryKey, setMemoryKey] = useState('');
  const [memoryKeyPrefix, setMemoryKeyPrefix] = useState('');

  const [httpBaseURL, setHTTPBaseURL] = useState(defaultHTTPBaseURL);
  const [mcpURL, setMCPURL] = useState(defaultMCPURL);
  const [testQuery, setTestQuery] = useState('连接测试');
  const [testing, setTesting] = useState(false);
  const [connectionResult, setConnectionResult] = useState<IntegrationConnectionResult | null>(
    null
  );

  const testControllerRef = useRef<AbortController | null>(null);
  const flowGenerationRef = useRef(0);
  const keyActionInFlightRef = useRef(false);

  // 客户端未显式配置环境变量时，自动按当前访问地址推导默认值，降低上手门槛。
  useEffect(() => {
    if (typeof window === 'undefined') {
      return;
    }
    const origin = window.location.origin;
    if (!httpBaseURL && isExplicitHTTPURL(origin)) {
      setHTTPBaseURL(`${origin}/api`);
    }
    if (!mcpURL && isExplicitHTTPURL(origin)) {
      setMCPURL(`${origin}/mcp`);
    }
  }, [httpBaseURL, mcpURL]);

  // 支持从资料库页带 ?kb_id= 一键预选。
  useEffect(() => {
    if (
      initialKnowledgeBaseId &&
      selectedKBIds.length === 0 &&
      bases.some((base) => base.id === initialKnowledgeBaseId)
    ) {
      setSelectedKBIds([initialKnowledgeBaseId]);
    }
  }, [bases, initialKnowledgeBaseId, selectedKBIds.length]);

  const clearSecret = useCallback(() => {
    setMemoryKey('');
    setMemoryKeyPrefix('');
    setConnectionResult(null);
    testControllerRef.current?.abort();
    testControllerRef.current = null;
  }, []);

  useEffect(() => {
    return () => {
      flowGenerationRef.current += 1;
      keyActionInFlightRef.current = false;
      testControllerRef.current?.abort();
    };
  }, []);

  const loadKeys = useCallback(async () => {
    setKeysLoading(true);
    try {
      setKeys(await listIntegrationAPIKeys());
    } catch {
      setKeys([]);
    } finally {
      setKeysLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadKeys();
  }, [loadKeys]);

  const reusableKeys = useMemo(
    () => filterReusableIntegrationKeys(keys, selectedKBIds),
    [keys, selectedKBIds]
  );

  const createKey = async (values: KeyFormValues) => {
    if (selectedKBIds.length === 0) {
      message.warning('请先选择至少一个要开放的资料库');
      return;
    }
    if (keyActionInFlightRef.current || memoryKey) {
      return;
    }
    const flowGeneration = flowGenerationRef.current;
    keyActionInFlightRef.current = true;
    setKeyActionLoading(true);
    try {
      const permissions = accessLevel === 'readwrite' ? ['retrieve', 'write'] : ['retrieve'];
      const created = await createIntegrationAPIKey({
        name: values.name.trim(),
        app_id: values.app_id.trim(),
        permissions,
        kb_ids: selectedKBIds,
        expires_in: values.expires_in,
      });
      if (flowGenerationRef.current !== flowGeneration) {
        return;
      }
      setMemoryKey(created.key);
      setMemoryKeyPrefix(created.key_prefix);
      setSelectedExistingKeyID(undefined);
      setKeys((current) => [created, ...current.filter((item) => item.id !== created.id)]);
      message.success('专属密钥已生成，请直接从右侧复制配置');
    } catch {
      if (flowGenerationRef.current === flowGeneration) {
        message.error('生成密钥失败，请检查资料库权限或稍后重试');
      }
    } finally {
      if (flowGenerationRef.current === flowGeneration) {
        keyActionInFlightRef.current = false;
        setKeyActionLoading(false);
      }
    }
  };

  const rotateKey = async () => {
    if (!selectedExistingKeyID || keyActionInFlightRef.current || memoryKey) {
      return;
    }
    const flowGeneration = flowGenerationRef.current;
    keyActionInFlightRef.current = true;
    setKeyActionLoading(true);
    try {
      const rotated = await rotateIntegrationAPIKey(selectedExistingKeyID);
      if (flowGenerationRef.current !== flowGeneration) {
        return;
      }
      setMemoryKey(rotated.key);
      setMemoryKeyPrefix(rotated.key_prefix);
      message.success('密钥已轮换，旧密钥已立即失效');
    } catch {
      if (flowGenerationRef.current === flowGeneration) {
        message.error('密钥轮换失败，请稍后重试');
      }
    } finally {
      if (flowGenerationRef.current === flowGeneration) {
        keyActionInFlightRef.current = false;
        setKeyActionLoading(false);
      }
    }
  };

  const testConnection = async () => {
    if (!memoryKey || testing) {
      return;
    }
    if (!isExplicitHTTPURL(httpBaseURL) || !isExplicitHTTPURL(mcpURL)) {
      message.warning('请填写有效的 HTTP Base URL 和 MCP URL');
      return;
    }
    setTesting(true);
    setConnectionResult(null);
    const flowGeneration = flowGenerationRef.current;
    const controller = new AbortController();
    const timeoutID = window.setTimeout(() => controller.abort(), connectionTestTimeoutMs);
    testControllerRef.current = controller;
    try {
      const result = await testIntegrationConnection({
        key: memoryKey,
        kbIds: selectedKBIds,
        query: testQuery,
        signal: controller.signal,
      });
      if (flowGenerationRef.current === flowGeneration) {
        setConnectionResult(result);
      }
    } finally {
      window.clearTimeout(timeoutID);
      if (
        testControllerRef.current === controller &&
        flowGenerationRef.current === flowGeneration
      ) {
        testControllerRef.current = null;
        setTesting(false);
      }
    }
  };

  const resetFlow = () => {
    flowGenerationRef.current += 1;
    keyActionInFlightRef.current = false;
    setKeyActionLoading(false);
    setTesting(false);
    clearSecret();
    form.resetFields();
    setSelectedKBIds([]);
    setSelectedExistingKeyID(undefined);
    setTestQuery('连接测试');
  };

  const generatedConfig = useMemo(() => {
    if (!memoryKey || !isExplicitHTTPURL(httpBaseURL) || !isExplicitHTTPURL(mcpURL)) {
      return '';
    }
    return generateClientIntegrationConfig(activeClientTab, {
      httpBaseURL,
      mcpURL,
      apiKey: memoryKey,
      kbIds: selectedKBIds,
    });
  }, [activeClientTab, httpBaseURL, mcpURL, memoryKey, selectedKBIds]);

  const activeTabMeta = CLIENT_TABS.find((item) => item.key === activeClientTab) ?? CLIENT_TABS[0];

  const handleCopyConfig = async () => {
    if (!generatedConfig) {
      return;
    }
    await navigator.clipboard.writeText(generatedConfig);
    message.success('配置已复制，请妥善保存专属密钥');
  };

  return (
    <div className="mx-auto flex max-w-7xl flex-col gap-5 pb-6">
      <header className="workspace-glass workspace-glass--light flex flex-wrap items-center justify-between gap-3 rounded-2xl px-5 py-4">
        <div>
          <Title level={3} className="!mb-1">
            连接外部 AI
          </Title>
          <Paragraph type="secondary" className="!mb-0 text-sm">
            一屏完成范围授权、专属密钥生成与多客户端配置复制，把你的资料库接入 Cursor、Claude
            Desktop 或 Cherry Studio。
          </Paragraph>
        </div>
        <Space wrap>
          <Link href="/api-keys">
            <Button icon={<ApiOutlined />}>管理全部密钥</Button>
          </Link>
          <Link href="/docs/integration">
            <Button icon={<FileTextOutlined />}>接入说明</Button>
          </Link>
        </Space>
      </header>

      {/* 一屏左右分栏式配置台 */}
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
        {/* 左栏：选范围、权限与生成密钥 + 5 个 MCP 工具能力卡 */}
        <div className="space-y-5 xl:col-span-6">
          <Card
            className="workspace-glass workspace-glass--standard rounded-2xl"
            title="1. 选择开放范围与密钥"
          >
            <Space direction="vertical" size={16} className="w-full">
              {isPermissionDenied ? (
                <Alert showIcon type="error" message="没有权限读取资料库列表" />
              ) : null}

              <div>
                <Text strong className="mb-1.5 block text-sm">
                  开放给外部 AI 的资料库
                </Text>
                <Select<number[]>
                  aria-label="选择 Agent 可访问知识库"
                  className="w-full"
                  mode="multiple"
                  maxCount={10}
                  loading={isLoading}
                  value={selectedKBIds}
                  options={bases.map((base) => ({ label: base.name, value: base.id }))}
                  placeholder="选择 1 至 10 个资料库"
                  onChange={(ids) => {
                    const normalized = normalizeKnowledgeBaseIDs(ids);
                    if (normalized.join(',') !== selectedKBIds.join(',')) {
                      clearSecret();
                      setSelectedExistingKeyID(undefined);
                    }
                    setSelectedKBIds(normalized);
                  }}
                />
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <Text strong className="mb-1.5 block text-sm">
                    访问权限
                  </Text>
                  <Segmented<'readonly' | 'readwrite'>
                    aria-label="外部 AI 访问权限"
                    block
                    disabled={Boolean(memoryKey)}
                    value={accessLevel}
                    options={[
                      { label: '只读检索', value: 'readonly' },
                      { label: '允许写入笔记', value: 'readwrite' },
                    ]}
                    onChange={(value) => setAccessLevel(value)}
                  />
                </div>

                <div>
                  <Text strong className="mb-1.5 block text-sm">
                    默认检索策略
                  </Text>
                  <Segmented<StrategyProfile>
                    aria-label="外部 AI 默认检索策略"
                    block
                    value={defaultStrategy}
                    options={[
                      { label: '标准', value: 'standard' },
                      { label: '严谨', value: 'strict' },
                      { label: '深度', value: 'deep' },
                    ]}
                    onChange={(value) => setDefaultStrategy(value)}
                  />
                </div>
              </div>

              {/* 密钥生成或轮换 */}
              {memoryKey ? (
                <Alert
                  showIcon
                  type="success"
                  message="专属密钥已生成，右侧配置已自动填入"
                  description={
                    <Space direction="vertical" size={6} className="w-full">
                      <span>
                        密钥前缀：<code>{memoryKeyPrefix}</code>
                        。完整密钥仅保留在当前页面内存中，离开或重置后会自动清除。
                      </span>
                      <div>
                        <Button danger size="small" disabled={testing} onClick={resetFlow}>
                          重置并清除 Key
                        </Button>
                      </div>
                    </Space>
                  }
                />
              ) : (
                <Space direction="vertical" size={14} className="w-full">
                  <Form<KeyFormValues>
                    form={form}
                    layout="vertical"
                    initialValues={defaultKeyForm}
                    onFinish={(values) => void createKey(values)}
                  >
                    <div className="grid grid-cols-1 gap-x-3 sm:grid-cols-3">
                      <Form.Item
                        name="name"
                        label="密钥名称"
                        rules={[{ required: true, whitespace: true, message: '请输入密钥名称' }]}
                      >
                        <Input maxLength={80} />
                      </Form.Item>
                      <Form.Item
                        name="app_id"
                        label="客户端标识"
                        rules={[{ required: true, whitespace: true, message: '请输入客户端标识' }]}
                      >
                        <Input maxLength={80} />
                      </Form.Item>
                      <Form.Item
                        name="expires_in"
                        label="有效期（秒）"
                        rules={[{ required: true, message: '请输入有效期' }]}
                      >
                        <InputNumber min={0} precision={0} className="w-full" />
                      </Form.Item>
                    </div>
                    <Button
                      block
                      type="primary"
                      htmlType="submit"
                      icon={<KeyOutlined />}
                      loading={keyActionLoading}
                      disabled={selectedKBIds.length === 0 || Boolean(memoryKey)}
                    >
                      生成专属密钥
                    </Button>
                  </Form>

                  <div className="rounded-xl border border-slate-300/45 p-3">
                    <Text type="secondary" className="mb-2 block text-xs">
                      或者轮换同范围的已有密钥（轮换会立即让旧密钥失效）：
                    </Text>
                    <div className="flex flex-col gap-2 sm:flex-row">
                      <Select<number>
                        aria-label="选择已有 API Key"
                        className="flex-1"
                        loading={keysLoading}
                        value={selectedExistingKeyID}
                        options={reusableKeys.map((key) => ({
                          value: key.id,
                          label: `${key.name}（${key.key_prefix}）`,
                        }))}
                        placeholder={
                          reusableKeys.length > 0
                            ? '选择要轮换的已有密钥'
                            : '当前所选范围暂无可轮换的已有密钥'
                        }
                        onChange={setSelectedExistingKeyID}
                      />
                      <Popconfirm
                        title="确认轮换 API Key？"
                        description="轮换会立即使旧 Key 失效，依赖旧 Key 的外部 AI 需要同步更新。"
                        okText="确认轮换"
                        cancelText="取消"
                        disabled={!selectedExistingKeyID || Boolean(memoryKey)}
                        onConfirm={() => void rotateKey()}
                      >
                        <Button
                          danger
                          icon={<ReloadOutlined />}
                          loading={keyActionLoading}
                          disabled={!selectedExistingKeyID || Boolean(memoryKey)}
                        >
                          轮换密钥
                        </Button>
                      </Popconfirm>
                    </div>
                  </div>
                </Space>
              )}
            </Space>
          </Card>

          {/* 5 个标准 MCP 工具能力卡片 */}
          <Card
            className="workspace-glass workspace-glass--standard rounded-2xl"
            title="接入后，外部 AI 将获得以下 5 项能力"
          >
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              {MCP_TOOL_CARDS.map((tool) => {
                const enabled = tool.access === 'read' || accessLevel === 'readwrite';
                return (
                  <div
                    key={tool.name}
                    className={`rounded-xl border p-3 transition-opacity ${
                      enabled
                        ? 'border-slate-300/60 bg-slate-500/5'
                        : 'border-dashed border-slate-300/45 opacity-60'
                    }`}
                  >
                    <div className="mb-1 flex items-center justify-between gap-2">
                      <Text strong className="text-xs">
                        {tool.title}
                      </Text>
                      <Tag
                        color={tool.access === 'read' ? 'blue' : enabled ? 'green' : 'default'}
                        className="m-0 text-[10px]"
                      >
                        {tool.access === 'read' ? '只读' : enabled ? '已开启写入' : '需写权限'}
                      </Tag>
                    </div>
                    <code className="block text-[11px] text-blue-600">{tool.name}</code>
                    <Text type="secondary" className="mt-1 block text-xs leading-5">
                      {tool.desc}
                    </Text>
                  </div>
                );
              })}
            </div>
          </Card>
        </div>

        {/* 右栏：多客户端一键复制 + 实测连通 */}
        <div className="space-y-5 xl:col-span-6">
          <Card
            className="workspace-glass workspace-glass--standard rounded-2xl"
            title="2. 一键复制配置并实测连通"
            extra={
              <Button
                icon={<CopyOutlined />}
                type="primary"
                disabled={!generatedConfig}
                onClick={() => void handleCopyConfig()}
              >
                一键复制配置
              </Button>
            }
          >
            <Space direction="vertical" size={16} className="w-full">
              <Tabs
                activeKey={activeClientTab}
                items={CLIENT_TABS.map((tab) => ({
                  key: tab.key,
                  label: tab.label,
                }))}
                onChange={(key) => setActiveClientTab(key as ClientConfigTab)}
              />

              <Text type="secondary" className="text-xs">
                {activeTabMeta.hint}
              </Text>

              {generatedConfig ? (
                <>
                  <Alert
                    showIcon
                    icon={<SafetyCertificateOutlined />}
                    type="warning"
                    message="配置中已自动填入本次专属密钥"
                    description="完整密钥只存在于当前页面内存，不会写入浏览器本地存储或页面地址。"
                  />
                  <pre
                    data-testid="integration-config-preview"
                    className="max-h-[340px] overflow-auto whitespace-pre-wrap break-all rounded-xl bg-slate-950 p-4 text-xs leading-6 text-slate-100"
                  >
                    {generatedConfig}
                  </pre>
                </>
              ) : (
                <div className="rounded-xl border border-dashed border-slate-300/60 px-5 py-10 text-center">
                  <CheckCircleOutlined className="mb-2 text-2xl opacity-45" aria-hidden />
                  <div className="text-sm font-medium">先在左侧选择资料库并生成专属密钥</div>
                  <Text type="secondary" className="mt-1 block text-xs">
                    生成后这里会自动填入完整地址与认证头，一键即可复制使用
                  </Text>
                </div>
              )}

              {/* 高级地址覆写（默认折叠，保持清爽） */}
              <Collapse
                size="small"
                items={[
                  {
                    key: 'endpoints',
                    label: '自定义服务端地址（默认已自动识别）',
                    children: (
                      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                        <label>
                          <Text strong className="text-xs">
                            Public HTTP Base URL
                          </Text>
                          <Input
                            aria-label="Public HTTP Base URL"
                            className="mt-1"
                            value={httpBaseURL}
                            onChange={(event) => setHTTPBaseURL(event.target.value)}
                          />
                        </label>
                        <label>
                          <Text strong className="text-xs">
                            MCP URL
                          </Text>
                          <Input
                            aria-label="MCP URL"
                            className="mt-1"
                            value={mcpURL}
                            onChange={(event) => setMCPURL(event.target.value)}
                          />
                        </label>
                      </div>
                    ),
                  },
                ]}
              />

              {/* 实时连通性测试 */}
              <div className="rounded-xl border border-slate-300/50 p-3.5">
                <div className="mb-2 text-xs font-semibold">实测连通性（真实检索请求）</div>
                <div className="flex flex-col gap-2 sm:flex-row">
                  <Input
                    aria-label="连接测试问题"
                    className="flex-1"
                    value={testQuery}
                    maxLength={4000}
                    placeholder="输入一句测试问题"
                    onChange={(event) => setTestQuery(event.target.value)}
                  />
                  <Button
                    type="primary"
                    icon={<ThunderboltOutlined />}
                    loading={testing}
                    disabled={!memoryKey || !testQuery.trim()}
                    onClick={() => void testConnection()}
                  >
                    测试连通
                  </Button>
                </div>
              </div>

              {connectionResult ? <ConnectionResult result={connectionResult} /> : null}
            </Space>
          </Card>
        </div>
      </div>
    </div>
  );
}
