import type { FocalPoint, PhotoVisualMetrics, ThemePhotoItem } from '@/types/theme';

const DB_NAME = 'ragdeck-theme-studio';
const DB_VERSION = 1;
const PHOTO_STORE_NAME = 'photos';

/** IndexedDB 中持久化的本地写真记录。 */
export type StoredPhotoRecord = {
  id: string;
  name: string;
  blob: Blob;
  createdAt: number;
  width: number;
  height: number;
  metrics: PhotoVisualMetrics;
  focalPoint: FocalPoint;
};

const memoryFallbackStore = new Map<string, StoredPhotoRecord>();
const activeObjectUrls = new Map<string, string>();

function isIndexedDbSupported(): boolean {
  return typeof window !== 'undefined' && typeof window.indexedDB !== 'undefined';
}

function openPhotoDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = window.indexedDB.open(DB_NAME, DB_VERSION);

    request.onupgradeneeded = () => {
      const db = request.result;
      if (!db.objectStoreNames.contains(PHOTO_STORE_NAME)) {
        db.createObjectStore(PHOTO_STORE_NAME, { keyPath: 'id' });
      }
    };

    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error('无法打开本地写真库'));
  });
}

function createPreviewUrl(id: string, blob: Blob): string {
  const existing = activeObjectUrls.get(id);
  if (existing) {
    return existing;
  }

  if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
    const objectUrl = URL.createObjectURL(blob);
    activeObjectUrls.set(id, objectUrl);
    return objectUrl;
  }

  return '';
}

function revokePreviewUrl(id: string): void {
  const url = activeObjectUrls.get(id);
  if (!url) {
    return;
  }
  activeObjectUrls.delete(id);
  if (typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
    URL.revokeObjectURL(url);
  }
}

function toThemePhotoItem(record: StoredPhotoRecord): ThemePhotoItem {
  return {
    id: record.id,
    name: record.name,
    source: 'custom',
    url: createPreviewUrl(record.id, record.blob),
    metrics: record.metrics,
    focalPoint: record.focalPoint,
    createdAt: record.createdAt,
    width: record.width,
    height: record.height,
  };
}

/** 读取浏览器 IndexedDB 中所有用户自定义写真，按上传时间倒序返回。 */
export async function listCustomPhotos(): Promise<ThemePhotoItem[]> {
  if (!isIndexedDbSupported()) {
    return Array.from(memoryFallbackStore.values())
      .sort((a, b) => b.createdAt - a.createdAt)
      .map(toThemePhotoItem);
  }

  try {
    const db = await openPhotoDatabase();
    const records = await new Promise<StoredPhotoRecord[]>((resolve, reject) => {
      const tx = db.transaction(PHOTO_STORE_NAME, 'readonly');
      const request = tx.objectStore(PHOTO_STORE_NAME).getAll();
      request.onsuccess = () => resolve((request.result as StoredPhotoRecord[]) ?? []);
      request.onerror = () => reject(request.error ?? new Error('读取写真列表失败'));
    });
    db.close();
    return records.sort((a, b) => b.createdAt - a.createdAt).map(toThemePhotoItem);
  } catch {
    return Array.from(memoryFallbackStore.values())
      .sort((a, b) => b.createdAt - a.createdAt)
      .map(toThemePhotoItem);
  }
}

/** 保存单张自定义写真到本地 IndexedDB 并返回可直接渲染的条目。 */
export async function saveCustomPhoto(record: StoredPhotoRecord): Promise<ThemePhotoItem> {
  if (!isIndexedDbSupported()) {
    memoryFallbackStore.set(record.id, record);
    return toThemePhotoItem(record);
  }

  try {
    const db = await openPhotoDatabase();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(PHOTO_STORE_NAME, 'readwrite');
      tx.objectStore(PHOTO_STORE_NAME).put(record);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('保存写真失败'));
    });
    db.close();
  } catch {
    memoryFallbackStore.set(record.id, record);
  }

  return toThemePhotoItem(record);
}

/** 删除指定自定义写真并释放其 ObjectURL 内存。 */
export async function deleteCustomPhoto(id: string): Promise<void> {
  revokePreviewUrl(id);
  memoryFallbackStore.delete(id);

  if (!isIndexedDbSupported()) {
    return;
  }

  try {
    const db = await openPhotoDatabase();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(PHOTO_STORE_NAME, 'readwrite');
      tx.objectStore(PHOTO_STORE_NAME).delete(id);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('删除写真失败'));
    });
    db.close();
  } catch {
    // 忽略 IndexedDB 清理异常，内存缓存已同步移除。
  }
}

/** 清空内存回退缓存（供单元测试隔离状态使用）。 */
export function resetPhotoLibraryMemoryCache(): void {
  for (const id of Array.from(activeObjectUrls.keys())) {
    revokePreviewUrl(id);
  }
  memoryFallbackStore.clear();
}
