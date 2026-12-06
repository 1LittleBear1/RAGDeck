import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { UserModelSettingsPage } from '@/components/admin/user-model-settings-page';

describe('模型与偏好设置页面', () => {
  it('极简展示对话/向量/重排三大生效槽位，且彻底隐藏 Pi Agent 诊断区块', () => {
    render(<UserModelSettingsPage />);

    expect(screen.getByRole('heading', { name: '模型与偏好设置' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '当前生效模型' })).toBeInTheDocument();
    expect(screen.getByText('对话模型 (LLM)')).toBeInTheDocument();
    expect(screen.getByText('向量模型 (Embedding)')).toBeInTheDocument();
    expect(screen.getByText('重排模型 (Rerank)')).toBeInTheDocument();

    // 确认三个默认生效模型正确回显名称与模型标识
    expect(screen.getByText('DeepSeek 日常对话 · deepseek-flash')).toBeInTheDocument();
    expect(screen.getByText('BGE-M3 向量主力 · BAAI/bge-m3')).toBeInTheDocument();
    expect(screen.getByText('BGE 重排精排 · BAAI/bge-reranker-v2-m3')).toBeInTheDocument();

    // 确认 Pi Agent 诊断区块已彻底移除
    expect(screen.queryByText('智能检索诊断设置')).not.toBeInTheDocument();
    expect(screen.queryByText('什么是回答规则？')).not.toBeInTheDocument();
  });

  it('支持按类型筛选模型并打开供应商密钥抽屉', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByText('向量 Embedding (1)'));
    expect(screen.getByText('BGE-M3 向量主力')).toBeInTheDocument();
    expect(screen.queryByText('DeepSeek 日常对话')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /供应商密钥/ }));
    expect(await screen.findByText('DeepSeek 主账号')).toBeInTheDocument();
    expect(screen.getByText('sk-••••a92c')).toBeInTheDocument();
  });

  it('添加模型弹窗支持切换类型、复用已有供应商及展开高级参数', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getAllByRole('button', { name: /添加模型/ })[0]);
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByText('复用已有供应商')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '保存并测试连通' })).toBeInTheDocument();

    // 展开高级参数并切到向量/重排类型核对专属配置
    fireEvent.click(screen.getByText(/高级参数/));
    fireEvent.click(screen.getByRole('radio', { name: '向量模型 (Embedding)' }));
    await waitFor(() => expect(screen.getByText('向量维度')).toBeInTheDocument());

    fireEvent.click(screen.getByRole('radio', { name: '重排模型 (Rerank)' }));
    await waitFor(() => expect(screen.getByText('默认保留条数（Top N）')).toBeInTheDocument());
  });

  it('保留外观与背景图库和账号与安全 Tab 切换能力', async () => {
    render(<UserModelSettingsPage />);

    fireEvent.click(screen.getByRole('tab', { name: /外观与背景图库/ }));
    expect(await screen.findByText('默认视觉主题')).toBeInTheDocument();
    expect(screen.getByText('玻璃态与背景参数')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('tab', { name: /账号与安全/ }));
    expect(await screen.findByText('修改登录密码')).toBeInTheDocument();
  });
});
