'use client';

import { useState } from 'react';
import { LockOutlined, LogoutOutlined, UserOutlined } from '@ant-design/icons';
import {
  Avatar,
  Button,
  Card,
  Col,
  Descriptions,
  Form,
  Input,
  Row,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import { useOptionalAuth } from '@/services/auth/store';

const { Text } = Typography;

/**
 * 「账号与安全」面板：展示当前登录账号信息，支持修改密码与退出登录。
 */
export function AccountSecurityPanel() {
  const auth = useOptionalAuth();
  const [passwordForm] = Form.useForm<{
    old_password: string;
    new_password: string;
    confirm_password: string;
  }>();
  const [updating, setUpdating] = useState(false);

  const user = auth?.user;

  const handleChangePassword = async (values: {
    old_password: string;
    new_password: string;
    confirm_password: string;
  }) => {
    if (!auth) {
      message.info('预览模式下不执行真实密码修改');
      return;
    }
    setUpdating(true);
    try {
      await auth.changePassword({
        old_password: values.old_password,
        new_password: values.new_password,
      });
      message.success('密码修改成功，请使用新密码重新登录');
      passwordForm.resetFields();
      auth.logout({ redirectTo: '/login?passwordChanged=1', silent: false });
    } catch {
      message.error('修改密码失败，请确认当前密码正确且新密码符合强度要求');
    } finally {
      setUpdating(false);
    }
  };

  return (
    <Row gutter={[20, 20]}>
      <Col xs={24} lg={11}>
        <Card
          className="workspace-glass workspace-glass--standard h-full rounded-2xl"
          title="当前账号"
        >
          <Space direction="vertical" size={18} className="w-full">
            <div className="flex items-center gap-3.5">
              <Avatar size={48} icon={<UserOutlined />} className="bg-indigo-600">
                {user?.name ? user.name.slice(0, 1).toUpperCase() : null}
              </Avatar>
              <div>
                <div className="text-base font-semibold">{user?.name || '预览体验账号'}</div>
                <Text type="secondary" className="text-sm">
                  {user?.email || 'preview@ragdeck.local'}
                </Text>
              </div>
            </div>

            <Descriptions column={1} size="small" bordered>
              <Descriptions.Item label="所属空间">
                {user?.tenant_name || (user ? `空间 #${user.tenant_id}` : '本地预览空间')}
              </Descriptions.Item>
              <Descriptions.Item label="当前角色">
                <Tag color="blue" className="m-0">
                  {user?.role ?? 'owner'}
                </Tag>
              </Descriptions.Item>
            </Descriptions>

            {auth ? (
              <Button danger icon={<LogoutOutlined />} onClick={() => auth.logout()}>
                退出当前登录
              </Button>
            ) : null}
          </Space>
        </Card>
      </Col>

      <Col xs={24} lg={13}>
        <Card
          className="workspace-glass workspace-glass--standard h-full rounded-2xl"
          title="修改登录密码"
        >
          <Form
            form={passwordForm}
            layout="vertical"
            onFinish={(values) => void handleChangePassword(values)}
          >
            <Form.Item
              label="当前密码"
              name="old_password"
              rules={[{ required: true, message: '请输入当前密码' }]}
            >
              <Input.Password prefix={<LockOutlined />} autoComplete="current-password" />
            </Form.Item>

            <Form.Item
              label="新密码"
              name="new_password"
              rules={[
                { required: true, message: '请输入新密码' },
                { min: 12, message: '新密码至少需要 12 位字符' },
              ]}
              extra="建议使用 12 位以上字母、数字与符号组合"
            >
              <Input.Password prefix={<LockOutlined />} autoComplete="new-password" />
            </Form.Item>

            <Form.Item
              label="确认新密码"
              name="confirm_password"
              dependencies={['new_password']}
              rules={[
                { required: true, message: '请再次输入新密码' },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    if (!value || getFieldValue('new_password') === value) {
                      return Promise.resolve();
                    }
                    return Promise.reject(new Error('两次输入的新密码不一致'));
                  },
                }),
              ]}
            >
              <Input.Password prefix={<LockOutlined />} autoComplete="new-password" />
            </Form.Item>

            <Button type="primary" htmlType="submit" loading={updating}>
              保存新密码
            </Button>
          </Form>
        </Card>
      </Col>
    </Row>
  );
}
