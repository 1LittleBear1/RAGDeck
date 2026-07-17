'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { usePathname, useRouter } from 'next/navigation';
import {
  DatabaseOutlined,
  LockOutlined,
  LogoutOutlined,
  MenuOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {
  Breadcrumb,
  Button,
  Drawer,
  Dropdown,
  Form,
  Input,
  Layout,
  Menu,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import type { MenuProps } from 'antd';
import { ProductModeSwitcher } from '@/components/workspace/product-mode-switcher';
import { PhotoPageBackground } from '@/components/ui/photo-page-background';
import {
  getBreadcrumbItems,
  getNavigationItems,
  getOpenKeys,
  getSelectedNavKey,
  isAdvancedPath,
  type NavItem,
} from '@/config/navigation';
import { getWorkspacePhotoTheme } from '@/config/workspace-theme';
import { TENANT_API } from '@/config/api';
import apiClient from '@/services/api/client';
import { useAuth } from '@/services/auth/store';
import { useProductModeStore, type ProductMode } from '@/services/workspace/mode-store';
import type { TenantDetail } from '@/types/tenant';
import { KnowledgeBaseProvider, useKnowledgeBaseContext } from './knowledge-base-provider';

const { Header, Sider, Content } = Layout;
const { Title, Text } = Typography;

function toMenuItem(item: NavItem): NonNullable<MenuProps['items']>[number] {
  return {
    key: item.key,
    icon: item.icon,
    disabled: item.disabled,
    label: item.href ? <Link href={item.href}>{item.label}</Link> : item.label,
    children: item.children?.map(toMenuItem),
  };
}

function ShellBrand() {
  return (
    <Space align="start">
      <div className="rounded-xl bg-blue-600 p-2 text-white">
        <DatabaseOutlined />
      </div>
      <div>
        <Title level={4} style={{ margin: 0 }}>
          RAGDeck
        </Title>
        <Text type="secondary">知识资产与 RetrievalOps</Text>
      </div>
    </Space>
  );
}

function AdminShellInner({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, changePassword, logout } = useAuth();
  const { bases, selectedBase, setSelectedBaseId } = useKnowledgeBaseContext();
  const storedMode = useProductModeStore((state) => state.mode);
  const setStoredMode = useProductModeStore((state) => state.setMode);
  const hydrateMode = useProductModeStore((state) => state.hydrateMode);
  const mode: ProductMode = isAdvancedPath(pathname) ? 'advanced' : storedMode;
  const [tenantDetail, setTenantDetail] = useState<TenantDetail | null>(null);
  const [openKeys, setOpenKeys] = useState<string[]>(() => getOpenKeys(pathname));
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [passwordModalOpen, setPasswordModalOpen] = useState(false);
  const [updatingPassword, setUpdatingPassword] = useState(false);
  const [passwordForm] = Form.useForm<{
    old_password: string;
    new_password: string;
    confirm_password: string;
  }>();

  useEffect(() => {
    hydrateMode();
  }, [hydrateMode]);

  useEffect(() => {
    const requiredOpenKeys = getOpenKeys(pathname);
    if (requiredOpenKeys.length > 0) {
      setOpenKeys(requiredOpenKeys);
    }
  }, [pathname]);

  useEffect(() => {
    setMobileMenuOpen(false);
  }, [pathname]);

  useEffect(() => {
    let cancelled = false;

    const loadTenantSummary = async () => {
      try {
        const detail = (await apiClient.get(TENANT_API.DETAIL)) as TenantDetail;
        if (!cancelled) {
          setTenantDetail(detail);
        }
      } catch {
        if (!cancelled) {
          setTenantDetail(null);
        }
      }
    };

    void loadTenantSummary();

    return () => {
      cancelled = true;
    };
  }, []);

  const menuItems = useMemo<MenuProps['items']>(
    () => getNavigationItems(mode, user?.role).map(toMenuItem),
    [mode, user?.role]
  );
  const workspacePhotoTheme = useMemo(
    () => getWorkspacePhotoTheme(pathname, mode),
    [mode, pathname]
  );

  const breadcrumbItems = useMemo(
    () =>
      getBreadcrumbItems(pathname, selectedBase?.name).map((item) => ({
        title: item.href ? <Link href={item.href}>{item.label}</Link> : item.label,
      })),
    [pathname, selectedBase?.name]
  );

  const userMenuItems: MenuProps['items'] = [
    {
      key: 'change-password',
      icon: <LockOutlined />,
      label: '修改密码',
      onClick: () => setPasswordModalOpen(true),
    },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      label: '退出登录',
      onClick: () => logout(),
    },
  ];

  const handleModeChange = (nextMode: ProductMode) => {
    setStoredMode(nextMode);

    if (nextMode === 'workspace' && isAdvancedPath(pathname)) {
      router.push('/dashboard');
      return;
    }

    if (
      nextMode === 'advanced' &&
      (pathname.startsWith('/chat') || pathname.startsWith('/integrations'))
    ) {
      router.push('/dashboard');
    }
  };

  const handleBaseChange = (value?: number) => {
    setSelectedBaseId(value ?? null);
    if (value && pathname.startsWith('/knowledge-bases/')) {
      router.push(`/knowledge-bases/${value}`);
    }
  };

  const handleChangePassword = async () => {
    const values = await passwordForm.validateFields();

    try {
      setUpdatingPassword(true);
      await changePassword({
        old_password: values.old_password,
        new_password: values.new_password,
      });
      message.success('密码修改成功，请重新登录');
      setPasswordModalOpen(false);
      passwordForm.resetFields();
      logout({ redirectTo: '/login?passwordChanged=1', silent: false });
    } finally {
      setUpdatingPassword(false);
    }
  };

  const navigationMenu = (mobile = false) => (
    <Menu
      aria-label={mobile ? '移动端主导航' : '桌面主导航'}
      mode="inline"
      selectedKeys={[getSelectedNavKey(pathname)]}
      openKeys={mode === 'advanced' ? openKeys : []}
      onOpenChange={setOpenKeys}
      onClick={() => {
        if (mobile) {
          setMobileMenuOpen(false);
        }
      }}
      items={menuItems}
    />
  );

  const shell = (
    <Layout className={`min-h-screen ${workspacePhotoTheme ? 'workspace-photo-shell' : ''}`}>
      <a
        href="#main-content"
        className="fixed left-3 top-3 z-[1100] -translate-y-20 rounded-md bg-blue-600 px-4 py-2 text-white transition-transform focus:translate-y-0"
      >
        跳到主要内容
      </a>

      <Sider
        width={256}
        theme="light"
        className={`hidden border-r border-slate-200 lg:block ${
          workspacePhotoTheme ? 'workspace-shell-sider' : ''
        }`}
        aria-label="桌面侧栏"
      >
        <div className="flex h-full flex-col">
          <div className="border-b border-slate-200 px-5 py-5">
            <ShellBrand />
          </div>

          <div className="flex-1 px-3 py-4">{navigationMenu()}</div>

          <div className="border-t border-slate-200 px-5 py-4">
            <Space direction="vertical" size={4}>
              <Text type="secondary">
                {mode === 'workspace' ? '按任务完成知识建设与使用。' : '查看检索、评测与治理能力。'}
              </Text>
              <Link href="/docs/integration">查看接入与使用说明</Link>
            </Space>
          </div>
        </div>
      </Sider>

      <Layout className={`min-w-0 ${workspacePhotoTheme ? 'workspace-shell-main' : ''}`}>
        <Header
          className={`h-auto min-h-16 border-b border-slate-200 px-3 py-2 md:px-4 lg:px-6 ${
            workspacePhotoTheme ? 'workspace-shell-header' : 'bg-white'
          }`}
        >
          <div className="flex min-h-12 flex-col gap-2 md:flex-row md:flex-wrap md:items-center md:justify-between lg:flex-nowrap">
            <div className="flex min-w-0 items-center gap-2 md:gap-4">
              <Button
                aria-label="打开主导航菜单"
                className="shrink-0 lg:hidden"
                icon={<MenuOutlined />}
                onClick={() => setMobileMenuOpen(true)}
              />
              <ProductModeSwitcher mode={mode} onModeChange={handleModeChange} />
              <div className="min-w-0 overflow-hidden">
                <Breadcrumb className="whitespace-nowrap" items={breadcrumbItems} />
              </div>
            </div>

            <div className="flex min-w-0 flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center md:justify-end">
              <Select
                allowClear
                aria-label="选择当前知识库"
                className="w-full min-w-0 sm:w-[220px]"
                placeholder="选择当前知识库"
                value={selectedBase?.id}
                onChange={handleBaseChange}
                options={bases.map((base) => ({ label: base.name, value: base.id }))}
              />
              <Tag color={selectedBase ? 'blue' : 'default'}>
                {selectedBase ? `当前知识库: ${selectedBase.name}` : '未选择知识库'}
              </Tag>
              {user ? (
                <Space size={6}>
                  <Tag color="geekblue">{user.tenant_name || `组织 ${user.tenant_id}`}</Tag>
                  {tenantDetail?.plan ? <Tag color="purple">{tenantDetail.plan}</Tag> : null}
                  <Tag color="cyan">{user.role}</Tag>
                </Space>
              ) : null}
              <Dropdown menu={{ items: userMenuItems }} trigger={['click']}>
                <Button icon={<UserOutlined />}>{user ? user.name || user.email : '账户'}</Button>
              </Dropdown>
              <Button onClick={() => router.refresh()}>刷新</Button>
            </div>
          </div>
        </Header>

        <Content
          id="main-content"
          tabIndex={-1}
          className={`relative isolate overflow-hidden p-3 md:p-4 lg:p-6 ${
            workspacePhotoTheme ? 'workspace-shell-content' : 'bg-slate-50'
          }`}
        >
          <div data-testid="shell-content-container" className="mx-auto w-full max-w-[1440px]">
            {children}
          </div>
        </Content>
      </Layout>

      <Drawer
        destroyOnClose
        aria-label="移动端主导航"
        title={<ShellBrand />}
        placement="left"
        width={288}
        open={mobileMenuOpen}
        onClose={() => setMobileMenuOpen(false)}
        className="lg:hidden"
        styles={{ body: { padding: 12 } }}
      >
        <div className="flex h-full flex-col">
          <nav className="flex-1" aria-label="移动端导航链接">
            {navigationMenu(true)}
          </nav>
          <div className="border-t border-slate-200 px-3 pt-4">
            <Space direction="vertical" size={4}>
              <Text type="secondary">
                {mode === 'workspace' ? '按任务完成知识建设与使用。' : '查看检索、评测与治理能力。'}
              </Text>
              <Link href="/docs/integration" onClick={() => setMobileMenuOpen(false)}>
                查看接入与使用说明
              </Link>
            </Space>
          </div>
        </div>
      </Drawer>

      <Modal
        title="修改密码"
        open={passwordModalOpen}
        okText="保存并重新登录"
        cancelText="取消"
        okButtonProps={{ loading: updatingPassword }}
        onCancel={() => {
          setPasswordModalOpen(false);
          passwordForm.resetFields();
        }}
        onOk={() => void handleChangePassword()}
      >
        <Form form={passwordForm} layout="vertical">
          <Form.Item
            label="当前密码"
            name="old_password"
            rules={[{ required: true, message: '请输入当前密码' }]}
          >
            <Input.Password autoComplete="current-password" />
          </Form.Item>

          <Form.Item
            label="新密码"
            name="new_password"
            rules={[
              { required: true, message: '请输入新密码' },
              { min: 12, message: '新密码至少需要 12 个字符' },
            ]}
          >
            <Input.Password autoComplete="new-password" />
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
            <Input.Password autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </Layout>
  );

  if (!workspacePhotoTheme) {
    return shell;
  }

  return (
    <PhotoPageBackground
      cardOpacity={workspacePhotoTheme.cardOpacity}
      imageUrl={workspacePhotoTheme.imageUrl}
      testId={`workspace-photo-background-${workspacePhotoTheme.pageKey}`}
      variant="workspace-shell"
      veilOpacity={workspacePhotoTheme.veilOpacity}
    >
      {shell}
    </PhotoPageBackground>
  );
}

export function AdminShell({ children }: { children: React.ReactNode }) {
  return (
    <KnowledgeBaseProvider>
      <AdminShellInner>{children}</AdminShellInner>
    </KnowledgeBaseProvider>
  );
}
