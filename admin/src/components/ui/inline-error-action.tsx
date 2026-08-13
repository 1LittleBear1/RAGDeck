'use client';

import { Alert, Button, Space, Typography } from 'antd';

import type { ActionableError } from '@/types/workspace';

const { Text } = Typography;

export interface InlineErrorActionProps {
  error: ActionableError;
  onAction?: () => void;
  type?: 'error' | 'warning';
}

/**
 * 统一展示用户可理解的错误原因和下一步动作。
 * 原始异常、堆栈和内部诊断信息应在进入组件前完成安全转换。
 */
export function InlineErrorAction({ error, onAction, type = 'error' }: InlineErrorActionProps) {
  const actionLabel = error.actionLabel ?? (error.retryable ? '重试' : undefined);
  const action =
    actionLabel && onAction ? (
      <Button aria-label={actionLabel} danger={type === 'error'} size="small" onClick={onAction}>
        {actionLabel}
      </Button>
    ) : null;

  return (
    <Alert
      action={action}
      className="w-full"
      description={
        <Space direction="vertical" size={4}>
          <Text>{error.message}</Text>
          {actionLabel && !onAction ? (
            <Text type="secondary" className="text-xs">
              建议操作：{actionLabel}
            </Text>
          ) : null}
        </Space>
      }
      message={error.title}
      role="alert"
      showIcon
      type={type}
    />
  );
}
