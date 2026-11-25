import { create } from 'zustand';
import {
  BUILTIN_PHOTO_PRESETS,
  DEFAULT_PAGE_PHOTO_IDS,
  DEFAULT_THEME_PREFERENCES,
} from '@/config/workspace-theme';
import type {
  FocalPoint,
  GlassTonePreference,
  PhotoScope,
  PhotoVisualMetrics,
  ResolvedGlassTone,
  ResolvedThemeSurface,
  ThemeMode,
  ThemePageSlot,
  ThemePhotoItem,
  ThemePreferences,
} from '@/types/theme';
import { analyzeImageSource, compressPhotoToWebp } from './image-analyzer';
import { deleteCustomPhoto, listCustomPhotos, saveCustomPhoto } from './photo-library-db';

export const THEME_PREFERENCES_STORAGE_KEY = 'ragdeck.themePreferences.v1';

const VALID_THEME_MODES: ReadonlySet<string> = new Set<ThemeMode>([
  'photo',
  'light',
  'dark',
  'aurora',
]);
const VALID_GLASS_TONES: ReadonlySet<string> = new Set<GlassTonePreference>([
  'auto',
  'light',
  'dark',
]);
const VALID_SCOPES: ReadonlySet<string> = new Set<PhotoScope>(['unified', 'per-page']);

function clampNumber(value: number, min: number, max: number, fallback: number): number {
  if (!Number.isFinite(value)) {
    return fallback;
  }
  return Math.max(min, Math.min(max, value));
}

function sanitizePreferences(raw: unknown): ThemePreferences {
  if (!raw || typeof raw !== 'object') {
    return {
      ...DEFAULT_THEME_PREFERENCES,
      pagePhotoIds: { ...DEFAULT_PAGE_PHOTO_IDS },
      focalPoint: { ...DEFAULT_THEME_PREFERENCES.focalPoint },
    };
  }

  const record = raw as Partial<ThemePreferences>;
  const mode: ThemeMode =
    typeof record.mode === 'string' && VALID_THEME_MODES.has(record.mode)
      ? (record.mode as ThemeMode)
      : DEFAULT_THEME_PREFERENCES.mode;

  const glassTonePreference: GlassTonePreference =
    typeof record.glassTonePreference === 'string' &&
    VALID_GLASS_TONES.has(record.glassTonePreference)
      ? (record.glassTonePreference as GlassTonePreference)
      : DEFAULT_THEME_PREFERENCES.glassTonePreference;

  const photoScope: PhotoScope =
    typeof record.photoScope === 'string' && VALID_SCOPES.has(record.photoScope)
      ? (record.photoScope as PhotoScope)
      : DEFAULT_THEME_PREFERENCES.photoScope;

  const pagePhotoIds: Record<ThemePageSlot, string> = {
    ...DEFAULT_PAGE_PHOTO_IDS,
    ...(record.pagePhotoIds && typeof record.pagePhotoIds === 'object' ? record.pagePhotoIds : {}),
  };

  const focalX = clampNumber(
    record.focalPoint?.x ?? DEFAULT_THEME_PREFERENCES.focalPoint.x,
    0,
    100,
    DEFAULT_THEME_PREFERENCES.focalPoint.x
  );
  const focalY = clampNumber(
    record.focalPoint?.y ?? DEFAULT_THEME_PREFERENCES.focalPoint.y,
    0,
    100,
    DEFAULT_THEME_PREFERENCES.focalPoint.y
  );

  return {
    mode,
    glassTonePreference,
    photoScope,
    unifiedPhotoId:
      typeof record.unifiedPhotoId === 'string' && record.unifiedPhotoId.trim().length > 0
        ? record.unifiedPhotoId
        : DEFAULT_THEME_PREFERENCES.unifiedPhotoId,
    pagePhotoIds,
    blurPx: clampNumber(
      record.blurPx ?? DEFAULT_THEME_PREFERENCES.blurPx,
      0,
      24,
      DEFAULT_THEME_PREFERENCES.blurPx
    ),
    veilOpacity: clampNumber(
      record.veilOpacity ?? DEFAULT_THEME_PREFERENCES.veilOpacity,
      0.05,
      0.65,
      DEFAULT_THEME_PREFERENCES.veilOpacity
    ),
    cardOpacity: clampNumber(
      record.cardOpacity ?? DEFAULT_THEME_PREFERENCES.cardOpacity,
      0.55,
      0.96,
      DEFAULT_THEME_PREFERENCES.cardOpacity
    ),
    focalPoint: { x: focalX, y: focalY },
    enablePhotoInAdvanced:
      typeof record.enablePhotoInAdvanced === 'boolean'
        ? record.enablePhotoInAdvanced
        : DEFAULT_THEME_PREFERENCES.enablePhotoInAdvanced,
  };
}

