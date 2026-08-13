import type { ReactNode } from 'react';
import {
  AlertOutlined,
  ApiOutlined,
  AppstoreOutlined,
  BarChartOutlined,
  BookOutlined,
  ControlOutlined,
  CloudServerOutlined,
  DatabaseOutlined,
  ExperimentOutlined,
  FileSearchOutlined,
  FolderOpenOutlined,
  InboxOutlined,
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

export const workspaceNavItems: NavItem[] = [
  { key: '/dashboard', label: '开始', href: '/dashboard', icon: <BarChartOutlined /> },
  {
    key: '/knowledge-bases',
    label: '知识库',
    href: '/knowledge-bases',
    icon: <DatabaseOutlined />,
  },
  {
    key: '/chat',
    label: '知识问答',
    href: '/chat',
    icon: <MessageOutlined />,
  },
  {
    key: '/model-settings',
    label: '我的模型',
    href: '/model-settings',
    icon: <CloudServerOutlined />,
  },
  {
    key: '/agent-diagnostics',
    label: 'Agent 检索诊断',
    href: '/agent-diagnostics',
    icon: <SafetyCertificateOutlined />,
  },
  {
    key: '/integrations',
    label: 'Agent 接入',
    href: '/integrations',
    icon: <ApiOutlined />,
  },
];

export const advancedNavItems: NavItem[] = [
  { key: '/dashboard', label: '工作台', href: '/dashboard', icon: <BarChartOutlined /> },
  {
    key: '/knowledge-bases',
    label: '知识库',
    href: '/knowledge-bases',
    icon: <DatabaseOutlined />,
  },
  {
    key: '/api-keys',
    label: '接入密钥',
    href: '/api-keys',
    icon: <ControlOutlined />,
  },
  {
    key: '/model-settings',
    label: '我的模型',
    href: '/model-settings',
    icon: <CloudServerOutlined />,
  },
  {
    key: '/retrieval-lab',
    label: '检索调优',
    href: '/retrieval-lab',
    icon: <ExperimentOutlined />,
  },
  {
    key: '/agent-diagnostics',
    label: 'Agent 检索诊断',
    href: '/agent-diagnostics',
    icon: <SafetyCertificateOutlined />,
  },
  {
    key: '/trace-logs',
    label: '链路追踪',
    href: '/trace-logs',
    icon: <FileSearchOutlined />,
    children: [
      { key: '/trace-logs/retrieval', label: '检索日志', href: '/trace-logs/retrieval' },
      { key: '/trace-logs/ingest', label: '入库日志', href: '/trace-logs/ingest' },
    ],
  },
  {
    key: '/docs',
    label: '接入文档',
    icon: <BookOutlined />,
    children: [{ key: '/docs/integration', label: '集成指南', href: '/docs/integration' }],
  },
  {
    key: '/evaluation',
    label: '质量评测',
    href: '/evaluation',
    icon: <BookOutlined />,
    children: [
      { key: '/evaluation/datasets', label: '评测样本', href: '/evaluation/datasets' },
      { key: '/evaluation/runs', label: '评测任务', href: '/evaluation/runs' },
    ],
  },
  {
    key: '/quality-monitor',
    label: '质量监控',
    href: '/quality-monitor',
    icon: <AppstoreOutlined />,
  },
  {
    key: '/strategy-center',
    label: '策略管理',
    href: '/strategy-center',
    icon: <SettingOutlined />,
  },
  {
    key: '/tenant',
    label: '组织',
    icon: <SettingOutlined />,
    children: [
      { key: '/tenant/settings', label: '组织设置', href: '/tenant/settings' },
      { key: '/tenant/usage', label: '组织用量', href: '/tenant/usage' },
    ],
  },
  {
    key: '/cost-ops',
    label: '成本与运维',
    icon: <WalletOutlined />,
    children: [
      { key: '/cost-ops/cost', label: '成本分析', href: '/cost-ops/cost' },
      { key: '/cost-ops/vector-db', label: '向量库运维', href: '/cost-ops/vector-db' },
    ],
  },
  { key: '/audit', label: '审计中心', href: '/audit', icon: <FolderOpenOutlined /> },
  { key: '/alerts', label: '告警中心', href: '/alerts', icon: <AlertOutlined /> },
  {
    key: '/reports',
    label: '报告',
    icon: <InboxOutlined />,
    children: [{ key: '/reports/weekly', label: '周报', href: '/reports/weekly' }],
  },
  {
    key: '/semantic-cache',
    label: '语义缓存',
    icon: <SafetyCertificateOutlined />,
    children: [
      { key: '/semantic-cache/overview', label: '语义缓存', href: '/semantic-cache' },
      { key: '/embedding-cache', label: 'Embedding 缓存', href: '/embedding-cache' },
    ],
  },
  {
    key: '/vector-ops',
    label: '向量库运维',
    href: '/vector-ops',
    icon: <DatabaseOutlined />,
  },
];

/**
 * 保持导航隐藏规则与页面权限判断一致；导航隐藏不能替代服务端鉴权。
 */
export function filterNavigationItems(items: NavItem[], role?: UserRole): NavItem[] {
  return items.flatMap((item) => {
    if (item.key === '/api-keys' && !canManageAPIKey(role)) {
      return [];
    }

    if (item.key !== '/tenant') {
      return [{ ...item, children: item.children?.map((child) => ({ ...child })) }];
    }

    const children = (item.children ?? []).filter((child) => {
      if (child.key === '/tenant/settings') {
        return canViewTenantSettings(role);
      }
      if (child.key === '/tenant/usage') {
        return canViewUsage(role);
      }
      return true;
    });

    return children.length > 0 ? [{ ...item, children }] : [];
  });
}

export function getNavigationItems(mode: ProductMode, role?: UserRole): NavItem[] {
  if (mode === 'workspace') {
    return workspaceNavItems.map((item) => ({ ...item }));
  }

  return filterNavigationItems(advancedNavItems, role);
}

export function getSelectedNavKey(pathname: string): string {
  if (pathname.startsWith('/trace-logs/ingest')) {
    return '/trace-logs/ingest';
  }
  if (pathname.startsWith('/trace-logs/retrieval')) {
    return '/trace-logs/retrieval';
  }
  if (pathname.startsWith('/evaluation/reports/')) {
    return '/evaluation/runs';
  }
  if (pathname.startsWith('/docs/integration')) {
    return '/docs/integration';
  }
  if (pathname.startsWith('/evaluation/datasets')) {
    return '/evaluation/datasets';
  }
  if (pathname.startsWith('/evaluation/runs')) {
    return '/evaluation/runs';
  }
  if (pathname.startsWith('/evaluation')) {
    return '/evaluation';
  }
  if (pathname.startsWith('/strategy-center')) {
    return '/strategy-center';
  }
  if (pathname.startsWith('/cost-ops/cost')) {
    return '/cost-ops/cost';
  }
  if (pathname.startsWith('/cost-ops/vector-db')) {
    return '/cost-ops/vector-db';
  }
  if (pathname.startsWith('/tenant/settings')) {
    return '/tenant/settings';
  }
  if (pathname.startsWith('/tenant/usage')) {
    return '/tenant/usage';
  }
  if (pathname.startsWith('/reports/weekly')) {
    return '/reports/weekly';
  }
  if (pathname.startsWith('/semantic-cache')) {
    return '/semantic-cache/overview';
  }
  if (pathname.startsWith('/embedding-cache')) {
    return '/embedding-cache';
  }
  if (pathname.startsWith('/quality-monitor')) {
    return '/quality-monitor';
  }
  if (pathname.startsWith('/knowledge-bases')) {
    return '/knowledge-bases';
  }
  if (pathname.startsWith('/api-keys')) {
    return '/api-keys';
  }
  if (pathname.startsWith('/model-settings')) {
    return '/model-settings';
  }
  if (pathname.startsWith('/agent-diagnostics')) {
    return '/agent-diagnostics';
  }
  if (pathname.startsWith('/retrieval-lab')) {
    return '/retrieval-lab';
  }
  if (pathname.startsWith('/trace-logs')) {
    return '/trace-logs';
  }
  if (pathname.startsWith('/vector-ops')) {
    return '/vector-ops';
  }
  if (pathname.startsWith('/audit')) {
    return '/audit';
  }
  if (pathname.startsWith('/alerts')) {
    return '/alerts';
  }
  if (pathname.startsWith('/chat')) {
    return '/chat';
  }
  if (pathname.startsWith('/integrations')) {
    return '/integrations';
  }
  return '/dashboard';
}

export function getOpenKeys(pathname: string): string[] {
  if (pathname.startsWith('/trace-logs')) {
    return ['/trace-logs'];
  }
  if (pathname.startsWith('/evaluation')) {
    return ['/evaluation'];
  }
  if (pathname.startsWith('/docs')) {
    return ['/docs'];
  }
  if (pathname.startsWith('/tenant')) {
    return ['/tenant'];
  }
  if (pathname.startsWith('/cost-ops')) {
    return ['/cost-ops'];
  }
  if (pathname.startsWith('/reports')) {
    return ['/reports'];
  }
  if (pathname.startsWith('/semantic-cache') || pathname.startsWith('/embedding-cache')) {
    return ['/semantic-cache'];
  }
  return [];
}

const advancedPathPrefixes = [
  '/api-keys',
  '/retrieval-lab',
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

export function isAdvancedPath(pathname: string): boolean {
  return advancedPathPrefixes.some((prefix) => pathname.startsWith(prefix));
}

export function getBreadcrumbItems(
  pathname: string,
  selectedBaseName?: string
): NavigationBreadcrumbItem[] {
  const home: NavigationBreadcrumbItem = { label: '开始', href: '/dashboard' };

  if (pathname.startsWith('/knowledge-bases/')) {
    return [
      home,
      { label: '知识库', href: '/knowledge-bases' },
      { label: selectedBaseName ?? '知识库详情' },
    ];
  }
  if (pathname.startsWith('/knowledge-bases')) {
    return [home, { label: '知识库' }];
  }
  if (pathname.startsWith('/chat')) {
    return [home, { label: '知识问答' }];
  }
  if (pathname.startsWith('/integrations')) {
    return [home, { label: 'Agent 接入' }];
  }
  if (pathname.startsWith('/agent-diagnostics')) {
    return [home, { label: 'Agent 检索诊断' }];
  }
  if (pathname.startsWith('/api-keys')) {
    return [home, { label: '接入密钥' }];
  }
  if (pathname.startsWith('/model-settings')) {
    return [home, { label: '我的模型' }];
  }
  if (pathname.startsWith('/docs/integration')) {
    return [home, { label: '接入文档' }, { label: '集成指南' }];
  }
  if (pathname.startsWith('/retrieval-lab/debug')) {
    return [home, { label: '检索调优', href: '/retrieval-lab' }, { label: '链路分析' }];
  }
  if (pathname.startsWith('/retrieval-lab')) {
    return [home, { label: '检索调优' }];
  }
  if (pathname.startsWith('/trace-logs/retrieval')) {
    return [home, { label: '链路追踪' }, { label: '检索日志' }];
  }
  if (pathname.startsWith('/trace-logs/ingest')) {
    return [home, { label: '链路追踪' }, { label: '入库日志' }];
  }
  if (pathname.startsWith('/tenant/settings')) {
    return [home, { label: '组织' }, { label: '组织设置' }];
  }
  if (pathname.startsWith('/tenant/usage')) {
    return [home, { label: '组织' }, { label: '组织用量' }];
  }
  if (pathname.startsWith('/evaluation/reports/')) {
    return [home, { label: '质量评测' }, { label: '评测任务' }, { label: '评测报告' }];
  }
  if (pathname.startsWith('/evaluation/runs')) {
    return [home, { label: '质量评测' }, { label: '评测任务' }];
  }
  if (pathname.startsWith('/evaluation/datasets')) {
    return [home, { label: '质量评测' }, { label: '评测样本' }];
  }
  if (pathname.startsWith('/evaluation')) {
    return [home, { label: '质量评测' }];
  }
  if (pathname.startsWith('/quality-monitor')) {
    return [home, { label: '质量监控' }];
  }
  if (pathname.startsWith('/strategy-center')) {
    return [home, { label: '策略管理' }];
  }
  if (pathname.startsWith('/cost-ops/cost')) {
    return [home, { label: '成本与运维' }, { label: '成本分析' }];
  }
  if (pathname.startsWith('/cost-ops/vector-db')) {
    return [home, { label: '成本与运维' }, { label: '向量库运维' }];
  }
  if (pathname.startsWith('/audit')) {
    return [home, { label: '审计中心' }];
  }
  if (pathname.startsWith('/alerts')) {
    return [home, { label: '告警中心' }];
  }
  if (pathname.startsWith('/reports/weekly')) {
    return [home, { label: '报告' }, { label: '周报' }];
  }
  if (pathname.startsWith('/semantic-cache')) {
    return [home, { label: '语义缓存' }, { label: '语义缓存总览' }];
  }
  if (pathname.startsWith('/embedding-cache')) {
    return [home, { label: '语义缓存' }, { label: 'Embedding 缓存' }];
  }
  if (pathname.startsWith('/vector-ops')) {
    return [home, { label: '向量库运维' }];
  }

  return [{ label: '开始' }];
}
