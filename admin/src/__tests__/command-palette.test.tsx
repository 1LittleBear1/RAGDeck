import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { CommandPalette } from '@/components/admin/command-palette';
import type { KnowledgeBase } from '@/types/kb';

const SAMPLE_BASES: KnowledgeBase[] = [
  {
    id: 7,
    name: '售后条款库',
    description: '2026 版退换货规则',
    status: 'active',
    created_at: '2026-11-24T00:00:00Z',
    updated_at: '2026-11-24T00:00:00Z',
  },
];

describe('CommandPalette 快捷搜索面板', () => {
  it('按关键词过滤资料库与主题操作并触发回调', () => {
    const onClose = vi.fn();
    const onNavigate = vi.fn();
    const onSwitchMode = vi.fn();
    const onSelectThemeMode = vi.fn();
    const onToggleZenPeek = vi.fn();

    render(
      <CommandPalette
        bases={SAMPLE_BASES}
        currentMode="workspace"
        isPhotoActive
        open
        onClose={onClose}
        onNavigate={onNavigate}
        onSelectThemeMode={onSelectThemeMode}
        onSwitchMode={onSwitchMode}
        onToggleZenPeek={onToggleZenPeek}
      />
    );

    const searchInput = screen.getByLabelText('搜索页面、资料库或快捷操作');
    fireEvent.change(searchInput, { target: { value: '售后' } });

    fireEvent.click(screen.getByText('售后条款库'));
    expect(onClose).toHaveBeenCalled();
    expect(onNavigate).toHaveBeenCalledWith('/knowledge-bases/7', 'workspace');

    fireEvent.change(searchInput, { target: { value: '极客暗夜' } });
    fireEvent.click(screen.getByText('切换主题：极客暗夜'));
    expect(onSelectThemeMode).toHaveBeenCalledWith('dark');
  });
});
