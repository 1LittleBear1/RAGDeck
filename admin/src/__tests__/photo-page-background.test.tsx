import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { PhotoPageBackground } from '@/components/ui/photo-page-background';

describe('照片页面背景', () => {
  it('渲染虚化层、完整照片层、遮罩层和业务内容', () => {
    const { container } = render(
      <PhotoPageBackground
        cardOpacity={0.92}
        imageUrl="/theme/workspace-chat.webp"
        testId="chat-photo-background"
        veilOpacity={0.36}
      >
        <button type="button">发送问题</button>
      </PhotoPageBackground>
    );

    const background = screen.getByTestId('chat-photo-background');

    expect(background).toHaveAttribute('data-image-url', '/theme/workspace-chat.webp');
    expect(background.style.getPropertyValue('--photo-background-image')).toBe(
      'url("/theme/workspace-chat.webp")'
    );
    expect(background.style.getPropertyValue('--photo-background-veil-opacity')).toBe('0.36');
    expect(background.style.getPropertyValue('--photo-card-opacity')).toBe('0.92');
    expect(container.querySelectorAll('[aria-hidden="true"]')).toHaveLength(3);
    expect(screen.getByRole('button', { name: '发送问题' })).toBeInTheDocument();
  });

  it('支持认证页样式并使用默认卡片透明度', () => {
    render(
      <PhotoPageBackground imageUrl="/theme/login-anime.webp" veilOpacity={0.18} variant="auth">
        登录内容
      </PhotoPageBackground>
    );

    const background = screen.getByTestId('photo-page-background');
    expect(background).toHaveClass('photo-page-background--auth');
    expect(background.style.getPropertyValue('--photo-card-opacity')).toBe('0.9');
  });

  it('支持覆盖整个知识空间壳层', () => {
    render(
      <PhotoPageBackground
        imageUrl="/theme/workspace-dashboard.webp"
        veilOpacity={0.22}
        variant="workspace-shell"
      >
        页面壳层
      </PhotoPageBackground>
    );

    expect(screen.getByTestId('photo-page-background')).toHaveClass(
      'photo-page-background--workspace-shell'
    );
  });
});
