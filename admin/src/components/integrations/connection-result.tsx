'use client';

import { CheckCircleOutlined, CloseCircleOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Descriptions, Space, Tag } from 'antd';
import Link from 'next/link';

import type { IntegrationConnectionResult } from '@/types/integration';

import { connectionStatusMeta } from './integration.helpers';

interface ConnectionResultProps {
  result: IntegrationConnectionResult;
}

export function ConnectionResult({ result }: ConnectionResultProps) {
  const meta = connectionStatusMeta[result.status];
  const traceHref = result.request_id
    ? `/retrieval-lab/debug?request_id=${encodeURIComponent(result.request_id)}`
    : '';

  return (
    <Card size="small" title="真实连通测试结果" data-testid="connection-result">
      <Space direction="vertical" size={16} className="w-full">
        <Alert
          showIcon
          type={result.success ? 'success' : 'error'}
          icon={result.success ? <CheckCircleOutlined /> : <CloseCircleOutlined />}
          message={meta.title}
          description={result.error_message || meta.description}
        />
        <Descriptions bordered size="small" column={1}>
          <Descriptions.Item label="状态">
            <Tag color={meta.color}>{result.status}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label="Request ID">
            {result.request_id || '本次失败未生成服务端 Request ID'}
          </Descriptions.Item>
          <Descriptions.Item label="可访问知识库">
            {result.accessible_kb_ids.length > 0
              ? result.accessible_kb_ids.map((id) => <Tag key={id}>{id}</Tag>)
              : '无'}
          </Descriptions.Item>
          <Descriptions.Item label="耗时">{result.latency_ms} ms</Descriptions.Item>
          {!result.success ? (
            <Descriptions.Item label="错误码">
              {result.error_code || result.status}
            </Descriptions.Item>
          ) : null}
        </Descriptions>
        {traceHref ? (
          <Link href={traceHref}>
            <Button type="link" className="px-0">
              查看本次检索 Trace
            </Button>
          </Link>
        ) : null}
      </Space>
    </Card>
  );
}
