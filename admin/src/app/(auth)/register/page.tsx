'use client';

import Link from 'next/link';
import { useState } from 'react';
import { useRouter } from 'next/navigation';
import { Alert, Button, Form, Input, Space, Typography } from 'antd';
import { AuthShell } from '@/components/auth/auth-shell';
import { getErrorMessage } from '@/services/api/errors';
import { useAuth } from '@/services/auth/store';
import type { RegisterPayload } from '@/types/auth';

const { Text } = Typography;

export default function RegisterPage() {
  const router = useRouter();
  const { register } = useAuth();
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (values: RegisterPayload) => {
    try {
      setSubmitting(true);
      setError(null);
      await register(values);
      router.replace('/login?registered=1');
    } catch (submitError) {
      setError(getErrorMessage(submitError, '注册失败，请检查输入信息后重试。'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthShell
      backgroundImageUrl="/theme/login-anime.webp"
      title="创建你的空间"
      description="注册后即可创建自己的资料库并开始问答。"
    >
      <Space direction="vertical" size={16} className="w-full">
        {error ? <Alert type="error" showIcon message={error} /> : null}

        <Form<RegisterPayload> layout="vertical" onFinish={(values) => void handleSubmit(values)}>
          <Form.Item
            label="昵称"
            name="name"
            rules={[{ required: true, message: '请输入你的昵称' }]}
          >
            <Input size="large" placeholder="你的称呼" autoComplete="name" />
          </Form.Item>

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
            label="空间名称"
            name="tenant_name"
            rules={[{ required: true, message: '请输入空间或团队名称' }]}
          >
            <Input size="large" placeholder="例如：我的知识空间" />
          </Form.Item>

          <Form.Item
            label="密码"
            name="password"
            rules={[
              { required: true, message: '请输入密码' },
              { min: 12, message: '密码至少需要 12 位字符' },
            ]}
            extra="请设置至少 12 位包含字母与数字的组合"
          >
            <Input.Password size="large" placeholder="设置登录密码" autoComplete="new-password" />
          </Form.Item>

          <Button
            block
            type="primary"
            htmlType="submit"
            size="large"
            loading={submitting}
            className="mt-1"
          >
            立即注册
          </Button>
        </Form>

        <div className="text-center text-sm">
          <Text type="secondary">
            已经有账号？
            <Link href="/login" className="ml-1 font-medium">
              返回登录
            </Link>
          </Text>
        </div>
      </Space>
    </AuthShell>
  );
}
