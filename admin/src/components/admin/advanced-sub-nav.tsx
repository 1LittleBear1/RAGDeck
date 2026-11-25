'use client';

import Link from 'next/link';
import type { AdvancedSubNavTab } from '@/config/navigation';

export interface AdvancedSubNavProps {
  tabs: readonly AdvancedSubNavTab[];
  pathname: string;
}

function isTabActive(pathname: string, tab: AdvancedSubNavTab): boolean {
  if (tab.key === '/evaluation') {
    return pathname === '/evaluation';
  }
  if (tab.key === '/evaluation/runs') {
    return pathname.startsWith('/evaluation/runs') || pathname.startsWith('/evaluation/reports');
  }
  return pathname === tab.key || pathname.startsWith(`${tab.key}/`);
}

/**
 * 专业控制台合并页面的顶部子视图切换条：
 * 保持左侧边栏精简为 4 组 7 页的同时，保留同域子页面的 1 次点击切换能力。
 */
export function AdvancedSubNav({ tabs, pathname }: AdvancedSubNavProps) {
  if (tabs.length <= 1) {
    return null;
  }

  return (
    <nav
      aria-label="专业控制台子视图切换"
      className="advanced-sub-nav mb-4 flex flex-wrap items-center gap-1.5 rounded-xl border border-slate-200/70 bg-white/80 p-1.5 backdrop-blur-md"
    >
      {tabs.map((tab) => {
        const active = isTabActive(pathname, tab);
        return (
          <Link
            key={tab.key}
            href={tab.href}
            aria-current={active ? 'page' : undefined}
            className={`advanced-sub-nav__item rounded-lg px-3 py-1.5 text-xs font-medium no-underline transition-colors sm:text-sm ${
              active
                ? 'advanced-sub-nav__item--active bg-blue-600 text-white shadow-sm'
                : 'text-slate-600 hover:bg-slate-200/60 hover:text-slate-900'
            }`}
          >
            {tab.label}
          </Link>
        );
      })}
    </nav>
  );
}
