import type { ProductMode } from '@/services/workspace/mode-store';

export type WorkspacePhotoPageKey = 'dashboard' | 'knowledge-bases' | 'chat' | 'integrations';

export type WorkspacePhotoTheme = {
  pageKey: WorkspacePhotoPageKey;
  imageUrl: string;
  veilOpacity: number;
  cardOpacity: number;
};

export const workspacePhotoThemes: readonly WorkspacePhotoTheme[] = [
  {
    pageKey: 'dashboard',
    imageUrl: '/theme/workspace-dashboard.webp',
    veilOpacity: 0.22,
    cardOpacity: 0.88,
  },
  {
    pageKey: 'knowledge-bases',
    imageUrl: '/theme/workspace-knowledge-bases.webp',
    veilOpacity: 0.32,
    cardOpacity: 0.93,
  },
  {
    pageKey: 'chat',
    imageUrl: '/theme/workspace-chat.webp',
    veilOpacity: 0.24,
    cardOpacity: 0.66,
  },
  {
    pageKey: 'integrations',
    imageUrl: '/theme/workspace-integrations.webp',
    veilOpacity: 0.28,
    cardOpacity: 0.92,
  },
];

const themeByPageKey = new Map(workspacePhotoThemes.map((theme) => [theme.pageKey, theme]));

function matchesRoute(pathname: string, route: string): boolean {
  return pathname === route || pathname.startsWith(`${route}/`);
}

/**
 * 仅知识空间模式启用照片背景，专业控制台保持原有视觉。
 */
export function getWorkspacePhotoTheme(
  pathname: string,
  mode: ProductMode
): WorkspacePhotoTheme | null {
  if (mode !== 'workspace') {
    return null;
  }

  const normalizedPathname = pathname.split(/[?#]/, 1)[0];

  if (matchesRoute(normalizedPathname, '/dashboard')) {
    return themeByPageKey.get('dashboard') ?? null;
  }
  if (matchesRoute(normalizedPathname, '/knowledge-bases')) {
    return themeByPageKey.get('knowledge-bases') ?? null;
  }
  if (matchesRoute(normalizedPathname, '/chat')) {
    return themeByPageKey.get('chat') ?? null;
  }
  if (matchesRoute(normalizedPathname, '/integrations')) {
    return themeByPageKey.get('integrations') ?? null;
  }

  return null;
}
