'use client';

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/services/auth/store';
import { AuthStatusScreen } from './auth-status-screen';

export function GuestOnly({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const { status } = useAuth();

  useEffect(() => {
    if (status === 'authenticated') {
      router.replace('/chat');
    }
  }, [router, status]);

  if (status === 'loading') {
    return <AuthStatusScreen title="正在检查登录状态" description="请稍候，正在确认你的会话。" />;
  }

  if (status === 'authenticated') {
    return (
      <AuthStatusScreen
        title="正在进入 RAGDeck"
        description="已检测到登录状态，正在为你打开对话问答。"
      />
    );
  }

  return <>{children}</>;
}
