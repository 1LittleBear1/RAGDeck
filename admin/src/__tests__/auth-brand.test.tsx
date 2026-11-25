import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';

import { AuthShell } from '@/components/auth/auth-shell';
import { DEFAULT_THEME_PREFERENCES } from '@/config/workspace-theme';
import { useThemeStore } from '@/services/theme/theme-store';

describe('AuthShell 电影海报单侧构图与自然文案', () => {
  beforeEach(() => {
    window.localStorage.clear();
    useThemeStore.setState({
      preferences: { ...DEFAULT_THEME_PREFERENCES },
      customPhotos: [],
      analyzedMetrics: {},
      zenPeek: false,
      hydrated: true,
    });
  });

  it('以自然中文表达核心价值并避免工程术语文案', () => {
    render(
      <AuthShell title="欢迎回来" description="登录后即可直接提问、管理资料库与连接外部 AI。">
        <label htmlFor="email">邮箱</label>
        <input id="email" />
        <button type="button">登 录</button>
      </AuthShell>
    );

    expect(
      screen.getByRole('heading', {
        name: '把你的文档，变成随时查得准的 AI 知识大脑',
        level: 1,
      })
    ).toBeInTheDocument();
    expect(screen.queryByText(/RetrievalOps/)).not.toBeInTheDocument();
    expect(screen.getByText('原文溯源问答')).toBeInTheDocument();
    expect(screen.getByText('多资料库管理')).toBeInTheDocument();
    expect(screen.getByText('一键接入外部 AI')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '欢迎回来', level: 2 })).toBeInTheDocument();
    expect(screen.getByLabelText('邮箱')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '登 录' })).toBeInTheDocument();
  });

  it('在语义 main 中按品牌标语区与单侧表单卡组织内容', () => {
    render(
      <AuthShell title="创建你的空间" description="注册后即可创建自己的资料库并开始问答。">
        <button type="button">立即注册</button>
      </AuthShell>
    );

    const main = screen.getByRole('main');
    expect(main).toHaveClass('auth-scene', 'auth-scene--cinema');
    expect(main).toContainElement(
      screen.getByRole('region', { name: '把你的文档，变成随时查得准的 AI 知识大脑' })
    );
    expect(main).toContainElement(screen.getByRole('region', { name: '创建你的空间' }));
  });

  it('默认启用全屏柔焦写真背景，并提供右上角主题切换与赏图入口', () => {
    render(
      <AuthShell
        backgroundImageUrl="/theme/login-anime.webp"
        title="欢迎回来"
        description="登录后即可开始使用"
      >
        <button type="button">登 录</button>
      </AuthShell>
    );

    const bg = screen.getByTestId('login-photo-background');
    expect(bg).toHaveAttribute('data-image-url', '/theme/login-anime.webp');
    expect(bg).toHaveAttribute('data-theme-mode', 'photo');
    expect(screen.getByRole('button', { name: '主题与背景' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '赏图模式' }));
    expect(screen.getByTestId('login-photo-background')).toHaveAttribute('data-zen-peek', 'true');
  });

  it('在登录页切换纯净白或极客暗夜主题时实时响应背景模式', () => {
    useThemeStore.getState().setMode('dark');

    render(
      <AuthShell title="欢迎回来" description="登录后即可开始使用">
        <button type="button">登 录</button>
      </AuthShell>
    );

    const bg = screen.getByTestId('login-photo-background');
    expect(bg).toHaveAttribute('data-theme-mode', 'dark');
    expect(bg).toHaveAttribute('data-glass-tone', 'dark');
    expect(screen.getByRole('button', { name: '赏图模式' })).toBeDisabled();
  });
});