export function readStoredThemePreferences(): ThemePreferences {
  if (typeof window === 'undefined') {
    return sanitizePreferences(null);
  }

  try {
    const raw = window.localStorage.getItem(THEME_PREFERENCES_STORAGE_KEY);
    if (!raw) {
      return sanitizePreferences(null);
    }
    return sanitizePreferences(JSON.parse(raw));
  } catch {
    return sanitizePreferences(null);
  }
}

function persistThemePreferences(preferences: ThemePreferences): void {
  if (typeof window === 'undefined') {
    return;
  }

  try {
    window.localStorage.setItem(THEME_PREFERENCES_STORAGE_KEY, JSON.stringify(preferences));
  } catch {
    // localStorage 不可用时保持内存状态，不中断主题切换。
  }
}

export type ThemeStoreState = {
  preferences: ThemePreferences;
  customPhotos: ThemePhotoItem[];
  analyzedMetrics: Record<string, PhotoVisualMetrics>;
  zenPeek: boolean;
  hydrated: boolean;
  uploadingPhoto: boolean;
  hydrate: () => Promise<void>;
  setMode: (mode: ThemeMode) => void;
  setGlassTonePreference: (tone: GlassTonePreference) => void;
  setPhotoScope: (scope: PhotoScope) => void;
  selectPhoto: (photoId: string, pageSlot?: ThemePageSlot) => void;
  setBlurPx: (blurPx: number) => void;
  setVeilOpacity: (veilOpacity: number) => void;
  setCardOpacity: (cardOpacity: number) => void;
  setFocalPoint: (focalPoint: FocalPoint) => void;
  setEnablePhotoInAdvanced: (enabled: boolean) => void;
  setZenPeek: (active: boolean) => void;
  toggleZenPeek: () => void;
  uploadPhoto: (file: File, pageSlot?: ThemePageSlot) => Promise<ThemePhotoItem>;
  removeCustomPhoto: (id: string) => Promise<void>;
  recordAnalyzedMetrics: (photoId: string, metrics: PhotoVisualMetrics) => void;
  resetPreferences: () => void;
};

/** 合并内置预设与本地上传写真，并附加运行时 Canvas 采样到的精确明暗指标。 */
export function getAllThemePhotos(
  customPhotos: readonly ThemePhotoItem[],
  analyzedMetrics: Readonly<Record<string, PhotoVisualMetrics>>
): ThemePhotoItem[] {
  const builtins = BUILTIN_PHOTO_PRESETS.map((preset) => {
    const measured = analyzedMetrics[preset.id];
    return measured ? { ...preset, metrics: measured } : preset;
  });

  const customs = customPhotos.map((photo) => {
    const measured = analyzedMetrics[photo.id];
    return measured ? { ...photo, metrics: measured } : photo;
  });

  return [...customs, ...builtins];
}

