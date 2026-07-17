'use client';

import { CopyOutlined, SafetyCertificateOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Space, Typography, message } from 'antd';
import { useMemo } from 'react';

import { generateIntegrationConfigs } from '@/services/integrations/config';

import type { IntegrationMethod } from './integration.helpers';

const { Paragraph, Text } = Typography;

interface ConfigPreviewProps {
  method: IntegrationMethod;
  httpBaseURL: string;
  mcpURL: string;
  apiKey: string;
  kbIds: number[];
}

export function ConfigPreview({ method, httpBaseURL, mcpURL, apiKey, kbIds }: ConfigPreviewProps) {
  const config = useMemo(() => {
    if (!apiKey || !httpBaseURL || !mcpURL || kbIds.length === 0) {
      return '';
    }
    return generateIntegrationConfigs({ httpBaseURL, mcpURL, apiKey, kbIds })[method];
  }, [apiKey, httpBaseURL, kbIds, mcpURL, method]);

  const copyConfig = async () => {
    if (!config) {
      return;
    }
    await navigator.clipboard.writeText(config);
    message.success('配置已复制，请妥善保存完整 API Key');
  };

  if (!apiKey) {
    return (
      <Alert
        showIcon
        type="warning"
        message="当前没有一次性明文 Key"
        description="已有 Key 的列表只包含 prefix。请返回上一步轮换或新建 Key 后再生成配置。"
      />
    );
  }

  if (!config) {
    return <Alert showIcon type="warning" message="请先填写有效的 HTTP Base URL 和 MCP URL" />;
  }

  return (
    <Card size="small" title="一次性接入配置">
      <Space direction="vertical" size={12} className="w-full">
        <Alert
          showIcon
          icon={<SafetyCertificateOutlined />}
          type="warning"
          message="配置包含完整 API Key"
          description="完整 Key 只保存在当前页面内存中；完成复制或测试后请重置流程。"
        />
        <pre
          data-testid="integration-config-preview"
          className="max-h-[420px] overflow-auto whitespace-pre-wrap break-all rounded-lg bg-slate-950 p-4 text-xs text-slate-100 sm:text-sm"
        >
          {config}
        </pre>
        <div className="flex flex-col justify-between gap-2 sm:flex-row sm:items-center">
          <Text type="secondary">配置不会写入浏览器存储、URL、日志或埋点。</Text>
          <Button icon={<CopyOutlined />} onClick={() => void copyConfig()}>
            复制配置
          </Button>
        </div>
        <Paragraph type="secondary" className="mb-0">
          生产环境请把 Key 放入服务端 Secret 或环境变量，不要提交到代码仓库。
        </Paragraph>
      </Space>
    </Card>
  );
}
