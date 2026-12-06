'use client';

import { useEffect, useMemo, type ReactNode } from 'react';
import { usePathname } from 'next/navigation';
import { ConfigProvider, theme as antdTheme } from 'antd';
import { EyeInvisibleOutlined } from '@ant-design/icons';
import { isAdvancedPath } from '@/config/navigation';
import { resolveThemePageSlot } from '@/config/workspace-theme';
import { analyzeImageSource } from '@/services/theme/image-analyzer';
import { resolveThemeSurface, useThemeStore } from '@/services/theme/theme-store';
import { useProductModeStore } from '@/services/workspace/mode-store';

/**
 * 全局主题引擎 Provider：
 * - 启动时从 localStorage 与 IndexedDB 恢复用户偏好和个人写真库
 * - 对当前写真进行轻量 Canvas 明暗感知，自动切换浅色/深色 Ant Design 算法与强调色
 * - 注册全局赏图快捷键（Alt+H 切换，Esc 退出）并渲染赏图退出浮条
 */
export function ThemeProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname() ?? '/';
  const preferences = useThemeStore((state) => state.preferences);
  const customPhotos = useThemeStore((state) => state.customPhotos);
  const analyzedMetrics = useThemeStore((state) => state.analyzedMetrics);
  const zenPeek = useThemeStore((state) => state.zenPeek);
  const hydrate = useThemeStore((state) => state.hydrate);
  const setZenPeek = useThemeStore((state) => state.setZenPeek);
  const toggleZenPeek = useThemeStore((state) => state.toggleZenPeek);
  const recordAnalyzedMetrics = useThemeStore((state) => state.recordAnalyzedMetrics);
  const storedProductMode = useProductModeStore((state) => state.mode);

  const pageSlot = useMemo(() => resolveThemePageSlot(pathname), [pathname]);
  const isAdvancedMode =
    pageSlot !== 'auth' && (isAdvancedPath(pathname) || storedProductMode === 'advanced');

  const surface = useMemo(
    () =>
      resolveThemeSurface({
        preferences,
        customPhotos,
        analyzedMetrics,
        pageSlot,
        isAdvancedMode,
      }),
    [analyzedMetrics, customPhotos, isAdvancedMode, pageSlot, preferences]
  );

  // 首次挂载时恢复主题偏好与本地写真库。
  useEffect(() => {
    void hydrate();
  }, [hydrate]);

  // 自动感知当前生效写真的实际亮度与主色，缓存结果避免重复采样。
  useEffect(() => {
    const activePhoto = surface.activePhoto;
    if (!activePhoto || !activePhoto.url || analyzedMetrics[activePhoto.id]) {
      return;
    }

    let cancelled = false;
    void analyzeImageSource(activePhoto.url, activePhoto.metrics).then((metrics) => {
      if (!cancelled) {
        recordAnalyzedMetrics(activePhoto.id, metrics);
      }
    });

    return () => {
      cancelled = true;
    };
  }, [analyzedMetrics, recordAnalyzedMetrics, surface.activePhoto]);

  // 将当前主题状态同步到根节点属性，驱动全局 CSS 变量与明暗样式。
  useEffect(() => {
    if (typeof document === 'undefined') {
      return;
    }
    const root = document.documentElement;
    root.dataset.themeMode = surface.effectiveMode;
    root.dataset.surfaceTone = surface.resolvedTone;
    root.dataset.zenPeek = zenPeek && surface.isPhotoActive ? 'true' : 'false';
    root.style.setProperty('--ragdeck-accent', surface.accentColor);
    root.style.setProperty('--ragdeck-base-gradient', surface.baseGradient);
    root.style.setProperty('--ragdeck-card-opacity', String(preferences.cardOpacity));
  }, [preferences.cardOpacity, surface, zenPeek]);

  // 全局注册 Alt+H 切换赏图模式与 Esc 退出赏图模式。
  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && zenPeek) {
        event.preventDefault();
        setZenPeek(false);
        return;
      }

      if (
        event.altKey &&
        !event.ctrlKey &&
        !event.metaKey &&
        event.key.toLowerCase() === 'h' &&
        surface.isPhotoActive
      ) {
        event.preventDefault();
        toggleZenPeek();
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [setZenPeek, surface.isPhotoActive, toggleZenPeek, zenPeek]);

  const antdThemeConfig = useMemo(() => {
    const isDark = surface.resolvedTone === 'dark';
    return {
      algorithm: isDark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
      token: {
        colorPrimary: surface.accentColor,
        borderRadius: 10,
        ...(isDark
          ? {
              colorBgContainer: surface.isPhotoActive ? 'rgba(15, 23, 42, 0.72)' : '#161b26',
              colorBgElevated: surface.isPhotoActive ? 'rgba(18, 25, 42, 0.92)' : '#1c2333',
              colorBorder: 'rgba(148, 163, 184, 0.24)',
              colorText: '#f1f5f9',
              colorTextSecondary: '#cbd5e1',
              colorLink: '#93c5fd',
              colorLinkHover: '#bfdbfe',
            }
          : {
              colorText: '#0f172a',
              colorTextSecondary: '#475569',
            }),
      },
    };
  }, [surface.accentColor, surface.isPhotoActive, surface.resolvedTone]);

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {children}

      {zenPeek && surface.isPhotoActive ? (
        <div
          className="zen-peek-exit-layer"
          data-testid="zen-peek-overlay"
          role="dialog"
          aria-label="赏图模式"
          onClick={() => setZenPeek(false)}
        >
          <button
            type="button"
            className="zen-peek-exit-pill"
            onClick={(event) => {
              event.stopPropagation();
              setZenPeek(false);
            }}
          >
            <EyeInvisibleOutlined aria-hidden />
            <span>返回工作台（Esc / Alt+H）</span>
          </button>
        </div>
      ) : null}
    </ConfigProvider>
  );
}
