import type { ReactNode } from 'react';
import { Blocks, Home, Link2, Settings, X } from 'lucide-react';
import appIconDarkUrl from '../assets/agenthand-icon-dark.png';
import appIconLightUrl from '../assets/agenthand-icon-light.png';
import type { NavTab } from '../types/desktop';

interface AppShellProps {
  activeTab: NavTab;
  onSelectTab: (tab: NavTab) => void;
  running: boolean;
  starting: boolean;
  hasError: boolean;
  tunnelRunning: boolean;
  tunnelConnected: boolean;
  version: string;
  notice: { kind: 'success' | 'error'; text: string } | null;
  onDismissNotice: () => void;
  children: ReactNode;
}

const NAV_ITEMS: Array<{ id: NavTab; label: string; icon: typeof Home }> = [
  { id: 'home', label: '主页', icon: Home },
  { id: 'connections', label: '连接', icon: Link2 },
  { id: 'capabilities', label: '能力', icon: Blocks },
  { id: 'settings', label: '设置', icon: Settings },
];

/**
 * 应用主框架：176px 紧凑原生侧边栏 + 主滚动区 + 轻量提示条
 * @param props 当前导航页、运行状态、提示消息与页面主体内容
 * @returns 应用壳层组件
 */
export function AppShell({
  activeTab,
  onSelectTab,
  running,
  starting,
  hasError,
  tunnelRunning,
  tunnelConnected,
  version,
  notice,
  onDismissNotice,
  children,
}: AppShellProps) {
  const statusInfo = hasError
    ? { dotClass: 'bg-rose-500', label: '运行异常' }
    : starting
      ? { dotClass: 'bg-amber-500 animate-pulse', label: '启动中' }
      : running
        ? {
            dotClass: 'bg-emerald-500',
            label: tunnelRunning ? (tunnelConnected ? '双通道在线' : '隧道连接中') : '运行中',
          }
        : { dotClass: 'bg-slate-400', label: '已停止' };

  return (
    <div className="flex h-full w-full overflow-hidden bg-[var(--surface-app)] text-[var(--text-primary)]">
      <aside className="flex w-[176px] shrink-0 flex-col border-r border-[var(--border-subtle)] bg-[var(--surface-sidebar)] px-2.5 py-3.5">
        <div className="mb-5 flex items-center gap-2.5 px-2">
          <img
            src={appIconLightUrl}
            alt="AgentHand"
            className="h-7 w-7 shrink-0 object-contain dark:hidden"
          />
          <img
            src={appIconDarkUrl}
            alt="AgentHand"
            className="hidden h-7 w-7 shrink-0 object-contain dark:block"
          />
          <div className="min-w-0">
            <div className="truncate text-[14px] font-semibold leading-tight tracking-tight">
              AgentHand
            </div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400">MCP Runtime</div>
          </div>
        </div>

        <nav className="flex-1 space-y-1">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active = activeTab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelectTab(item.id)}
                className={`flex w-full items-center gap-2.5 rounded-[8px] px-2.5 py-2 text-[13px] font-medium transition-colors cursor-pointer ${
                  active
                    ? 'bg-blue-600/12 text-blue-700 dark:bg-blue-500/20 dark:text-blue-300'
                    : 'text-slate-600 hover:bg-slate-200/70 dark:text-slate-300 dark:hover:bg-slate-800/70'
                }`}
              >
                <Icon className="h-[16px] w-[16px] shrink-0" />
                <span>{item.label}</span>
              </button>
            );
          })}
        </nav>

        <div className="mt-auto border-t border-[var(--border-subtle)] pt-3 px-2 flex items-center justify-between gap-2 text-[11.5px] text-slate-500 dark:text-slate-400">
          <span className="inline-flex min-w-0 items-center gap-1.5 truncate" title={statusInfo.label}>
            <span className={`h-2 w-2 shrink-0 rounded-full ${statusInfo.dotClass}`} />
            <span className="truncate">{statusInfo.label}</span>
          </span>
          <span className="shrink-0 font-mono text-[11px]">v{version.replace(/^v/, '')}</span>
        </div>
      </aside>

      <main className="relative flex-1 overflow-y-auto">
        {/* 脱离文档流的悬浮提示条，避免弹出与消失时顶动页面内容 */}
        {notice && (
          <div className="pointer-events-none fixed top-3.5 right-6 z-40 max-w-[440px]">
            <div
              role="status"
              className={`pointer-events-auto flex items-center justify-between gap-3 rounded-[9px] border px-3.5 py-2 text-[12.5px] font-medium shadow-lg backdrop-blur-sm ${
                notice.kind === 'error'
                  ? 'border-rose-300 bg-rose-50/95 text-rose-800 dark:border-rose-800 dark:bg-rose-950/95 dark:text-rose-200'
                  : 'border-emerald-300 bg-emerald-50/95 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/95 dark:text-emerald-200'
              }`}
            >
              <span className="leading-snug">{notice.text}</span>
              <button
                type="button"
                onClick={onDismissNotice}
                className="shrink-0 rounded p-0.5 opacity-70 hover:opacity-100 cursor-pointer"
                aria-label="关闭提示"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        )}

        <div className="mx-auto max-w-[820px] px-7 py-6">{children}</div>
      </main>
    </div>
  );
}
