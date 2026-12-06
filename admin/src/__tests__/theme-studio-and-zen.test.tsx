import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/components/theme/theme-provider';
import { ThemeStudioPopover } from '@/components/theme/theme-studio-popover';
import { ZenPeekButton } from '@/components/theme/zen-peek-button';
import { DEFAULT_PAGE_PHOTO_IDS, DEFAULT_THEME_PREFERENCES } from '@/config/workspace-theme';
import { resetPhotoLibraryMemoryCache } from '@/services/theme/photo-library-db';
import { useThemeStore } from '@/services/theme/theme-store';

vi.mock('next/navigation', () => ({
  usePathname: () => '/chat',
}));

describe('ThemeStudioPopover 与赏图模式交互', () => {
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
      hydrated: true,
      uploadingPhoto: false,
    });
  });

  it('可在主题浮层中一键切换纯净白/极客暗夜/个人写真并上传本地照片', async () => {
    render(
      <ThemeProvider>
        <ThemeStudioPopover pageSlot="chat" />
      </ThemeProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: '主题与背景' }));

    const darkRadio = await screen.findByRole('radio', { name: /极客暗夜/ });
    fireEvent.click(darkRadio);
    expect(useThemeStore.getState().preferences.mode).toBe('dark');
    expect(document.documentElement.dataset.themeMode).toBe('dark');

    fireEvent.click(screen.getByRole('radio', { name: /个人写真/ }));
    expect(useThemeStore.getState().preferences.mode).toBe('photo');

    const fileInput = screen.getByLabelText('上传我的照片') as HTMLInputElement;
    const mockFile = new File(['mock-img'], 'sakura-photo.webp', { type: 'image/webp' });
    fireEvent.change(fileInput, { target: { files: [mockFile] } });

    await waitFor(() =>
      expect(screen.getByRole('button', { name: '选择背景 sakura-photo' })).toBeInTheDocument()
    );
  });

  it('支持通过按钮、Alt+H 快捷键进入赏图模式，并按 Esc 或点击浮条退出', async () => {
    render(
      <ThemeProvider>
        <ZenPeekButton isPhotoActive />
      </ThemeProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: '赏图模式' }));
    expect(await screen.findByTestId('zen-peek-overlay')).toBeInTheDocument();
    expect(document.documentElement.dataset.zenPeek).toBe('true');

    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByTestId('zen-peek-overlay')).not.toBeInTheDocument());

    fireEvent.keyDown(window, { key: 'h', altKey: true });
    expect(await screen.findByTestId('zen-peek-overlay')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /返回工作台/ }));
    await waitFor(() => expect(screen.queryByTestId('zen-peek-overlay')).not.toBeInTheDocument());
  });
});
