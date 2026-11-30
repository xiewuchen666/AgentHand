interface StatusBadgeProps {
  tone: 'green' | 'amber' | 'red' | 'blue' | 'gray';
  label: string;
}

const TONE_CLASS: Record<StatusBadgeProps['tone'], { bg: string; dot: string }> = {
  green: {
    bg: 'bg-emerald-500/12 text-emerald-700 dark:text-emerald-300',
    dot: 'bg-emerald-500',
  },
  amber: {
    bg: 'bg-amber-500/12 text-amber-700 dark:text-amber-300',
    dot: 'bg-amber-500',
  },
  red: {
    bg: 'bg-rose-500/12 text-rose-700 dark:text-rose-300',
    dot: 'bg-rose-500',
  },
  blue: {
    bg: 'bg-blue-500/12 text-blue-700 dark:text-blue-300',
    dot: 'bg-blue-500',
  },
  gray: {
    bg: 'bg-slate-500/12 text-slate-600 dark:text-slate-300',
    dot: 'bg-slate-400',
  },
};

/**
 * 紧凑语义状态徽章
 * @param props 颜色语义与显示文案
 * @returns 状态徽章组件
 */
export function StatusBadge({ tone, label }: StatusBadgeProps) {
  const styles = TONE_CLASS[tone];
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11.5px] font-medium ${styles.bg}`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${styles.dot}`} />
      {label}
    </span>
  );
}
