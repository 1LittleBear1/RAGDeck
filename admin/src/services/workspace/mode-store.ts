import { create } from 'zustand';

export type ProductMode = 'workspace' | 'advanced';

export const DEFAULT_PRODUCT_MODE: ProductMode = 'workspace';
export const PRODUCT_MODE_STORAGE_KEY = 'admin.productMode';

type ProductModeState = {
  mode: ProductMode;
  setMode: (mode: ProductMode) => void;
  hydrateMode: () => void;
};

export function isProductMode(value: string | null): value is ProductMode {
  return value === 'workspace' || value === 'advanced';
}

export function readProductModePreference(): ProductMode {
  if (typeof window === 'undefined') {
    return DEFAULT_PRODUCT_MODE;
  }

  try {
    const storedMode = window.localStorage.getItem(PRODUCT_MODE_STORAGE_KEY);
    return isProductMode(storedMode) ? storedMode : DEFAULT_PRODUCT_MODE;
  } catch {
    // localStorage 被浏览器策略禁用时，继续使用安全的默认模式。
    return DEFAULT_PRODUCT_MODE;
  }
}

function persistProductModePreference(mode: ProductMode): void {
  if (typeof window === 'undefined') {
    return;
  }

  try {
    window.localStorage.setItem(PRODUCT_MODE_STORAGE_KEY, mode);
  } catch {
    // 持久化失败不应阻断本次模式切换，当前会话仍保留内存状态。
  }
}

export const useProductModeStore = create<ProductModeState>((set) => ({
  mode: DEFAULT_PRODUCT_MODE,
  setMode: (mode) => {
    persistProductModePreference(mode);
    set({ mode });
  },
  hydrateMode: () => {
    set({ mode: readProductModePreference() });
  },
}));
