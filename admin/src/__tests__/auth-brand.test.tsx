import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { AuthShell } from '@/components/auth/auth-shell';

describe('AuthShell 品牌表达', () => {
  it('表达知识资产、RetrievalOps 和登录后的核心闭环', () => {
    render(
      <AuthShell title="登录 RAGDeck" description="进入工作台">
        <label htmlFor="email">邮箱</label>
        <input id="email" />
        <button type="button">登录</button>
      </AuthShell>
    );

    expect(
      screen.getByRole('heading', { name: '让企业知识从资料变成可信答案', level: 1 })
    ).toBeInTheDocument();
    expect(screen.getByText(/知识资产管理与 RetrievalOps/)).toBeInTheDocument();
    expect(screen.getByText('建库与入库')).toBeInTheDocument();
    expect(screen.getByText('问答与引用')).toBeInTheDocument();
    expect(screen.getAllByText('Agent 接入').length).toBeGreaterThan(0);
    expect(screen.getByText('高级 RetrievalOps')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '登录 RAGDeck', level: 2 })).toBeInTheDocument();
    expect(screen.getByLabelText('邮箱')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '登录' })).toBeInTheDocument();
  });

  it('在语义 main 中按品牌区和表单区组织内容', () => {
    render(
      <AuthShell title="创建账号" description="创建工作区">
        <button type="button">提交</button>
      </AuthShell>
    );

    const main = screen.getByRole('main');
    expect(main).toContainElement(
      screen.getByRole('region', { name: '让企业知识从资料变成可信答案' })
    );
    expect(main).toContainElement(screen.getByRole('region', { name: '创建账号' }));
  });

  it('按需启用登录页动漫背景且不改变表单语义', () => {
    render(
      <AuthShell
        backgroundImageUrl="/theme/login-anime.webp"
        title="登录 RAGDeck"
        description="进入工作台"
      >
        <button type="button">登录</button>
      </AuthShell>
    );

    expect(screen.getByTestId('login-photo-background')).toHaveAttribute(
      'data-image-url',
      '/theme/login-anime.webp'
    );
    expect(screen.getByRole('region', { name: '登录 RAGDeck' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '登录' })).toBeInTheDocument();
  });
  it('为照片登录页提供动效场景容器', () => {
    render(
      <AuthShell backgroundImageUrl="/theme/login-anime.webp" title="Login" description="Welcome">
        <button type="button">Submit</button>
      </AuthShell>
    );

    expect(screen.getByRole('main').firstElementChild).toHaveClass(
      'auth-scene',
      'auth-scene--subject-safe'
    );
  });
});
