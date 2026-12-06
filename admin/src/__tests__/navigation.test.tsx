import { describe, expect, it } from 'vitest';
import {
  advancedNavItems,
  getAdvancedSubNavTabs,
  getBreadcrumbItems,
  getNavigationItems,
  getOpenKeys,
  getSelectedNavKey,
  isAdvancedPath,
  workspaceNavItems,
} from '@/config/navigation';

function flattenLeafNavItems(items: typeof advancedNavItems) {
  return items.flatMap((item) => (item.children ? item.children : [item]));
}

describe('导航配置', () => {
  it('日常使用模式仅保留四个高频核心入口', () => {
    expect(workspaceNavItems.map((item) => [item.key, item.label])).toEqual([
      ['/chat', '对话问答'],
      ['/knowledge-bases', '我的资料库'],
      ['/integrations', '连接外部 AI'],
      ['/model-settings', '模型与偏好'],
    ]);
    expect(workspaceNavItems).toHaveLength(4);
    const chatItem = workspaceNavItems.find((item) => item.key === '/chat');
    const integrationsItem = workspaceNavItems.find((item) => item.key === '/integrations');

    expect(chatItem?.href).toBe('/chat');
    expect(chatItem?.disabled).toBeUndefined();
    expect(integrationsItem?.href).toBe('/integrations');
    expect(integrationsItem?.disabled).toBeUndefined();
  });

  it('专业控制台严格收口为 4 组 7 页，并消除重复的向量库运维入口', () => {
    expect(advancedNavItems.map((item) => [item.key, item.label])).toEqual([
      ['group-retrieval', '检索与诊断'],
      ['group-eval', '评测与策略'],
      ['group-ops', '运维与成本'],
      ['group-security', '权限与安全'],
    ]);

    const leaves = flattenLeafNavItems(advancedNavItems);
    expect(leaves).toHaveLength(7);
    expect(leaves.map((item) => [item.key, item.label])).toEqual([
      ['/retrieval-lab', '检索实验室'],
      ['/trace-logs/retrieval', '链路追踪与诊断'],
      ['/evaluation', '质量评测中心'],
      ['/strategy-center', '策略与灰度发布'],
      ['/cost-ops/cost', '运行总览与成本'],
      ['/vector-ops', '入库队列与向量索引'],
      ['/api-keys', '密钥、权限与审计'],
    ]);
  });

  it('按角色过滤密钥、权限与审计菜单及子视图标签', () => {
    const ownerLeaves = flattenLeafNavItems(getNavigationItems('advanced', 'owner'));
    const viewerLeaves = flattenLeafNavItems(getNavigationItems('advanced', 'viewer'));

    expect(ownerLeaves.some((item) => item.key === '/api-keys')).toBe(true);
    expect(viewerLeaves.some((item) => item.key === '/api-keys')).toBe(false);
    expect(viewerLeaves.some((item) => item.key === '/audit')).toBe(true);

    const ownerSecurityTabs = getAdvancedSubNavTabs('/api-keys', 'owner').map((tab) => tab.key);
    const memberSecurityTabs = getAdvancedSubNavTabs('/audit', 'member').map((tab) => tab.key);
    const viewerSecurityTabs = getAdvancedSubNavTabs('/audit', 'viewer').map((tab) => tab.key);

    expect(ownerSecurityTabs).toEqual(
      expect.arrayContaining(['/api-keys', '/tenant/settings', '/tenant/usage', '/audit'])
    );
    expect(memberSecurityTabs).toContain('/tenant/usage');
    expect(memberSecurityTabs).not.toContain('/tenant/settings');
    expect(viewerSecurityTabs).not.toContain('/api-keys');
    expect(viewerSecurityTabs).not.toContain('/tenant/settings');
    expect(viewerSecurityTabs).not.toContain('/tenant/usage');
  });

  it('日常使用模式不受专业导航角色过滤影响', () => {
    expect(getNavigationItems('workspace', 'viewer').map((item) => item.key)).toEqual([
      '/chat',
      '/knowledge-bases',
      '/integrations',
      '/model-settings',
    ]);
  });

  it('正确映射合并子路由的侧栏选中态与顶部子视图标签', () => {
    expect(getSelectedNavKey('/evaluation/reports/42')).toBe('/evaluation');
    expect(getSelectedNavKey('/quality-monitor')).toBe('/evaluation');
    expect(getSelectedNavKey('/knowledge-bases/12')).toBe('/knowledge-bases');
    expect(getSelectedNavKey('/chat/conversations/9')).toBe('/chat');
    expect(getSelectedNavKey('/model-settings')).toBe('/model-settings');
    expect(getSelectedNavKey('/agent-diagnostics')).toBe('/trace-logs/retrieval');
    expect(getSelectedNavKey('/trace-logs/ingest')).toBe('/trace-logs/retrieval');
    expect(getSelectedNavKey('/integrations/mcp')).toBe('/integrations');
    expect(getSelectedNavKey('/vector-ops')).toBe('/vector-ops');
    expect(getSelectedNavKey('/cost-ops/vector-db')).toBe('/vector-ops');
    expect(getSelectedNavKey('/audit', 'viewer')).toBe('/audit');
    expect(getSelectedNavKey('/audit', 'owner')).toBe('/api-keys');

    expect(getAdvancedSubNavTabs('/trace-logs/retrieval').map((tab) => tab.key)).toEqual([
      '/trace-logs/retrieval',
      '/trace-logs/ingest',
      '/agent-diagnostics',
    ]);
  });

  it('语义缓存和 Embedding 缓存统一归属运维与成本分组及子视图切换条', () => {
    expect(getSelectedNavKey('/semantic-cache')).toBe('/cost-ops/cost');
    expect(getSelectedNavKey('/embedding-cache')).toBe('/cost-ops/cost');
    expect(getOpenKeys('/semantic-cache')).toEqual(['group-ops']);
    expect(getOpenKeys('/embedding-cache')).toEqual(['group-ops']);
    expect(getAdvancedSubNavTabs('/semantic-cache').map((tab) => tab.key)).toEqual(
      expect.arrayContaining([
        '/cost-ops/cost',
        '/dashboard',
        '/semantic-cache',
        '/embedding-cache',
      ])
    );
  });

  it('专业深链自动识别进入专业控制台，日常页面保持日常模式', () => {
    expect(isAdvancedPath('/vector-ops')).toBe(true);
    expect(isAdvancedPath('/evaluation/reports/42')).toBe(true);
    expect(isAdvancedPath('/agent-diagnostics')).toBe(true);
    expect(isAdvancedPath('/dashboard')).toBe(false);
    expect(isAdvancedPath('/knowledge-bases/12')).toBe(false);
    expect(isAdvancedPath('/chat')).toBe(false);
    expect(isAdvancedPath('/model-settings')).toBe(false);
    expect(isAdvancedPath('/integrations')).toBe(false);
  });

  it('Agent 诊断台提供清晰分组面包屑', () => {
    expect(getBreadcrumbItems('/agent-diagnostics')).toEqual([
      { label: '检索与诊断' },
      { label: 'Agent 诊断台' },
    ]);
  });

  it('向量索引和资料库详情提供自然中文面包屑', () => {
    expect(getBreadcrumbItems('/vector-ops')).toEqual([
      { label: '运维与成本' },
      { label: '入库队列与向量索引' },
    ]);
    expect(getBreadcrumbItems('/knowledge-bases/12', '产品资料库')).toEqual([
      { label: '我的资料库', href: '/knowledge-bases' },
      { label: '产品资料库' },
    ]);
  });
});
