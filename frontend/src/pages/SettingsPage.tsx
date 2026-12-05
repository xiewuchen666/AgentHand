import {
  ChevronDown,
  ChevronRight,
  Download,
  ExternalLink,
  FolderOpen,
  LogOut,
  Monitor,
  Moon,
  RefreshCw,
  Sun,
} from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import fullLogoDarkUrl from '../assets/agenthand-logo-dark.png';
import fullLogoLightUrl from '../assets/agenthand-logo-light.png';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import { ToggleSwitch } from '../components/ToggleSwitch';
import { desktopBridge } from '../services/desktop-bridge';
import type {
  AgentHandConfig,
  AppUpdateProgress,
  AppUpdateResult,
  DesktopSnapshot,
  DirectoryKind,
  PermissionSnapshot,
  ThemeMode,
} from '../types/desktop';

type SettingsSection = 'permissions' | 'startup' | 'logs' | 'appearance' | 'about';

interface SettingsPageProps {
  snapshot: DesktopSnapshot;
  theme: ThemeMode;
  busyAction: string | null;
  onChangeTheme: (mode: ThemeMode) => void;
  onSaveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  onToggleAutoStart: (enabled: boolean) => Promise<void>;
  onOpenDirectory: (kind: DirectoryKind) => Promise<void>;
}

const SUB_TABS: Array<{ id: SettingsSection; label: string }> = [
  { id: 'permissions', label: '权限' },
  { id: 'startup', label: '常规与启动' },
  { id: 'logs', label: '日志' },
  { id: 'appearance', label: '外观' },
  { id: 'about', label: '关于' },
];

/**
 * 设置页：分栏管理运行权限（Win 管理员提权 / macOS 隐私权限）、开机启动、日志、外观与 GitHub 更新关于页
 * @param props 状态快照、主题与配置操作回调
 * @returns 设置页组件
 */
