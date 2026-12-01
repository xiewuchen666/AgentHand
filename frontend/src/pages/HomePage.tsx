import {
  Blocks,
  Check,
  ChevronRight,
  Copy,
  FolderOpen,
  Globe,
  Laptop,
  Link2,
  Play,
  RefreshCw,
  Settings,
  Square,
  Zap,
} from 'lucide-react';
import { useCallback, useState } from 'react';
import appIconDarkUrl from '../assets/agenthand-icon-dark.png';
import appIconLightUrl from '../assets/agenthand-icon-light.png';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import type { DesktopSnapshot, NavTab, RuntimeAnalytics } from '../types/desktop';

interface HomePageProps {
  snapshot: DesktopSnapshot;
  analytics: RuntimeAnalytics | null;
  lastUpdated: string;
  busyAction: string | null;
  onStart: () => Promise<void>;
  onStop: () => Promise<void>;
  onRestart: () => Promise<void>;
  onRefreshAnalytics: () => Promise<void>;
  onOpenDirectory: (kind: 'home' | 'default' | 'recall' | 'logs') => Promise<void>;
  onNavigate: (tab: NavTab) => void;
}

/**
 * 将字节数格式化为易读 MB 文案
 * @param bytes 字节数
 * @returns 格式化字符串
 */
