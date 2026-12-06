import type { CSSProperties, ReactNode } from 'react';
import type { FocalPoint, ResolvedGlassTone, ThemeMode } from '@/types/theme';

type PhotoBackgroundVariant = 'auth' | 'workspace' | 'workspace-shell';

export interface PhotoPageBackgroundProps {
  imageUrl?: string;
  veilOpacity: number;
  children: ReactNode;
  cardOpacity?: number;
  blurPx?: number;
  focalPoint?: FocalPoint;
  glassTone?: ResolvedGlassTone;
  baseGradient?: string;
  themeMode?: ThemeMode;
  zenPeek?: boolean;
  testId?: string;
  variant?: PhotoBackgroundVariant;
}

type PhotoBackgroundStyle = CSSProperties & {
  '--photo-background-image': string;
  '--photo-background-veil-opacity': number;
  '--photo-card-opacity': number;
  '--photo-blur-px': string;
  '--photo-focal-x': string;
  '--photo-focal-y': string;
  '--photo-base-gradient': string;
};

/**
 * 四层全屏柔焦背景引擎：
 * Layer 1 主色渐变底色 -> Layer 2 全屏 cover 柔焦写真 -> Layer 3 自适应护眼遮罩 -> Layer 4 前景玻璃 UI。
 * 开启赏图模式（zenPeek）时，背景虚化平滑归零且前景自动隐去。
 */
export function PhotoPageBackground({
  imageUrl = '',
  veilOpacity,
  children,
  cardOpacity = 0.9,
  blurPx = 12,
  focalPoint = { x: 50, y: 25 },
  glassTone = 'light',
  baseGradient = 'linear-gradient(135deg, #f8fbff 0%, #fdf4ff 48%, #eff6ff 100%)',
  themeMode = 'photo',
  zenPeek = false,
  testId = 'photo-page-background',
  variant = 'workspace',
}: PhotoPageBackgroundProps) {
  const style: PhotoBackgroundStyle = {
    '--photo-background-image': imageUrl ? `url("${imageUrl}")` : 'none',
    '--photo-background-veil-opacity': veilOpacity,
    '--photo-card-opacity': cardOpacity,
    '--photo-blur-px': `${blurPx}px`,
    '--photo-focal-x': `${focalPoint.x}%`,
    '--photo-focal-y': `${focalPoint.y}%`,
    '--photo-base-gradient': baseGradient,
  };

  return (
    <div
      className={`photo-page-background photo-page-background--${variant} photo-page-background--mode-${themeMode}`}
      data-glass-tone={glassTone}
      data-image-url={imageUrl}
      data-testid={testId}
      data-theme-mode={themeMode}
      data-zen-peek={zenPeek ? 'true' : 'false'}
      style={style}
    >
      <div aria-hidden="true" className="photo-page-background__base" />
      <div aria-hidden="true" className="photo-page-background__photo" />
      <div aria-hidden="true" className="photo-page-background__veil" />
      <div className="photo-page-background__content">{children}</div>
    </div>
  );
}
