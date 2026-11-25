'use client';

import { useMemo } from 'react';
import { DatabaseOutlined } from '@ant-design/icons';
import { Layout, Typography } from 'antd';
import { ThemeStudioPopover } from '@/components/theme/theme-studio-popover';
import { ZenPeekButton } from '@/components/theme/zen-peek-button';
import { PhotoPageBackground } from '@/components/ui/photo-page-background';
import { resolveThemeSurface, useThemeStore } from '@/services/theme/theme-store';

const { Content } = Layout;
const { Paragraph, Text, Title } = Typography;

export function AuthShell({
  title,
  description,
  backgroundImageUrl,
  children,
}: {
  title: string;
  description: string;
  backgroundImageUrl?: string;
  children: React.ReactNode;
}) {
  const preferences = useThemeStore((state) => state.preferences);
  const customPhotos = useThemeStore((state) => state.customPhotos);
  const analyzedMetrics = useThemeStore((state) => state.analyzedMetrics);
  const zenPeek = useThemeStore((state) => state.zenPeek);

  const surface = useMemo(
    () =>
      resolveThemeSurface({
        preferences,
        customPhotos,
        analyzedMetrics,
        pageSlot: 'auth',
        isAdvancedMode: false,
      }),
    [analyzedMetrics, customPhotos, preferences]
  );

  // 优先采用用户在主题面板选定的写真；若显式传入背景且用户仍为默认预设，则平滑兼容。
  const effectiveImageUrl = surface.isPhotoActive
    ? surface.activePhoto?.url || backgroundImageUrl || '/theme/login-anime.webp'
    : '';

  const isDarkCaption = surface.resolvedTone === 'dark';

  const content = (
    <Content className="auth-scene auth-scene--cinema">
      {/* 顶部克制浮动栏：左侧简洁品牌标识，右侧主题切换与一键赏图 */}
      <header className="flex items-center justify-between gap-4">
        <div className="flex items-center gap-2.5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-500 to-blue-600 text-base text-white shadow-md">
            <DatabaseOutlined aria-hidden />
          </div>
          <div>
            <div
              className={`text-base font-semibold tracking-tight ${
                isDarkCaption ? 'text-slate-50' : 'text-slate-900'
              }`}
            >
              RAGDeck
            </div>
            <div className={`text-xs ${isDarkCaption ? 'text-slate-300' : 'text-slate-600'}`}>
              你的可溯源 AI 知识库
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <ThemeStudioPopover pageSlot="auth" showAdvancedToggle={false} />
          <ZenPeekButton compact isPhotoActive={surface.isPhotoActive} />
        </div>
      </header>

      {/* 中部主体：左侧大面积留白透出完整写真氛围，右侧单张轻磨砂悬浮表单卡 */}
      <div className="mx-auto my-auto flex w-full max-w-[1280px] flex-1 flex-col justify-center gap-6 py-4 lg:flex-row lg:items-end lg:justify-between lg:py-6">
        <section
          aria-labelledby="ragdeck-brand-title"
          className="auth-brand-caption space-y-3.5 lg:pb-4"
        >
          <Title
            id="ragdeck-brand-title"
            level={1}
            className={`!mb-0 !text-3xl !font-bold !leading-snug tracking-tight sm:!text-4xl ${
              isDarkCaption
                ? '!text-white drop-shadow-[0_2px_18px_rgba(0,0,0,0.45)]'
                : '!text-slate-900 drop-shadow-[0_2px_16px_rgba(255,255,255,0.85)]'
            }`}
          >
            把你的文档，变成随时查得准的 AI 知识大脑
          </Title>

          <Paragraph
            className={`!mb-0 max-w-md text-sm leading-relaxed sm:text-base ${
              isDarkCaption ? '!text-slate-200' : '!text-slate-700'
            }`}
          >
            拖入文档即可开始问答，每条回答都标出原文出处，也能一键接入你常用的 AI 客户端。
          </Paragraph>

          <div className="flex flex-wrap gap-2 pt-1" aria-label="核心体验标签">
            <span className="auth-brand-pill">原文溯源问答</span>
            <span className="auth-brand-pill">多资料库管理</span>
            <span className="auth-brand-pill">一键接入外部 AI</span>
          </div>
        </section>

        <section
          aria-labelledby="auth-form-title"
          className="auth-form-panel w-full max-w-[400px] self-center p-6 sm:p-8 lg:self-center"
        >
          <div className="mb-6">
            <Title level={2} className="!mb-1.5 !text-2xl !font-semibold">
              <span id="auth-form-title">{title}</span>
            </Title>
            <Text type="secondary" className="text-sm">
              {description}
            </Text>
          </div>
          {children}
        </section>
      </div>

      {/* 底部轻量胶囊条，确保在亮/暗写真背景下均清晰可读 */}
      <footer className="flex items-center justify-between gap-3 text-xs">
        <span className="auth-footer-chip">RAGDeck · 个人与团队 AI 知识库工作台</span>
        {surface.isPhotoActive ? (
          <span className="auth-footer-chip hidden sm:inline-flex">
            按 Alt+H 可随时隐藏卡片欣赏背景
          </span>
        ) : null}
      </footer>
    </Content>
  );

  return (
    <Layout className="min-h-screen bg-transparent">
      <PhotoPageBackground
        baseGradient={surface.baseGradient}
        blurPx={preferences.blurPx}
        cardOpacity={preferences.cardOpacity}
        focalPoint={preferences.focalPoint}
        glassTone={surface.resolvedTone}
        imageUrl={effectiveImageUrl}
        testId="login-photo-background"
        themeMode={surface.effectiveMode}
        variant="auth"
        veilOpacity={preferences.veilOpacity}
        zenPeek={zenPeek && surface.isPhotoActive}
      >
        {content}
      </PhotoPageBackground>
    </Layout>
  );
}
