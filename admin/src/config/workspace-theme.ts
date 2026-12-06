import type { ProductMode } from '@/services/workspace/mode-store';
import type { ThemeMode, ThemePageSlot, ThemePhotoItem, ThemePreferences } from '@/types/theme';

export type WorkspacePhotoPageKey =
  | 'dashboard'
  | 'knowledge-bases'
  | 'chat'
  | 'integrations'
  | 'model-settings';

export type WorkspacePhotoTheme = {
  pageKey: WorkspacePhotoPageKey;
  imageUrl: string;
  veilOpacity: number;
  cardOpacity: number;
};

/** 主题模式卡片展示元数据。 */
export type ThemeModeOption = {
  mode: ThemeMode;
  label: string;
  shortDesc: string;
  previewClass: string;
};

export const THEME_MODE_OPTIONS: readonly ThemeModeOption[] = [
  {
    mode: 'photo',
    label: '个人写真',
    shortDesc: '柔焦铺底 · 玻璃态',
    previewClass: 'theme-mode-swatch--photo',
  },
  {
    mode: 'light',
    label: '纯净白',
    shortDesc: '专注学习 · 零干扰',
    previewClass: 'theme-mode-swatch--light',
  },
  {
    mode: 'dark',
    label: '极客暗夜',
    shortDesc: '深石板灰 · 夜间护眼',
    previewClass: 'theme-mode-swatch--dark',
  },
  {
    mode: 'aurora',
    label: '柔光渐变',
    shortDesc: '低饱和弥散光晕',
    previewClass: 'theme-mode-swatch--aurora',
  },
];

/** 内置 5 套个人写真预设（已按真实画面明暗校准，加载后仍会通过 Canvas 动态精算）。 */
export const BUILTIN_PHOTO_PRESETS: readonly ThemePhotoItem[] = [
  {
    id: 'builtin-login',
    name: '星光花海',
    source: 'builtin',
    url: '/theme/login-anime.webp',
    focalPoint: { x: 50, y: 25 },
    metrics: {
      luminance: 168,
      tone: 'light',
      dominantColor: '#e9d5ff',
      accentColor: '#7c3aed',
      baseGradient: 'linear-gradient(135deg, #fdf4ff 0%, #f5f3ff 52%, #fdf2f8 100%)',
    },
  },
  {
    id: 'builtin-chat',
    name: '蓝金夜色',
    source: 'builtin',
    url: '/theme/workspace-chat.webp',
    focalPoint: { x: 50, y: 24 },
    metrics: {
      luminance: 88,
      tone: 'dark',
      dominantColor: '#1e293b',
      accentColor: '#38bdf8',
      baseGradient: 'linear-gradient(135deg, #0f172a 0%, #1e293b 52%, #172554 100%)',
    },
  },
  {
    id: 'builtin-library',
    name: '彩窗花影',
    source: 'builtin',
    url: '/theme/workspace-knowledge-bases.webp',
    focalPoint: { x: 50, y: 25 },
    metrics: {
      luminance: 170,
      tone: 'light',
      dominantColor: '#ddd6fe',
      accentColor: '#8b5cf6',
      baseGradient: 'linear-gradient(135deg, #f5f3ff 0%, #fdf4ff 52%, #eff6ff 100%)',
    },
  },
  {
    id: 'builtin-dashboard',
    name: '柔光花庭',
    source: 'builtin',
    url: '/theme/workspace-dashboard.webp',
    focalPoint: { x: 50, y: 25 },
    metrics: {
      luminance: 166,
      tone: 'light',
      dominantColor: '#e9d5ff',
      accentColor: '#6366f1',
      baseGradient: 'linear-gradient(135deg, #f5f3ff 0%, #eff6ff 55%, #fdf2f8 100%)',
    },
  },
  {
    id: 'builtin-integrations',
    name: '流光暗夜',
    source: 'builtin',
    url: '/theme/workspace-integrations.webp',
    focalPoint: { x: 50, y: 24 },
    metrics: {
      luminance: 90,
      tone: 'dark',
      dominantColor: '#1e1b4b',
      accentColor: '#60a5fa',
      baseGradient: 'linear-gradient(135deg, #0f172a 0%, #1e1b4b 50%, #172554 100%)',
    },
  },
];

