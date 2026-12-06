import type { ReactNode } from 'react';
import {
  ApiOutlined,
  BookOutlined,
  DatabaseOutlined,
  ExperimentOutlined,
  FileSearchOutlined,
  FolderOpenOutlined,
  MessageOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  WalletOutlined,
} from '@ant-design/icons';
import { canManageAPIKey, canViewTenantSettings, canViewUsage } from '@/services/auth/permissions';
import type { ProductMode } from '@/services/workspace/mode-store';
import type { UserRole } from '@/types/auth';

export type NavItem = {
  key: string;
  label: string;
  href?: string;
  icon?: ReactNode;
  disabled?: boolean;
  children?: NavItem[];
};

export type NavigationBreadcrumbItem = {
  label: string;
  href?: string;
};

/** 专业控制台合并页面顶部的子视图切换项。 */
export type AdvancedSubNavTab = {
  key: string;
  label: string;
  href: string;
};

/**
 * 日常使用模式导航：仅保留四个高频日常核心入口，界面清爽易懂。
 */
export const workspaceNavItems: NavItem[] = [
  {
    key: '/chat',
    label: '对话问答',
    href: '/chat',
    icon: <MessageOutlined />,
  },
  {
    key: '/knowledge-bases',
    label: '我的资料库',
    href: '/knowledge-bases',
    icon: <FolderOpenOutlined />,
  },
  {
    key: '/integrations',
    label: '连接外部 AI',
    href: '/integrations',
    icon: <ApiOutlined />,
  },
  {
    key: '/model-settings',
    label: '模型与偏好',
    href: '/model-settings',
    icon: <SettingOutlined />,
  },
];

/**
 * 专业控制台导航：严格收口为 4 组 7 页（消除原有 18 项冗杂菜单与重复的向量库运维入口），
 * 组内细分视角通过页面顶部子切换条一键切换。
 */
export const advancedNavItems: NavItem[] = [
  {
    key: 'group-retrieval',
    label: '检索与诊断',
    icon: <ExperimentOutlined />,
    children: [
      { key: '/retrieval-lab', label: '检索实验室', href: '/retrieval-lab' },
      {
        key: '/trace-logs/retrieval',
        label: '链路追踪与诊断',
        href: '/trace-logs/retrieval',
        icon: <FileSearchOutlined />,
      },
    ],
  },
  {
    key: 'group-eval',
    label: '评测与策略',
    icon: <BookOutlined />,
    children: [
      { key: '/evaluation', label: '质量评测中心', href: '/evaluation' },
      { key: '/strategy-center', label: '策略与灰度发布', href: '/strategy-center' },
    ],
  },
  {
    key: 'group-ops',
    label: '运维与成本',
    icon: <WalletOutlined />,
    children: [
      { key: '/cost-ops/cost', label: '运行总览与成本', href: '/cost-ops/cost' },
      {
        key: '/vector-ops',
        label: '入库队列与向量索引',
        href: '/vector-ops',
        icon: <DatabaseOutlined />,
      },
    ],
  },
  {
    key: 'group-security',
    label: '权限与安全',
    icon: <SafetyCertificateOutlined />,
    children: [{ key: '/api-keys', label: '密钥、权限与审计', href: '/api-keys' }],
  },
];

/**
 * 按角色调整专业控制台菜单权限落点；前端隐藏不替代服务端鉴权。
 */
export function filterNavigationItems(items: NavItem[], role?: UserRole): NavItem[] {
  return items.flatMap((item) => {
    if (item.key === '/api-keys' && !canManageAPIKey(role)) {
      return [
        {
          ...item,
          key: '/audit',
          href: '/audit',
          label: '权限与审计中心',
        },
      ];
    }

    if (item.children) {
      const nextChildren = filterNavigationItems(item.children, role);
      if (nextChildren.length === 0) {
        return [];
      }
      return [{ ...item, children: nextChildren }];
    }

    return [{ ...item }];
  });
}

/** 按当前模式与用户角色获取左侧导航树。 */
export function getNavigationItems(mode: ProductMode, role?: UserRole): NavItem[] {
  if (mode === 'workspace') {
    return workspaceNavItems.map((item) => ({ ...item }));
  }

  return filterNavigationItems(advancedNavItems, role);
}

