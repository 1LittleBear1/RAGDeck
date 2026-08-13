import { describe, expect, it } from 'vitest';
import {
  advancedNavItems,
  getBreadcrumbItems,
  getNavigationItems,
  getOpenKeys,
  getSelectedNavKey,
  isAdvancedPath,
  workspaceNavItems,
} from '@/config/navigation';

describe('导航配置', () => {
  it('知识空间提供 Agent 检索诊断入口', () => {
    expect(workspaceNavItems.map((item) => [item.key, item.label])).toEqual([
      ['/dashboard', '开始'],
      ['/knowledge-bases', '知识库'],
      ['/chat', '知识问答'],
      ['/model-settings', '我的模型'],
      ['/agent-diagnostics', 'Agent 检索诊断'],
      ['/integrations', 'Agent 接入'],
    ]);
    expect(workspaceNavItems).toHaveLength(6);
    const chatItem = workspaceNavItems.find((item) => item.key === '/chat');
    const integrationsItem = workspaceNavItems.find((item) => item.key === '/integrations');

    expect(chatItem?.href).toBe('/chat');
    expect(chatItem?.disabled).toBeUndefined();
    expect(integrationsItem?.href).toBe('/integrations');
    expect(integrationsItem?.disabled).toBeUndefined();
  });

  it('高级控制台保留专业入口并补齐向量运维', () => {
    const keys = advancedNavItems.map((item) => item.key);

    expect(keys).toEqual(
      expect.arrayContaining([
        '/api-keys',
        '/retrieval-lab',
        '/agent-diagnostics',
        '/trace-logs',
        '/evaluation',
        '/cost-ops',
        '/semantic-cache',
        '/vector-ops',
      ])
    );
    expect(advancedNavItems.find((item) => item.key === '/vector-ops')).toMatchObject({
      href: '/vector-ops',
      label: '向量库运维',
    });
  });

  it('按角色过滤接入密钥和组织入口', () => {
    const ownerItems = getNavigationItems('advanced', 'owner');
    const memberItems = getNavigationItems('advanced', 'member');
    const viewerItems = getNavigationItems('advanced', 'viewer');

    expect(
      ownerItems.find((item) => item.key === '/tenant')?.children?.map((item) => item.key)
    ).toEqual(['/tenant/settings', '/tenant/usage']);
    expect(
      memberItems.find((item) => item.key === '/tenant')?.children?.map((item) => item.key)
    ).toEqual(['/tenant/usage']);
    expect(viewerItems.some((item) => item.key === '/api-keys')).toBe(false);
    expect(viewerItems.some((item) => item.key === '/tenant')).toBe(false);
  });

  it('知识空间不受专业导航角色过滤影响', () => {
    expect(getNavigationItems('workspace', 'viewer').map((item) => item.key)).toEqual([
      '/dashboard',
      '/knowledge-bases',
      '/chat',
      '/model-settings',
      '/agent-diagnostics',
      '/integrations',
    ]);
  });

  it('正确映射专业路由和知识空间路由的选中态', () => {
    expect(getSelectedNavKey('/evaluation/reports/42')).toBe('/evaluation/runs');
    expect(getSelectedNavKey('/knowledge-bases/12')).toBe('/knowledge-bases');
    expect(getSelectedNavKey('/chat/conversations/9')).toBe('/chat');
    expect(getSelectedNavKey('/model-settings')).toBe('/model-settings');
    expect(getSelectedNavKey('/agent-diagnostics')).toBe('/agent-diagnostics');
    expect(getSelectedNavKey('/integrations/mcp')).toBe('/integrations');
    expect(getSelectedNavKey('/vector-ops')).toBe('/vector-ops');
  });

  it('语义缓存和 Embedding 缓存保持同一分组', () => {
    const cacheGroup = advancedNavItems.find((item) => item.key === '/semantic-cache');

    expect(cacheGroup?.children?.map((item) => item.key)).toEqual([
      '/semantic-cache/overview',
      '/embedding-cache',
    ]);
    expect(getSelectedNavKey('/semantic-cache')).toBe('/semantic-cache/overview');
    expect(getSelectedNavKey('/embedding-cache')).toBe('/embedding-cache');
    expect(getOpenKeys('/semantic-cache')).toEqual(['/semantic-cache']);
    expect(getOpenKeys('/embedding-cache')).toEqual(['/semantic-cache']);
  });

  it('仅专业深链要求自动进入高级控制台', () => {
    expect(isAdvancedPath('/vector-ops')).toBe(true);
    expect(isAdvancedPath('/evaluation/reports/42')).toBe(true);
    expect(isAdvancedPath('/dashboard')).toBe(false);
    expect(isAdvancedPath('/knowledge-bases/12')).toBe(false);
    expect(isAdvancedPath('/chat')).toBe(false);
    expect(isAdvancedPath('/model-settings')).toBe(false);
    expect(isAdvancedPath('/integrations')).toBe(false);
    expect(isAdvancedPath('/agent-diagnostics')).toBe(false);
  });

  it('Agent 检索诊断提供独立面包屑', () => {
    expect(getBreadcrumbItems('/agent-diagnostics')).toEqual([
      { label: '开始', href: '/dashboard' },
      { label: 'Agent 检索诊断' },
    ]);
  });

  it('向量运维和知识库详情提供正确面包屑', () => {
    expect(getBreadcrumbItems('/vector-ops')).toEqual([
      { label: '开始', href: '/dashboard' },
      { label: '向量库运维' },
    ]);
    expect(getBreadcrumbItems('/knowledge-bases/12', '产品资料库')).toEqual([
      { label: '开始', href: '/dashboard' },
      { label: '知识库', href: '/knowledge-bases' },
      { label: '产品资料库' },
    ]);
  });
});
