'use client';

import { EyeInvisibleOutlined, EyeOutlined } from '@ant-design/icons';
import { Button, Tooltip } from 'antd';
import { useThemeStore } from '@/services/theme/theme-store';

export interface ZenPeekButtonProps {
  /** 当前页面是否处于可赏图的写真渲染态。 */
  isPhotoActive: boolean;
  /** 可选紧凑按钮样式（用于顶栏与登录页右上角）。 */
  compact?: boolean;
  className?: string;
}

/**
 * 一键赏图模式按钮（快捷键 Alt+H）。
 */
export function ZenPeekButton({ isPhotoActive, compact = false, className }: ZenPeekButtonProps) {
  const zenPeek = useThemeStore((state) => state.zenPeek);
  const toggleZenPeek = useThemeStore((state) => state.toggleZenPeek);

  const tooltipText = isPhotoActive
    ? zenPeek
      ? '退出赏图模式 (Esc)'
      : '赏图模式：隐藏卡片看清原图 (Alt+H)'
    : '切换到「个人写真」模式即可开启赏图';

  return (
    <Tooltip title={tooltipText}>
      <Button
        aria-label={zenPeek ? '退出赏图模式' : '赏图模式'}
        aria-pressed={zenPeek}
        className={className}
        disabled={!isPhotoActive}
        icon={zenPeek ? <EyeInvisibleOutlined /> : <EyeOutlined />}
        size="middle"
        type={zenPeek ? 'primary' : 'default'}
        onClick={toggleZenPeek}
      >
        {compact ? null : '赏图'}
      </Button>
    </Tooltip>
  );
}