/** 获取专业控制台合并页面顶部的子视图切换标签。 */
export function getAdvancedSubNavTabs(pathname: string, role?: UserRole): AdvancedSubNavTab[] {
  if (pathname.startsWith('/trace-logs') || pathname.startsWith('/agent-diagnostics')) {
    return [
      { key: '/trace-logs/retrieval', label: '检索链路日志', href: '/trace-logs/retrieval' },
      { key: '/trace-logs/ingest', label: '入库处理日志', href: '/trace-logs/ingest' },
      { key: '/agent-diagnostics', label: 'Agent 诊断台', href: '/agent-diagnostics' },
    ];
  }

  if (pathname.startsWith('/evaluation') || pathname.startsWith('/quality-monitor')) {
    return [
      { key: '/evaluation', label: '评测总览', href: '/evaluation' },
      { key: '/evaluation/datasets', label: '评测数据集', href: '/evaluation/datasets' },
      { key: '/evaluation/runs', label: '评测任务与报告', href: '/evaluation/runs' },
      { key: '/quality-monitor', label: '质量趋势监控', href: '/quality-monitor' },
    ];
  }

  if (
    pathname.startsWith('/cost-ops/cost') ||
    pathname.startsWith('/dashboard') ||
    pathname.startsWith('/semantic-cache') ||
    pathname.startsWith('/embedding-cache') ||
    pathname.startsWith('/reports')
  ) {
    return [
      { key: '/cost-ops/cost', label: '成本与用量分析', href: '/cost-ops/cost' },
      { key: '/dashboard', label: '运行总览', href: '/dashboard' },
      { key: '/semantic-cache', label: '语义缓存', href: '/semantic-cache' },
      { key: '/embedding-cache', label: 'Embedding 缓存', href: '/embedding-cache' },
      { key: '/reports/weekly', label: '周度运行报告', href: '/reports/weekly' },
    ];
  }

  if (
    pathname.startsWith('/api-keys') ||
    pathname.startsWith('/tenant') ||
    pathname.startsWith('/audit') ||
    pathname.startsWith('/alerts') ||
    pathname.startsWith('/docs')
  ) {
    const tabs: AdvancedSubNavTab[] = [];
    if (canManageAPIKey(role)) {
      tabs.push({ key: '/api-keys', label: '接入密钥', href: '/api-keys' });
    }
    if (canViewTenantSettings(role)) {
      tabs.push({ key: '/tenant/settings', label: '组织设置', href: '/tenant/settings' });
    }
    if (canViewUsage(role)) {
      tabs.push({ key: '/tenant/usage', label: '配额与用量', href: '/tenant/usage' });
    }
    tabs.push(
      { key: '/audit', label: '操作审计', href: '/audit' },
      { key: '/alerts', label: '告警中心', href: '/alerts' },
      { key: '/docs/integration', label: '接口接入文档', href: '/docs/integration' }
    );
    return tabs;
  }

  return [];
}

/** 将当前路由映射为侧栏菜单选中 Key。 */
export function getSelectedNavKey(pathname: string, role?: UserRole): string {
  if (pathname.startsWith('/trace-logs') || pathname.startsWith('/agent-diagnostics')) {
    return '/trace-logs/retrieval';
  }
  if (pathname.startsWith('/evaluation') || pathname.startsWith('/quality-monitor')) {
    return '/evaluation';
  }
  if (pathname.startsWith('/strategy-center')) {
    return '/strategy-center';
  }
  if (
    pathname.startsWith('/cost-ops/cost') ||
    pathname.startsWith('/dashboard') ||
    pathname.startsWith('/semantic-cache') ||
    pathname.startsWith('/embedding-cache') ||
    pathname.startsWith('/reports')
  ) {
    return '/cost-ops/cost';
  }
  if (pathname.startsWith('/cost-ops/vector-db') || pathname.startsWith('/vector-ops')) {
    return '/vector-ops';
  }
  if (
    pathname.startsWith('/api-keys') ||
    pathname.startsWith('/tenant') ||
    pathname.startsWith('/audit') ||
    pathname.startsWith('/alerts') ||
    pathname.startsWith('/docs')
  ) {
    return canManageAPIKey(role) ? '/api-keys' : '/audit';
  }
  if (pathname.startsWith('/retrieval-lab')) {
    return '/retrieval-lab';
  }
  if (pathname.startsWith('/knowledge-bases') || pathname.startsWith('/library')) {
    return '/knowledge-bases';
  }
  if (pathname.startsWith('/model-settings') || pathname.startsWith('/settings')) {
    return '/model-settings';
  }
  if (pathname.startsWith('/integrations') || pathname.startsWith('/connect')) {
    return '/integrations';
  }
  return '/chat';
}

/** 计算专业控制台默认展开的分组 Key。 */
export function getOpenKeys(pathname: string): string[] {
  if (
    pathname.startsWith('/retrieval-lab') ||
    pathname.startsWith('/trace-logs') ||
    pathname.startsWith('/agent-diagnostics')
  ) {
    return ['group-retrieval'];
  }
  if (
    pathname.startsWith('/evaluation') ||
    pathname.startsWith('/quality-monitor') ||
    pathname.startsWith('/strategy-center')
  ) {
    return ['group-eval'];
  }
  if (
    pathname.startsWith('/dashboard') ||
    pathname.startsWith('/cost-ops') ||
    pathname.startsWith('/semantic-cache') ||
    pathname.startsWith('/embedding-cache') ||
    pathname.startsWith('/vector-ops') ||
    pathname.startsWith('/reports')
  ) {
    return ['group-ops'];
  }
  if (
    pathname.startsWith('/api-keys') ||
    pathname.startsWith('/tenant') ||
    pathname.startsWith('/audit') ||
    pathname.startsWith('/alerts') ||
    pathname.startsWith('/docs')
  ) {
    return ['group-security'];
  }
  return ['group-retrieval'];
}