function formatMegabytes(bytes?: number): string {
  if (!bytes || bytes <= 0) {
    return '0.0 MB';
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * 将 RFC3339 时间戳格式化为本地时分秒，便于快速浏览最近调用
 * @param raw 原始时间字符串
 * @returns 本地时间字符串
 */
function formatCallTime(raw: string): string {
  const dt = new Date(raw);
  if (Number.isNaN(dt.getTime())) {
    return raw;
  }
  return dt.toLocaleTimeString('zh-CN', { hour12: false });
}

/**
 * 主页：品牌控制头 + 三列快捷导航 + 合并后的实时活动与运行资源监控
 * @param props 运行快照、活动分析数据与操作回调
 * @returns 主页组件
 */
export function HomePage({
  snapshot,
  analytics,
  lastUpdated,
  busyAction,
  onStart,
  onStop,
  onRestart,
  onRefreshAnalytics,
  onOpenDirectory,
  onNavigate,
}: HomePageProps) {
  const [copiedKind, setCopiedKind] = useState<'local' | 'public' | null>(null);

  // 仅当隧道正在运行且公网地址有效时，才将公网入口视为在线；避免停用固定隧道后仍误复制旧公网地址
  const activePublicUrl =
    snapshot.tunnel.running && snapshot.public_mcp_url ? snapshot.public_mcp_url : '';

  const handleCopyUrl = useCallback(
    async (
      event: React.MouseEvent<HTMLButtonElement>,
      kind: 'local' | 'public',
      targetUrl: string,
    ) => {
      event.stopPropagation();
      if (!targetUrl) {
        return;
      }
      try {
        await navigator.clipboard.writeText(targetUrl);
        setCopiedKind(kind);
        window.setTimeout(() => setCopiedKind(null), 1800);
      } catch {
        // 忽略受限剪贴板环境下的异常
      }
    },
    [],
  );

  const toolCount = snapshot.overview?.tools_count ?? (snapshot.config.browser_enabled ? 26 : 23);
  const recallCount = snapshot.overview?.recall?.count ?? 0;
  const skillCount = snapshot.overview?.skills?.count ?? 0;
  const mcpCount = snapshot.overview?.mcp?.count ?? 0;

  const toolStats = analytics?.tool_stats ?? [];
  const recentCalls = analytics?.recent_calls ?? [];
  const proc = analytics?.process;

  const versionLabel = `v${snapshot.version.replace(/^v/, '')}`;
  const isUnconfigured = !snapshot.connection_mode && !snapshot.running;

  const effectiveTunnelMode =
    snapshot.tunnel.running && snapshot.tunnel.mode !== 'none'
      ? snapshot.tunnel.mode
      : snapshot.connection_mode === 'named' || snapshot.connection_mode === 'quick'
        ? snapshot.connection_mode
        : 'none';

  const isTunnelOnline =
    snapshot.tunnel.running &&
    (effectiveTunnelMode === 'named'
      ? Boolean(snapshot.tunnel.connected)
      : Boolean(snapshot.tunnel.public_url));

  const connectionSummary = (() => {
    if (isUnconfigured) {
      return '尚未选择连接方式';
    }
    const localPart = `本地 :${snapshot.config.port}`;
    if (effectiveTunnelMode === 'named') {
      if (isTunnelOnline) {
        return `${localPart} + 固定隧道在线`;
      }
      if (snapshot.tunnel.running) {
        return `${localPart} + 固定隧道连接中`;
      }
      return `${localPart} + 固定隧道（未启动）`;
    }
    if (effectiveTunnelMode === 'quick') {
      if (isTunnelOnline) {
        return `${localPart} + 临时隧道在线`;
      }
      if (snapshot.tunnel.running) {
        return `${localPart} + 临时隧道连接中`;
      }
      return `${localPart} + 临时隧道（未启动）`;
    }
    return `本地连接 :${snapshot.config.port}`;
  })();

  const tunnelBadge = (() => {
    if (effectiveTunnelMode === 'named') {
      return {
        label: snapshot.tunnel.running
          ? isTunnelOnline
            ? '固定隧道 · 在线'
            : '固定隧道 · 连接中'
          : '固定隧道',
        className: snapshot.tunnel.running
          ? 'border-indigo-200 bg-indigo-50 text-indigo-700 hover:bg-indigo-100/80 dark:border-indigo-800/70 dark:bg-indigo-950/60 dark:text-indigo-300 dark:hover:bg-indigo-900/60'
          : 'border-slate-200 bg-slate-100/80 text-slate-600 hover:bg-slate-200/70 dark:border-slate-700 dark:bg-slate-800/70 dark:text-slate-300 dark:hover:bg-slate-800',
        icon: <Globe className="h-3 w-3" />,
      };
    }
    if (effectiveTunnelMode === 'quick') {
      return {
        label: snapshot.tunnel.running
          ? isTunnelOnline
            ? '临时隧道 · 在线'
            : '临时隧道 · 连接中'
          : '临时隧道',
        className: snapshot.tunnel.running
          ? 'border-sky-200 bg-sky-50 text-sky-700 hover:bg-sky-100/80 dark:border-sky-800/70 dark:bg-sky-950/60 dark:text-sky-300 dark:hover:bg-sky-900/60'
          : 'border-slate-200 bg-slate-100/80 text-slate-600 hover:bg-slate-200/70 dark:border-slate-700 dark:bg-slate-800/70 dark:text-slate-300 dark:hover:bg-slate-800',
        icon: <Zap className="h-3 w-3" />,
      };
    }
    return null;
  })();

  return (
    <div className="space-y-5">
      {/* 顶部品牌区：Logo、版本、运行状态、醒目连接方式标识与启停主按钮 */}
      <section className="overflow-hidden rounded-[12px] border border-[var(--border-subtle)] bg-[var(--surface-card)]">
        <div className="flex flex-wrap items-center justify-between gap-4 px-5 py-4">
          <div className="flex items-center gap-3.5 min-w-0">
            <img
              src={appIconLightUrl}
              alt="AgentHand"
              className="h-12 w-12 shrink-0 object-contain dark:hidden"
            />
            <img
              src={appIconDarkUrl}
              alt="AgentHand"
              className="hidden h-12 w-12 shrink-0 object-contain dark:block"
            />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-[19px] font-semibold tracking-tight leading-none">
                  AgentHand
                </h1>
                <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                  {versionLabel}
                </span>
                {snapshot.last_error ? (
                  <StatusBadge tone="red" label="运行异常" />
                ) : snapshot.starting ? (
                  <StatusBadge tone="amber" label="启动中" />
                ) : snapshot.running ? (
                  <StatusBadge tone="green" label="正在运行" />
                ) : isUnconfigured ? (
                  <StatusBadge tone="amber" label="待配置" />
                ) : (
                  <StatusBadge tone="gray" label="已停用" />
                )}
                {isUnconfigured ? (
                  <button
                    type="button"
                    onClick={() => onNavigate('connections')}
                    title="点击前往连接页选择连接方式"
                    className="inline-flex items-center gap-1 rounded-full border border-amber-200 bg-amber-50 px-2.5 py-0.5 text-[11.5px] font-medium text-amber-700 transition-colors hover:bg-amber-100/80 dark:border-amber-800/70 dark:bg-amber-950/60 dark:text-amber-300 dark:hover:bg-amber-900/60 cursor-pointer"
                  >
                    <Link2 className="h-3 w-3" />
                    <span>未配置连接</span>
                  </button>
                ) : (
                  <>
                    {/* 本地入口始终与隧道并存，运行中以绿色高亮展示 */}
                    <button
                      type="button"
                      onClick={() => onNavigate('connections')}
                      title={`本地入口：${snapshot.local_mcp_url}（点击管理连接）`}
                      className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11.5px] font-medium transition-colors cursor-pointer ${
                        snapshot.running
                          ? 'border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100/80 dark:border-emerald-800/70 dark:bg-emerald-950/60 dark:text-emerald-300 dark:hover:bg-emerald-900/60'
                          : 'border-slate-200 bg-slate-100/80 text-slate-600 hover:bg-slate-200/70 dark:border-slate-700 dark:bg-slate-800/70 dark:text-slate-300 dark:hover:bg-slate-800'
                      }`}
                    >
                      <Laptop className="h-3 w-3" />
                      <span>本地 :{snapshot.config.port}</span>
                    </button>
                    {tunnelBadge && (
                      <button
                        type="button"
                        onClick={() => onNavigate('connections')}
                        title={
                          activePublicUrl
                            ? `公网隧道入口：${activePublicUrl}（点击管理隧道）`
                            : '点击前往连接页查看或管理隧道'
                        }
                        className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11.5px] font-medium transition-colors cursor-pointer ${tunnelBadge.className}`}
                      >
                        {tunnelBadge.icon}
                        <span>{tunnelBadge.label}</span>
                      </button>
                    )}
                  </>
                )}
              </div>
              <p className="mt-1.5 text-[13px] text-slate-500 dark:text-slate-400">
                赋予AI一双万能的手
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            {snapshot.running ? (
              <>
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => void onRestart()}
                  className="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-3 text-[12.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
                >
                  <RefreshCw
                    className={`h-3.5 w-3.5 ${busyAction === 'restart' ? 'animate-spin' : ''}`}
                  />
                  重启
                </button>
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => void onStop()}
                  className="inline-flex h-8 items-center gap-1.5 rounded-[7px] bg-slate-900 px-3.5 text-[12.5px] font-medium text-white hover:bg-slate-800 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white disabled:opacity-50 cursor-pointer"
                >
                  <Square className="h-3.5 w-3.5" />
                  停用
                </button>
              </>
            ) : isUnconfigured ? (
              <>
                <button
                  type="button"
                  onClick={() => onNavigate('connections')}
                  className="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-3 text-[12.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                >
                  <Link2 className="h-3.5 w-3.5" />
                  配置连接
                </button>
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => void onStart()}
                  className="inline-flex h-8 items-center gap-1.5 rounded-[7px] bg-blue-600 px-3.5 text-[12.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
                >
                  <Play className="h-3.5 w-3.5" />
                  启用本地连接
                </button>
              </>
            ) : (
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void onStart()}
                className="inline-flex h-8 items-center gap-1.5 rounded-[7px] bg-blue-600 px-4 text-[12.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
              >
                <Play className="h-3.5 w-3.5" />
                启动
              </button>
            )}
          </div>
        </div>

        {isUnconfigured && !snapshot.last_error && (
          <div className="flex items-center justify-between gap-3 border-t border-blue-200/70 bg-blue-50/70 px-5 py-2.5 text-[12px] text-blue-700 dark:border-blue-900/50 dark:bg-blue-950/40 dark:text-blue-300">
            <span>
              首次使用请先确认连接方式（本地连接或 Cloudflare 公网隧道），确认后每次打开软件将自动按所选方式连接。
            </span>
          </div>
        )}

        {snapshot.last_error && (
          <div className="flex items-center justify-between gap-3 border-t border-rose-200 bg-rose-50/80 px-5 py-2.5 text-[12px] text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/50 dark:text-rose-300">
            <span className="leading-relaxed">异常信息：{snapshot.last_error}</span>
            {snapshot.last_error.includes('端口') && (
              <button
                type="button"
                onClick={() => onNavigate('connections')}
                className="shrink-0 rounded-[6px] border border-rose-300 bg-white/80 px-2.5 py-1 text-[11.5px] font-medium text-rose-700 hover:bg-rose-100 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-200 dark:hover:bg-rose-900 cursor-pointer"
              >
                去更换端口
              </button>
            )}
          </div>
        )}
      </section>

      {/* 重新规划的 3 列快捷按键导航卡片 */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div
          role="button"
          tabIndex={0}
          onClick={() => onNavigate('connections')}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              onNavigate('connections');
            }
          }}
          className="group flex flex-col justify-between rounded-[10px] border border-[var(--border-subtle)] bg-[var(--surface-card)] p-3.5 text-left transition-colors hover:border-blue-400/60 hover:bg-slate-50/60 dark:hover:bg-slate-800/40 cursor-pointer"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[7px] bg-blue-500/10 text-blue-600 dark:text-blue-400">
              <Link2 className="h-4 w-4" />
            </span>
            <div className="flex items-center gap-1">
              <button
                type="button"
                onClick={(e) => void handleCopyUrl(e, 'local', snapshot.local_mcp_url)}
                className="inline-flex h-6 items-center gap-1 rounded-[5px] border border-[var(--border-subtle)] px-2 text-[11px] font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-700 cursor-pointer"
                title={`复制本地 MCP 地址：${snapshot.local_mcp_url}`}
              >
                {copiedKind === 'local' ? (
                  <Check className="h-3 w-3 text-emerald-500" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
                {copiedKind === 'local' ? '已复制' : activePublicUrl ? '本地' : '复制本地'}
              </button>
              {activePublicUrl && (
                <button
                  type="button"
                  onClick={(e) => void handleCopyUrl(e, 'public', activePublicUrl)}
                  className="inline-flex h-6 items-center gap-1 rounded-[5px] border border-indigo-200 bg-indigo-50/70 px-2 text-[11px] font-medium text-indigo-700 hover:bg-indigo-100 dark:border-indigo-800/70 dark:bg-indigo-950/60 dark:text-indigo-300 dark:hover:bg-indigo-900/60 cursor-pointer"
                  title={`复制公网隧道 MCP 地址：${activePublicUrl}`}
                >
                  {copiedKind === 'public' ? (
                    <Check className="h-3 w-3 text-emerald-500" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  {copiedKind === 'public' ? '已复制' : '公网'}
                </button>
              )}
            </div>
          </div>
          <div className="mt-3">
            <div className="flex items-center justify-between text-[13px] font-semibold">
              <span>连接与穿透</span>
              <ChevronRight className="h-3.5 w-3.5 text-slate-400 transition-transform group-hover:translate-x-0.5" />
            </div>
            <p className="mt-0.5 truncate text-[11.5px] text-slate-500 dark:text-slate-400">
              {connectionSummary}
            </p>
          </div>
        </div>

        <button
          type="button"
          onClick={() => onNavigate('capabilities')}
          className="group flex flex-col justify-between rounded-[10px] border border-[var(--border-subtle)] bg-[var(--surface-card)] p-3.5 text-left transition-colors hover:border-blue-400/60 hover:bg-slate-50/60 dark:hover:bg-slate-800/40 cursor-pointer"
        >
          <div className="flex items-center justify-between w-full">
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-[7px] bg-emerald-500/10 text-emerald-600 dark:text-emerald-400">
              <Blocks className="h-4 w-4" />
            </span>
            <span className="text-[11px] font-medium text-slate-500 dark:text-slate-400">
              {toolCount} 个工具
            </span>
          </div>
          <div className="mt-3 w-full">
            <div className="flex items-center justify-between text-[13px] font-semibold">
              <span>能力与记忆</span>
              <ChevronRight className="h-3.5 w-3.5 text-slate-400 transition-transform group-hover:translate-x-0.5" />
            </div>
            <p className="mt-0.5 truncate text-[11.5px] text-slate-500 dark:text-slate-400">
              记忆 {recallCount} 条 · Skill {skillCount} · MCP {mcpCount}
            </p>
          </div>
        </button>

        <button
          type="button"
          onClick={() => onNavigate('settings')}
          className="group flex flex-col justify-between rounded-[10px] border border-[var(--border-subtle)] bg-[var(--surface-card)] p-3.5 text-left transition-colors hover:border-blue-400/60 hover:bg-slate-50/60 dark:hover:bg-slate-800/40 cursor-pointer"
        >
          <div className="flex items-center justify-between w-full">
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-[7px] bg-amber-500/10 text-amber-600 dark:text-amber-400">
              <Settings className="h-4 w-4" />
            </span>
            <span className="text-[11px] font-medium text-slate-500 dark:text-slate-400">
              {snapshot.auto_start ? '自启已开' : '自启未开'}
            </span>
          </div>
          <div className="mt-3 w-full">
            <div className="flex items-center justify-between text-[13px] font-semibold">
              <span>运行设置</span>
              <ChevronRight className="h-3.5 w-3.5 text-slate-400 transition-transform group-hover:translate-x-0.5" />
            </div>
            <p className="mt-0.5 truncate text-[11.5px] text-slate-500 dark:text-slate-400">
              端口 {snapshot.config.port} · 日志 {snapshot.config.log_level}
            </p>
          </div>
        </button>
      </section>

      {/* 合并后的实时活动监控区 */}
      <SectionCard
        title="实时活动"
        description="实时统计本机 MCP 工具调用元数据（不展示参数与敏感正文）"
        action={
          snapshot.running ? (
            <div className="flex items-center gap-2.5">
              {lastUpdated && (
                <span className="text-[11.5px] text-slate-400">刷新于 {lastUpdated}</span>
              )}
              <button
                type="button"
                onClick={() => void onRefreshAnalytics()}
                className="inline-flex h-6 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-2 text-[11.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <RefreshCw className="h-3 w-3" />
                刷新
              </button>
            </div>
          ) : (
            <span className="text-[11.5px] text-slate-400">服务未运行</span>
          )
        }
      >
        <div className="grid grid-cols-3 divide-x divide-[var(--border-subtle)]">
          <div className="px-4 py-3">
            <div className="text-[12px] text-slate-500 dark:text-slate-400">总调用次数</div>
            <div className="mt-1 text-[20px] font-semibold font-mono">
              {analytics?.total_calls ?? 0}
            </div>
          </div>
          <div className="px-4 py-3">
            <div className="text-[12px] text-slate-500 dark:text-slate-400">失败调用</div>
            <div className="mt-1 text-[20px] font-semibold font-mono text-rose-600 dark:text-rose-400">
              {analytics?.total_errors ?? 0}
            </div>
          </div>
          <div className="px-4 py-3">
            <div className="text-[12px] text-slate-500 dark:text-slate-400">进行中</div>
            <div className="mt-1 text-[20px] font-semibold font-mono text-blue-600 dark:text-blue-400">
              {analytics?.active_calls ?? 0}
            </div>
          </div>
        </div>
      </SectionCard>

      <SectionCard title="最近调用">
        {recentCalls.length === 0 ? (
          <div className="px-4 py-6 text-center text-[12.5px] text-slate-400">
            暂无工具调用记录。AI 客户端接入 AgentHand 后将在此实时显示。
          </div>
        ) : (
          recentCalls.slice(0, 12).map((item, idx) => (
            <SettingRow
              key={`${item.id ?? idx}-${item.tool}-${item.started_at}`}
              label={item.tool}
              description={`${item.source} · ${formatCallTime(item.started_at)} · ${item.duration_ms.toFixed(1)} ms${
                item.error_code ? ` · ${item.error_code}` : ''
              }`}
              right={
                <StatusBadge
                  tone={item.success ? 'green' : 'red'}
                  label={item.success ? '成功' : '失败'}
                />
              }
            />
          ))
        )}
      </SectionCard>

      {toolStats.length > 0 && (
        <SectionCard title="工具统计">
          {toolStats.map((stat) => (
            <SettingRow
              key={stat.tool}
              label={stat.tool}
              description={`P50 ${(stat.p50_duration_ms ?? 0).toFixed(1)} ms · P95 ${(stat.p95_duration_ms ?? 0).toFixed(1)} ms`}
              right={
                <span className="font-mono text-[12px] text-slate-600 dark:text-slate-300">
                  {stat.count} 次 / {stat.error_count} 错
                </span>
              }
            />
          ))}
        </SectionCard>
      )}

      <SectionCard title="运行资源与诊断目录">
        <SettingRow
          label="Go 堆内存 / 协程"
          description={
            snapshot.running
              ? `Heap Alloc ${formatMegabytes(proc?.heap_alloc_bytes)} · Heap In Use ${formatMegabytes(proc?.heap_inuse_bytes)}`
              : '服务未运行，启动后将实时采集 Go 堆内存与协程指标'
          }
          right={
            <span className="font-mono text-[12px] text-slate-500 dark:text-slate-400">
              {snapshot.running
                ? `${proc?.goroutines ?? 0} goroutines · GC ${proc?.gc_cycles ?? 0}`
                : '已停用'}
            </span>
          }
        />
        <SettingRow
          label="快捷目录"
          description={`工作目录 ${snapshot.paths.default_dir}`}
          right={
            <div className="flex flex-wrap items-center justify-end gap-1.5">
              <button
                type="button"
                onClick={() => void onOpenDirectory('default')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                工作目录
              </button>
              <button
                type="button"
                onClick={() => void onOpenDirectory('home')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                配置目录
              </button>
              <button
                type="button"
                onClick={() => void onOpenDirectory('recall')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                记忆库
              </button>
              <button
                type="button"
                onClick={() => void onOpenDirectory('logs')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                日志目录
              </button>
            </div>
          }
        />
      </SectionCard>
    </div>
  );
}
