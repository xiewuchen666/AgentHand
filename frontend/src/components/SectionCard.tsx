import type { ReactNode } from 'react';

interface SectionCardProps {
  title?: string;
  description?: string;
  action?: ReactNode;
  children: ReactNode;
}

/**
 * 原生桌面风格的分组内容容器（Grouped Section）
 * @param props 分组标题、说明、右上角操作与子行内容
 * @returns 分组卡片组件
 */
export function SectionCard({ title, description, action, children }: SectionCardProps) {
  return (
    <section className="space-y-2">
      {(title || action) && (
        <div className="flex items-end justify-between gap-3 px-0.5">
          <div>
            {title && (
              <h2 className="text-[13px] font-semibold text-slate-700 dark:text-slate-200">
                {title}
              </h2>
            )}
            {description && (
              <p className="mt-0.5 text-[12px] text-slate-500 dark:text-slate-400">
                {description}
              </p>
            )}
          </div>
          {action}
        </div>
      )}
      <div className="overflow-hidden rounded-[10px] border border-[var(--border-subtle)] bg-[var(--surface-card)] divide-y divide-[var(--border-subtle)]">
        {children}
      </div>
    </section>
  );
}