/** 按作用域与页面槽位解析当前应展示的写真条目。 */
export function resolveActivePhoto(
  preferences: ThemePreferences,
  customPhotos: readonly ThemePhotoItem[],
  analyzedMetrics: Readonly<Record<string, PhotoVisualMetrics>>,
  pageSlot: ThemePageSlot
): ThemePhotoItem {
  const allPhotos = getAllThemePhotos(customPhotos, analyzedMetrics);
  const targetId =
    preferences.photoScope === 'unified'
      ? preferences.unifiedPhotoId
      : (preferences.pagePhotoIds[pageSlot] ?? DEFAULT_PAGE_PHOTO_IDS[pageSlot]);

  return (
    allPhotos.find((item) => item.id === targetId) ??
    allPhotos.find((item) => item.id === DEFAULT_PAGE_PHOTO_IDS[pageSlot]) ??
    allPhotos[0]
  );
}

/** 解析当前页面生效的渲染模式、明暗基调、强调色与渐变底色。 */
export function resolveThemeSurface(params: {
  preferences: ThemePreferences;
  customPhotos: readonly ThemePhotoItem[];
  analyzedMetrics: Readonly<Record<string, PhotoVisualMetrics>>;
  pageSlot: ThemePageSlot;
  isAdvancedMode?: boolean;
}): ResolvedThemeSurface {
  const { preferences, customPhotos, analyzedMetrics, pageSlot, isAdvancedMode = false } = params;

  const effectiveMode: ThemeMode =
    isAdvancedMode && preferences.mode === 'photo' && !preferences.enablePhotoInAdvanced
      ? 'light'
      : preferences.mode;

  if (effectiveMode === 'light') {
    return {
      effectiveMode: 'light',
      resolvedTone: 'light',
      isPhotoActive: false,
      activePhoto: null,
      accentColor: '#2563eb',
      baseGradient: 'linear-gradient(180deg, #f8fafc 0%, #f1f5f9 100%)',
    };
  }

  if (effectiveMode === 'dark') {
    return {
      effectiveMode: 'dark',
      resolvedTone: 'dark',
      isPhotoActive: false,
      activePhoto: null,
      accentColor: '#60a5fa',
      baseGradient: 'linear-gradient(180deg, #0f1117 0%, #111827 100%)',
    };
  }

  if (effectiveMode === 'aurora') {
    return {
      effectiveMode: 'aurora',
      resolvedTone: 'light',
      isPhotoActive: false,
      activePhoto: null,
      accentColor: '#6366f1',
      baseGradient:
        'radial-gradient(circle at 12% 18%, rgba(167, 139, 250, 0.28), transparent 40%), radial-gradient(circle at 86% 16%, rgba(56, 189, 248, 0.24), transparent 36%), radial-gradient(circle at 52% 88%, rgba(244, 114, 182, 0.18), transparent 44%), linear-gradient(135deg, #f8fafc 0%, #eef2ff 48%, #f0f9ff 100%)',
    };
  }

  const activePhoto = resolveActivePhoto(preferences, customPhotos, analyzedMetrics, pageSlot);
  const resolvedTone: ResolvedGlassTone =
    preferences.glassTonePreference === 'auto'
      ? activePhoto.metrics.tone
      : preferences.glassTonePreference;

  return {
    effectiveMode: 'photo',
    resolvedTone,
    isPhotoActive: true,
    activePhoto,
    accentColor: activePhoto.metrics.accentColor,
    baseGradient: activePhoto.metrics.baseGradient,
  };
}

function updatePreferences(
  set: (partial: Partial<ThemeStoreState>) => void,
  get: () => ThemeStoreState,
  updater: (prev: ThemePreferences) => ThemePreferences
): void {
  const next = sanitizePreferences(updater(get().preferences));
  persistThemePreferences(next);
  set({ preferences: next });
}

