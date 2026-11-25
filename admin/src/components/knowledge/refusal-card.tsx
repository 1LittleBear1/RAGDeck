'use client';

import { FileSearchOutlined, FolderOpenOutlined, ThunderboltOutlined } from '@ant-design/icons';
import { Button, Card, Space, Typography } from 'antd';
import Link from 'next/link';

const { Paragraph, Text } = Typography;

export interface RefusalCardProps {
  onRetry?: () => void;
  onRetryDeep?: () => void;
}

/**
 * 温和清晰的证据不足拒答卡片，引导用户调整资料范围或切换深度研读重试。
 */
export function RefusalCard({ onRetry, onRetryDeep }: RefusalCardProps) {
  return (
    <Card className="border-amber-200/80 bg-amber-500/10">
      <Space direction="vertical" size={12} className="w-full">
        <div>
          <Text strong className="text-base">
            在选中的资料里没找到可靠依据
          </Text>
          <Paragraph type="secondary" className="mb-0 mt-1 text-sm">
            为了不瞎编答案，系统没有直接生成结论。你可以换个资料库、换种问法，或用深度研读模式再试一次。
          </Paragraph>
        </div>

        <Space wrap size={8}>
          {onRetry ? (
            <Button icon={<FileSearchOutlined />} onClick={onRetry}>
              重新查一次
            </Button>
          ) : null}
          {onRetryDeep ? (
            <Button icon={<ThunderboltOutlined />} type="primary" onClick={onRetryDeep}>
              切换深度研读重试
            </Button>
          ) : null}
          <Link href="/knowledge-bases">
            <Button icon={<FolderOpenOutlined />}>去查看资料库</Button>
          </Link>
        </Space>
      </Space>
    </Card>
  );
}
