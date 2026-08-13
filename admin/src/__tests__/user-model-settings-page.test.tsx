import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { UserModelSettingsPage } from '@/components/admin/user-model-settings-page';

describe('用户模型配置页面', () => {
  it('按 LLM、Embedding 和 Rerank 展示模型类型', () => {
    render(<UserModelSettingsPage />);

    expect(screen.getByRole('heading', { name: '我的模型' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'LLM' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Embedding' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Rerank' })).toBeInTheDocument();
    expect(screen.getByText('供应商凭据与模型配置分离')).toBeInTheDocument();
    expect(screen.getByText('Pi Agent · 检索诊断设置')).toBeInTheDocument();
    expect(screen.getByText('知识问答运行模型')).toBeInTheDocument();
    expect(screen.getAllByLabelText('知识问答回答模型').length).toBeGreaterThan(0);
    expect(screen.getAllByLabelText('知识问答 Embedding 模型').length).toBeGreaterThan(0);
    expect(screen.getAllByLabelText('知识问答 Rerank 模型').length).toBeGreaterThan(0);
    expect(screen.getAllByLabelText('Pi Agent 主模型').length).toBeGreaterThan(0);
    expect(screen.getAllByLabelText('Pi Agent 备用模型').length).toBeGreaterThan(0);
    expect(screen.getByText('知识问答生成')).toBeInTheDocument();
    expect(screen.getByText('Pi Agent · 检索诊断')).toBeInTheDocument();
  });

  it('Embedding 类型展示向量维度配置', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('button', { name: '添加 Embedding 模型' }));

    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('向量维度')).toBeInTheDocument();
    expect(screen.getByText(/Milvus Collection Schema/)).toBeInTheDocument();
  });

  it('Rerank 类型展示 Top N 配置', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('button', { name: '添加 Rerank 模型' }));

    await waitFor(() => expect(screen.getByText('默认返回数量 Top N')).toBeInTheDocument());
  });

  it('用通俗说明解释回答规则并支持多轮分析设置', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('button', { name: '这是什么？' }));
    expect(await screen.findByText('回答规则就是给 Agent 的工作说明书')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('radio', { name: /允许多轮分析/ }));
    expect(screen.getByLabelText('最多分析轮数')).toBeInTheDocument();
  });
});
