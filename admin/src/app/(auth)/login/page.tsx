'use client';

import Link from 'next/link';
import { useMemo, useState } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { Alert, Button, Form, Input, Space, Typography } from 'antd';
import { AuthShell } from '@/components/auth/auth-shell';
import { getErrorMessage } from '@/services/api/errors';
import { useAuth } from '@/services/auth/store';
import type { LoginPayload } from '@/types/auth';

const { Paragraph, Text } = Typography;

export default function LoginPage() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { login } = useAuth();
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const noticeMessage = useMemo(() => {
    if (searchParams.get('registered') === '1') {
      return '注册成功，请使用刚创建的邮箱和密码登录。';
    }
    if (searchParams.get('passwordChanged') === '1') {
      return '密码已更新，请使用新密码重新登录。';
    }
    return null;
  }, [searchParams]);

  const handleSubmit = async (values: LoginPayload) => {
    try {
      setSubmitting(true);
      setError(null);
      await login(values);
      const next = searchParams.get('next');
      router.replace(next || '/dashboard');
    } catch (submitError) {
      setError(getErrorMessage(submitError, '登录失败，请检查邮箱和密码后重试。'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthShell
      backgroundImageUrl="/theme/login-anime.webp"
      title="登录 RAGDeck"
      description="进入你的知识资产工作台与 RetrievalOps 控制台。"
    >
      <Space direction="vertical" size={20} className="w-full">
        {noticeMessage ? <Alert type="success" showIcon message={noticeMessage} /> : null}
        {error ? <Alert type="error" showIcon message={error} /> : null}

        <Form<LoginPayload> layout="vertical" onFinish={(values) => void handleSubmit(values)}>
          <Form.Item
            label="邮箱"
            name="email"
            rules={[
              { required: true, message: '请输入邮箱地址' },
              { type: 'email', message: '请输入有效的邮箱地址' },
            ]}
          >
            <Input size="large" placeholder="owner@example.com" autoComplete="email" />
          </Form.Item>

          <Form.Item
            label="密码"
            name="password"
            rules={[{ required: true, message: '请输入密码' }]}
          >
            <Input.Password size="large" placeholder="请输入密码" autoComplete="current-password" />
          </Form.Item>

          <Button block type="primary" htmlType="submit" size="large" loading={submitting}>
            登录并进入工作台
          </Button>
        </Form>

        <div className="rounded-2xl border border-slate-200 bg-slate-50 px-4 py-3">
          <Paragraph className="mb-1 text-sm text-slate-700">
            登录后可创建知识库、提交资料入库、进行带引用的知识问答，并配置 Agent 接入。
          </Paragraph>
          <Text type="secondary">高级检索调试、评测与治理能力仍可在专业模式中使用。</Text>
        </div>

        <Text type="secondary">
          还没有账号？<Link href="/register">创建组织管理员账号</Link>
        </Text>
      </Space>
    </AuthShell>
  );
}
