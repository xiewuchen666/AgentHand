import { ExternalLink, FolderOpen, LogOut, Monitor, Moon, RefreshCw, Sun } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import fullLogoUrl from '../assets/agenthand-logo.svg';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import { ToggleSwitch } from '../components/ToggleSwitch';
import { desktopBridge } from '../services/desktop-bridge';
import type {
  AgentHandConfig,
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
  { id: 'startup', label: '开机启动' },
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
  const [updateRepo, setUpdateRepo] = useState(snapshot.config.update_repo ?? '');
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [updateResult, setUpdateResult] = useState<AppUpdateResult | null>(null);
  const [updateError, setUpdateError] = useState<string | null>(null);

  useEffect(() => {
    setUpdateRepo(snapshot.config.update_repo ?? '');
  }, [snapshot.config.update_repo]);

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

  const handleToggleAdmin = useCallback(async (enabled: boolean) => {
    setPermBusy(true);
    setPermError(null);
    try {
      await desktopBridge.setAdminMode(enabled);
    } catch (error) {
      setPermError(error instanceof Error ? error.message : String(error));
    } finally {
      setPermBusy(false);
    }
  }, []);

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

  const handleSaveUpdateRepo = useCallback(async () => {
    await onSaveConfig({
      ...snapshot.config,
      update_repo: updateRepo.trim(),
    });
  }, [onSaveConfig, snapshot.config, updateRepo]);

  const handleCheckUpdate = useCallback(async () => {
    setCheckingUpdate(true);
    setUpdateError(null);
    try {
      // 若用户刚修改了仓库地址但还没点保存，先同步持久化再检测。
      if (updateRepo.trim() !== (snapshot.config.update_repo ?? '').trim()) {
        await onSaveConfig({
          ...snapshot.config,
          update_repo: updateRepo.trim(),
        });
      }
      const res = await desktopBridge.checkAppUpdate();
      setUpdateResult(res);
    } catch (error) {
      setUpdateError(error instanceof Error ? error.message : String(error));
    } finally {
      setCheckingUpdate(false);
    }
  }, [onSaveConfig, snapshot.config, updateRepo]);

  const isMac = (permissions?.platform ?? snapshot.os) === 'darwin';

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
          {!isMac ? (
            <SectionCard
              title="运行权限"
              description="查看和调整 Windows Runtime 运行权限。切换后将通过 UAC 以新权限重新启动 AgentHand。"
            >
              <SettingRow
                label="以管理员权限运行 AgentHand 核心"
                description={
                  permissions?.is_elevated
                    ? '当前正以管理员权限运行，可执行需要提权的系统命令与目录操作。'
                    : '当前为普通用户权限；需要修改系统级目录或运行特权命令时可开启。'
                }
                right={
                  <ToggleSwitch
                    checked={permissions?.is_elevated ?? false}
                    disabled={permBusy || busyAction !== null}
                    onChange={(checked) => void handleToggleAdmin(checked)}
                    ariaLabel="以管理员权限运行 AgentHand 核心"
                  />
                }
              />
            </SectionCard>
          ) : (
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
          )}

          {permError && (
            <div className="rounded-[9px] border border-rose-200 bg-rose-50/80 px-3.5 py-2.5 text-[12.5px] text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/50 dark:text-rose-300">
              {permError}
            </div>
          )}
        </div>
      )}

      {/* 2. 开机启动 */}
      {section === 'startup' && (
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
                className="h-8 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-2.5 text-[12.5px] outline-none focus:border-blue-500"
              >
                <option value="debug">debug（详细调试）</option>
                <option value="info">info（常规推荐）</option>
                <option value="warn">warn（仅警告）</option>
                <option value="error">error（仅错误）</option>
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
              src={fullLogoUrl}
              alt="AgentHand Logo"
              className="h-11 w-auto max-w-[200px] object-contain"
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
                disabled={checkingUpdate || busyAction !== null}
                onClick={() => void handleCheckUpdate()}
                className="inline-flex h-7 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-50 cursor-pointer"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? 'animate-spin' : ''}`} />
                {checkingUpdate ? '检测中...' : '检测更新'}
              </button>
            }
          />

          {(updateResult || updateError) && (
            <div
              className={`flex items-center justify-between gap-3 px-3.5 py-2.5 text-[12px] ${
                updateError
                  ? 'bg-rose-50/70 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300'
                  : updateResult?.has_update
                    ? 'bg-blue-50/70 text-blue-700 dark:bg-blue-950/40 dark:text-blue-300'
                    : 'bg-emerald-50/70 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300'
              }`}
            >
              <span>{updateError ?? updateResult?.message}</span>
              {updateResult?.release_url && (
                <button
                  type="button"
                  onClick={() => void desktopBridge.openExternalURL(updateResult.release_url!)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-[5px] border border-current/30 px-2 py-0.5 text-[11.5px] font-medium hover:opacity-80 cursor-pointer"
                >
                  前往 GitHub
                  <ExternalLink className="h-3 w-3" />
                </button>
              )}
            </div>
          )}

          <div className="space-y-2 px-3.5 py-3">
            <div className="text-[12.5px] font-medium text-slate-700 dark:text-slate-200">
              GitHub 更新仓库
            </div>
            <div className="flex items-center gap-2">
              <input
                type="text"
                value={updateRepo}
                onChange={(e) => setUpdateRepo(e.target.value)}
                placeholder="例如 yourname/AgentHand"
                className="h-8 flex-1 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 select-text"
              />
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void handleSaveUpdateRepo()}
                className="inline-flex h-8 items-center rounded-[7px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-50 cursor-pointer"
              >
                保存
              </button>
            </div>
          </div>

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
