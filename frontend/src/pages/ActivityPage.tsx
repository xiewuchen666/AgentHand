import { FolderOpen, RefreshCw } from 'lucide-react';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import type { DesktopSnapshot, RuntimeAnalytics } from '../types/desktop';

interface ActivityPageProps {
  snapshot: DesktopSnapshot;
  analytics: RuntimeAnalytics | null;
  lastUpdated: string;
  onRefresh: () => Promise<void>;
  onOpenDirectory: (kind: 'home' | 'default' | 'recall' | 'logs') => Promise<void>;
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
 * 活动页：展示工具调用统计、最近调用记录、Go 进程资源与本机诊断目录入口
 * @param props 状态快照、实时分析数据与目录打开回调
 * @returns 活动页组件
 */
export function ActivityPage({
  snapshot,
  analytics,
  lastUpdated,
  onRefresh,
  onOpenDirectory,
}: ActivityPageProps) {
  const toolStats = analytics?.tool_stats ?? [];
  const recentCalls = analytics?.recent_calls ?? [];
  const proc = analytics?.process;

  return (
    <div className="space-y-6">
      <header className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-[20px] font-semibold tracking-tight">活动</h1>
          <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
            实时监控本机 MCP 工具调用元数据与进程资源（不展示参数与敏感正文）。
          </p>
        </div>
        <button
          type="button"
          onClick={() => void onRefresh()}
          className="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 text-[12.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          刷新
        </button>
      </header>

      <SectionCard
        title="调用概览"
        action={
          lastUpdated ? (
            <span className="text-[11.5px] text-slate-400">最后刷新 {lastUpdated}</span>
          ) : null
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
          <div className="px-4 py-7 text-center text-[12.5px] text-slate-400">
            暂无工具调用记录。通过 AI 客户端连接 AgentHand 后将在此实时显示。
          </div>
        ) : (
          recentCalls.slice(0, 15).map((item, idx) => (
            <SettingRow
              key={`${item.tool}-${item.started_at}-${idx}`}
              label={item.tool}
              description={`${item.source} · ${item.started_at} · ${item.duration_ms.toFixed(1)} ms${
                item.error_code ? ` · ${item.error_code}` : ''
              }`}
              right={
                <StatusBadge
                  tone={item.ok ? 'green' : 'red'}
                  label={item.ok ? '成功' : '失败'}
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
              description={`P50 ${(stat.p50_ms ?? 0).toFixed(1)} ms · P95 ${(stat.p95_ms ?? 0).toFixed(1)} ms`}
              right={
                <span className="font-mono text-[12px] text-slate-600 dark:text-slate-300">
                  {stat.calls} 次 / {stat.errors} 错
                </span>
              }
            />
          ))}
        </SectionCard>
      )}

      <SectionCard title="运行资源与诊断目录">
        <SettingRow
          label="Go 堆内存 / 协程"
          description={`Heap Alloc ${formatMegabytes(proc?.heap_alloc_bytes)} · Heap In Use ${formatMegabytes(proc?.heap_inuse_bytes)}`}
          right={
            <span className="font-mono text-[12px] text-slate-500 dark:text-slate-400">
              {proc?.goroutines ?? 0} goroutines · GC {proc?.num_gc ?? 0}
            </span>
          }
        />
        <SettingRow
          label="工作目录（Default Dir）"
          description={snapshot.paths.default_dir}
          right={
            <button
              type="button"
              onClick={() => void onOpenDirectory('default')}
              className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
            >
              <FolderOpen className="h-3.5 w-3.5" />
              打开
            </button>
          }
        />
        <SettingRow
          label="配置与数据目录（AgentHand Home）"
          description={snapshot.paths.home_dir}
          right={
            <button
              type="button"
              onClick={() => void onOpenDirectory('home')}
              className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
            >
              <FolderOpen className="h-3.5 w-3.5" />
              打开
            </button>
          }
        />
      </SectionCard>
    </div>
  );
}
