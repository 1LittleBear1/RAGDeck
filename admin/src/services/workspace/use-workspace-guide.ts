'use client';

import { useCallback, useEffect, useState } from 'react';

export const WORKSPACE_GUIDE_VERSION = 1;
export const WORKSPACE_GUIDE_STORAGE_KEY = 'admin.workspaceGuide';

interface WorkspaceGuidePreference {
  dismissed: true;
  version: number;
}

export interface UseWorkspaceGuideResult {
  open: boolean;
  openGuide: () => void;
  dismissGuide: () => void;
  completeGuide: () => void;
}

function isCurrentPreference(value: unknown): value is WorkspaceGuidePreference {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return false;
  }
  const preference = value as Record<string, unknown>;
  return (
    Object.keys(preference).length === 2 &&
    preference.dismissed === true &&
    preference.version === WORKSPACE_GUIDE_VERSION
  );
}

export function readWorkspaceGuideDismissed(): boolean {
  if (typeof window === 'undefined') {
    return false;
  }
  try {
    const raw = window.localStorage.getItem(WORKSPACE_GUIDE_STORAGE_KEY);
    if (!raw) {
      return false;
    }
    return isCurrentPreference(JSON.parse(raw) as unknown);
  } catch {
    return false;
  }
}

export function persistWorkspaceGuideDismissed(): void {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    const preference: WorkspaceGuidePreference = {
      dismissed: true,
      version: WORKSPACE_GUIDE_VERSION,
    };
    window.localStorage.setItem(WORKSPACE_GUIDE_STORAGE_KEY, JSON.stringify(preference));
  } catch {
    // 浏览器禁用 localStorage 时只影响下次自动展示，不阻断当前页面操作。
  }
}

export function useWorkspaceGuide(): UseWorkspaceGuideResult {
  const [open, setOpen] = useState(false);

  useEffect(() => {
    setOpen(!readWorkspaceGuideDismissed());
  }, []);

  const openGuide = useCallback(() => setOpen(true), []);
  const dismissGuide = useCallback(() => {
    persistWorkspaceGuideDismissed();
    setOpen(false);
  }, []);
  const completeGuide = useCallback(() => {
    persistWorkspaceGuideDismissed();
    setOpen(false);
  }, []);

  return { open, openGuide, dismissGuide, completeGuide };
}
