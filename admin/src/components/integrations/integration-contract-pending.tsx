'use client';

import { ApiOutlined, FileTextOutlined, SafetyCertificateOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Space, Typography } from 'antd';
import Link from 'next/link';

const { Paragraph, Text, Title } = Typography;

export function IntegrationContractPending() {
  return (
    <div className="mx-auto max-w-3xl py-4">
      <Card>
        <Space direction="vertical" size={20} className="w-full">
          <div className="flex items-start gap-4">
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-amber-50 text-xl text-amber-600">
              <SafetyCertificateOutlined />
            </div>
            <div>
              <Title level={2} style={{ marginBottom: 8 }}>
                Agent 接入
              </Title>
              <Paragraph type="secondary" style={{ marginBottom: 0 }}>
                API Key 权限、知识库授权、配置生成与连通测试契约仍在冻结中。
              </Paragraph>
            </div>
          </div>

          <Alert
            type="warning"
            showIcon
            message="Agent 接入契约尚未通过 L10 Gate"
            description="在契约评审和真实连通验证完成前，本页不会执行模拟测试，也不会展示伪造的接入成功结果。"
          />

          <div className="rounded-xl border border-slate-200 bg-slate-50 p-4">
            <Space direction="vertical" size={6}>
              <Text strong>当前可用：密钥管理与接入文档</Text>
              <Text type="secondary">
                你仍可通过现有专业页面管理 API
                密钥，并查阅已发布的接入说明；页面中的示例不等同于已完成连通验证。
              </Text>
            </Space>
          </div>

          <Space wrap>
            <Link href="/api-keys">
              <Button type="primary" icon={<ApiOutlined />}>
                管理 API Key
              </Button>
            </Link>
            <Link href="/docs/integration">
              <Button icon={<FileTextOutlined />}>查看接入文档</Button>
            </Link>
          </Space>
        </Space>
      </Card>
    </div>
  );
}
