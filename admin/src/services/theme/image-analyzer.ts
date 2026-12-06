import type { PhotoVisualMetrics, ResolvedGlassTone } from '@/types/theme';

const SAMPLE_GRID_SIZE = 32;
const LUMINANCE_LIGHT_THRESHOLD = 132;
const MAX_UPLOAD_EDGE = 2560;
const WEBP_QUALITY = 0.85;

/** 默认视觉回退指标（当浏览器禁用 Canvas 或测试环境无解码能力时使用）。 */
export const FALLBACK_PHOTO_METRICS: PhotoVisualMetrics = {
  luminance: 152,
  tone: 'light',
  dominantColor: '#cbd5e1',
  accentColor: '#3b82f6',
  baseGradient: 'linear-gradient(135deg, #f8fafc 0%, #eef2ff 50%, #f1f5f9 100%)',
};

function clampByte(value: number): number {
  return Math.max(0, Math.min(255, Math.round(value)));
}

function rgbToHex(r: number, g: number, b: number): string {
  const toHex = (channel: number) => clampByte(channel).toString(16).padStart(2, '0');
  return `#${toHex(r)}${toHex(g)}${toHex(b)}`;
}

function rgbToHsl(r: number, g: number, b: number): { h: number; s: number; l: number } {
  const rn = r / 255;
  const gn = g / 255;
  const bn = b / 255;
  const max = Math.max(rn, gn, bn);
  const min = Math.min(rn, gn, bn);
  const l = (max + min) / 2;

  if (max === min) {
    return { h: 0, s: 0, l };
  }

  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  let h = 0;
  if (max === rn) {
    h = (gn - bn) / d + (gn < bn ? 6 : 0);
  } else if (max === gn) {
    h = (bn - rn) / d + 2;
  } else {
    h = (rn - gn) / d + 4;
  }

  return { h: (h / 6) * 360, s, l };
}

function hslToHex(h: number, s: number, l: number): string {
  const hn = (((h % 360) + 360) % 360) / 360;
  const sn = Math.max(0, Math.min(1, s));
  const ln = Math.max(0, Math.min(1, l));

  const hueToRgb = (p: number, q: number, t: number): number => {
    let tn = t;
    if (tn < 0) tn += 1;
    if (tn > 1) tn -= 1;
    if (tn < 1 / 6) return p + (q - p) * 6 * tn;
    if (tn < 1 / 2) return q;
    if (tn < 2 / 3) return p + (q - p) * (2 / 3 - tn) * 6;
    return p;
  };

  if (sn === 0) {
    const gray = ln * 255;
    return rgbToHex(gray, gray, gray);
  }

  const q = ln < 0.5 ? ln * (1 + sn) : ln + sn - ln * sn;
  const p = 2 * ln - q;
  return rgbToHex(
    hueToRgb(p, q, hn + 1 / 3) * 255,
    hueToRgb(p, q, hn) * 255,
    hueToRgb(p, q, hn - 1 / 3) * 255
  );
}

/**
 * 从 RGBA 像素数组计算平均亮度、玻璃态明暗基调、主色与协调强调色。
 * 纯函数实现，便于单元测试和服务端安全回退。
 */
export function computeMetricsFromRgba(data: ArrayLike<number>): PhotoVisualMetrics {
  const pixelCount = Math.floor(data.length / 4);
  if (pixelCount <= 0) {
    return FALLBACK_PHOTO_METRICS;
  }

  let totalR = 0;
  let totalG = 0;
  let totalB = 0;
  let totalLuminance = 0;
  let validPixels = 0;

  let bestAccentWeight = -1;
  let accentR = 99;
  let accentG = 102;
  let accentB = 241;

  for (let i = 0; i < pixelCount * 4; i += 4) {
    const alpha = data[i + 3] ?? 255;
    if (alpha < 32) {
      continue;
    }

    const r = data[i] ?? 0;
    const g = data[i + 1] ?? 0;
    const b = data[i + 2] ?? 0;
    const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;

    totalR += r;
    totalG += g;
    totalB += b;
    totalLuminance += lum;
    validPixels += 1;

    // 寻找中等亮度且饱和度更高的色相作为强调色，避免选中过暗或惨白的像素。
    const { s, l } = rgbToHsl(r, g, b);
    const lightnessBalance = 1 - Math.abs(l - 0.52) * 1.4;
    const accentWeight = s * Math.max(0.1, lightnessBalance);
    if (accentWeight > bestAccentWeight && s > 0.16) {
      bestAccentWeight = accentWeight;
      accentR = r;
      accentG = g;
      accentB = b;
    }
  }

  if (validPixels === 0) {
    return FALLBACK_PHOTO_METRICS;
  }

  const avgR = totalR / validPixels;
  const avgG = totalG / validPixels;
  const avgB = totalB / validPixels;
  const luminance = Math.round(totalLuminance / validPixels);
  const tone: ResolvedGlassTone = luminance >= LUMINANCE_LIGHT_THRESHOLD ? 'light' : 'dark';
  const dominantColor = rgbToHex(avgR, avgG, avgB);

  const accentHsl =
    bestAccentWeight > 0 ? rgbToHsl(accentR, accentG, accentB) : rgbToHsl(avgR, avgG, avgB);
  const effectiveHue = accentHsl.s > 0.08 ? accentHsl.h : 221;
  const effectiveSat = accentHsl.s > 0.08 ? Math.max(0.54, Math.min(0.82, accentHsl.s)) : 0.72;
  const accentColor = hslToHex(effectiveHue, effectiveSat, tone === 'dark' ? 0.62 : 0.52);

  const gradStart =
    tone === 'dark'
      ? hslToHex(effectiveHue, Math.min(0.42, effectiveSat * 0.5), 0.12)
      : hslToHex(effectiveHue, Math.min(0.55, effectiveSat * 0.55), 0.94);
  const gradMid =
    tone === 'dark'
      ? hslToHex(effectiveHue + 18, Math.min(0.36, effectiveSat * 0.45), 0.16)
      : hslToHex(effectiveHue + 22, Math.min(0.48, effectiveSat * 0.45), 0.96);
  const gradEnd =
    tone === 'dark'
      ? hslToHex(effectiveHue - 18, Math.min(0.34, effectiveSat * 0.4), 0.1)
      : hslToHex(effectiveHue - 16, Math.min(0.42, effectiveSat * 0.4), 0.92);

  return {
    luminance,
    tone,
    dominantColor,
    accentColor,
    baseGradient: `linear-gradient(135deg, ${gradStart} 0%, ${gradMid} 52%, ${gradEnd} 100%)`,
  };
}

function loadHtmlImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.crossOrigin = 'anonymous';
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error('图片加载失败'));
    img.src = src;
  });
}

/**
 * 使用轻量离屏 Canvas 采样图片亮度与主色相；在 SSR、跨域受限或测试环境安全降级。
 */
export async function analyzeImageSource(
  source: string | Blob,
  fallback: PhotoVisualMetrics = FALLBACK_PHOTO_METRICS
): Promise<PhotoVisualMetrics> {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return fallback;
  }

  let objectUrl: string | null = null;
  try {
    const src =
      typeof source === 'string'
        ? source
        : typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function'
          ? (objectUrl = URL.createObjectURL(source))
          : null;

    if (!src) {
      return fallback;
    }

    const image = await loadHtmlImage(src);
    const canvas = document.createElement('canvas');
    canvas.width = SAMPLE_GRID_SIZE;
    canvas.height = SAMPLE_GRID_SIZE;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      return fallback;
    }

    ctx.drawImage(image, 0, 0, SAMPLE_GRID_SIZE, SAMPLE_GRID_SIZE);
    const imageData = ctx.getImageData(0, 0, SAMPLE_GRID_SIZE, SAMPLE_GRID_SIZE);
    return computeMetricsFromRgba(imageData.data);
  } catch {
    return fallback;
  } finally {
    if (objectUrl && typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
      URL.revokeObjectURL(objectUrl);
    }
  }
}

/**
 * 前端重绘压缩为高清 WebP 并自动剥离 EXIF；若运行环境不支持 Canvas 编码则回退原始文件。
 */
export async function compressPhotoToWebp(
  file: File
): Promise<{ blob: Blob; width: number; height: number }> {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return { blob: file, width: 0, height: 0 };
  }

  let objectUrl: string | null = null;
  try {
    if (typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
      return { blob: file, width: 0, height: 0 };
    }
    objectUrl = URL.createObjectURL(file);
    const image = await loadHtmlImage(objectUrl);

    const naturalWidth = image.naturalWidth || image.width || 0;
    const naturalHeight = image.naturalHeight || image.height || 0;
    if (naturalWidth <= 0 || naturalHeight <= 0) {
      return { blob: file, width: 0, height: 0 };
    }

    const scale = Math.min(1, MAX_UPLOAD_EDGE / Math.max(naturalWidth, naturalHeight));
    const targetWidth = Math.max(1, Math.round(naturalWidth * scale));
    const targetHeight = Math.max(1, Math.round(naturalHeight * scale));

    const canvas = document.createElement('canvas');
    canvas.width = targetWidth;
    canvas.height = targetHeight;
    const ctx = canvas.getContext('2d');
    if (!ctx || typeof canvas.toBlob !== 'function') {
      return { blob: file, width: targetWidth, height: targetHeight };
    }

    ctx.drawImage(image, 0, 0, targetWidth, targetHeight);
    const encoded = await new Promise<Blob | null>((resolve) => {
      canvas.toBlob((result) => resolve(result), 'image/webp', WEBP_QUALITY);
    });

    return {
      blob: encoded ?? file,
      width: targetWidth,
      height: targetHeight,
    };
  } catch {
    return { blob: file, width: 0, height: 0 };
  } finally {
    if (objectUrl && typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
      URL.revokeObjectURL(objectUrl);
    }
  }
}
