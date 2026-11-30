import type { ReactNode } from 'react';

interface SettingRowProps {
  label: ReactNode;
  description?: string;
  right?: ReactNode;
  onClick?: () => void;
}

/**
 * 分组容器内的单行设置/信息项（左标题说明、右状态或控件）
 * @param props 行标题、辅助说明、右侧区域与可选点击回调
 * @returns 设置行组件
 */
export function SettingRow({ label, description, right, onClick }: SettingRowProps) {
  const interactiveClass = onClick
    ? 'cursor-pointer transition-colors hover:bg-slate-50 dark:hover:bg-slate-800/50'
    : '';

  return (
    <div
      onClick={onClick}
      className={`flex min-h-[46px] items-center justify-between gap-4 px-3.5 py-2.5 ${interactiveClass}`}
    >
      <div className="min-w-0 flex-1">
        <div className="text-[13px] font-medium text-slate-800 dark:text-slate-100">{label}</div>
        {description && (
          <div className="mt-0.5 text-[12px] text-slate-500 dark:text-slate-400 break-all">
            {description}
          </div>
        )}
      </div>
      {right && <div className="shrink-0 flex items-center gap-2">{right}</div>}
    </div>
  );
}
