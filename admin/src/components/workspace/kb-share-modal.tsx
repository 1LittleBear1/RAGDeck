'use client';

import { useCallback, useEffect, useState } from 'react';
import { CopyOutlined, DeleteOutlined, LinkOutlined, LockOutlined } from '@ant-design/icons';
import {
  Alert,
  Button,
  Form,
  Input,
  InputNumber,
  List,
  Modal,
  Popconfirm,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import {
  createKnowledgeBaseShare,
  isContractPendingError,
  listKnowledgeBaseShares,
  revokeKnowledgeBaseShare,
  type KnowledgeBaseShareItem,
} from '@/services/knowledge-bases/extended-contracts';

const { Text } = Typography;

export interface KnowledgeBaseShareModalProps {
  open: boolean;
  kbId: number;
  kbName: string;
  onClose: () => void;
}

interface ShareFormValues {
  password?: string;
  expires_in_days: number;
  daily_limit: number;
}

function buildShareURL(item: KnowledgeBaseShareItem): string {
  if (item.share_url) {
    return item.share_url;
  }
  if (typeof window !== 'undefined') {
    return `${window.location.origin}/share/${item.token}`;
  }
  return `/share/${item.token}`;
}

/**
 * 「分享给朋友」只读访客链接管理弹窗：
 * 支持配置访问密码、有效期和每日提问上限，生成/复制/撤销免登录只读链接。
 */
export function KnowledgeBaseShareModal({
  open,
  kbId,
  kbName,
  onClose,
}: KnowledgeBaseShareModalProps) {
  const [form] = Form.useForm<ShareFormValues>();
  const [shares, setShares] = useState<KnowledgeBaseShareItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [creating, setCreating] = useState(false);
  const [pendingNotice, setPendingNotice] = useState<string | null>(null);

  const loadShares = useCallback(async () => {
    setLoading(true);
    setPendingNotice(null);
    try {
      const list = await listKnowledgeBaseShares(kbId);
      setShares(list);
    } catch (error) {
      if (isContractPendingError(error)) {
        setPendingNotice('无法读取分享链接，请确认资料库仍可用且你具有管理权限。');
      } else {
        message.error('加载分享链接失败，请稍后重试');
      }
      setShares([]);
    } finally {
      setLoading(false);
    }
  }, [kbId]);

  useEffect(() => {
    if (open) {
      void loadShares();
    }
  }, [loadShares, open]);

  const handleCreate = async (values: ShareFormValues) => {
    setCreating(true);
    setPendingNotice(null);
    try {
      const created = await createKnowledgeBaseShare({
        kbId,
        password: values.password,
        expires_in_days: values.expires_in_days > 0 ? values.expires_in_days : undefined,
        daily_limit: values.daily_limit ?? undefined,
      });
      setShares((current) => [created, ...current]);
      form.resetFields(['password']);
      message.success('已生成只读分享链接');
    } catch (error) {
      if (isContractPendingError(error)) {
        setPendingNotice('无法创建分享链接，请确认资料库仍可用且你具有管理权限。');
      } else {
        message.error('创建分享链接失败，请稍后重试');
      }
    } finally {
      setCreating(false);
    }
  };

  const handleCopy = async (item: KnowledgeBaseShareItem) => {
    const url = buildShareURL(item);
    try {
      await navigator.clipboard.writeText(url);
      message.success('分享链接已复制到剪贴板');
    } catch {
      message.info(url);
    }
  };

  const handleRevoke = async (item: KnowledgeBaseShareItem) => {
    try {
      await revokeKnowledgeBaseShare(kbId, item.id);
      setShares((current) =>
        current.map((share) => (share.id === item.id ? { ...share, status: 'revoked' } : share))
      );
      message.success('分享链接已撤销');
    } catch (error) {
      if (isContractPendingError(error)) {
        setPendingNotice('分享链接不存在或已失去管理权限。');
      } else {
        message.error('撤销分享链接失败，请稍后重试');
      }
    }
  };

  return (
    <Modal
      destroyOnHidden
      footer={null}
      open={open}
      title={`分享给朋友 · ${kbName}`}
      width={600}
      onCancel={onClose}
    >
      <Space direction="vertical" size={16} className="w-full">
        <Text type="secondary" className="text-sm">
          生成免登录的只读问答页（<code>/share/[token]</code>
          ），朋友只能基于这份资料提问并查看出处，无法修改或下载你的私有配置。
        </Text>

        {pendingNotice ? <Alert showIcon type="info" message={pendingNotice} /> : null}

        <Form<ShareFormValues>
          form={form}
          layout="vertical"
          initialValues={{ expires_in_days: 7, daily_limit: 50 }}
          onFinish={(values) => void handleCreate(values)}
        >
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <Form.Item label="访问密码（可选）" name="password">
              <Input.Password
                prefix={<LockOutlined />}
                placeholder="不设密码可留空"
                autoComplete="new-password"
              />
            </Form.Item>

            <Form.Item label="链接有效期" name="expires_in_days">
              <Select
                aria-label="链接有效期"
                options={[
                  { label: '7 天有效', value: 7 },
                  { label: '30 天有效', value: 30 },
                  { label: '长期有效', value: 0 },
                ]}
              />
            </Form.Item>

            <Form.Item label="每日提问上限" name="daily_limit">
              <InputNumber min={0} max={10000} className="w-full" placeholder="0 使用系统上限" />
            </Form.Item>
          </div>

          <Button type="primary" htmlType="submit" icon={<LinkOutlined />} loading={creating}>
            生成只读分享链接
          </Button>
        </Form>

        <div className="border-t border-slate-200/70 pt-3">
          <div className="mb-2 text-xs font-medium opacity-70">已创建的分享链接</div>
          <List
            loading={loading}
            locale={{ emptyText: '还没有创建分享链接' }}
            dataSource={shares}
            renderItem={(item) => (
              <List.Item
                actions={[
                  <Button
                    key="copy"
                    disabled={item.status !== 'active'}
                    icon={<CopyOutlined />}
                    size="small"
                    type="link"
                    onClick={() => void handleCopy(item)}
                  >
                    复制链接
                  </Button>,
                  <Popconfirm
                    key="revoke"
                    title="撤销这个分享链接？"
                    description="撤销后，持有旧链接的访客将无法继续提问。"
                    okText="确认撤销"
                    cancelText="取消"
                    onConfirm={() => void handleRevoke(item)}
                  >
                    <Button
                      disabled={item.status !== 'active'}
                      danger
                      icon={<DeleteOutlined />}
                      size="small"
                      type="link"
                    >
                      撤销
                    </Button>
                  </Popconfirm>,
                ]}
              >
                <List.Item.Meta
                  title={
                    <Space size={6} wrap>
                      <Text code className="text-xs">
                        {buildShareURL(item)}
                      </Text>
                      {item.status !== 'active' && (
                        <Tag>{item.status === 'revoked' ? '已撤销' : '已过期'}</Tag>
                      )}
                      {item.has_password ? <Tag color="gold">需密码</Tag> : null}
                      {item.daily_limit ? <Tag>{item.daily_limit} 次/日</Tag> : null}
                    </Space>
                  }
                  description={
                    <Text type="secondary" className="text-xs">
                      {item.expires_at ? `到期时间：${item.expires_at}` : '长期有效'}
                    </Text>
                  }
                />
              </List.Item>
            )}
          />
        </div>
      </Space>
    </Modal>
  );
}
