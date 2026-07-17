import type { CSSProperties, ReactNode } from 'react';

type PhotoBackgroundVariant = 'auth' | 'workspace' | 'workspace-shell';

export interface PhotoPageBackgroundProps {
  imageUrl: string;
  veilOpacity: number;
  children: ReactNode;
  cardOpacity?: number;
  testId?: string;
  variant?: PhotoBackgroundVariant;
}

type PhotoBackgroundStyle = CSSProperties & {
  '--photo-background-image': string;
  '--photo-background-veil-opacity': number;
  '--photo-card-opacity': number;
};

export function PhotoPageBackground({
  imageUrl,
  veilOpacity,
  children,
  cardOpacity = 0.9,
  testId = 'photo-page-background',
  variant = 'workspace',
}: PhotoPageBackgroundProps) {
  const style: PhotoBackgroundStyle = {
    '--photo-background-image': `url("${imageUrl}")`,
    '--photo-background-veil-opacity': veilOpacity,
    '--photo-card-opacity': cardOpacity,
  };

  return (
    <div
      className={`photo-page-background photo-page-background--${variant}`}
      data-image-url={imageUrl}
      data-testid={testId}
      style={style}
    >
      <div aria-hidden="true" className="photo-page-background__blur" />
      <div aria-hidden="true" className="photo-page-background__photo" />
      <div aria-hidden="true" className="photo-page-background__veil" />
      <div className="photo-page-background__content">{children}</div>
    </div>
  );
}
