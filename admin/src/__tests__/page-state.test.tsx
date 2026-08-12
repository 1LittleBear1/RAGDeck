import { fireEvent, render, screen } from '@testing-library/react';
import { Button } from 'antd';
import { describe, expect, it, vi } from 'vitest';

import { InlineErrorAction } from '@/components/ui/inline-error-action';
import { PageState } from '@/components/ui/page-state';
import type { ActionableError } from '@/types/workspace';

const retryableError: ActionableError = {
  category: 'network',
  title: '知识库加载失败',
  message: '网络连接已中断。',
  actionLabel: '重新加载',
  retryable: true,
};

describe('PageState', () => {
  it('展示 initial 状态的引导信息', () => {
    render(<PageState status="initial" title="选择知识库" description="选择后即可查看资料。" />);

    expect(screen.getByText('选择知识库')).toBeInTheDocument();
    expect(screen.getByText('选择后即可查看资料。')).toBeInTheDocument();
  });

  it('展示 loading 状态且提供可访问名称', () => {
    render(<PageState status="loading" title="正在加载知识库" />);

    expect(screen.getByRole('status', { name: '正在加载知识库' })).toBeInTheDocument();
  });

  it('展示 empty 状态的原因、建议和主要行动', () => {
    render(
      <PageState
        status="empty"
        title="还没有知识库"
        description="创建知识库后即可上传资料。"
        action={<Button>创建知识库</Button>}
      />
    );

    expect(screen.getByText('还没有知识库')).toBeInTheDocument();
    expect(screen.getByText('创建知识库后即可上传资料。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建知识库' })).toBeInTheDocument();
  });

  it('展示 partial 状态时保留已加载内容并允许重试', () => {
    const onRetry = vi.fn();

    render(
      <PageState status="partial" error={retryableError} onErrorAction={onRetry}>
        <section>已加载的知识库</section>
      </PageState>
    );

    expect(screen.getByText('已加载的知识库')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('知识库加载失败');
    fireEvent.click(screen.getByRole('button', { name: '重新加载' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('展示 error 状态和可执行的恢复动作', () => {
    const onRetry = vi.fn();

    render(<PageState status="error" error={retryableError} onErrorAction={onRetry} />);

    expect(screen.getByRole('alert')).toHaveTextContent('网络连接已中断。');
    fireEvent.click(screen.getByRole('button', { name: '重新加载' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('展示 forbidden 状态及返回行动', () => {
    render(
      <PageState
        status="forbidden"
        description="当前账号没有该知识库的访问权限。"
        action={<Button>返回知识库</Button>}
      />
    );

    expect(screen.getByText('无权访问')).toBeInTheDocument();
    expect(screen.getByText('当前账号没有该知识库的访问权限。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '返回知识库' })).toBeInTheDocument();
  });
});

describe('InlineErrorAction', () => {
  it('retryable 错误缺少动作文案时使用默认重试操作', () => {
    const onRetry = vi.fn();

    render(
      <InlineErrorAction
        error={{
          category: 'timeout',
          title: '请求超时',
          message: '服务未在规定时间内响应。',
          retryable: true,
        }}
        onAction={onRetry}
      />
    );

    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('无执行回调时仍展示建议动作但不渲染无效按钮', () => {
    render(<InlineErrorAction error={retryableError} />);

    expect(screen.queryByRole('button', { name: '重新加载' })).not.toBeInTheDocument();
    expect(screen.getByText('建议操作：重新加载')).toBeInTheDocument();
  });
});
