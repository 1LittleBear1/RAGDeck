'use client';

import { AdminShell } from '@/components/admin/admin-shell';
import { RequireAuth } from '@/components/auth/require-auth';
import { QueryClientProvider } from '@/services/query-client';

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    <QueryClientProvider>
      <RequireAuth>
        <AdminShell>{children}</AdminShell>
      </RequireAuth>
    </QueryClientProvider>
  );
}
