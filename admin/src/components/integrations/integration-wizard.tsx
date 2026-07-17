'use client';

import {
  ApiOutlined,
  ArrowLeftOutlined,
  ArrowRightOutlined,
  FileTextOutlined,
  KeyOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Popconfirm,
  Radio,
  Select,
  Space,
  Steps,
  Typography,
  message,
} from 'antd';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { useKnowledgeBaseContext } from '@/components/admin/knowledge-base-provider';
import { testIntegrationConnection } from '@/services/integrations/connection';
import {
  createIntegrationAPIKey,
  listIntegrationAPIKeys,
  rotateIntegrationAPIKey,
} from '@/services/integrations/keys';
import type { IntegrationAPIKeyRecord, IntegrationConnectionResult } from '@/types/integration';

import { ConfigPreview } from './config-preview';
import { ConnectionResult } from './connection-result';
import {
  filterReusableIntegrationKeys,
  integrationMethodOptions,
  isExplicitHTTPURL,
  normalizeKnowledgeBaseIDs,
  type IntegrationMethod,
} from './integration.helpers';

const { Paragraph, Text, Title } = Typography;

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

const stepItems = [
  { title: '接入方式' },
  { title: '知识库范围' },
  { title: 'API Key' },
  { title: '配置与测试' },
];

