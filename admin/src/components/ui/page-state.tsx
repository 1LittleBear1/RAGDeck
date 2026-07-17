'use client';

import { Empty, Result, Skeleton, Space, Typography } from 'antd';
import type { ReactNode } from 'react';

import type { ActionableError, PageStatus } from '@/types/workspace';

import { InlineErrorAction } from './inline-error-action';

const { Paragraph, Text } = Typography;

export interface PageStateProps {
  status: PageStatus;
  children?: ReactNode;
  title?: string;
  description?: ReactNode;
  action?: ReactNode;
  error?: ActionableError;
  onErrorAction?: () => void;
  loadingRows?: number;
  className?: string;
}

const fallbackError: ActionableError = {
  category: 'server_error',
  title: '暂时无法加载',
  message: '服务暂时不可用，请稍后重试。',
  actionLabel: '重试',
  retryable: true,
};

/**
 * 页面级状态边界。partial 状态会保留已经成功加载的内容，
 * 避免后台刷新或局部失败时把可用内容清空。
 */
export function PageState({
  status,
  children,
  title,
  description,
  action,
  error,
  onErrorAction,
  loadingRows = 5,
  className = '',
}: PageStateProps) {
  const containerClassName = `w-full ${className}`.trim();

  if (status === 'loading') {
    return (
      <div
        aria-label={title ?? '页面加载中'}
        aria-live="polite"
        className={`${containerClassName} rounded-xl bg-white p-5`}
        role="status"
      >
        <Skeleton active paragraph={{ rows: loadingRows }} title />
      </div>
    );
  }

  if (status === 'partial') {
    const partialError: ActionableError = error ?? {
      category: 'unknown',
      title: title ?? '部分内容暂时不可用',
      message:
        typeof description === 'string'
          ? description
          : '已保留成功加载的内容，你可以重试未完成的部分。',
      actionLabel: onErrorAction ? '重试' : undefined,
      retryable: Boolean(onErrorAction),
    };

    return (
      <Space className={containerClassName} direction="vertical" size={16}>
        <InlineErrorAction error={partialError} onAction={onErrorAction} type="warning" />
        {children}
      </Space>
    );
  }

  if (status === 'error') {
    return (
      <div className={containerClassName}>
        <InlineErrorAction error={error ?? fallbackError} onAction={onErrorAction} />
      </div>
    );
  }

  if (status === 'forbidden') {
    return (
      <Result
        className={containerClassName}
        status="403"
        title={title ?? '无权访问'}
        subTitle={description ?? '你没有访问当前内容的权限，请联系管理员确认授权。'}
        extra={action}
      />
    );
  }

  if (status === 'empty') {
    return (
      <Empty
        className={`${containerClassName} py-10`}
        image={Empty.PRESENTED_IMAGE_SIMPLE}
        description={
          <Space direction="vertical" size={8}>
            <Text strong>{title ?? '暂无内容'}</Text>
            <Paragraph className="mb-0 max-w-lg text-sm text-slate-500">
              {description ?? '当前还没有可展示的内容，请完成下一步操作。'}
            </Paragraph>
            {action}
          </Space>
        }
      />
    );
  }

  if (children !== undefined && children !== null) {
    return <div className={containerClassName}>{children}</div>;
  }

  return (
    <Empty
      className={`${containerClassName} py-10`}
      image={Empty.PRESENTED_IMAGE_SIMPLE}
      description={
        <Space direction="vertical" size={8}>
          <Text strong>{title ?? '准备开始'}</Text>
          <Paragraph className="mb-0 max-w-lg text-sm text-slate-500">
            {description ?? '请选择一项操作开始。'}
          </Paragraph>
          {action}
        </Space>
      }
    />
  );
}
