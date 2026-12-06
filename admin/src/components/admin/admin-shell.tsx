'use client';

import Link from 'next/link';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { usePathname, useRouter } from 'next/navigation';
import {
  DatabaseOutlined,
  LockOutlined,
  LogoutOutlined,
  MenuOutlined,
  SearchOutlined,
  SettingOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {
  Avatar,
  Breadcrumb,
  Button,
  Drawer,
  Dropdown,
  Form,
  Input,
  Layout,
  Menu,
  Modal,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import type { MenuProps } from 'antd';
import { AdvancedSubNav } from '@/components/admin/advanced-sub-nav';
import { CommandPalette } from '@/components/admin/command-palette';
import { ThemeStudioPopover } from '@/components/theme/theme-studio-popover';
import { ZenPeekButton } from '@/components/theme/zen-peek-button';
import { PhotoPageBackground } from '@/components/ui/photo-page-background';
import { ProductModeSwitcher } from '@/components/workspace/product-mode-switcher';
import {
  getAdvancedSubNavTabs,
  getBreadcrumbItems,
  getNavigationItems,
  getOpenKeys,
  getSelectedNavKey,
  isAdvancedPath,
  type NavItem,
} from '@/config/navigation';
import { resolveThemePageSlot } from '@/config/workspace-theme';
import { TENANT_API } from '@/config/api';
import apiClient from '@/services/api/client';
import { useAuth } from '@/services/auth/store';
import { resolveThemeSurface, useThemeStore } from '@/services/theme/theme-store';
import { useProductModeStore, type ProductMode } from '@/services/workspace/mode-store';
import type { TenantDetail } from '@/types/tenant';
import type { ThemeMode } from '@/types/theme';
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
    <Link href="/chat" className="flex items-center gap-2.5 text-inherit no-underline">
      <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-500 to-blue-600 text-base text-white shadow-sm">
        <DatabaseOutlined aria-hidden />
      </div>
      <div className="min-w-0">
        <Title level={5} style={{ margin: 0, lineHeight: 1.2 }}>
          RAGDeck
        </Title>
        <Text type="secondary" className="block truncate text-[11px]">
          你的可溯源 AI 知识库
        </Text>
      </div>
    </Link>
  );
}

