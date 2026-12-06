'use client';

import Link from 'next/link';
import { useMemo, useState } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { Alert, Button, Form, Input, Space, Typography } from 'antd';
import { AuthShell } from '@/components/auth/auth-shell';
import { getErrorMessage } from '@/services/api/errors';
import { useAuth } from '@/services/auth/store';
import type { LoginPayload } from '@/types/auth';

const { Text } = Typography;

export default function LoginPage() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { login } = useAuth();
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const noticeMessage = useMemo(() => {
    if (searchParams.get('registered') === '1') {
      return '注册成功，请使用刚才的邮箱和密码登录。';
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
      router.replace(next || '/chat');
    } catch (submitError) {
      setError(getErrorMessage(submitError, '登录失败，请检查邮箱和密码后重试。'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthShell
      backgroundImageUrl="/theme/login-anime.webp"
      title="欢迎回来"
      description="登录后即可直接提问、管理资料库与连接外部 AI。"
    >
      <Space direction="vertical" size={18} className="w-full">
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
            <Input size="large" placeholder="you@example.com" autoComplete="email" />
          </Form.Item>

          <Form.Item
            label="密码"
            name="password"
            rules={[{ required: true, message: '请输入密码' }]}
          >
            <Input.Password size="large" placeholder="请输入密码" autoComplete="current-password" />
          </Form.Item>

          <Button
            block
            type="primary"
            htmlType="submit"
            size="large"
            loading={submitting}
            className="mt-1"
          >
            登 录
          </Button>
        </Form>

        <div className="text-center text-sm">
          <Text type="secondary">
            还没有账号？
            <Link href="/register" className="ml-1 font-medium">
              立即注册
            </Link>
          </Text>
        </div>
      </Space>
    </AuthShell>
  );
}
