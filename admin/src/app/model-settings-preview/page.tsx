import { UserModelSettingsPage } from '@/components/admin/user-model-settings-page';

/** 仅用于产品评审的无数据原型，正式功能入口仍由后台登录态保护。 */
export default function ModelSettingsPreviewRoute() {
  return (
    <main className="min-h-screen bg-slate-50 p-4 md:p-8">
      <div className="mx-auto max-w-[1440px]">
        <UserModelSettingsPage />
      </div>
    </main>
  );
}