/** 各页面槽位的默认绑定写真。 */
export const DEFAULT_PAGE_PHOTO_IDS: Record<ThemePageSlot, string> = {
  auth: 'builtin-login',
  chat: 'builtin-chat',
  library: 'builtin-library',
  dashboard: 'builtin-dashboard',
  integrations: 'builtin-integrations',
  settings: 'builtin-dashboard',
};

/** 主题系统的默认偏好设置。 */
export const DEFAULT_THEME_PREFERENCES: ThemePreferences = {
  mode: 'photo',
  glassTonePreference: 'auto',
  photoScope: 'per-page',
  unifiedPhotoId: 'builtin-chat',
  pagePhotoIds: { ...DEFAULT_PAGE_PHOTO_IDS },
  blurPx: 12,
  veilOpacity: 0.26,
  cardOpacity: 0.82,
  focalPoint: { x: 50, y: 25 },
  enablePhotoInAdvanced: false,
};

/** 页面槽位的中文展示名称。 */
export const THEME_PAGE_SLOT_LABELS: Record<ThemePageSlot, string> = {
  auth: '登录与注册页',
  chat: '对话问答页',
  library: '我的资料库',
  dashboard: '概览页',
  integrations: '连接外部 AI',
  settings: '模型与偏好',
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
    veilOpacity: 0.28,
    cardOpacity: 0.86,
  },
  {
    pageKey: 'chat',
    imageUrl: '/theme/workspace-chat.webp',
    veilOpacity: 0.24,
    cardOpacity: 0.78,
  },
  {
    pageKey: 'integrations',
    imageUrl: '/theme/workspace-integrations.webp',
    veilOpacity: 0.26,
    cardOpacity: 0.86,
  },
  {
    pageKey: 'model-settings',
    imageUrl: '/theme/workspace-dashboard.webp',
    veilOpacity: 0.26,
    cardOpacity: 0.88,
  },
];

const themeByPageKey = new Map(workspacePhotoThemes.map((theme) => [theme.pageKey, theme]));

function matchesRoute(pathname: string, route: string): boolean {
  return pathname === route || pathname.startsWith(`${route}/`);
}

/** 将当前路径映射为可绑定独立写真的页面槽位。 */
export function resolveThemePageSlot(pathname: string): ThemePageSlot {
  const normalizedPathname = pathname.split(/[?#]/, 1)[0];

  if (matchesRoute(normalizedPathname, '/login') || matchesRoute(normalizedPathname, '/register')) {
    return 'auth';
  }
  if (matchesRoute(normalizedPathname, '/chat')) {
    return 'chat';
  }
  if (
    matchesRoute(normalizedPathname, '/knowledge-bases') ||
    matchesRoute(normalizedPathname, '/library')
  ) {
    return 'library';
  }
  if (
    matchesRoute(normalizedPathname, '/integrations') ||
    matchesRoute(normalizedPathname, '/connect')
  ) {
    return 'integrations';
  }
  if (
    matchesRoute(normalizedPathname, '/model-settings') ||
    matchesRoute(normalizedPathname, '/settings')
  ) {
    return 'settings';
  }
  return 'dashboard';
}

/**
 * 根据路由与模式解析默认写真配置；日常模式全量支持，专业控制台默认采用高可读底色。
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
  if (
    matchesRoute(normalizedPathname, '/knowledge-bases') ||
    matchesRoute(normalizedPathname, '/library')
  ) {
    return themeByPageKey.get('knowledge-bases') ?? null;
  }
  if (matchesRoute(normalizedPathname, '/chat')) {
    return themeByPageKey.get('chat') ?? null;
  }
  if (
    matchesRoute(normalizedPathname, '/integrations') ||
    matchesRoute(normalizedPathname, '/connect')
  ) {
    return themeByPageKey.get('integrations') ?? null;
  }
  if (
    matchesRoute(normalizedPathname, '/model-settings') ||
    matchesRoute(normalizedPathname, '/settings')
  ) {
    return themeByPageKey.get('model-settings') ?? null;
  }

  return null;
}
