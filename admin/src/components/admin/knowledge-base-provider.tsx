'use client';

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { message } from 'antd';
import { classifyActionableError } from '@/services/workspace/workspace.helpers';
import {
  useCreateKnowledgeBaseMutation,
  useDeleteKnowledgeBaseMutation,
  useKnowledgeBasesQuery,
} from '@/services/knowledge-bases';
import type { KnowledgeBase } from '@/types/kb';

type CreateKnowledgeBasePayload = {
  name: string;
  description?: string;
};

type KnowledgeBaseContextValue = {
  bases: KnowledgeBase[];
  selectedBase: KnowledgeBase | null;
  isLoading: boolean;
  error: string | null;
  /** true when the last load failure was a 403 permission error */
  isPermissionDenied: boolean;
  refreshBases: () => Promise<KnowledgeBase[]>;
  createBase: (payload: CreateKnowledgeBasePayload) => Promise<KnowledgeBase>;
  deleteBase: (id: number) => Promise<void>;
  setSelectedBaseId: (id?: number | null) => void;
};

const STORAGE_KEY = 'admin.selectedKnowledgeBaseId';

const KnowledgeBaseContext = createContext<KnowledgeBaseContextValue | null>(null);

export function KnowledgeBaseProvider({ children }: { children: React.ReactNode }) {
  const [selectedBaseId, setSelectedBaseIdState] = useState<number | null>(null);
  const basesQuery = useKnowledgeBasesQuery({ page: 1, pageSize: 100 });
  const createBaseMutation = useCreateKnowledgeBaseMutation();
  const deleteBaseMutation = useDeleteKnowledgeBaseMutation();
  const { refetch: refetchBases } = basesQuery;
  const { mutateAsync: createBaseRequest } = createBaseMutation;
  const { mutateAsync: deleteBaseRequest } = deleteBaseMutation;
  const bases = useMemo<KnowledgeBase[]>(
    () => basesQuery.data?.items ?? [],
    [basesQuery.data?.items]
  );
  const actionableError = useMemo(
    () => (basesQuery.error ? classifyActionableError(basesQuery.error) : null),
    [basesQuery.error]
  );

  const setSelectedBaseId = useCallback((id?: number | null) => {
    const normalized = typeof id === 'number' ? id : null;
    setSelectedBaseIdState(normalized);

    if (typeof window !== 'undefined') {
      if (normalized === null) {
        window.localStorage.removeItem(STORAGE_KEY);
      } else {
        window.localStorage.setItem(STORAGE_KEY, String(normalized));
      }
    }
  }, []);

  const refreshBases = useCallback(async (): Promise<KnowledgeBase[]> => {
    const result = await refetchBases();
    return result.data?.items ?? [];
  }, [refetchBases]);

  const createBase = useCallback(
    async (payload: CreateKnowledgeBasePayload): Promise<KnowledgeBase> => {
      const created = await createBaseRequest(payload);
      message.success(`知识库"${created.name}"已创建`);
      setSelectedBaseId(created.id);
      return created;
    },
    [createBaseRequest, setSelectedBaseId]
  );

  const deleteBase = useCallback(
    async (id: number): Promise<void> => {
      await deleteBaseRequest({ kbId: id });
      message.success('知识库已删除');
      if (selectedBaseId === id) {
        setSelectedBaseId(null);
      }
    },
    [deleteBaseRequest, selectedBaseId, setSelectedBaseId]
  );

  useEffect(() => {
    if (bases.length === 0) {
      if (!basesQuery.isLoading) {
        setSelectedBaseId(null);
      }
      return;
    }

    if (selectedBaseId && bases.some((item) => item.id === selectedBaseId)) {
      return;
    }

    if (typeof window !== 'undefined') {
      const storedValue = window.localStorage.getItem(STORAGE_KEY);
      const storedId = storedValue ? Number(storedValue) : Number.NaN;
      if (Number.isFinite(storedId) && bases.some((item) => item.id === storedId)) {
        setSelectedBaseId(storedId);
        return;
      }
    }

    setSelectedBaseId(bases[0].id);
  }, [bases, basesQuery.isLoading, selectedBaseId, setSelectedBaseId]);

  useEffect(() => {
    if (actionableError) {
      message.error(actionableError.message);
    }
  }, [actionableError]);

  const selectedBase = useMemo(
    () => bases.find((item) => item.id === selectedBaseId) ?? null,
    [bases, selectedBaseId]
  );

  const value = useMemo<KnowledgeBaseContextValue>(
    () => ({
      bases,
      selectedBase,
      isLoading: basesQuery.isLoading,
      error: actionableError?.message ?? null,
      isPermissionDenied: actionableError?.category === 'forbidden',
      refreshBases,
      createBase,
      deleteBase,
      setSelectedBaseId,
    }),
    [
      bases,
      selectedBase,
      basesQuery.isLoading,
      actionableError,
      refreshBases,
      createBase,
      deleteBase,
      setSelectedBaseId,
    ]
  );

  return <KnowledgeBaseContext.Provider value={value}>{children}</KnowledgeBaseContext.Provider>;
}

export function useKnowledgeBaseContext(): KnowledgeBaseContextValue {
  const context = useContext(KnowledgeBaseContext);

  if (!context) {
    throw new Error('useKnowledgeBaseContext must be used within KnowledgeBaseProvider');
  }

  return context;
}