function AdminShellInner({ children }: { children: React.ReactNode }) {
  const pathname = usePathname() ?? '/chat';
  const router = useRouter();
  const { user, changePassword, logout } = useAuth();
  const { bases, selectedBase } = useKnowledgeBaseContext();

  const storedMode = useProductModeStore((state) => state.mode);
  const setStoredMode = useProductModeStore((state) => state.setMode);
  const hydrateMode = useProductModeStore((state) => state.hydrateMode);
  const mode: ProductMode = isAdvancedPath(pathname) ? 'advanced' : storedMode;

  const preferences = useThemeStore((state) => state.preferences);
  const customPhotos = useThemeStore((state) => state.customPhotos);
  const analyzedMetrics = useThemeStore((state) => state.analyzedMetrics);
  const zenPeek = useThemeStore((state) => state.zenPeek);
  const setThemeMode = useThemeStore((state) => state.setMode);
  const toggleZenPeek = useThemeStore((state) => state.toggleZenPeek);

  const [tenantDetail, setTenantDetail] = useState<TenantDetail | null>(null);
  const [openKeys, setOpenKeys] = useState<string[]>(() => getOpenKeys(pathname));
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);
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

  // 注册全局 Cmd/Ctrl + K 打开快捷命令面板。
  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setCommandOpen((prev) => !prev);
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, []);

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

  const pageSlot = useMemo(() => resolveThemePageSlot(pathname), [pathname]);
  const surface = useMemo(
    () =>
      resolveThemeSurface({
        preferences,
        customPhotos,
        analyzedMetrics,
        pageSlot,
        isAdvancedMode: mode === 'advanced',
      }),
    [analyzedMetrics, customPhotos, mode, pageSlot, preferences]
  );

  const menuItems = useMemo<MenuProps['items']>(
    () => getNavigationItems(mode, user?.role).map(toMenuItem),
    [mode, user?.role]
  );
  const advancedSubNavTabs = useMemo(
    () => (mode === 'advanced' ? getAdvancedSubNavTabs(pathname, user?.role) : []),
    [mode, pathname, user?.role]
  );

  const breadcrumbItems = useMemo(
    () =>
      getBreadcrumbItems(pathname, selectedBase?.name).map((item) => ({
        title: item.href ? <Link href={item.href}>{item.label}</Link> : item.label,
      })),
    [pathname, selectedBase?.name]
  );

  const handleModeChange = useCallback(
    (nextMode: ProductMode) => {
      setStoredMode(nextMode);

      if (nextMode === 'workspace' && isAdvancedPath(pathname)) {
        router.push('/chat');
        return;
      }

      if (
        nextMode === 'advanced' &&
        (pathname.startsWith('/chat') || pathname.startsWith('/integrations'))
      ) {
        router.push('/dashboard');
      }
    },
    [pathname, router, setStoredMode]
  );

  const handleCommandNavigate = useCallback(
    (href: string, targetMode?: ProductMode) => {
      if (targetMode) {
        setStoredMode(targetMode);
      }
      router.push(href);
    },
    [router, setStoredMode]
  );

  const handleSelectThemeMode = useCallback(
    (nextThemeMode: ThemeMode) => {
      setThemeMode(nextThemeMode);
    },
    [setThemeMode]
  );

  const userDisplayName = user ? user.name || user.email : '账户';
  const avatarText = userDisplayName.slice(0, 1).toUpperCase();

  // 将原本挤在顶栏的组织、套餐与角色信息收纳进头像菜单。
  const userMenuItems: MenuProps['items'] = [
    ...(user
      ? [
          {
            key: 'account-summary',
            disabled: true,
            label: (
              <div className="min-w-[196px] py-1">
                <div className="text-sm font-semibold">{userDisplayName}</div>
                <Text type="secondary" className="block text-xs">
                  {user.email}
                </Text>
                <div className="mt-2 flex flex-wrap gap-1">
                  <Tag color="geekblue" className="m-0 text-[11px]">
                    {user.tenant_name || `空间 ${user.tenant_id}`}
                  </Tag>
                  {tenantDetail?.plan ? (
                    <Tag color="purple" className="m-0 text-[11px]">
                      {tenantDetail.plan}
                    </Tag>
                  ) : null}
                  <Tag color="cyan" className="m-0 text-[11px]">
                    {user.role}
                  </Tag>
                </div>
              </div>
            ),
          },
          { type: 'divider' as const },
        ]
      : []),
    {
      key: 'model-settings',
      icon: <SettingOutlined />,
      label: '模型与偏好',
      onClick: () => {
        setStoredMode('workspace');
        router.push('/model-settings');
      },
    },
    {
      key: 'change-password',
      icon: <LockOutlined />,
      label: '修改密码',
      onClick: () => setPasswordModalOpen(true),
    },
    { type: 'divider' },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      danger: true,
      label: '退出登录',
      onClick: () => logout(),
    },
  ];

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

  const isDarkSurface = surface.resolvedTone === 'dark';
  const navigationMenu = (mobile = false) => (
    <Menu
      aria-label={mobile ? '移动端主导航' : '桌面主导航'}
      mode="inline"
      theme={isDarkSurface ? 'dark' : 'light'}
      selectedKeys={[getSelectedNavKey(pathname, user?.role)]}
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
    <Layout className="workspace-photo-shell min-h-screen">
      <a
        href="#main-content"
        className="fixed left-3 top-3 z-[1100] -translate-y-20 rounded-md bg-blue-600 px-4 py-2 text-white transition-transform focus:translate-y-0"
      >
        跳到主要内容
      </a>

      <Sider
        width={240}
        theme={isDarkSurface ? 'dark' : 'light'}
        className="workspace-shell-sider hidden border-r lg:block"
        aria-label="桌面侧栏"
      >
        <div className="flex h-full flex-col">
          <div className="border-b border-slate-200/40 px-4 py-4">
            <ShellBrand />
          </div>

          <div className="flex-1 overflow-y-auto px-2.5 py-3">{navigationMenu()}</div>

          <div className="border-t border-slate-200/40 px-4 py-3.5">
            <Space direction="vertical" size={2}>
              <Text type="secondary" className="text-xs">
                {mode === 'workspace' ? '选好资料，直接开问。' : '高阶检索调优与系统排障。'}
              </Text>
              <Link href="/docs/integration" className="text-xs">
                查看接入说明
              </Link>
            </Space>
          </div>
        </div>
      </Sider>

      <Layout className="workspace-shell-main min-w-0">
        <Header className="workspace-shell-header flex h-14 min-h-14 items-center border-b px-3 leading-normal md:px-4 lg:px-6">
          <div className="flex w-full min-w-0 items-center justify-between gap-2">
            {/* 左侧：移动端菜单 + 模式切换 + 精简面包屑 */}
            <div className="flex min-w-0 items-center gap-2 md:gap-3.5">
              <Button
                aria-label="打开主导航菜单"
                className="shrink-0 lg:hidden"
                icon={<MenuOutlined />}
                onClick={() => setMobileMenuOpen(true)}
              />
              <ProductModeSwitcher mode={mode} onModeChange={handleModeChange} />
              <div className="hidden min-w-0 overflow-hidden md:block">
                <Breadcrumb className="whitespace-nowrap" items={breadcrumbItems} />
              </div>
            </div>

            {/* 右侧：克制清爽的四个快捷入口（⌘K 搜索 / 主题 / 赏图 / 头像） */}
            <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
              <Button
                aria-label="快捷搜索"
                className="hidden sm:inline-flex"
                icon={<SearchOutlined />}
                onClick={() => setCommandOpen(true)}
              >
                <span className="mr-1.5">搜索</span>
                <kbd className="rounded border border-current/20 px-1 text-[11px] opacity-70">
                  ⌘K
                </kbd>
              </Button>
              <Button
                aria-label="打开快捷搜索"
                className="sm:hidden"
                icon={<SearchOutlined />}
                onClick={() => setCommandOpen(true)}
              />

              <ThemeStudioPopover pageSlot={pageSlot} />

              <ZenPeekButton compact isPhotoActive={surface.isPhotoActive} />

              <Dropdown menu={{ items: userMenuItems }} trigger={['click']} placement="bottomRight">
                <Button
                  aria-label="账户与空间菜单"
                  className="inline-flex items-center gap-1.5 px-2"
                >
                  <Avatar
                    size={22}
                    icon={!user ? <UserOutlined /> : undefined}
                    style={{ backgroundColor: surface.accentColor }}
                  >
                    {user ? avatarText : null}
                  </Avatar>
                  <span className="hidden max-w-[96px] truncate text-xs font-medium md:inline">
                    {userDisplayName}
                  </span>
                </Button>
              </Dropdown>
            </div>
          </div>
        </Header>

        <Content
          id="main-content"
          tabIndex={-1}
          className="workspace-shell-content relative isolate overflow-x-hidden p-3 md:p-4 lg:p-6"
        >
          <div data-testid="shell-content-container" className="mx-auto w-full max-w-[1440px]">
            {advancedSubNavTabs.length > 0 ? (
              <AdvancedSubNav pathname={pathname} tabs={advancedSubNavTabs} />
            ) : null}
            {children}
          </div>
        </Content>
      </Layout>

      <Drawer
        destroyOnClose
        aria-label="移动端主导航"
        title={<ShellBrand />}
        placement="left"
        width={280}
        open={mobileMenuOpen}
        onClose={() => setMobileMenuOpen(false)}
        className="lg:hidden"
        styles={{ body: { padding: 12 } }}
      >
        <div className="flex h-full flex-col">
          <nav className="flex-1" aria-label="移动端导航链接">
            {navigationMenu(true)}
          </nav>
          <div className="border-t border-slate-200/40 px-3 pt-4">
            <Space direction="vertical" size={4}>
              <Text type="secondary" className="text-xs">
                {mode === 'workspace' ? '选好资料，直接开问。' : '高阶检索调优与系统排障。'}
              </Text>
              <Link
                href="/docs/integration"
                className="text-xs"
                onClick={() => setMobileMenuOpen(false)}
              >
                查看接入说明
              </Link>
            </Space>
          </div>
        </div>
      </Drawer>

      <CommandPalette
        bases={bases}
        currentMode={mode}
        isPhotoActive={surface.isPhotoActive}
        open={commandOpen}
        onClose={() => setCommandOpen(false)}
        onNavigate={handleCommandNavigate}
        onSelectThemeMode={handleSelectThemeMode}
        onSwitchMode={handleModeChange}
        onToggleZenPeek={toggleZenPeek}
      />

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

  return (
    <PhotoPageBackground
      baseGradient={surface.baseGradient}
      blurPx={preferences.blurPx}
      cardOpacity={preferences.cardOpacity}
      focalPoint={preferences.focalPoint}
      glassTone={surface.resolvedTone}
      imageUrl={surface.activePhoto?.url ?? ''}
      testId={
        surface.isPhotoActive
          ? `workspace-photo-background-${pageSlot}`
          : `workspace-theme-background-${surface.effectiveMode}`
      }
      themeMode={surface.effectiveMode}
      variant="workspace-shell"
      veilOpacity={preferences.veilOpacity}
      zenPeek={zenPeek && surface.isPhotoActive}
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
