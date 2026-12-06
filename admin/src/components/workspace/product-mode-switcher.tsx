'use client';

import { useEffect } from 'react';
import { Segmented } from 'antd';
import { type ProductMode, useProductModeStore } from '@/services/workspace/mode-store';

export type ProductModeSwitcherProps = {
  mode?: ProductMode;
  onModeChange?: (mode: ProductMode) => void;
  disabled?: boolean;
  className?: string;
};

const MODE_OPTIONS: Array<{ label: string; value: ProductMode }> = [
  { label: '日常使用', value: 'workspace' },
  { label: '专业控制台', value: 'advanced' },
];

export function ProductModeSwitcher({
  mode,
  onModeChange,
  disabled = false,
  className,
}: ProductModeSwitcherProps) {
  const storedMode = useProductModeStore((state) => state.mode);
  const setStoredMode = useProductModeStore((state) => state.setMode);
  const hydrateMode = useProductModeStore((state) => state.hydrateMode);
  const isControlled = mode !== undefined;
  const selectedMode = mode ?? storedMode;

  useEffect(() => {
    if (!isControlled) {
      hydrateMode();
    }
  }, [hydrateMode, isControlled]);

  const handleModeChange = (nextMode: ProductMode) => {
    if (!isControlled) {
      setStoredMode(nextMode);
    }
    onModeChange?.(nextMode);
  };

  return (
    <Segmented<ProductMode>
      aria-label="产品模式"
      className={className}
      disabled={disabled}
      options={MODE_OPTIONS}
      value={selectedMode}
      onChange={handleModeChange}
    />
  );
}
