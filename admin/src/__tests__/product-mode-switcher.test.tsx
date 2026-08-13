import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ProductModeSwitcher } from '@/components/workspace/product-mode-switcher';
import {
  DEFAULT_PRODUCT_MODE,
  PRODUCT_MODE_STORAGE_KEY,
  useProductModeStore,
} from '@/services/workspace/mode-store';

describe('ProductModeSwitcher', () => {
  beforeEach(() => {
    window.localStorage.clear();
    useProductModeStore.setState({ mode: DEFAULT_PRODUCT_MODE });
  });

  it('首次进入默认选择知识空间', () => {
    render(<ProductModeSwitcher />);

    expect(screen.getByRole('radio', { name: '知识空间' })).toBeChecked();
    expect(screen.getByRole('radio', { name: '高级控制台' })).not.toBeChecked();
  });

  it('使用 Store 切换模式并保存非敏感偏好', () => {
    render(<ProductModeSwitcher />);

    fireEvent.click(screen.getByRole('radio', { name: '高级控制台' }));

    expect(useProductModeStore.getState().mode).toBe('advanced');
    expect(window.localStorage.getItem(PRODUCT_MODE_STORAGE_KEY)).toBe('advanced');
  });

  it('挂载时恢复已保存的产品模式', async () => {
    window.localStorage.setItem(PRODUCT_MODE_STORAGE_KEY, 'advanced');

    render(<ProductModeSwitcher />);

    await waitFor(() => expect(screen.getByRole('radio', { name: '高级控制台' })).toBeChecked());
    expect(useProductModeStore.getState().mode).toBe('advanced');
  });

  it('忽略无效偏好并回退知识空间', () => {
    window.localStorage.setItem(PRODUCT_MODE_STORAGE_KEY, 'invalid-mode');

    render(<ProductModeSwitcher />);

    expect(screen.getByRole('radio', { name: '知识空间' })).toBeChecked();
    expect(useProductModeStore.getState().mode).toBe('workspace');
  });

  it('受控模式只通知外部状态，不改写 Store', () => {
    const onModeChange = vi.fn();
    render(<ProductModeSwitcher mode="advanced" onModeChange={onModeChange} />);

    fireEvent.click(screen.getByRole('radio', { name: '知识空间' }));

    expect(onModeChange).toHaveBeenCalledWith('workspace');
    expect(useProductModeStore.getState().mode).toBe('workspace');
    expect(window.localStorage.getItem(PRODUCT_MODE_STORAGE_KEY)).toBeNull();
  });
});