const advancedPathPrefixes = [
  '/api-keys',
  '/retrieval-lab',
  '/agent-diagnostics',
  '/trace-logs',
  '/docs',
  '/evaluation',
  '/quality-monitor',
  '/strategy-center',
  '/tenant',
  '/cost-ops',
  '/audit',
  '/alerts',
  '/reports',
  '/semantic-cache',
  '/embedding-cache',
  '/vector-ops',
];

/** 判断路径是否属于专业控制台深链。 */
export function isAdvancedPath(pathname: string): boolean {
  return advancedPathPrefixes.some((prefix) => pathname.startsWith(prefix));
}

/** 按当前路由生成自然中文面包屑。 */
export function getBreadcrumbItems(
  pathname: string,
  selectedBaseName?: string
): NavigationBreadcrumbItem[] {
  const home: NavigationBreadcrumbItem = { label: '对话问答', href: '/chat' };

  if (pathname.startsWith('/knowledge-bases/')) {
    return [
      { label: '我的资料库', href: '/knowledge-bases' },
      { label: selectedBaseName ?? '资料库详情' },
    ];
  }
  if (pathname.startsWith('/knowledge-bases') || pathname.startsWith('/library')) {
    return [{ label: '我的资料库' }];
  }
  if (pathname.startsWith('/chat')) {
    return [{ label: '对话问答' }];
  }
  if (pathname.startsWith('/integrations') || pathname.startsWith('/connect')) {
    return [{ label: '连接外部 AI' }];
  }
  if (pathname.startsWith('/model-settings') || pathname.startsWith('/settings')) {
    return [{ label: '模型与偏好' }];
  }
  if (pathname.startsWith('/dashboard')) {
    return [{ label: '运维与成本' }, { label: '运行总览' }];
  }
  if (pathname.startsWith('/agent-diagnostics')) {
    return [{ label: '检索与诊断' }, { label: 'Agent 诊断台' }];
  }
  if (pathname.startsWith('/retrieval-lab/debug')) {
    return [
      { label: '检索与诊断' },
      { label: '检索实验室', href: '/retrieval-lab' },
      { label: '链路分析' },
    ];
  }
  if (pathname.startsWith('/retrieval-lab')) {
    return [{ label: '检索与诊断' }, { label: '检索实验室' }];
  }
  if (pathname.startsWith('/trace-logs/retrieval')) {
    return [{ label: '检索与诊断' }, { label: '检索链路日志' }];
  }
  if (pathname.startsWith('/trace-logs/ingest')) {
    return [{ label: '检索与诊断' }, { label: '入库处理日志' }];
  }
  if (pathname.startsWith('/evaluation/reports/')) {
    return [
      { label: '评测与策略' },
      { label: '评测任务与报告', href: '/evaluation/runs' },
      { label: '评测报告' },
    ];
  }
  if (pathname.startsWith('/evaluation/runs')) {
    return [{ label: '评测与策略' }, { label: '评测任务与报告' }];
  }
  if (pathname.startsWith('/evaluation/datasets')) {
    return [{ label: '评测与策略' }, { label: '评测数据集' }];
  }
  if (pathname.startsWith('/evaluation')) {
    return [{ label: '评测与策略' }, { label: '质量评测中心' }];
  }
  if (pathname.startsWith('/quality-monitor')) {
    return [{ label: '评测与策略' }, { label: '质量趋势监控' }];
  }
  if (pathname.startsWith('/strategy-center')) {
    return [{ label: '评测与策略' }, { label: '策略与灰度发布' }];
  }
  if (pathname.startsWith('/cost-ops/cost')) {
    return [{ label: '运维与成本' }, { label: '运行总览与成本' }];
  }
  if (pathname.startsWith('/cost-ops/vector-db') || pathname.startsWith('/vector-ops')) {
    return [{ label: '运维与成本' }, { label: '入库队列与向量索引' }];
  }
  if (pathname.startsWith('/semantic-cache')) {
    return [{ label: '运维与成本' }, { label: '语义缓存' }];
  }
  if (pathname.startsWith('/embedding-cache')) {
    return [{ label: '运维与成本' }, { label: 'Embedding 缓存' }];
  }
  if (pathname.startsWith('/reports/weekly')) {
    return [{ label: '运维与成本' }, { label: '周度运行报告' }];
  }
  if (pathname.startsWith('/api-keys')) {
    return [{ label: '权限与安全' }, { label: '接入密钥管理' }];
  }
  if (pathname.startsWith('/tenant/settings')) {
    return [{ label: '权限与安全' }, { label: '组织设置' }];
  }
  if (pathname.startsWith('/tenant/usage')) {
    return [{ label: '权限与安全' }, { label: '配额与用量' }];
  }
  if (pathname.startsWith('/audit')) {
    return [{ label: '权限与安全' }, { label: '操作审计日志' }];
  }
  if (pathname.startsWith('/alerts')) {
    return [{ label: '权限与安全' }, { label: '告警中心' }];
  }
  if (pathname.startsWith('/docs/integration')) {
    return [{ label: '权限与安全' }, { label: '接口接入文档' }];
  }

  return [home];
}
