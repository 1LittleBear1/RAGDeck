'use client';

import { ExperimentOutlined, SafetyCertificateOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Space, Typography } from 'antd';
import Link from 'next/link';

const { Paragraph, Text, Title } = Typography;

export function ChatContractPending() {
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
                知识问答
              </Title>
              <Paragraph type="secondary" style={{ marginBottom: 0 }}>
                回答、流式事件、引用与拒答行为仍在冻结中，当前页面不会生成或拼接自然语言答案。
              </Paragraph>
            </div>
          </div>

          <Alert
            type="warning"
            showIcon
            message="知识问答契约尚未通过 L7 Gate"
            description="在前后端完成契约评审和真实环境验证前，知识问答保持受控关闭，避免把检索片段误呈现为可信回答。"
          />

          <div className="rounded-xl border border-slate-200 bg-slate-50 p-4">
            <Space direction="vertical" size={6}>
              <Text strong>当前可用：检索证据预览</Text>
              <Text type="secondary">
                检索实验室会展示真实检索结果，用于核对知识库中的证据；它不代表模型回答，也不表示问答契约已就绪。
              </Text>
            </Space>
          </div>

          <Link href="/retrieval-lab">
            <Button type="primary" icon={<ExperimentOutlined />}>
              前往检索证据预览
            </Button>
          </Link>
        </Space>
      </Card>
    </div>
  );
}
