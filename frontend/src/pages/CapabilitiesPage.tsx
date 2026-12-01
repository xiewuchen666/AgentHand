import { ChevronDown, ChevronRight, FolderOpen, RefreshCw, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { ConfirmModal } from '../components/ConfirmModal';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import { ToggleSwitch } from '../components/ToggleSwitch';
import { desktopBridge } from '../services/desktop-bridge';
import type {
  AgentHandConfig,
  DesktopSnapshot,
  DirectoryKind,
  ExtensionDetails,
} from '../types/desktop';

type ExtensionGroupKey = 'recall' | 'skills' | 'plugins' | 'mcp' | 'tasks';

type PendingDeleteAction =
  | { kind: 'recall'; path: string; title: string }
  | { kind: 'task'; id: string; title: string }
  | null;

interface CapabilitiesPageProps {
  snapshot: DesktopSnapshot;
  busyAction: string | null;
  onSaveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  onOpenDirectory: (kind: DirectoryKind) => Promise<void>;
  onNotify: (kind: 'success' | 'error', text: string) => void;
}

/**
 * 将 RFC3339 等时间字符串格式化为简洁的本地日期时间
 * @param raw 原始时间字符串
 * @returns 易读时间文案
 */
function formatDateTime(raw?: string): string {
  if (!raw) {
    return '';
  }
  const dt = new Date(raw);
  if (Number.isNaN(dt.getTime())) {
    return raw;
  }
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}`;
}

/**
 * 将任务英文状态映射为统一中文徽标文案与色调
 * @param status 原始任务状态
 * @returns 中文标签与徽标色调
 */
function formatTaskStatus(status: string): { label: string; tone: 'green' | 'amber' | 'blue' | 'red' | 'gray' } {
  switch (status.toLowerCase()) {
    case 'completed':
    case 'done':
      return { label: '已完成', tone: 'green' };
    case 'blocked':
      return { label: '已阻塞', tone: 'amber' };
    case 'active':
    case 'in_progress':
    case 'running':
      return { label: '进行中', tone: 'blue' };
    case 'pending':
      return { label: '待处理', tone: 'gray' };
    case 'failed':
    case 'error':
      return { label: '失败', tone: 'red' };
    case 'cancelled':
    case 'canceled':
      return { label: '已取消', tone: 'gray' };
    default:
      return { label: status || '未知', tone: 'gray' };
  }
}

const BUILTIN_CAPABILITIES = [
  {
    id: 'file',
    title: '文件读写与编辑（含 WSL）',
    tools: 'read_file · list_dir · search_text · file_edit',
    description: '读写文件、列目录、全文/正则搜索与原子 Patch 事务编辑，Windows 下自动兼容 WSL 路径。',
  },
  {
    id: 'command',
    title: '命令与交互式终端',
    tools: 'exec_command · session_observe · session_act',
    description: '同步执行命令、托管长时后台任务与 PTY / ConPTY 交互式终端会话。',
  },
  {
    id: 'context',
    title: '上下文与工作区规则',
    tools: 'agenthand_context · workspace_context',
    description: '自动注入本机环境索引，并逐级继承全局与项目内的 AGENTS.md 规则和本地 Skills。',
  },
  {
    id: 'media',
    title: '图片查看与文件发布',
    tools: 'view_image · file_publish',
    description: '将本机图片或截图以标准 MCP Image 返回给 AI，或将文件/目录打包为临时签名下载链接。',
  },
  {
    id: 'recall',
    title: '本地 Recall 长期记忆',
    tools: 'recall_search · recall_read · recall_write · recall_maintain',
    description: '纯本地 Markdown 与结构化卡片记忆库，跨对话记住项目背景与个人习惯。',
  },
  {
    id: 'ext',
    title: '扩展与可恢复任务引擎',
    tools: 'skill_manage · plugin_manage · mcp_* · task_*',
    description: '支持受管 Skills、便携插件包、动态挂载外部 MCP 服务与断点可恢复本地任务。',
  },
] as const;

const EMPTY_DETAILS: ExtensionDetails = {
  recall: [],
  skills: [],
  plugins: [],
  mcp_servers: [],
  tasks: [],
};

/**
 * 能力页：展示全部内置核心能力、浏览器即点即生效开关与 5 类扩展的可展开明细列表
 * @param props 状态快照与配置保存回调
 * @returns 能力页组件
 */
export function CapabilitiesPage({
  snapshot,
  busyAction,
  onSaveConfig,
  onOpenDirectory,
  onNotify,
}: CapabilitiesPageProps) {
  const [advancedExpanded, setAdvancedExpanded] = useState(false);
  const [cdpURL, setCdpURL] = useState(snapshot.config.browser_cdp_url ?? '');
  const [executablePath, setExecutablePath] = useState(snapshot.config.browser_executable_path ?? '');
  const [expandedGroup, setExpandedGroup] = useState<ExtensionGroupKey | null>(null);
  const [details, setDetails] = useState<ExtensionDetails>(EMPTY_DETAILS);
  const [loadingDetails, setLoadingDetails] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<PendingDeleteAction>(null);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    // 展开编辑高级选项时，不因 2.5 秒快照轮询覆盖正在输入的内容
    if (!advancedExpanded) {
      setCdpURL(snapshot.config.browser_cdp_url ?? '');
      setExecutablePath(snapshot.config.browser_executable_path ?? '');
    }
  }, [advancedExpanded, snapshot.config.browser_cdp_url, snapshot.config.browser_executable_path]);

  const loadDetails = useCallback(async () => {
    setLoadingDetails(true);
    try {
      const next = await desktopBridge.getExtensionDetails();
      setDetails(next);
    } catch (error) {
      onNotify('error', `读取扩展明细失败：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      setLoadingDetails(false);
    }
  }, [onNotify]);

  // 使用标量签名而非 snapshot.overview 对象引用，防止每 2.5 秒轮询触发无意义的重复刷新和图标闪烁
  const ov = snapshot.overview;
  const overviewSignature = `${snapshot.running ? 1 : 0}:${ov?.recall?.count ?? 0}:${ov?.skills?.count ?? 0}:${ov?.plugins?.count ?? 0}:${ov?.mcp?.count ?? 0}:${ov?.tasks?.total ?? 0}`;

  useEffect(() => {
    void loadDetails();
  }, [loadDetails, overviewSignature]);

  const handleToggleBrowser = useCallback(
    async (enabled: boolean) => {
      await onSaveConfig({
        ...snapshot.config,
        browser_enabled: enabled,
      });
    },
    [onSaveConfig, snapshot.config],
  );

  const handleToggleReuseCDP = useCallback(
    async (enabled: boolean) => {
      await onSaveConfig({
        ...snapshot.config,
        browser_reuse_existing_cdp: enabled,
      });
    },
    [onSaveConfig, snapshot.config],
  );

  const handleApplyAdvancedBrowser = useCallback(async () => {
    const ok = await onSaveConfig({
      ...snapshot.config,
      browser_cdp_url: cdpURL.trim(),
      browser_executable_path: executablePath.trim(),
    });
    if (ok) {
      setAdvancedExpanded(false);
    }
  }, [onSaveConfig, snapshot.config, cdpURL, executablePath]);

  const handleToggleGroup = useCallback(
    (key: ExtensionGroupKey) => {
      setExpandedGroup((prev) => {
        const next = prev === key ? null : key;
        if (next !== null) {
          void loadDetails();
        }
        return next;
      });
    },
    [loadDetails],
  );

  const handleConfirmDelete = useCallback(async () => {
    if (!pendingDelete || deleting) {
      return;
    }
    setDeleting(true);
    try {
      if (pendingDelete.kind === 'recall') {
        await desktopBridge.deleteRecallEntry(pendingDelete.path);
        onNotify('success', `已删除记忆：${pendingDelete.title}`);
      } else {
        await desktopBridge.deleteTask(pendingDelete.id);
        onNotify('success', `已删除任务：${pendingDelete.title}`);
      }
      setPendingDelete(null);
      await loadDetails();
    } catch (error) {
      onNotify(
        'error',
        `删除失败：${error instanceof Error ? error.message : String(error)}`,
      );
    } finally {
      setDeleting(false);
    }
  }, [deleting, loadDetails, onNotify, pendingDelete]);

  const recallCount = details.recall.length || (ov?.recall?.count ?? 0);
  const skillCount = details.skills.length || (ov?.skills?.count ?? 0);
  const pluginCount = details.plugins.length || (ov?.plugins?.count ?? 0);
  const mcpCount = details.mcp_servers.length || (ov?.mcp?.count ?? 0);
  const taskCount = details.tasks.length || (ov?.tasks?.total ?? 0);

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-[20px] font-semibold tracking-tight">能力</h1>
        <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
          查看 AgentHand 内置的全部本机能力、控制浏览器自动化开关与管理本地扩展明细。
        </p>
      </header>

      {/* 1. 内置核心能力总览 */}
      <SectionCard
        title="内置核心能力"
        description={
          snapshot.running
            ? `默认内置开启（当前对外暴露 ${ov?.tools_count ?? (snapshot.config.browser_enabled ? 26 : 23)} 个 MCP 工具）`
            : `服务未启动，启动后将对外暴露 ${snapshot.config.browser_enabled ? 26 : 23} 个 MCP 工具`
        }
      >
        {BUILTIN_CAPABILITIES.map((cap) => (
          <SettingRow
            key={cap.id}
            label={cap.title}
            description={`${cap.description}（${cap.tools}）`}
            right={
              snapshot.running ? (
                <StatusBadge tone="green" label="已就绪" />
              ) : (
                <StatusBadge tone="gray" label="未启动" />
              )
            }
          />
        ))}
      </SectionCard>

      {/* 2. 浏览器自动化（主开关即点即生效，高级输入框默认折叠） */}
      <SectionCard title="浏览器自动化（Browser）">
        <SettingRow
          label="启用浏览器工具"
          description="开启后向 AI 暴露 browser_session / browser_act / browser_snapshot（切换后自动生效）"
          right={
            <ToggleSwitch
              checked={snapshot.config.browser_enabled}
              disabled={busyAction !== null}
              onChange={(checked) => void handleToggleBrowser(checked)}
              ariaLabel="启用浏览器自动化"
            />
          }
        />

        <SettingRow
          label="复用已有浏览器登录态（自动发现 CDP）"
          description="优先连接本机已开启远程调试的 Chrome / Edge，避免重复登录网站"
          right={
            <ToggleSwitch
              checked={snapshot.config.browser_reuse_existing_cdp}
              disabled={busyAction !== null || !snapshot.config.browser_enabled}
              onChange={(checked) => void handleToggleReuseCDP(checked)}
              ariaLabel="复用已有 CDP 浏览器"
            />
          }
        />

        <div>
          <button
            type="button"
            onClick={() => setAdvancedExpanded((prev) => !prev)}
            className="flex w-full items-center gap-1.5 px-3.5 py-2.5 text-left text-[13px] font-medium text-slate-700 hover:bg-slate-50 dark:text-slate-200 dark:hover:bg-slate-800/40 cursor-pointer"
          >
            {advancedExpanded ? (
              <ChevronDown className="h-4 w-4 text-slate-400" />
            ) : (
              <ChevronRight className="h-4 w-4 text-slate-400" />
            )}
            高级选项（自定义 CDP / 浏览器路径）
          </button>

          {advancedExpanded && (
            <div className="space-y-3 border-t border-[var(--border-subtle)] px-4 py-3.5">
              <div className="space-y-1">
                <label className="text-[12px] font-medium text-slate-600 dark:text-slate-300">
                  指定 CDP 地址（可选）
                </label>
                <input
                  type="text"
                  value={cdpURL}
                  onChange={(e) => setCdpURL(e.target.value)}
                  placeholder="例如 http://127.0.0.1:9222"
                  className="h-8 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 select-text"
                />
              </div>

              <div className="space-y-1">
                <label className="text-[12px] font-medium text-slate-600 dark:text-slate-300">
                  自定义浏览器可执行文件路径（可选）
                </label>
                <input
                  type="text"
                  value={executablePath}
                  onChange={(e) => setExecutablePath(e.target.value)}
                  placeholder="留空则自动探测本机 Chrome / Edge / Chromium"
                  className="h-8 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 select-text"
                />
              </div>

              <div className="flex justify-end">
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => void handleApplyAdvancedBrowser()}
                  className="inline-flex h-8 items-center rounded-[7px] bg-blue-600 px-3.5 text-[12px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
                >
                  保存高级配置
                </button>
              </div>
            </div>
          )}
        </div>
      </SectionCard>

      {/* 3. 扩展与本地记忆（点击可展开查看明细与管理） */}
      <SectionCard
        title="扩展与本地记忆"
        description="点击任意条目可展开查看本机已有记录与明细"
        action={
          <button
            type="button"
            onClick={() => void loadDetails()}
            className="inline-flex h-6 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-2 text-[11.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
          >
            <RefreshCw className={`h-3 w-3 ${loadingDetails ? 'animate-spin' : ''}`} />
            刷新
          </button>
        }
      >
        {/* Recall 记忆库 */}
        <div>
          <SettingRow
            label="本地 Recall 记忆库"
            description={snapshot.paths.recall_dir}
            onClick={() => handleToggleGroup('recall')}
            right={
              <>
                <StatusBadge tone="blue" label={`${recallCount} 条记录`} />
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    void onOpenDirectory('recall');
                  }}
                  className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                  打开目录
                </button>
                {expandedGroup === 'recall' ? (
                  <ChevronDown className="h-4 w-4 text-slate-400" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                )}
              </>
            }
          />
          {expandedGroup === 'recall' && (
            <div className="border-t border-[var(--border-subtle)] bg-slate-50/60 px-4 py-3 dark:bg-slate-900/40">
              {details.recall.length === 0 ? (
                <p className="text-[12px] text-slate-400">
                  暂无本地记忆。对话中让 AI 调用 recall_write 记录后将在此展示。
                </p>
              ) : (
                <div className="space-y-2">
                  {details.recall.map((item) => (
                    <div
                      key={item.path}
                      className="flex items-center justify-between gap-3 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 py-2"
                    >
                      <div className="min-w-0">
                        <div className="truncate text-[12.5px] font-medium">
                          {item.title || item.path}
                        </div>
                        <div className="truncate font-mono text-[11px] text-slate-400">
                          {item.path} · {item.kind} · {formatDateTime(item.updated_at)}
                        </div>
                      </div>
                      <button
                        type="button"
                        disabled={deleting}
                        onClick={() =>
                          setPendingDelete({
                            kind: 'recall',
                            path: item.path,
                            title: item.title || item.path,
                          })
                        }
                        className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[6px] text-slate-400 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/50 disabled:opacity-40 cursor-pointer"
                        title="删除该条记忆"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* 受管 Skills */}
        <div>
          <SettingRow
            label="受管 Skills"
            description="通过 skill_manage 安装维护的独立技能包"
            onClick={() => handleToggleGroup('skills')}
            right={
              <>
                <StatusBadge tone="gray" label={`${skillCount} 个`} />
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    void onOpenDirectory('skills');
                  }}
                  className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                  打开目录
                </button>
                {expandedGroup === 'skills' ? (
                  <ChevronDown className="h-4 w-4 text-slate-400" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                )}
              </>
            }
          />
          {expandedGroup === 'skills' && (
            <div className="border-t border-[var(--border-subtle)] bg-slate-50/60 px-4 py-3 dark:bg-slate-900/40">
              {details.skills.length === 0 ? (
                <p className="text-[12px] text-slate-400">
                  暂无受管 Skill。可通过 AI 对话调用 skill_manage 安装，或放入 ~/.agenthand/skills 目录。
                </p>
              ) : (
                <div className="space-y-2">
                  {details.skills.map((item) => (
                    <div
                      key={`${item.source_type ?? 'managed'}-${item.name}`}
                      className="rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 py-2"
                    >
                      <div className="text-[12.5px] font-medium">{item.name}</div>
                      {item.description && (
                        <div className="mt-0.5 text-[11.5px] text-slate-500 dark:text-slate-400">
                          {item.description}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* 已安装 Plugins */}
        <div>
          <SettingRow
            label="已安装 Plugins"
            description="通过 plugin_manage 导入的便携 / OpenAI / Claude 插件"
            onClick={() => handleToggleGroup('plugins')}
            right={
              <>
                <StatusBadge tone="gray" label={`${pluginCount} 个`} />
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    void onOpenDirectory('plugins');
                  }}
                  className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                  打开目录
                </button>
                {expandedGroup === 'plugins' ? (
                  <ChevronDown className="h-4 w-4 text-slate-400" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                )}
              </>
            }
          />
          {expandedGroup === 'plugins' && (
            <div className="border-t border-[var(--border-subtle)] bg-slate-50/60 px-4 py-3 dark:bg-slate-900/40">
              {details.plugins.length === 0 ? (
                <p className="text-[12px] text-slate-400">
                  暂无已安装 Plugin。可通过 AI 调用 plugin_manage 导入本地目录或 ZIP 插件包。
                </p>
              ) : (
                <div className="space-y-2">
                  {details.plugins.map((item) => (
                    <div
                      key={item.name}
                      className="flex items-center justify-between gap-3 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 py-2"
                    >
                      <div className="min-w-0">
                        <div className="text-[12.5px] font-medium">
                          {item.name} {item.version ? `v${item.version}` : ''}
                        </div>
                        {item.description && (
                          <div className="text-[11.5px] text-slate-500 dark:text-slate-400">
                            {item.description}
                          </div>
                        )}
                      </div>
                      <StatusBadge
                        tone={item.enabled ? 'green' : 'gray'}
                        label={item.enabled ? '已启用' : '已停用'}
                      />
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* 动态外部 MCP */}
        <div>
          <SettingRow
            label="动态外部 MCP 服务"
            description="通过 mcp_manage 动态挂载的第三方 MCP Server"
            onClick={() => handleToggleGroup('mcp')}
            right={
              <>
                <StatusBadge tone="gray" label={`${mcpCount} 个`} />
                {expandedGroup === 'mcp' ? (
                  <ChevronDown className="h-4 w-4 text-slate-400" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                )}
              </>
            }
          />
          {expandedGroup === 'mcp' && (
            <div className="border-t border-[var(--border-subtle)] bg-slate-50/60 px-4 py-3 dark:bg-slate-900/40">
              {details.mcp_servers.length === 0 ? (
                <p className="text-[12px] text-slate-400">
                  暂无外部 MCP 服务。对话中让 AI 使用 mcp_manage 注册第三方 MCP 后将在此显示。
                </p>
              ) : (
                <div className="space-y-2">
                  {details.mcp_servers.map((srv) => (
                    <div
                      key={srv.name}
                      className="flex items-center justify-between gap-3 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 py-2"
                    >
                      <div>
                        <div className="text-[12.5px] font-medium">{srv.name}</div>
                        <div className="font-mono text-[11px] text-slate-400">
                          {srv.transport || 'stdio'} {srv.status ? `· ${srv.status}` : ''}
                        </div>
                      </div>
                      <StatusBadge
                        tone={srv.enabled ? 'green' : 'gray'}
                        label={srv.enabled ? '已启用' : '已停用'}
                      />
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* 可恢复本地任务 */}
        <div>
          <SettingRow
            label="可恢复本地任务"
            description="通过 task_create / task_manage 持久化的长任务检查点"
            onClick={() => handleToggleGroup('tasks')}
            right={
              <>
                <StatusBadge tone="gray" label={`${taskCount} 个任务`} />
                {expandedGroup === 'tasks' ? (
                  <ChevronDown className="h-4 w-4 text-slate-400" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                )}
              </>
            }
          />
          {expandedGroup === 'tasks' && (
            <div className="border-t border-[var(--border-subtle)] bg-slate-50/60 px-4 py-3 dark:bg-slate-900/40">
              {details.tasks.length === 0 ? (
                <p className="text-[12px] text-slate-400">
                  暂无本地任务记录。复杂多步骤任务会通过 task_create 自动保存在本机。
                </p>
              ) : (
                <div className="space-y-2">
                  {details.tasks.map((task) => {
                    const taskStatus = formatTaskStatus(task.status);
                    return (
                      <div
                        key={task.id}
                        className="flex items-center justify-between gap-3 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 py-2"
                      >
                        <div className="min-w-0">
                          <div className="truncate text-[12.5px] font-medium">{task.title}</div>
                          <div className="truncate text-[11px] text-slate-400">
                            {task.summary || task.id}
                          </div>
                        </div>
                        <div className="flex items-center gap-2 shrink-0">
                          <StatusBadge tone={taskStatus.tone} label={taskStatus.label} />
                          <button
                            type="button"
                            disabled={deleting}
                            onClick={() =>
                              setPendingDelete({
                                kind: 'task',
                                id: task.id,
                                title: task.title || task.id,
                              })
                            }
                            className="inline-flex h-7 w-7 items-center justify-center rounded-[6px] text-slate-400 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/50 disabled:opacity-40 cursor-pointer"
                            title="删除该任务"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          )}
        </div>
      </SectionCard>

      <ConfirmModal
        open={Boolean(pendingDelete)}
        title={pendingDelete?.kind === 'recall' ? '确认删除该条本地记忆？' : '确认删除该本地任务？'}
        description={
          pendingDelete?.kind === 'recall'
            ? `将永久删除记忆「${pendingDelete.title}」，删除后无法恢复。`
            : `将永久删除任务「${pendingDelete?.title ?? ''}」及其检查点记录，删除后无法恢复。`
        }
        confirmLabel="确认删除"
        busy={deleting}
        onConfirm={() => void handleConfirmDelete()}
        onCancel={() => {
          if (!deleting) {
            setPendingDelete(null);
          }
        }}
      />
    </div>
  );
}
