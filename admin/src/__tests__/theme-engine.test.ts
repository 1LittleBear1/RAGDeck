import { beforeEach, describe, expect, it } from 'vitest';
import {
  DEFAULT_PAGE_PHOTO_IDS,
  DEFAULT_THEME_PREFERENCES,
  resolveThemePageSlot,
} from '@/config/workspace-theme';
import { fromAppearanceContract, toAppearanceContract } from '@/services/theme/appearance-api';
import { computeMetricsFromRgba, FALLBACK_PHOTO_METRICS } from '@/services/theme/image-analyzer';
import { resetPhotoLibraryMemoryCache } from '@/services/theme/photo-library-db';
import {
  resolveThemeSurface,
  THEME_PREFERENCES_STORAGE_KEY,
  useThemeStore,
} from '@/services/theme/theme-store';

describe('智能主题与写真背景引擎', () => {
  beforeEach(() => {
    window.localStorage.clear();
    resetPhotoLibraryMemoryCache();
    useThemeStore.setState({
      preferences: {
        ...DEFAULT_THEME_PREFERENCES,
        pagePhotoIds: { ...DEFAULT_PAGE_PHOTO_IDS },
        focalPoint: { ...DEFAULT_THEME_PREFERENCES.focalPoint },
      },
      customPhotos: [],
      analyzedMetrics: {},
      zenPeek: false,
      hydrated: false,
      uploadingPhoto: false,
    });
  });

  it('根据像素 RGBA 自动区分浅色写真与暗色写真并生成协调强调色', () => {
    // 浅粉紫明亮像素
    const brightPixels = new Uint8ClampedArray([242, 210, 248, 255, 236, 200, 244, 255]);
    const brightMetrics = computeMetricsFromRgba(brightPixels);
    expect(brightMetrics.tone).toBe('light');
    expect(brightMetrics.luminance).toBeGreaterThanOrEqual(132);
    expect(brightMetrics.accentColor).toMatch(/^#[0-9a-f]{6}$/);

    // 蓝金暗调夜景像素
    const darkPixels = new Uint8ClampedArray([18, 32, 68, 255, 28, 48, 92, 255]);
    const darkMetrics = computeMetricsFromRgba(darkPixels);
    expect(darkMetrics.tone).toBe('dark');
    expect(darkMetrics.luminance).toBeLessThan(132);
    expect(darkMetrics.baseGradient).toContain('linear-gradient');

    // 空数据安全回退
    expect(computeMetricsFromRgba([])).toEqual(FALLBACK_PHOTO_METRICS);
  });

  it('支持四套主题模式切换、持久化与非法参数边界保护', async () => {
    const store = useThemeStore.getState();
    store.setMode('dark');
    store.setBlurPx(999);
    store.setVeilOpacity(-1);
    store.setCardOpacity(2);
    store.setFocalPoint({ x: 140, y: -10 });

    const next = useThemeStore.getState().preferences;
    expect(next.mode).toBe('dark');
    expect(next.blurPx).toBe(24);
    expect(next.veilOpacity).toBe(0.05);
    expect(next.cardOpacity).toBe(0.96);
    expect(next.focalPoint).toEqual({ x: 100, y: 0 });

    expect(window.localStorage.getItem(THEME_PREFERENCES_STORAGE_KEY)).toContain('"mode":"dark"');

    // 重新 hydrate 后能完整恢复本地配置
    useThemeStore.setState({ preferences: { ...DEFAULT_THEME_PREFERENCES } });
    await useThemeStore.getState().hydrate();
    expect(useThemeStore.getState().preferences.mode).toBe('dark');
    expect(useThemeStore.getState().preferences.blurPx).toBe(24);
  });

  it('专业控制台默认自动切回高可读浅色底色，开启延续开关后恢复写真渲染', () => {
    const state = useThemeStore.getState();

    const defaultAdvanced = resolveThemeSurface({
      preferences: state.preferences,
      customPhotos: [],
      analyzedMetrics: {},
      pageSlot: 'dashboard',
      isAdvancedMode: true,
    });
    expect(defaultAdvanced.effectiveMode).toBe('light');
    expect(defaultAdvanced.isPhotoActive).toBe(false);

    state.setEnablePhotoInAdvanced(true);
    const photoInAdvanced = resolveThemeSurface({
      preferences: useThemeStore.getState().preferences,
      customPhotos: [],
      analyzedMetrics: {},
      pageSlot: 'dashboard',
      isAdvancedMode: true,
    });
    expect(photoInAdvanced.effectiveMode).toBe('photo');
    expect(photoInAdvanced.isPhotoActive).toBe(true);
  });

  it('支持全站统一与按页面槽位绑定写真，并能强制覆盖玻璃明暗态', () => {
    const store = useThemeStore.getState();

    // 默认按页绑定：对话页默认使用暗调蓝金夜色，资料库页默认使用浅调彩窗花影
    const chatSurface = resolveThemeSurface({
      preferences: store.preferences,
      customPhotos: [],
      analyzedMetrics: {},
      pageSlot: 'chat',
    });
    expect(chatSurface.activePhoto?.id).toBe('builtin-chat');
    expect(chatSurface.resolvedTone).toBe('dark');

    // 手动强制浅色玻璃覆盖自动识别
    store.setGlassTonePreference('light');
    const forcedLight = resolveThemeSurface({
      preferences: useThemeStore.getState().preferences,
      customPhotos: [],
      analyzedMetrics: {},
      pageSlot: 'chat',
    });
    expect(forcedLight.resolvedTone).toBe('light');

    // 切换全站统一后，所有槽位共用同一张写真
    store.setPhotoScope('unified');
    store.selectPhoto('builtin-login');
    const unifiedChat = resolveThemeSurface({
      preferences: useThemeStore.getState().preferences,
      customPhotos: [],
      analyzedMetrics: {},
      pageSlot: 'chat',
    });
    expect(unifiedChat.activePhoto?.id).toBe('builtin-login');
  });

  it('支持本地上传自定义写真、自动设为当前背景以及删除后回退默认图', async () => {
    const file = new File(['fake-image-bytes'], 'my-cosplay.webp', { type: 'image/webp' });
    const saved = await useThemeStore.getState().uploadPhoto(file, 'chat');

    expect(saved.source).toBe('custom');
    expect(saved.name).toBe('my-cosplay');
    expect(useThemeStore.getState().customPhotos).toHaveLength(1);
    expect(useThemeStore.getState().preferences.pagePhotoIds.chat).toBe(saved.id);

    await useThemeStore.getState().removeCustomPhoto(saved.id);
    expect(useThemeStore.getState().customPhotos).toHaveLength(0);
    expect(useThemeStore.getState().preferences.pagePhotoIds.chat).toBe(
      DEFAULT_PAGE_PHOTO_IDS.chat
    );
  });

  it('正确映射路径到页面槽位并完成云端外观契约转换', () => {
    expect(resolveThemePageSlot('/login')).toBe('auth');
    expect(resolveThemePageSlot('/register')).toBe('auth');
    expect(resolveThemePageSlot('/chat')).toBe('chat');
    expect(resolveThemePageSlot('/knowledge-bases/10')).toBe('library');
    expect(resolveThemePageSlot('/integrations')).toBe('integrations');
    expect(resolveThemePageSlot('/model-settings')).toBe('settings');

    const contract = toAppearanceContract(DEFAULT_THEME_PREFERENCES);
    expect(fromAppearanceContract(contract)).toEqual(DEFAULT_THEME_PREFERENCES);
  });
});
