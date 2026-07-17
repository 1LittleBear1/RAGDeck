import { describe, expect, it } from 'vitest';

import { getWorkspacePhotoTheme, workspacePhotoThemes } from '@/config/workspace-theme';

describe('知识空间照片主题配置', () => {
  it.each([
    ['/dashboard', 'dashboard', '/theme/workspace-dashboard.webp'],
    ['/knowledge-bases', 'knowledge-bases', '/theme/workspace-knowledge-bases.webp'],
    [
      '/knowledge-bases/12?section=tasks',
      'knowledge-bases',
      '/theme/workspace-knowledge-bases.webp',
    ],
    ['/chat/conversations/9', 'chat', '/theme/workspace-chat.webp'],
    ['/integrations/mcp', 'integrations', '/theme/workspace-integrations.webp'],
  ])('将 %s 映射到 %s 照片', (pathname, pageKey, imageUrl) => {
    expect(getWorkspacePhotoTheme(pathname, 'workspace')).toMatchObject({ pageKey, imageUrl });
  });

  it('专业控制台和未知路由不启用照片背景', () => {
    expect(getWorkspacePhotoTheme('/dashboard', 'advanced')).toBeNull();
    expect(getWorkspacePhotoTheme('/vector-ops', 'workspace')).toBeNull();
    expect(getWorkspacePhotoTheme('', 'workspace')).toBeNull();
  });

  it('所有透明度配置都在合法范围内', () => {
    for (const theme of workspacePhotoThemes) {
      expect(theme.veilOpacity).toBeGreaterThanOrEqual(0);
      expect(theme.veilOpacity).toBeLessThanOrEqual(1);
      expect(theme.cardOpacity).toBeGreaterThanOrEqual(0);
      expect(theme.cardOpacity).toBeLessThanOrEqual(1);
    }
  });
});
