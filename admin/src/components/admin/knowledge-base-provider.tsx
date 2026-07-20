'use client';

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { message } from 'antd';
import apiClient from '@/services/api/client';
import { KB_ADMIN_API } from '@/config/api';
import type { KnowledgeBase } from '@/types/kb';

/** 创建知识库请求载荷。 */
type CreateKnowledgeBasePayload = {
  name: string;
  description?: string;
};

/**
 * 知识库上下文值。由 KnowledgeBaseProvider 提供，供管理台各页面消费。
 *
 * 维护"当前租户下的知识库列表"与"当前选中的知识库"两个核心状态，
 * 选中知识库会持久化到 localStorage，跨刷新保留。
 */
type KnowledgeBaseContextValue = {
  /** 知识库列表 */
  bases: KnowledgeBase[];
  /** 当前选中的知识库（null 表示未选中） */
  selectedBase: KnowledgeBase | null;
  /** 列表加载中 */
  isLoading: boolean;
  /** 加载错误信息 */
  error: string | null;
  /** 最近一次加载失败是否为 403 权限错误 */
  isPermissionDenied: boolean;
  /** 重新拉取知识库列表 */
  refreshBases: () => Promise<KnowledgeBase[]>;
  /** 创建知识库并自动选中 */
  createBase: (payload: CreateKnowledgeBasePayload) => Promise<KnowledgeBase>;
  /** 删除知识库并自动切换选中 */
  deleteBase: (id: number) => Promise<void>;
  /** 设置当前选中的知识库 ID（同步持久化到 localStorage） */
  setSelectedBaseId: (id?: number | null) => void;
};

/** localStorage 键名：持久化当前选中的知识库 ID，跨刷新保留。 */
const STORAGE_KEY = 'admin.selectedKnowledgeBaseId';

const KnowledgeBaseContext = createContext<KnowledgeBaseContextValue | null>(null);

/**
 * 判断错误是否为权限错误（403）。
 *
 * 兼容两种来源：
 * - axios 层 HTTP 403 状态码（error.response.status）
 * - 业务层 code === 403（响应体已解包的业务码）
 */
function isPermissionError(error: unknown): boolean {
  if (error && typeof error === 'object') {
    // Axios 层 HTTP 403 状态码
    if (
      'response' in error &&
      error.response &&
      typeof error.response === 'object' &&
      'status' in error.response &&
      error.response.status === 403
    ) {
      return true;
    }
    // 业务层 code === 403
    if ('code' in error && error.code === 403) {
      return true;
    }
  }
  return false;
}

/** 规范化错误信息：优先取 error.message，否则回退到 fallback。 */
function normalizeError(error: unknown, fallback: string): string {
  if (
    error &&
    typeof error === 'object' &&
    'message' in error &&
    typeof error.message === 'string'
  ) {
    return error.message;
  }

  return fallback;
}

/**
 * 知识库上下文 Provider。
 *
 * 职责：
 * - 挂载时拉取知识库列表，并按优先级恢复选中项（内存 > localStorage > 列表首项）
 * - 提供创建/删除知识库操作，操作后自动刷新列表并调整选中项
 * - 暴露 isPermissionDenied 供页面展示 403 兜底态
 *
 * 选中项恢复策略（refreshBases 内）：
 * 1. 当前内存中的 selectedBaseId 仍存在于新列表 -> 保持选中
 * 2. 否则查 localStorage 持久化值，若仍存在 -> 选中它
 * 3. 都不存在 -> 退化为列表首项，无列表则 null
 */