export function SettingsPage({
  snapshot,
  theme,
  busyAction,
  onChangeTheme,
  onSaveConfig,
  onToggleAutoStart,
  onOpenDirectory,
}: SettingsPageProps) {
  const [section, setSection] = useState<SettingsSection>('permissions');
  const [permissions, setPermissions] = useState<PermissionSnapshot | null>(null);
  const [permBusy, setPermBusy] = useState(false);
  const [permError, setPermError] = useState<string | null>(null);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [installingUpdate, setInstallingUpdate] = useState(false);
  const [updateProgress, setUpdateProgress] = useState<AppUpdateProgress | null>(null);
  const [updateResult, setUpdateResult] = useState<AppUpdateResult | null>(null);
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [dirExpanded, setDirExpanded] = useState(false);
  const [defaultDirInput, setDefaultDirInput] = useState(
    snapshot.config.agenthand_default_dir || snapshot.paths.default_dir,
  );

  useEffect(() => {
    const unsubscribe = desktopBridge.onAppUpdateProgress((progress) => {
      setUpdateProgress(progress);
    });
    return unsubscribe;
  }, []);

  useEffect(() => {
    if (!dirExpanded) {
      setDefaultDirInput(snapshot.config.agenthand_default_dir || snapshot.paths.default_dir);
    }
  }, [dirExpanded, snapshot.config.agenthand_default_dir, snapshot.paths.default_dir]);

  const loadPermissions = useCallback(async () => {
    try {
      const next = await desktopBridge.getPermissions();
      setPermissions(next);
    } catch {
      // 忽略单次读取异常
    }
  }, []);

  useEffect(() => {
    if (section === 'permissions') {
      void loadPermissions();
    }
  }, [section, loadPermissions]);

  const watchAdminStatus = section === 'permissions' && permissions?.platform === 'windows' && !permBusy;
  useEffect(() => {
    if (!watchAdminStatus) return;
    let stopped = false;
    let timer: number;
    const refresh = async () => {
      await loadPermissions();
      if (!stopped) timer = window.setTimeout(refresh, 4000);
    };
    timer = window.setTimeout(refresh, 4000);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [watchAdminStatus, loadPermissions]);

  const handleToggleAdmin = useCallback(async (enabled: boolean) => {
    setPermBusy(true);
    setPermError(null);
    try {
      await desktopBridge.setAdminMode(enabled);
    } catch (error) {
      setPermError(error instanceof Error ? error.message : String(error));
    } finally {
      await loadPermissions();
      setPermBusy(false);
    }
  }, [loadPermissions]);

  const handleOpenMacPermission = useCallback(async (pane: string) => {
    setPermError(null);
    try {
      await desktopBridge.openSystemPermission(pane);
    } catch (error) {
      setPermError(error instanceof Error ? error.message : String(error));
    }
  }, []);

  const handleChangeLogLevel = useCallback(
    async (level: AgentHandConfig['log_level']) => {
      await onSaveConfig({
        ...snapshot.config,
        log_level: level,
      });
    },
    [onSaveConfig, snapshot.config],
  );

  const handleCheckUpdate = useCallback(async () => {
    setCheckingUpdate(true);
    setUpdateError(null);
    setUpdateProgress(null);
    try {
      const res = await desktopBridge.checkAppUpdate();
      setUpdateResult(res);
    } catch (error) {
      setUpdateError(error instanceof Error ? error.message : String(error));
    } finally {
      setCheckingUpdate(false);
    }
  }, []);

  const handleInstallUpdate = useCallback(async () => {
    setInstallingUpdate(true);
    setUpdateError(null);
    setUpdateProgress({
      stage: 'checking',
      percent: 0,
      message: '正在准备下载更新...',
    });
    try {
      const res = await desktopBridge.applyAppUpdate();
      if (!res.started) {
        setUpdateProgress(null);
        setUpdateResult((prev) =>
          prev
            ? { ...prev, has_update: false, message: res.message }
            : {
                has_update: false,
                current_version: snapshot.version,
                message: res.message,
              },
        );
        setInstallingUpdate(false);
      } else {
        setUpdateProgress({
          stage: 'installing',
          percent: 100,
          message: res.message,
        });
      }
    } catch (error) {
      setUpdateProgress(null);
      setUpdateError(error instanceof Error ? error.message : String(error));
      setInstallingUpdate(false);
    }
  }, [snapshot.version]);

  const handleSaveDefaultDir = useCallback(async () => {
    const trimmed = defaultDirInput.trim();
    if (!trimmed) {
      return;
    }
    const ok = await onSaveConfig({
      ...snapshot.config,
      agenthand_default_dir: trimmed,
    });
    if (ok) {
      setDirExpanded(false);
    }
  }, [defaultDirInput, onSaveConfig, snapshot.config]);

  const platform = (permissions?.platform ?? snapshot.os).toLowerCase();
  const isMac = platform === 'darwin';
  const isWindows = platform === 'windows';

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-[20px] font-semibold tracking-tight">设置</h1>
        <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
          管理运行权限、开机启动、日志记录、外观主题与版本更新。
        </p>
      </header>

      <div className="flex items-center gap-1.5 border-b border-[var(--border-subtle)] pb-2">
        {SUB_TABS.map((item) => {
          const active = section === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setSection(item.id)}
              className={`rounded-[7px] px-3 py-1.5 text-[12.5px] font-medium transition-colors cursor-pointer ${
                active
                  ? 'bg-blue-600/12 text-blue-700 dark:bg-blue-500/20 dark:text-blue-300'
                  : 'text-slate-600 hover:bg-slate-200/60 dark:text-slate-300 dark:hover:bg-slate-800'
              }`}
            >
              {item.label}
            </button>
          );
        })}
      </div>

      {/* 1. 权限 */}
      {section === 'permissions' && (
        <div className="space-y-4">
          {isWindows ? (
            <SectionCard
              title="运行权限"
              description="本机管理员客户端可以连接独立核心。普通连接和公网 MCP 使用普通权限。"
            >
              <SettingRow
                label="本机管理员核心"
                description={
                  permissions?.admin_error
                    ?? (permissions?.is_elevated
                      ? '已授权且正在运行。已提权的本机客户端可通过 agenthand-cli.exe admin-connect 连接。'
                      : permissions?.admin_disabled
                        ? '已授权，Windows 计划任务已停用。'
                        : permissions?.admin_configured
                          ? '已授权，AgentHand 正在尝试启动管理员核心。'
                          : '首次开启时确认一次 UAC，之后打开 AgentHand 会恢复此模式。')
                }
                right={
                  <ToggleSwitch
                    checked={permissions?.admin_configured ?? false}
                    disabled={!permissions || Boolean(permissions.admin_error) || permBusy || busyAction !== null}
                    onChange={(checked) => void handleToggleAdmin(checked)}
                    ariaLabel="本机管理员核心"
                  />
                }
              />
              {permissions?.admin_legacy && (
                <SettingRow
                  label="管理员后台入口"
                  description="旧任务使用控制台程序。确认一次 UAC 后，可迁移到无控制台的后台宿主。"
                  right={
                    <button
                      type="button"
                      disabled={permBusy || busyAction !== null}
                      onClick={() => void handleToggleAdmin(true)}
                      className="inline-flex h-6 items-center rounded-[6px] border border-[var(--border-subtle)] px-2 text-[11.5px] font-medium disabled:opacity-50"
                    >
                      迁移后台入口
                    </button>
                  }
                />
              )}
            </SectionCard>
          ) : isMac ? (
            <SectionCard
              title="macOS 系统权限"
              description="授予以下隐私与安全权限后，AgentHand 才能稳定访问受保护文件夹和执行桌面操作。"
              action={
                <button
                  type="button"
                  onClick={() => void loadPermissions()}
                  className="inline-flex h-6 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-2 text-[11.5px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                >
                  <RefreshCw className="h-3 w-3" />
                  重新检测
                </button>
              }
            >
              {(permissions?.mac_items ?? []).map((item) => (
                <SettingRow
                  key={item.id}
                  label={item.title}
                  description={item.description}
                  right={
                    <div className="flex items-center gap-2">
                      <StatusBadge
                        tone={
                          item.status === 'granted'
                            ? 'green'
                            : item.status === 'denied'
                              ? 'red'
                              : 'gray'
                        }
                        label={item.status_label}
                      />
                      <button
                        type="button"
                        onClick={() => void handleOpenMacPermission(item.settings_key)}
                        className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-2.5 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 cursor-pointer"
                      >
                        打开设置
                      </button>
                    </div>
                  }
                />
              ))}
            </SectionCard>
          ) : (
            <SectionCard
              title="运行权限"
              description="Linux 环境直接继承当前启动用户的文件与进程权限，无需单独提权配置。"
            >
              <SettingRow
                label="当前运行身份"
                description={
                  permissions?.is_elevated
                    ? '当前以 root 特权身份运行。'
                    : '当前以普通用户身份运行，可正常访问当前用户有权限的目录与命令。'
                }
                right={
                  <StatusBadge
                    tone={permissions?.is_elevated ? 'amber' : 'green'}
                    label={permissions?.is_elevated ? 'root 权限' : '普通用户'}
                  />
                }
              />
            </SectionCard>
          )}

          {permError && (
            <div className="rounded-[9px] border border-rose-200 bg-rose-50/80 px-3.5 py-2.5 text-[12.5px] text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/50 dark:text-rose-300">
              {permError}
            </div>
          )}
        </div>
      )}

      {/* 2. 常规与启动 */}
      {section === 'startup' && (
        <div className="space-y-4">
          <SectionCard title="启动行为">
            <SettingRow
              label="登录系统时自动启动"
              description="开机后静默启动到系统托盘，保持本机 MCP 服务随时可用"
              right={
                <ToggleSwitch
                  checked={snapshot.auto_start}
                  disabled={busyAction !== null}
                  onChange={(checked) => void onToggleAutoStart(checked)}
                  ariaLabel="开机自动启动"
                />
              }
            />
            <SettingRow
              label="关闭窗口行为"
              description="点击窗口右上角关闭按钮时隐藏至托盘，不中断后台 AI 工具连接"
              right={<span className="text-[12px] text-slate-500">最小化到托盘</span>}
            />
          </SectionCard>

          <SectionCard title="默认工作目录">
            <SettingRow
              label="当前默认目录"
              description={snapshot.paths.default_dir}
              right={
                <button
                  type="button"
                  onClick={() => void onOpenDirectory('default')}
                  className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-2.5 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 cursor-pointer"
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                  打开目录
                </button>
              }
            />
            <div>
              <button
                type="button"
                onClick={() => setDirExpanded((prev) => !prev)}
                className="flex w-full items-center gap-1.5 px-3.5 py-2.5 text-left text-[13px] font-medium text-slate-700 hover:bg-slate-50 dark:text-slate-200 dark:hover:bg-slate-800/40 cursor-pointer"
              >
                {dirExpanded ? (
                  <ChevronDown className="h-4 w-4 text-slate-400" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                )}
                修改默认工作目录
              </button>
              {dirExpanded && (
                <div className="space-y-2.5 border-t border-[var(--border-subtle)] px-4 py-3">
                  <input
                    type="text"
                    value={defaultDirInput}
                    onChange={(e) => setDefaultDirInput(e.target.value)}
                    placeholder="输入绝对路径，例如 C:\Users\Name\Workspace"
                    className="h-8 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 select-text"
                  />
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[11.5px] text-slate-400">
                      未指定工作区时，AI 执行命令和文件操作将默认落在该目录（保存后自动重启生效）
                    </span>
                    <button
                      type="button"
                      disabled={busyAction !== null || !defaultDirInput.trim()}
                      onClick={() => void handleSaveDefaultDir()}
                      className="inline-flex h-8 shrink-0 items-center rounded-[7px] bg-blue-600 px-3.5 text-[12px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
                    >
                      保存目录
                    </button>
                  </div>
                </div>
              )}
            </div>
          </SectionCard>
        </div>
      )}

      {/* 3. 日志 */}
      {section === 'logs' && (
        <SectionCard
          title="日志设置"
          description="更改日志级别后将自动重启本机服务以立即生效。"
        >
          <SettingRow
            label="日志级别"
            description="日常使用推荐 info；排查连接或工具问题时可临时切换为 debug"
            right={
              <select
                value={snapshot.config.log_level}
                disabled={busyAction !== null}
                onChange={(e) =>
                  void handleChangeLogLevel(e.target.value as AgentHandConfig['log_level'])
                }
                className="h-8 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-2.5 text-[12.5px] text-[var(--text-primary)] outline-none focus:border-blue-500 [color-scheme:light] dark:[color-scheme:dark]"
              >
                <option className="bg-white text-slate-900 dark:bg-slate-800 dark:text-slate-100" value="debug">
                  debug（详细调试）
                </option>
                <option className="bg-white text-slate-900 dark:bg-slate-800 dark:text-slate-100" value="info">
                  info（常规推荐）
                </option>
                <option className="bg-white text-slate-900 dark:bg-slate-800 dark:text-slate-100" value="warn">
                  warn（仅警告）
                </option>
                <option className="bg-white text-slate-900 dark:bg-slate-800 dark:text-slate-100" value="error">
                  error（仅错误）
                </option>
              </select>
            }
          />
          <SettingRow
            label="日志目录"
            description={snapshot.paths.logs_dir}
            right={
              <button
                type="button"
                onClick={() => void onOpenDirectory('logs')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-2.5 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                打开目录
              </button>
            }
          />
          <SettingRow
            label="配置文件"
            description={snapshot.paths.config_file}
            right={
              <button
                type="button"
                onClick={() => void onOpenDirectory('home')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-2.5 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                所在目录
              </button>
            }
          />
        </SectionCard>
      )}

      {/* 4. 外观 */}
      {section === 'appearance' && (
        <SectionCard title="外观主题">
          <div className="grid grid-cols-3 gap-2.5 p-3.5">
            {(
              [
                { id: 'system', label: '跟随系统', icon: Monitor },
                { id: 'light', label: '浅色模式', icon: Sun },
                { id: 'dark', label: '深色模式', icon: Moon },
              ] as const
            ).map((option) => {
              const Icon = option.icon;
              const selected = theme === option.id;
              return (
                <button
                  key={option.id}
                  type="button"
                  onClick={() => onChangeTheme(option.id)}
                  className={`flex flex-col items-center justify-center gap-2 rounded-[9px] border py-4 text-[12.5px] font-medium transition-colors cursor-pointer ${
                    selected
                      ? 'border-blue-600 bg-blue-600/8 text-blue-700 dark:border-blue-500 dark:bg-blue-500/15 dark:text-blue-300'
                      : 'border-[var(--border-subtle)] hover:bg-slate-50 dark:hover:bg-slate-800/50'
                  }`}
                >
                  <Icon className="h-5 w-5" />
                  {option.label}
                </button>
              );
            })}
          </div>
        </SectionCard>
      )}

      {/* 5. 关于 */}
      {section === 'about' && (
        <SectionCard title="关于 AgentHand">
          <div className="flex items-center justify-between gap-4 px-4 py-4">
            <img
              src={fullLogoLightUrl}
              alt="AgentHand Logo"
              className="h-8 w-auto max-w-[190px] object-contain dark:hidden"
            />
            <img
              src={fullLogoDarkUrl}
              alt="AgentHand Logo"
              className="hidden h-8 w-auto max-w-[190px] object-contain dark:block"
            />
            <span className="text-[12px] text-slate-500 dark:text-slate-400">
              赋予AI一双万能的手
            </span>
          </div>

          <SettingRow
            label="当前版本"
            description={`v${snapshot.version.replace(/^v/, '')}`}
            right={
              <button
                type="button"
                disabled={checkingUpdate || installingUpdate || busyAction !== null}
                onClick={() => void handleCheckUpdate()}
                className="inline-flex h-7 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-50 cursor-pointer"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? 'animate-spin' : ''}`} />
                {checkingUpdate ? '检测中...' : '检测更新'}
              </button>
            }
          />

          {(updateResult || updateError || updateProgress) && (
            <div
              className={`space-y-2 px-3.5 py-2.5 text-[12px] ${
                updateError
                  ? 'bg-rose-50/70 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300'
                  : updateProgress || updateResult?.has_update
                    ? 'bg-blue-50/70 text-blue-700 dark:bg-blue-950/40 dark:text-blue-300'
                    : 'bg-emerald-50/70 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300'
              }`}
            >
              <div className="flex flex-wrap items-center justify-between gap-2.5">
                <span className="min-w-0 flex-1 leading-relaxed">
                  {updateError ?? updateProgress?.message ?? updateResult?.message}
                </span>
                <div className="flex shrink-0 items-center gap-1.5">
                  {updateResult?.has_update && updateResult.can_auto_update && (
                    <button
                      type="button"
                      disabled={installingUpdate || checkingUpdate}
                      onClick={() => void handleInstallUpdate()}
                      className="inline-flex h-7 items-center gap-1 rounded-[6px] bg-blue-600 px-2.5 text-[11.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-60 cursor-pointer"
                    >
                      {installingUpdate ? (
                        <RefreshCw className="h-3 w-3 animate-spin" />
                      ) : (
                        <Download className="h-3 w-3" />
                      )}
                      {installingUpdate ? '更新中...' : '立即更新'}
                    </button>
                  )}
                  {updateResult?.release_url && (
                    <button
                      type="button"
                      disabled={installingUpdate}
                      onClick={() => void desktopBridge.openExternalURL(updateResult.release_url!)}
                      className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-current/30 px-2.5 text-[11.5px] font-medium hover:opacity-80 disabled:opacity-40 cursor-pointer"
                    >
                      前往 GitHub
                      <ExternalLink className="h-3 w-3" />
                    </button>
                  )}
                </div>
              </div>
              {updateProgress && (
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-blue-200/70 dark:bg-blue-900/60">
                  <div
                    className="h-full rounded-full bg-blue-600 transition-[width] duration-200 dark:bg-blue-400"
                    style={{ width: `${Math.max(4, Math.min(100, updateProgress.percent))}%` }}
                  />
                </div>
              )}
            </div>
          )}

          <SettingRow
            label="运行平台"
            right={
              <span className="font-mono text-[12.5px]">
                {snapshot.os}/{snapshot.arch}
              </span>
            }
          />

          <SettingRow
            label="彻底退出 AgentHand"
            description="停止本地 MCP 服务、Cloudflare 隧道与托盘进程"
            right={
              <button
                type="button"
                onClick={() => void desktopBridge.quitApp()}
                className="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-rose-300 px-3 text-[12.5px] font-medium text-rose-600 hover:bg-rose-50 dark:border-rose-800 dark:text-rose-400 dark:hover:bg-rose-950/60 cursor-pointer"
              >
                <LogOut className="h-3.5 w-3.5" />
                退出应用
              </button>
            }
          />
        </SectionCard>
      )}
    </div>
  );
}