export function IntegrationWizard() {
  const { bases, isLoading, isPermissionDenied } = useKnowledgeBaseContext();
  const [form] = Form.useForm<KeyFormValues>();
  const [step, setStep] = useState(0);
  const [method, setMethod] = useState<IntegrationMethod>();
  const [selectedKBIds, setSelectedKBIds] = useState<number[]>([]);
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

  const reusableKeys = useMemo(
    () => filterReusableIntegrationKeys(keys, selectedKBIds),
    [keys, selectedKBIds]
  );

  const loadKeys = useCallback(async () => {
    setKeysLoading(true);
    try {
      setKeys(await listIntegrationAPIKeys());
    } catch {
      message.error('API Key 列表加载失败，请稍后重试');
      setKeys([]);
    } finally {
      setKeysLoading(false);
    }
  }, []);

  useEffect(() => {
    if (step === 2) {
      void loadKeys();
    }
  }, [loadKeys, step]);

  const goNext = () => {
    if (step === 0 && !method) {
      message.warning('请先选择接入方式');
      return;
    }
    if (step === 1 && selectedKBIds.length === 0) {
      message.warning('请至少选择一个知识库');
      return;
    }
    if (step === 2 && !memoryKey) {
      message.warning('请创建或轮换 API Key，取得一次性明文后继续');
      return;
    }
    setStep((current) => Math.min(3, current + 1));
  };

  const createKey = async (values: KeyFormValues) => {
    if (keyActionInFlightRef.current || memoryKey) {
      return;
    }
    const flowGeneration = flowGenerationRef.current;
    keyActionInFlightRef.current = true;
    setKeyActionLoading(true);
    try {
      const created = await createIntegrationAPIKey({
        name: values.name.trim(),
        app_id: values.app_id.trim(),
        permissions: ['retrieve'],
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
      message.success('API Key 已创建，完整 Key 仅本次可见');
    } catch {
      if (flowGenerationRef.current === flowGeneration) {
        message.error('API Key 创建失败，请检查授权范围后重试');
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
      message.success('API Key 已轮换，旧 Key 已立即失效');
    } catch {
      if (flowGenerationRef.current === flowGeneration) {
        message.error('API Key 轮换失败，请稍后重试');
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
    setStep(0);
    setMethod(undefined);
    setSelectedKBIds([]);
    setKeys([]);
    setSelectedExistingKeyID(undefined);
    setTestQuery('连接测试');
  };

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4 pb-6">
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-start">
        <div>
          <Title level={2} className="mb-1">
            Agent 接入
          </Title>
          <Paragraph type="secondary" className="mb-0">
            选择知识库范围，创建一次性 API Key，并用真实检索请求完成接入验证。
          </Paragraph>
        </div>
        <Space wrap>
          <Link href="/api-keys">
            <Button icon={<ApiOutlined />}>高级 API Key 管理</Button>
          </Link>
          <Link href="/docs/integration">
            <Button icon={<FileTextOutlined />}>接入文档</Button>
          </Link>
        </Space>
      </div>

      <Alert
        showIcon
        type="info"
        message="完整 Key 只保存在当前页面内存"
        description="刷新、离页、重置流程或关闭页面都会丢失完整 Key；已有 Key 无法恢复明文，只能轮换或新建。"
      />

      <Card>
        <Steps current={step} items={stepItems} responsive className="mb-8" />

        {step === 0 ? (
          <Space direction="vertical" size={16} className="w-full">
            <Title level={4}>1. 选择接入方式</Title>
            <Radio.Group
              aria-label="接入方式"
              value={method}
              onChange={(event) => setMethod(event.target.value as IntegrationMethod)}
              className="grid grid-cols-1 gap-3 sm:grid-cols-2"
            >
              {integrationMethodOptions.map((option) => (
                <Radio.Button
                  key={option.value}
                  value={option.value}
                  className="h-auto min-h-20 whitespace-normal rounded-lg p-4"
                >
                  <Text strong>{option.label}</Text>
                  <div className="mt-1 text-xs text-slate-500">{option.description}</div>
                </Radio.Button>
              ))}
            </Radio.Group>
          </Space>
        ) : null}

        {step === 1 ? (
          <Space direction="vertical" size={16} className="w-full">
            <Title level={4}>2. 选择可访问知识库</Title>
            {isPermissionDenied ? (
              <Alert showIcon type="error" message="没有权限读取知识库列表" />
            ) : null}
            <Select<number[]>
              aria-label="选择 Agent 可访问知识库"
              mode="multiple"
              maxCount={10}
              loading={isLoading}
              value={selectedKBIds}
              options={bases.map((base) => ({ label: base.name, value: base.id }))}
              placeholder="选择 1 至 10 个知识库"
              onChange={(ids) => {
                const normalized = normalizeKnowledgeBaseIDs(ids);
                if (normalized.join(',') !== selectedKBIds.join(',')) {
                  clearSecret();
                  setSelectedExistingKeyID(undefined);
                }
                setSelectedKBIds(normalized);
              }}
            />
            <Text type="secondary">
              服务端会把这些 KB 固化为 Key scope，并在每次检索时重新授权。
            </Text>
          </Space>
        ) : null}

        {step === 2 ? (
          <Space direction="vertical" size={20} className="w-full">
            <Title level={4}>3. 创建或轮换 scoped API Key</Title>
            {memoryKey ? (
              <Alert
                showIcon
                type="success"
                message="已取得一次性完整 API Key"
                description={`Key prefix：${memoryKeyPrefix}。返回上一步不会再次创建；继续后可复制配置并测试。`}
              />
            ) : (
              <>
                <Card size="small" title="默认：创建新 Key">
                  <Form<KeyFormValues>
                    form={form}
                    layout="vertical"
                    initialValues={defaultKeyForm}
                    onFinish={(values) => void createKey(values)}
                  >
                    <div className="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
                      <Form.Item
                        name="name"
                        label="Key 名称"
                        rules={[{ required: true, whitespace: true, message: '请输入 Key 名称' }]}
                      >
                        <Input maxLength={80} />
                      </Form.Item>
                      <Form.Item
                        name="app_id"
                        label="App ID"
                        rules={[{ required: true, whitespace: true, message: '请输入 App ID' }]}
                      >
                        <Input maxLength={80} />
                      </Form.Item>
                    </div>
                    <Form.Item
                      name="expires_in"
                      label="有效期（秒，0 表示不设置到期时间）"
                      rules={[{ required: true, message: '请输入有效期' }]}
                    >
                      <InputNumber min={0} precision={0} className="w-full" />
                    </Form.Item>
                    <Button
                      type="primary"
                      htmlType="submit"
                      icon={<KeyOutlined />}
                      loading={keyActionLoading}
                      disabled={Boolean(memoryKey)}
                    >
                      创建 scoped API Key
                    </Button>
                  </Form>
                </Card>

                <Card size="small" title="或者：轮换范围完全一致的 active Key">
                  <Space direction="vertical" size={12} className="w-full">
                    <Select<number>
                      aria-label="选择已有 API Key"
                      loading={keysLoading}
                      value={selectedExistingKeyID}
                      options={reusableKeys.map((key) => ({
                        value: key.id,
                        label: `${key.name}（${key.key_prefix}）`,
                      }))}
                      placeholder={
                        reusableKeys.length > 0
                          ? '选择需要轮换的 Key'
                          : '没有 scope 完全一致的 active Key'
                      }
                      onChange={setSelectedExistingKeyID}
                    />
                    <Popconfirm
                      title="确认轮换 API Key？"
                      description="轮换会立即使旧 Key 失效，依赖旧 Key 的 Agent 将无法继续调用。"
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
                        轮换并获取一次性明文
                      </Button>
                    </Popconfirm>
                  </Space>
                </Card>
              </>
            )}
          </Space>
        ) : null}

        {step === 3 && method ? (
          <Space direction="vertical" size={20} className="w-full">
            <Title level={4}>4. 配置与真实连通测试</Title>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <label>
                <Text strong>Public HTTP Base URL</Text>
                <Input
                  aria-label="Public HTTP Base URL"
                  className="mt-2"
                  value={httpBaseURL}
                  onChange={(event) => setHTTPBaseURL(event.target.value)}
                />
              </label>
              <label>
                <Text strong>MCP URL</Text>
                <Input
                  aria-label="MCP URL"
                  className="mt-2"
                  value={mcpURL}
                  onChange={(event) => setMCPURL(event.target.value)}
                />
              </label>
            </div>
            <Text type="secondary">
              地址来自部署显式配置并用于生成客户端模板；在线测试固定走当前 RAGDeck
              同源代理，避免把一次性 Key 发往未受信地址。
            </Text>
            <ConfigPreview
              method={method}
              httpBaseURL={httpBaseURL}
              mcpURL={mcpURL}
              apiKey={memoryKey}
              kbIds={selectedKBIds}
            />
            <Card size="small" title="真实测试 POST /v1/retrieve">
              <Space direction="vertical" size={12} className="w-full">
                <Input
                  aria-label="连接测试问题"
                  value={testQuery}
                  maxLength={4000}
                  onChange={(event) => setTestQuery(event.target.value)}
                />
                <Button
                  type="primary"
                  loading={testing}
                  disabled={!memoryKey || !testQuery.trim()}
                  onClick={() => void testConnection()}
                >
                  执行真实连通测试
                </Button>
              </Space>
            </Card>
            {connectionResult ? <ConnectionResult result={connectionResult} /> : null}
          </Space>
        ) : null}

        <div className="mt-8 flex flex-col-reverse justify-between gap-3 border-t pt-5 sm:flex-row">
          <Space wrap>
            <Button
              icon={<ArrowLeftOutlined />}
              disabled={step === 0 || testing}
              onClick={() => setStep((current) => Math.max(0, current - 1))}
            >
              上一步
            </Button>
            <Button danger onClick={resetFlow} disabled={testing}>
              重置并清除 Key
            </Button>
          </Space>
          {step < 3 ? (
            <Button type="primary" icon={<ArrowRightOutlined />} onClick={goNext}>
              下一步
            </Button>
          ) : null}
        </div>
      </Card>
    </div>
  );
}