export const useThemeStore = create<ThemeStoreState>((set, get) => ({
  preferences: sanitizePreferences(null),
  customPhotos: [],
  analyzedMetrics: {},
  zenPeek: false,
  hydrated: false,
  uploadingPhoto: false,

  hydrate: async () => {
    const stored = readStoredThemePreferences();
    set({ preferences: stored });
    const photos = await listCustomPhotos();
    set({ customPhotos: photos, hydrated: true });
  },

  setMode: (mode) => {
    updatePreferences(set, get, (prev) => ({ ...prev, mode }));
    if (mode !== 'photo') {
      set({ zenPeek: false });
    }
  },

  setGlassTonePreference: (glassTonePreference) => {
    updatePreferences(set, get, (prev) => ({ ...prev, glassTonePreference }));
  },

  setPhotoScope: (photoScope) => {
    updatePreferences(set, get, (prev) => ({ ...prev, photoScope }));
  },

  selectPhoto: (photoId, pageSlot) => {
    updatePreferences(set, get, (prev) => {
      if (prev.photoScope === 'unified' || !pageSlot) {
        return {
          ...prev,
          mode: 'photo',
          unifiedPhotoId: photoId,
        };
      }
      return {
        ...prev,
        mode: 'photo',
        pagePhotoIds: {
          ...prev.pagePhotoIds,
          [pageSlot]: photoId,
        },
      };
    });
  },

  setBlurPx: (blurPx) => {
    updatePreferences(set, get, (prev) => ({ ...prev, blurPx }));
  },

  setVeilOpacity: (veilOpacity) => {
    updatePreferences(set, get, (prev) => ({ ...prev, veilOpacity }));
  },

  setCardOpacity: (cardOpacity) => {
    updatePreferences(set, get, (prev) => ({ ...prev, cardOpacity }));
  },

  setFocalPoint: (focalPoint) => {
    updatePreferences(set, get, (prev) => ({ ...prev, focalPoint }));
  },

  setEnablePhotoInAdvanced: (enablePhotoInAdvanced) => {
    updatePreferences(set, get, (prev) => ({ ...prev, enablePhotoInAdvanced }));
  },

  setZenPeek: (active) => {
    set({ zenPeek: active });
  },

  toggleZenPeek: () => {
    set((state) => ({ zenPeek: !state.zenPeek }));
  },

  uploadPhoto: async (file, pageSlot) => {
    set({ uploadingPhoto: true });
    try {
      const { blob, width, height } = await compressPhotoToWebp(file);
      const metrics = await analyzeImageSource(blob);
      const cleanName = file.name.replace(/\.[^.]+$/, '').slice(0, 24) || '我的写真';
      const id = `custom-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;

      const saved = await saveCustomPhoto({
        id,
        name: cleanName,
        blob,
        createdAt: Date.now(),
        width,
        height,
        metrics,
        focalPoint: { x: 50, y: 25 },
      });

      set((state) => ({
        customPhotos: [saved, ...state.customPhotos],
        analyzedMetrics: { ...state.analyzedMetrics, [saved.id]: metrics },
      }));

      get().selectPhoto(saved.id, pageSlot);
      return saved;
    } finally {
      set({ uploadingPhoto: false });
    }
  },

  removeCustomPhoto: async (id) => {
    await deleteCustomPhoto(id);
    set((state) => {
      const nextCustomPhotos = state.customPhotos.filter((item) => item.id !== id);
      const prev = state.preferences;
      const nextPagePhotoIds = { ...prev.pagePhotoIds };
      (Object.keys(nextPagePhotoIds) as ThemePageSlot[]).forEach((slot) => {
        if (nextPagePhotoIds[slot] === id) {
          nextPagePhotoIds[slot] = DEFAULT_PAGE_PHOTO_IDS[slot];
        }
      });

      const nextPreferences = sanitizePreferences({
        ...prev,
        unifiedPhotoId:
          prev.unifiedPhotoId === id
            ? DEFAULT_THEME_PREFERENCES.unifiedPhotoId
            : prev.unifiedPhotoId,
        pagePhotoIds: nextPagePhotoIds,
      });
      persistThemePreferences(nextPreferences);

      return {
        customPhotos: nextCustomPhotos,
        preferences: nextPreferences,
      };
    });
  },

  recordAnalyzedMetrics: (photoId, metrics) => {
    set((state) => ({
      analyzedMetrics: {
        ...state.analyzedMetrics,
        [photoId]: metrics,
      },
    }));
  },

  resetPreferences: () => {
    const defaults = sanitizePreferences(null);
    persistThemePreferences(defaults);
    set({ preferences: defaults, zenPeek: false });
  },
}));
