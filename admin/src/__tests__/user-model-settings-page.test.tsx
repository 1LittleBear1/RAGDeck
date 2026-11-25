import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { UserModelSettingsPage } from '@/components/admin/user-model-settings-page';

describe('模型与偏好设置页面', () => {
  it('按对话模型、资料理解模型、精准排序模型分类展示并正确回显默认模型', () => {
    render(<UserModelSettingsPage />);

    expect(screen.getByRole('heading', { name: '模型与偏好设置' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '对话模型' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '资料理解模型' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '精准排序模型（可选）' })).toBeInTheDocument();
    expect(screen.getByText('日常问答默认模型')).toBeInTheDocument();
    // 确认三个默认模型下拉框正确回显已选模型名称而非空白
    expect(screen.getByText('日常问答 · deepseek-chat')).toBeInTheDocument();
    expect(screen.getByText('资料理解主力 · text-embedding-3-large')).toBeInTheDocument();
    expect(screen.getByText('精准排序 · jina-reranker-v2-base-multilingual')).toBeInTheDocument();
  });

  it('资料理解模型弹窗展示向量维度配置', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('button', { name: '添加资料理解模型' }));

    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('向量维度')).toBeInTheDocument();
  });

  it('精准排序模型弹窗展示 Top N 配置', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('button', { name: '添加精准排序模型' }));

    await waitFor(() => expect(screen.getByText('默认保留条数（Top N）')).toBeInTheDocument());
  });

  it('支持切换外观与背景图库和账号与安全 Tab，并保留通俗诊断说明', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('button', { name: '什么是回答规则？' }));
    expect(await screen.findByText('回答规则就是给诊断助手的工作说明书')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('radio', { name: /允许多轮分析/ }));
    expect(screen.getByLabelText('最多分析轮数')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('tab', { name: /外观与背景图库/ }));
    expect(await screen.findByText('默认视觉主题')).toBeInTheDocument();
    expect(screen.getByText('玻璃态与背景参数')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('tab', { name: /账号与安全/ }));
    expect(await screen.findByText('修改登录密码')).toBeInTheDocument();
  });
});