export function KnowledgeBaseProvider({ children }: { children: React.ReactNode }) {
  const [bases, setBases] = useState<KnowledgeBase[]>([]);
  const [selectedBaseId, setSelectedBaseIdState] = useState<number | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [isPermissionDenied, setIsPermissionDenied] = useState(false);

  /**
   * 设置选中知识库 ID，并同步持久化到 localStorage。
   * 传 null/undefined 清除选中并移除 localStorage 记录。
   */
  const setSelectedBaseId = (id?: number | null) => {
    const normalized = typeof id === 'number' ? id : null;
    setSelectedBaseIdState(normalized);

    if (typeof window !== 'undefined') {
      if (normalized === null) {
        window.localStorage.removeItem(STORAGE_KEY);
      } else {
        window.localStorage.setItem(STORAGE_KEY, String(normalized));
      }
    }
  };

  /**
   * 重新拉取知识库列表。
   *
   * 成功时按"内存选中 > localStorage > 首项"策略恢复选中项；
   * 失败时区分 403 与其他错误，403 标记权限拒绝供页面展示兜底态。
   */
  const refreshBases = useCallback(async (): Promise<KnowledgeBase[]> => {
    try {
      setIsLoading(true);
      setError(null);
      setIsPermissionDenied(false);
      const data = (await apiClient.get(KB_ADMIN_API.LIST_BASES)) as { items?: KnowledgeBase[] };
      const items = data?.items ?? [];
      setBases(items);

      // 按优先级恢复选中项：内存已有 > localStorage 持久化 > 列表首项
      setSelectedBaseIdState((previous) => {
        // 1. 当前内存选中项仍在新列表中，保持不变
        const existingSelected = items.find((item) => item.id === previous);
        if (existingSelected) {
          return existingSelected.id;
        }

        // 2. 查 localStorage 持久化值，若仍存在则选中
        if (typeof window !== 'undefined') {
          const storedValue = window.localStorage.getItem(STORAGE_KEY);
          if (storedValue) {
            const parsed = Number(storedValue);
            if (items.some((item) => item.id === parsed)) {
              return parsed;
            }
          }
        }

        // 3. 退化为列表首项，无列表则 null
        return items[0]?.id ?? null;
      });

      return items;
    } catch (error) {
      const nextError = normalizeError(error, '加载知识库列表失败');
      setError(nextError);
      setIsPermissionDenied(isPermissionError(error));
      message.error(nextError);
      setBases([]);
      return [];
    } finally {
      setIsLoading(false);
    }
  }, []);

  /**
   * 创建知识库。
   *
   * 创建成功后自动刷新列表，并把新创建的知识库设为选中项，
   * 便于用户立即在上传文档等操作中继续使用。
   */
  const createBase = useCallback(
    async (payload: CreateKnowledgeBasePayload): Promise<KnowledgeBase> => {
      const created = (await apiClient.post(KB_ADMIN_API.CREATE_BASE, payload)) as KnowledgeBase;
      message.success(`知识库"${created.name}"已创建`);
      // 刷新列表以拿到完整字段，并定位到新建项
      const items = await refreshBases();
      const latest = items.find((item) => item.id === created.id) ?? created;
      setSelectedBaseId(latest.id);
      return latest;
    },
    [refreshBases]
  );

  /**
   * 删除知识库。
   *
   * 删除成功后刷新列表；若被删除的正是当前选中项，
   * 自动切换到列表首项（或 null），并同步 localStorage。
   */
  const deleteBase = useCallback(
    async (id: number): Promise<void> => {
      await apiClient.delete(KB_ADMIN_API.DELETE_BASE(id));
      message.success('知识库已删除');
      const items = await refreshBases();
      // 仅当删除的是当前选中项时才切换，避免误改用户选中
      setSelectedBaseIdState((previous) => {
        if (previous !== id) {
          return previous;
        }
        const next = items[0]?.id ?? null;
        if (typeof window !== 'undefined') {
          if (next === null) {
            window.localStorage.removeItem(STORAGE_KEY);
          } else {
            window.localStorage.setItem(STORAGE_KEY, String(next));
          }
        }
        return next;
      });
    },
    [refreshBases]
  );

  // 挂载时首次拉取知识库列表
  useEffect(() => {
    void refreshBases();
  }, [refreshBases]);

  // 由 ID 反查完整的选中知识库对象
  const selectedBase = useMemo(
    () => bases.find((item) => item.id === selectedBaseId) ?? null,
    [bases, selectedBaseId]
  );

  const value = useMemo<KnowledgeBaseContextValue>(
    () => ({
      bases,
      selectedBase,
      isLoading,
      error,
      isPermissionDenied,
      refreshBases,
      createBase,
      deleteBase,
      setSelectedBaseId,
    }),
    [bases, selectedBase, isLoading, error, isPermissionDenied, refreshBases, createBase, deleteBase]
  );

  return <KnowledgeBaseContext.Provider value={value}>{children}</KnowledgeBaseContext.Provider>;
}

/**
 * 获取知识库上下文。必须在 KnowledgeBaseProvider 子树内调用，否则抛错。
 * 返回当前知识库列表、选中项与操作方法。
 */
export function useKnowledgeBaseContext(): KnowledgeBaseContextValue {
  const context = useContext(KnowledgeBaseContext);

  if (!context) {
    throw new Error('useKnowledgeBaseContext must be used within KnowledgeBaseProvider');
  }

  return context;
}
