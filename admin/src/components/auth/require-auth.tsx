'use client';

import { useEffect } from 'react';
import { usePathname, useRouter } from 'next/navigation';
import { useAuth } from '@/services/auth/store';
import { AuthStatusScreen } from './auth-status-screen';

/**
 * 前端路由鉴权组件（仅作 UX 优化，非安全防线）。
 *
 * 安全说明（对应 FE-04）：
 * 本组件仅在客户端做会话状态判断，用于把未登录用户引导至登录页、
 * 避免受保护页面闪烁，属于用户体验层面的优化，不能作为安全保障。
 * 真正的安全防线必须在后端 API 独立鉴权——每个受保护接口都需校验
 * token 合法性与权限，不得信任前端的路由守卫结果。
 * 当后端 API 返回 401 时，HTTP 客户端（services/api/client）会自动
 * 清除会话并重定向至登录页，确保鉴权失败时前端能正确兜底。
 */
export function RequireAuth({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const { status } = useAuth();

  useEffect(() => {
    if (status === 'anonymous') {
      const next = pathname && pathname !== '/' ? `?next=${encodeURIComponent(pathname)}` : '';
      router.replace(`/login${next}`);
    }
  }, [pathname, router, status]);

  if (status === 'loading') {
    return (
      <AuthStatusScreen
        title="正在恢复会话"
        description="我们正在验证你的身份，受保护内容会在验证完成后再显示。"
      />
    );
  }

  if (status === 'anonymous') {
    return (
      <AuthStatusScreen
        title="正在跳转登录页"
        description="当前页面需要先登录后访问，我们正在带你前往登录页。"
      />
    );
  }

  return <>{children}</>;
}
