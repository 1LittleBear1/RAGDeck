import type { ReactNode } from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdminShell } from '@/components/admin/admin-shell';
import { DEFAULT_THEME_PREFERENCES } from '@/config/workspace-theme';
import { useThemeStore } from '@/services/theme/theme-store';
import { DEFAULT_PRODUCT_MODE, useProductModeStore } from '@/services/workspace/mode-store';

const navigation = vi.hoisted(() => ({
  pathname: '/chat',
  push: vi.fn(),
  refresh: vi.fn(),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => navigation.pathname,
  useRouter: () => ({ push: navigation.push, refresh: navigation.refresh }),
}));

vi.mock('@/services/api/client', () => ({
  default: {
    get: vi.fn().mockResolvedValue({ plan: 'enterprise' }),
  },
}));

vi.mock('@/services/auth/store', () => ({
  useAuth: () => ({
    user: {
      id: 1,
      name: '测试管理员',
      email: 'admin@example.com',
      tenant_id: 1,
      tenant_name: '测试组织',
      role: 'owner',
    },
    changePassword: vi.fn(),
    logout: vi.fn(),
  }),
}));

vi.mock('@/components/admin/knowledge-base-provider', () => ({
  KnowledgeBaseProvider: ({ children }: { children: ReactNode }) => children,
  useKnowledgeBaseContext: () => ({
    bases: [{ id: 12, name: '产品手册', description: '内部产品说明' }],
    selectedBase: null,
    setSelectedBaseId: vi.fn(),
  }),
}));

describe('AdminShell 双模式导航与瘦身顶栏', () => {
  beforeEach(() => {
    navigation.pathname = '/chat';
    navigation.push.mockReset();
    navigation.refresh.mockReset();
    window.localStorage.clear();
    useProductModeStore.setState({ mode: DEFAULT_PRODUCT_MODE });
    useThemeStore.setState({
      preferences: { ...DEFAULT_THEME_PREFERENCES },
      customPhotos: [],
      analyzedMetrics: {},
      zenPeek: false,
      hydrated: true,
    });
  });

  it('首次进入展示四个日常核心入口、精简顶栏与收纳到头像菜单的账号信息', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    expect(await screen.findByRole('link', { name: '对话问答' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '我的资料库' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '连接外部 AI' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '模型与偏好' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: '检索实验室' })).not.toBeInTheDocument();

    // 顶栏瘦身：不再堆叠知识库下拉框和冗余 Tag，只保留搜索/主题/赏图/头像菜单。
    expect(screen.queryByLabelText('选择当前知识库')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '快捷搜索' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '主题与背景' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '赏图模式' })).toBeInTheDocument();
    expect(screen.getByLabelText('桌面侧栏')).toHaveClass('workspace-shell-sider');
    expect(screen.getByRole('banner')).toHaveClass('workspace-shell-header');
    expect(screen.getByRole('main')).toHaveClass('workspace-shell-content');

    // 点击头像打开账号菜单，可以看到收纳后的组织与套餐信息。
    fireEvent.click(screen.getByRole('button', { name: '账户与空间菜单' }));
    await waitFor(() => expect(screen.getByText('测试组织')).toBeInTheDocument());
    expect(screen.getByText('enterprise')).toBeInTheDocument();
  });

  it.each([
    ['/chat', 'chat', '/theme/workspace-chat.webp'],
    ['/knowledge-bases/12', 'library', '/theme/workspace-knowledge-bases.webp'],
    ['/integrations', 'integrations', '/theme/workspace-integrations.webp'],
    ['/model-settings', 'settings', '/theme/workspace-dashboard.webp'],
  ])('为日常使用路由 %s 使用按页绑定的默认写真', (pathname, pageSlot, imageUrl) => {
    navigation.pathname = pathname;

    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByTestId(`workspace-photo-background-${pageSlot}`)).toHaveAttribute(
      'data-image-url',
      imageUrl
    );
  });

  it('提供跳转主要内容、桌面侧栏语义和快捷命令面板', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByRole('link', { name: '跳到主要内容' })).toHaveAttribute(
      'href',
      '#main-content'
    );
    expect(screen.getByRole('main')).toHaveAttribute('id', 'main-content');
    expect(screen.getByLabelText('桌面侧栏')).toHaveClass('hidden', 'lg:block');
    expect(screen.getByLabelText('桌面主导航')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '快捷搜索' }));
    expect(await screen.findByLabelText('搜索页面、资料库或快捷操作')).toBeInTheDocument();
    expect(screen.getByText('产品手册')).toBeInTheDocument();
  });

  it('手机菜单可以打开、关闭，并在导航后自动收起', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    fireEvent.click(screen.getByRole('button', { name: '打开主导航菜单' }));
    const mobileNavigation = await screen.findByLabelText('移动端导航链接');
    const drawer = mobileNavigation.closest('.ant-drawer-content');
    expect(drawer).not.toBeNull();
    expect(within(drawer as HTMLElement).getByText('RAGDeck')).toBeInTheDocument();
    expect(within(drawer as HTMLElement).getByText('选好资料，直接开问。')).toBeInTheDocument();

    fireEvent.click(within(drawer as HTMLElement).getByRole('menuitem', { name: /我的资料库/ }));
    await waitFor(() => expect(screen.queryByLabelText('移动端导航链接')).not.toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: '打开主导航菜单' }));
    const reopenedNavigation = await screen.findByLabelText('移动端导航链接');
    const reopenedDrawer = reopenedNavigation.closest('.ant-drawer-content');
    expect(reopenedDrawer).not.toBeNull();
    fireEvent.click(within(reopenedDrawer as HTMLElement).getByRole('button', { name: 'Close' }));
    await waitFor(() => expect(screen.queryByLabelText('移动端导航链接')).not.toBeInTheDocument());
  });

  it('Header 与内容区保持清爽单行高度与宽屏约束', () => {
    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByRole('banner')).toHaveClass('h-14', 'px-3', 'md:px-4', 'lg:px-6');
    expect(screen.getByRole('main')).toHaveClass('p-3', 'md:p-4', 'lg:p-6');
    expect(screen.getByTestId('shell-content-container')).toHaveClass('max-w-[1440px]');
  });

  it('切换专业控制台后显示四大分组导航、默认启用高可读浅色底色并保留模式偏好', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    fireEvent.click(screen.getByRole('radio', { name: '专业控制台' }));

    expect(await screen.findByText('检索与诊断')).toBeInTheDocument();
    expect(screen.getByText('评测与策略')).toBeInTheDocument();
    expect(screen.getByText('运维与成本')).toBeInTheDocument();
    expect(screen.getByText('权限与安全')).toBeInTheDocument();
    expect(useProductModeStore.getState().mode).toBe('advanced');
    expect(screen.getByTestId('workspace-theme-background-light')).toBeInTheDocument();
  });

  it('专业深链自动展示专业控制台，切回日常使用返回对话问答页', async () => {
    navigation.pathname = '/vector-ops';

    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByRole('radio', { name: '专业控制台' })).toBeChecked();
    expect(screen.queryByTestId(/workspace-photo-background/)).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: '入库队列与向量索引' })).toHaveAttribute(
      'href',
      '/vector-ops'
    );

    fireEvent.click(screen.getByRole('radio', { name: '日常使用' }));

    await waitFor(() => expect(navigation.push).toHaveBeenCalledWith('/chat'));
  });
});
