'use client';

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { AuthStatusScreen } from '@/components/auth/auth-status-screen';
import { useAuth } from '@/services/auth/store';

export default function RootPage() {
  const router = useRouter();
  const { status } = useAuth();

  useEffect(() => {
    if (status === 'authenticated') {
      router.replace('/chat');
    } else if (status === 'anonymous') {
      router.replace('/login');
    }
  }, [router, status]);

  return (
    <AuthStatusScreen title="正在进入 RAGDeck" description="请稍候，正在为你准备知识工作台。" />
  );
}
