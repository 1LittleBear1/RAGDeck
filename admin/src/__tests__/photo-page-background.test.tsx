import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { PhotoPageBackground } from '@/components/ui/photo-page-background';

describe('四层全屏柔焦照片页面背景', () => {
  it('渲染底色层、照片层、遮罩层和业务内容并写入核心 CSS 变量', () => {
    const { container } = render(
      <PhotoPageBackground
        blurPx={14}
        cardOpacity={0.92}
        focalPoint={{ x: 45, y: 20 }}
        glassTone="dark"
        imageUrl="/theme/workspace-chat.webp"
        testId="chat-photo-background"
        veilOpacity={0.36}
      >
        <button type="button">发送问题</button>
      </PhotoPageBackground>
    );

    const background = screen.getByTestId('chat-photo-background');

    expect(background).toHaveAttribute('data-image-url', '/theme/workspace-chat.webp');
    expect(background).toHaveAttribute('data-glass-tone', 'dark');
    expect(background).toHaveAttribute('data-zen-peek', 'false');
    expect(background.style.getPropertyValue('--photo-background-image')).toBe(
      'url("/theme/workspace-chat.webp")'
    );
    expect(background.style.getPropertyValue('--photo-background-veil-opacity')).toBe('0.36');
    expect(background.style.getPropertyValue('--photo-card-opacity')).toBe('0.92');
    expect(background.style.getPropertyValue('--photo-blur-px')).toBe('14px');
    expect(background.style.getPropertyValue('--photo-focal-x')).toBe('45%');
    expect(background.style.getPropertyValue('--photo-focal-y')).toBe('20%');
    expect(container.querySelectorAll('[aria-hidden="true"]')).toHaveLength(3);
    expect(screen.getByRole('button', { name: '发送问题' })).toBeInTheDocument();
  });

  it('支持认证页样式并使用默认卡片透明度与焦点锚点', () => {
    render(
      <PhotoPageBackground imageUrl="/theme/login-anime.webp" veilOpacity={0.18} variant="auth">
        登录内容
      </PhotoPageBackground>
    );

    const background = screen.getByTestId('photo-page-background');
    expect(background).toHaveClass('photo-page-background--auth');
    expect(background.style.getPropertyValue('--photo-card-opacity')).toBe('0.9');
    expect(background.style.getPropertyValue('--photo-focal-x')).toBe('50%');
    expect(background.style.getPropertyValue('--photo-focal-y')).toBe('25%');
  });

  it('支持覆盖整个壳层并响应赏图模式标记', () => {
    render(
      <PhotoPageBackground
        imageUrl="/theme/workspace-dashboard.webp"
        veilOpacity={0.22}
        variant="workspace-shell"
        zenPeek
      >
        页面壳层
      </PhotoPageBackground>
    );

    const background = screen.getByTestId('photo-page-background');
    expect(background).toHaveClass('photo-page-background--workspace-shell');
    expect(background).toHaveAttribute('data-zen-peek', 'true');
  });
});
