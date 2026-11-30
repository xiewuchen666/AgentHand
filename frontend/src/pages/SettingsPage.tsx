import { LogOut, Monitor, Moon, Sun } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import fullLogoUrl from '../assets/agenthand-logo.svg';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { ToggleSwitch } from '../components/ToggleSwitch';
import { desktopBridge } from '../services/desktop-bridge';
import type { AgentHandConfig, DesktopSnapshot, ThemeMode } from '../types/desktop';

type SettingsSection = 'runtime' | 'startup' | 'appearance' | 'about';

interface SettingsPageProps {
  snapshot: DesktopSnapshot;
  theme: ThemeMode;
  busyAction: string | null;
  onChangeTheme: (mode: ThemeMode) => void;
  onSaveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  onToggleAutoStart: (enabled: boolean) => Promise<void>;
}

const SUB_TABS: Array<{ id: SettingsSection; label: string }> = [
  { id: 'runtime', label: '运行时' },
  { id: 'startup', label: '开机启动' },
  { id: 'appearance', label: '外观' },
  { id: 'about', label: '关于' },
];

/**
 * 设置页：二级分类管理运行时参数、开机启动、主题外观与关于信息
 * @param props 状态快照、主题状态及保存回调
 * @returns 设置页组件
 */
export function SettingsPage({
  snapshot,
  theme,
  busyAction,
  onChangeTheme,
  onSaveConfig,
  onToggleAutoStart,
}: SettingsPageProps) {
  const [section, setSection] = useState<SettingsSection>('runtime');
  const [host, setHost] = useState(snapshot.config.host);
  const [port, setPort] = useState(String(snapshot.config.port));
  const [logLevel, setLogLevel] = useState<AgentHandConfig['log_level']>(snapshot.config.log_level);

  useEffect(() => {
    setHost(snapshot.config.host);
    setPort(String(snapshot.config.port));
    setLogLevel(snapshot.config.log_level);
  }, [snapshot.config.host, snapshot.config.port, snapshot.config.log_level]);

  const handleApplyRuntime = useCallback(async () => {
    const parsedPort = Number.parseInt(port, 10);
    if (Number.isNaN(parsedPort) || parsedPort < 1 || parsedPort > 65535) {
      return;
    }
    await onSaveConfig({
      ...snapshot.config,
      host: host.trim() || '127.0.0.1',
      port: parsedPort,
      log_level: logLevel,
    });
  }, [host, port, logLevel, onSaveConfig, snapshot.config]);

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-[20px] font-semibold tracking-tight">设置</h1>
        <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
          调整运行端口、日志级别、开机启动与界面主题。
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

      {section === 'runtime' && (
        <SectionCard
          title="运行时参数"
          description="更改监听地址、端口或日志级别后将自动重启 AgentHand 使配置立即生效。"
        >
          <SettingRow
            label="监听地址（Host）"
            description="默认 127.0.0.1（仅本机）；如需局域网访问请先配置 Bearer Token"
            right={
              <input
                type="text"
                value={host}
                onChange={(e) => setHost(e.target.value)}
                className="h-8 w-40 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12.5px] outline-none focus:border-blue-500 select-text"
              />
            }
          />
          <SettingRow
            label="服务端口（Port）"
            description="默认 8765，范围 1 - 65535"
            right={
              <input
                type="number"
                min={1}
                max={65535}
                value={port}
                onChange={(e) => setPort(e.target.value)}
                className="h-8 w-28 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12.5px] outline-none focus:border-blue-500 select-text"
              />
            }
          />
          <SettingRow
            label="日志级别"
            description="排查问题时可切换为 debug"
            right={
              <select
                value={logLevel}
                onChange={(e) => setLogLevel(e.target.value as AgentHandConfig['log_level'])}
                className="h-8 rounded-[7px] border border-[var(--border-subtle)] bg-[var(--surface-card)] px-2.5 text-[12.5px] outline-none focus:border-blue-500"
              >
                <option value="debug">debug</option>
                <option value="info">info</option>
                <option value="warn">warn</option>
                <option value="error">error</option>
              </select>
            }
          />
          <div className="flex items-center justify-between px-3.5 py-3">
            <span className="text-[12px] text-slate-500 dark:text-slate-400">
              配置文件：{snapshot.paths.config_file}
            </span>
            <button
              type="button"
              disabled={busyAction !== null}
              onClick={() => void handleApplyRuntime()}
              className="inline-flex h-8 items-center rounded-[7px] bg-blue-600 px-3.5 text-[12.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
            >
              应用更改
            </button>
          </div>
        </SectionCard>
      )}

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

      {section === 'about' && (
        <SectionCard title="关于 AgentHand">
          <div className="flex items-center gap-4 px-4 py-4">
            <img
              src={fullLogoUrl}
              alt="AgentHand Logo"
              className="h-11 w-auto max-w-[200px] object-contain"
            />
          </div>
          <SettingRow label="当前版本" right={<span className="font-mono text-[12.5px]">{snapshot.version}</span>} />
          <SettingRow label="Commit" right={<span className="font-mono text-[12.5px]">{snapshot.commit}</span>} />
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
