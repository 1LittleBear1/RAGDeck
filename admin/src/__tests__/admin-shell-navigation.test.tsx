import type { ReactNode } from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdminShell } from '@/components/admin/admin-shell';
import { DEFAULT_PRODUCT_MODE, useProductModeStore } from '@/services/workspace/mode-store';

const navigation = vi.hoisted(() => ({
  pathname: '/dashboard',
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
    bases: [],
    selectedBase: null,
    setSelectedBaseId: vi.fn(),
  }),
}));

describe('AdminShell 双模式导航', () => {
  beforeEach(() => {
    navigation.pathname = '/dashboard';
    navigation.push.mockReset();
    navigation.refresh.mockReset();
    window.localStorage.clear();
    useProductModeStore.setState({ mode: DEFAULT_PRODUCT_MODE });
  });

  it('首次进入只展示四个知识空间入口', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    expect(await screen.findByRole('link', { name: '开始' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '知识库' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '知识问答' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Agent 接入' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: '检索调优' })).not.toBeInTheDocument();
    expect(screen.getByLabelText('桌面侧栏')).toHaveClass('workspace-shell-sider');
    expect(screen.getByRole('banner')).toHaveClass('workspace-shell-header');
    expect(screen.getByRole('main')).toHaveClass('workspace-shell-content');
    await waitFor(() => expect(screen.getByText('enterprise')).toBeInTheDocument());
  });

  it.each([
    ['/dashboard', 'dashboard', '/theme/workspace-dashboard.webp'],
    ['/knowledge-bases/12', 'knowledge-bases', '/theme/workspace-knowledge-bases.webp'],
    ['/chat', 'chat', '/theme/workspace-chat.webp'],
    ['/integrations', 'integrations', '/theme/workspace-integrations.webp'],
  ])('为知识空间路由 %s 使用独立照片', (pathname, pageKey, imageUrl) => {
    navigation.pathname = pathname;

    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByTestId(`workspace-photo-background-${pageKey}`)).toHaveAttribute(
      'data-image-url',
      imageUrl
    );
  });

  it('提供跳转主要内容和桌面侧栏语义', () => {
    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByRole('link', { name: '跳到主要内容' })).toHaveAttribute(
      'href',
      '#main-content'
    );
    expect(screen.getByRole('main')).toHaveAttribute('id', 'main-content');
    expect(screen.getByLabelText('桌面侧栏')).toHaveClass('hidden', 'lg:block');
    expect(screen.getByLabelText('桌面主导航')).toBeInTheDocument();
  });

  it('手机菜单可以打开、关闭，并在导航后自动收起', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    fireEvent.click(screen.getByRole('button', { name: '打开主导航菜单' }));
    const mobileNavigation = await screen.findByLabelText('移动端导航链接');
    const drawer = mobileNavigation.closest('.ant-drawer-content');
    expect(drawer).not.toBeNull();
    expect(within(drawer as HTMLElement).getByText('RAGDeck')).toBeInTheDocument();
    expect(
      within(drawer as HTMLElement).getByText('按任务完成知识建设与使用。')
    ).toBeInTheDocument();

    fireEvent.click(within(drawer as HTMLElement).getByRole('menuitem', { name: /知识库/ }));
    await waitFor(() => expect(screen.queryByLabelText('移动端导航链接')).not.toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: '打开主导航菜单' }));
    const reopenedNavigation = await screen.findByLabelText('移动端导航链接');
    const reopenedDrawer = reopenedNavigation.closest('.ant-drawer-content');
    expect(reopenedDrawer).not.toBeNull();
    fireEvent.click(within(reopenedDrawer as HTMLElement).getByRole('button', { name: 'Close' }));
    await waitFor(() => expect(screen.queryByLabelText('移动端导航链接')).not.toBeInTheDocument());
  });

  it('Header 与内容区具有手机、平板和宽屏约束', () => {
    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByRole('banner')).toHaveClass('h-auto', 'px-3', 'md:px-4', 'lg:px-6');
    const knowledgeBaseSelector = screen
      .getAllByLabelText('选择当前知识库')
      .find((element) => element.classList.contains('ant-select'));
    expect(knowledgeBaseSelector).toHaveClass('w-full', 'sm:w-[220px]');
    expect(screen.getByRole('main')).toHaveClass('p-3', 'md:p-4', 'lg:p-6');
    expect(screen.getByTestId('shell-content-container')).toHaveClass('max-w-[1440px]');
  });

  it('切换高级控制台后显示专业导航并保留模式偏好', async () => {
    render(<AdminShell>页面内容</AdminShell>);

    fireEvent.click(screen.getByRole('radio', { name: '高级控制台' }));

    expect(await screen.findByRole('link', { name: '检索调优' })).toBeInTheDocument();
    expect(
      screen
        .getAllByRole('link', { name: '向量库运维' })
        .find((link) => link.getAttribute('href') === '/vector-ops')
    ).toBeDefined();
    expect(useProductModeStore.getState().mode).toBe('advanced');
  });

  it('专业深链自动展示高级控制台，切回知识空间返回开始页', async () => {
    navigation.pathname = '/vector-ops';

    render(<AdminShell>页面内容</AdminShell>);

    expect(screen.getByRole('radio', { name: '高级控制台' })).toBeChecked();
    expect(screen.queryByTestId(/workspace-photo-background/)).not.toBeInTheDocument();
    expect(
      screen
        .getAllByRole('link', { name: '向量库运维' })
        .some((link) => link.getAttribute('href') === '/vector-ops')
    ).toBe(true);

    fireEvent.click(screen.getByRole('radio', { name: '知识空间' }));

    await waitFor(() => expect(navigation.push).toHaveBeenCalledWith('/dashboard'));
  });
});
