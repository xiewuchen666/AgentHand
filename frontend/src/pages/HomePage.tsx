import { ChevronRight, Copy, Play, RefreshCw, Square } from 'lucide-react';
import { useCallback, useState } from 'react';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import type { DesktopSnapshot, NavTab } from '../types/desktop';

interface HomePageProps {
  snapshot: DesktopSnapshot;
  busyAction: string | null;
  onStart: () => Promise<void>;
  onStop: () => Promise<void>;
  onRestart: () => Promise<void>;
  onNavigate: (tab: NavTab) => void;
}

/**
 * 主页：汇总 AgentHand 整体运行状态、公网直连状态、核心能力概览与快捷入口
 * @param props 运行状态快照与服务控制回调
 * @returns 主页组件
 */
export function HomePage({
  snapshot,
  busyAction,
  onStart,
  onStop,
  onRestart,
  onNavigate,
}: HomePageProps) {
  const [copiedLocal, setCopiedLocal] = useState(false);

  const handleCopyLocal = useCallback(async () => {
    try {
      await navigator.clipboard.writeText(snapshot.local_mcp_url);
      setCopiedLocal(true);
      window.setTimeout(() => setCopiedLocal(false), 1800);
    } catch {
      // 忽略剪贴板权限受限时的异常
    }
  }, [snapshot.local_mcp_url]);

  const toolCount = snapshot.overview?.tools_count ?? (snapshot.config.browser_enabled ? 26 : 23);
  const recallCount = snapshot.overview?.recall?.count ?? 0;
  const skillCount = snapshot.overview?.skills?.count ?? 0;
  const mcpCount = snapshot.overview?.mcp?.count ?? 0;

  return (
    <div className="space-y-6">
      <header className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-[20px] font-semibold tracking-tight">主页</h1>
          <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
            管理本机 AgentHand MCP 服务与直连通道。
          </p>
        </div>

        <div className="flex items-center gap-2">
          {snapshot.running ? (
            <>
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void onRestart()}
                className="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 text-[12.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${busyAction === 'restart' ? 'animate-spin' : ''}`} />
                重启
              </button>
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void onStop()}
                className="inline-flex h-8 items-center gap-1.5 rounded-[7px] bg-slate-900 px-3.5 text-[12.5px] font-medium text-white hover:bg-slate-800 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white disabled:opacity-50 cursor-pointer"
              >
                <Square className="h-3.5 w-3.5" />
                停止服务
              </button>
            </>
          ) : (
            <button
              type="button"
              disabled={busyAction !== null}
              onClick={() => void onStart()}
              className="inline-flex h-8 items-center gap-1.5 rounded-[7px] bg-blue-600 px-3.5 text-[12.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
            >
              <Play className="h-3.5 w-3.5" />
              启动服务
            </button>
          )}
        </div>
      </header>

      <SectionCard title="运行概览">
        <SettingRow
          label="AgentHand 运行时"
          description={
            snapshot.last_error
              ? snapshot.last_error
              : snapshot.running
                ? `已就绪，对外暴露 ${toolCount} 个 MCP 工具`
                : '服务已停止，点击右上角「启动服务」恢复接入'
          }
          right={
            snapshot.last_error ? (
              <StatusBadge tone="red" label="运行异常" />
            ) : snapshot.running ? (
              <StatusBadge tone="green" label="正在运行" />
            ) : (
              <StatusBadge tone="gray" label="已停止" />
            )
          }
        />

        <SettingRow
          label="本机 MCP 地址"
          description={snapshot.local_mcp_url}
          right={
            <button
              type="button"
              onClick={() => void handleCopyLocal()}
              className="inline-flex h-7 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
            >
              <Copy className="h-3.5 w-3.5" />
              {copiedLocal ? '已复制' : '复制'}
            </button>
          }
        />

        <SettingRow
          label="公网直连"
          description={
            snapshot.tunnel.running && snapshot.tunnel.public_url
              ? `${snapshot.tunnel.public_url}/mcp`
              : snapshot.public_mcp_url
                ? snapshot.public_mcp_url
                : '当前仅本机回环可用；可启用 Cloudflare Tunnel 或自有域名反代'
          }
          onClick={() => onNavigate('connections')}
          right={
            <>
              {snapshot.tunnel.running ? (
                <StatusBadge
                  tone="green"
                  label={snapshot.tunnel.mode === 'quick' ? '临时隧道已连接' : '固定隧道已连接'}
                />
              ) : snapshot.public_mcp_url ? (
                <StatusBadge tone="blue" label="已配置公网地址" />
              ) : (
                <StatusBadge tone="gray" label="仅本机" />
              )}
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </>
          }
        />
      </SectionCard>

      <SectionCard
        title="能力状态"
        action={
          <button
            type="button"
            onClick={() => onNavigate('capabilities')}
            className="text-[12px] font-medium text-blue-600 hover:underline dark:text-blue-400 cursor-pointer"
          >
            管理能力
          </button>
        }
      >
        <SettingRow
          label="浏览器自动化"
          description="通过 CDP 拉起独立 Chromium 或复用已有登录态"
          right={
            <StatusBadge
              tone={snapshot.config.browser_enabled ? 'green' : 'gray'}
              label={snapshot.config.browser_enabled ? '已启用' : '未启用'}
            />
          }
        />
        <SettingRow
          label="本地 Recall 记忆库"
          description={`已保存 ${recallCount} 条本地 Markdown / 记忆卡片（~/.agenthand/recall）`}
          right={<StatusBadge tone="blue" label="纯本地" />}
        />
        <SettingRow
          label="扩展生态"
          description={`受管 Skills ${skillCount} 个 · 动态 MCP ${mcpCount} 个`}
          onClick={() => onNavigate('capabilities')}
          right={<ChevronRight className="h-4 w-4 text-slate-400" />}
        />
      </SectionCard>

      <div className="flex items-center gap-4 pt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
        <button
          type="button"
          onClick={() => onNavigate('connections')}
          className="hover:text-blue-600 dark:hover:text-blue-400 cursor-pointer"
        >
          配置公网隧道 →
        </button>
        <button
          type="button"
          onClick={() => onNavigate('activity')}
          className="hover:text-blue-600 dark:hover:text-blue-400 cursor-pointer"
        >
          查看调用活动 →
        </button>
        <button
          type="button"
          onClick={() => onNavigate('settings')}
          className="hover:text-blue-600 dark:hover:text-blue-400 cursor-pointer"
        >
          修改端口与开机启动 →
        </button>
      </div>
    </div>
  );
}
