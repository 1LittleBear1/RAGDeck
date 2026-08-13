'use client';

import { FileSearchOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Space, Typography } from 'antd';

const { Paragraph, Text } = Typography;

export interface RefusalCardProps {
  onRetry?: () => void;
}

export function RefusalCard({ onRetry }: RefusalCardProps) {
  return (
    <Card className="border-amber-200 bg-amber-50">
      <Space direction="vertical" size={12} className="w-full">
        <Alert
          showIcon
          type="warning"
          message="当前知识库证据不足"
          description="系统没有找到足以支持可靠回答的证据，因此没有生成正文或引用。"
        />
        <Paragraph className="mb-0">
          可以换一种更具体的问法，或先确认相关资料已经上传并完成处理。
        </Paragraph>
        {onRetry ? (
          <Button icon={<FileSearchOutlined />} onClick={onRetry}>
            基于同一问题重新生成
          </Button>
        ) : null}
        <Text type="secondary">证据不足是正常拒答，不代表系统发生故障。</Text>
      </Space>
    </Card>
  );
}
