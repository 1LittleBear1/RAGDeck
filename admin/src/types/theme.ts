/**
 * RAGDeck 个性化视觉与主题系统类型定义。
 */

/** 全站支持的四种主题模式：个人写真（默认）、纯净白、极客暗夜、柔光渐变。 */
export type ThemeMode = 'photo' | 'light' | 'dark' | 'aurora';

/** 玻璃态明暗偏好：自动按图片亮度感知，或手动强制浅色/深色玻璃。 */
export type GlassTonePreference = 'auto' | 'light' | 'dark';

/** 实际渲染使用的玻璃态明暗基调。 */
export type ResolvedGlassTone = 'light' | 'dark';

/** 写真背景作用域：全站统一使用一张图，或按页面槽位分别绑定。 */
export type PhotoScope = 'unified' | 'per-page';

/** 支持单独绑定写真背景的页面槽位。 */
export type ThemePageSlot = 'auth' | 'chat' | 'library' | 'dashboard' | 'integrations' | 'settings';

/** 写真构图焦点锚点（百分比坐标 0~100）。 */
export type FocalPoint = {
  x: number;
  y: number;
};

/** 从写真采样提取的明暗与主色视觉指标。 */
export type PhotoVisualMetrics = {
  /** 平均相对亮度（0~255）。 */
  luminance: number;
  /** 推荐的玻璃态明暗基调。 */
  tone: ResolvedGlassTone;
  /** 提取的主色（十六进制）。 */
  dominantColor: string;
  /** 适配主题交互控件的强调色（十六进制）。 */
  accentColor: string;
  /** Layer 1 渐变底色，防止加载闪烁。 */
  baseGradient: string;
};

/** 主题库中的单张写真条目（内置预设或用户本地上传）。 */
export type ThemePhotoItem = {
  id: string;
  name: string;
  source: 'builtin' | 'custom';
  url: string;
  metrics: PhotoVisualMetrics;
  focalPoint: FocalPoint;
  createdAt?: number;
  width?: number;
  height?: number;
};

/** 持久化在本地的主题与写真背景偏好。 */
export type ThemePreferences = {
  mode: ThemeMode;
  glassTonePreference: GlassTonePreference;
  photoScope: PhotoScope;
  unifiedPhotoId: string;
  pagePhotoIds: Record<ThemePageSlot, string>;
  blurPx: number;
  veilOpacity: number;
  cardOpacity: number;
  focalPoint: FocalPoint;
  enablePhotoInAdvanced: boolean;
};

/** 解析后的当前页面渲染外观快照。 */
export type ResolvedThemeSurface = {
  /** 当前实际渲染的主题模式（专业模式默认自动切回高可读浅色底，除非用户开启延续写真）。 */
  effectiveMode: ThemeMode;
  /** 实际使用的明暗基调（驱动 Ant Design 算法与前景文字对比度）。 */
  resolvedTone: ResolvedGlassTone;
  /** 是否处于写真渲染态。 */
  isPhotoActive: boolean;
  /** 当前生效的写真条目（非写真模式时为 null）。 */
  activePhoto: ThemePhotoItem | null;
  /** 强调色（用于主按钮与激活状态）。 */
  accentColor: string;
  /** 背景底色渐变。 */
  baseGradient: string;
};

/** 后端多端外观同步预留契约（GET/PUT /api/v1/user/appearance）。 */
export type UserAppearanceContract = {
  mode: ThemeMode;
  glass_tone_preference: GlassTonePreference;
  photo_scope: PhotoScope;
  unified_photo_id: string;
  page_photo_ids: Record<ThemePageSlot, string>;
  blur_px: number;
  veil_opacity: number;
  card_opacity: number;
  focal_point: FocalPoint;
  enable_photo_in_advanced: boolean;
};
