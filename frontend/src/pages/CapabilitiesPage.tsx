import { FolderOpen } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import { ToggleSwitch } from '../components/ToggleSwitch';
import type { AgentHandConfig, DesktopSnapshot } from '../types/desktop';

interface CapabilitiesPageProps {
  snapshot: DesktopSnapshot;
  busyAction: string | null;
  onSaveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  onOpenDirectory: (kind: 'home' | 'default' | 'recall' | 'logs') => Promise<void>;
}

/**
 * 能力页：管理浏览器自动化配置，并实时展示 Skills、Plugins、动态 MCP 与本地 Recall 概况
 * @param props 状态快照与配置保存回调
 * @returns 能力页组件
 */
export function CapabilitiesPage({
  snapshot,
  busyAction,
  onSaveConfig,
  onOpenDirectory,
}: CapabilitiesPageProps) {
  const [browserEnabled, setBrowserEnabled] = useState(snapshot.config.browser_enabled);
  const [reuseCDP, setReuseCDP] = useState(snapshot.config.browser_reuse_existing_cdp);
  const [cdpURL, setCdpURL] = useState(snapshot.config.browser_cdp_url ?? '');
  const [executablePath, setExecutablePath] = useState(snapshot.config.browser_executable_path ?? '');

  useEffect(() => {
    setBrowserEnabled(snapshot.config.browser_enabled);
    setReuseCDP(snapshot.config.browser_reuse_existing_cdp);
    setCdpURL(snapshot.config.browser_cdp_url ?? '');
    setExecutablePath(snapshot.config.browser_executable_path ?? '');
  }, [
    snapshot.config.browser_enabled,
    snapshot.config.browser_reuse_existing_cdp,
    snapshot.config.browser_cdp_url,
    snapshot.config.browser_executable_path,
  ]);

  const handleSaveBrowser = useCallback(async () => {
    await onSaveConfig({
      ...snapshot.config,
      browser_enabled: browserEnabled,
      browser_reuse_existing_cdp: reuseCDP,
      browser_cdp_url: cdpURL.trim(),
      browser_executable_path: executablePath.trim(),
    });
  }, [onSaveConfig, snapshot.config, browserEnabled, reuseCDP, cdpURL, executablePath]);

  const ov = snapshot.overview;

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-[20px] font-semibold tracking-tight">能力</h1>
        <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
          配置 AgentHand 提供给 AI 的本机能力，并查看扩展与记忆库实时统计。
        </p>
      </header>

      <SectionCard title="浏览器自动化（Browser）">
        <SettingRow
          label="启用浏览器工具"
          description="开启后向 AI 暴露 browser_session / browser_act / browser_snapshot"
          right={
            <ToggleSwitch
              checked={browserEnabled}
              disabled={busyAction !== null}
              onChange={setBrowserEnabled}
              ariaLabel="启用浏览器自动化"
            />
          }
        />

        <SettingRow
          label="复用已有浏览器登录态（自动发现 CDP）"
          description="优先连接本机已打开的远程调试 Chrome / Edge，避免重复登录"
          right={
            <ToggleSwitch
              checked={reuseCDP}
              disabled={busyAction !== null || !browserEnabled}
              onChange={setReuseCDP}
              ariaLabel="复用已有 CDP 浏览器"
            />
          }
        />

        <div className="px-3.5 py-3 space-y-2.5">
          <div className="space-y-1">
            <label className="text-[12px] font-medium text-slate-600 dark:text-slate-300">
              指定 CDP 地址（可选）
            </label>
            <input
              type="text"
              disabled={!browserEnabled}
              value={cdpURL}
              onChange={(e) => setCdpURL(e.target.value)}
              placeholder="例如 http://127.0.0.1:9222"
              className="h-8 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 disabled:opacity-50 select-text"
            />
          </div>

          <div className="space-y-1">
            <label className="text-[12px] font-medium text-slate-600 dark:text-slate-300">
              自定义浏览器可执行文件路径（可选）
            </label>
            <input
              type="text"
              disabled={!browserEnabled}
              value={executablePath}
              onChange={(e) => setExecutablePath(e.target.value)}
              placeholder="留空则自动探测本机 Chrome / Edge / Chromium"
              className="h-8 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 disabled:opacity-50 select-text"
            />
          </div>

          <div className="flex justify-end pt-1">
            <button
              type="button"
              disabled={busyAction !== null}
              onClick={() => void handleSaveBrowser()}
              className="inline-flex h-8 items-center rounded-[7px] bg-blue-600 px-3.5 text-[12.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
            >
              应用浏览器配置
            </button>
          </div>
        </div>
      </SectionCard>

      <SectionCard title="扩展与本地记忆">
        <SettingRow
          label="本地 Recall 记忆库"
          description={snapshot.paths.recall_dir}
          right={
            <>
              <StatusBadge tone="blue" label={`${ov?.recall?.count ?? 0} 条记录`} />
              <button
                type="button"
                onClick={() => void onOpenDirectory('recall')}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <FolderOpen className="h-3.5 w-3.5" />
                打开目录
              </button>
            </>
          }
        />
        <SettingRow
          label="受管 Skills"
          description="通过 skill_manage 安装维护的独立技能包"
          right={<StatusBadge tone="gray" label={`${ov?.skills?.count ?? 0} 个`} />}
        />
        <SettingRow
          label="已安装 Plugins"
          description="通过 plugin_manage 导入的便携 / OpenAI / Claude 插件"
          right={<StatusBadge tone="gray" label={`${ov?.plugins?.count ?? 0} 个`} />}
        />
        <SettingRow
          label="动态外部 MCP 服务"
          description="通过 mcp_manage 动态挂载的第三方 MCP Server"
          right={<StatusBadge tone="gray" label={`${ov?.mcp?.count ?? 0} 个`} />}
        />
        <SettingRow
          label="可恢复本地任务"
          description="通过 task_create / task_manage 持久化的长任务检查点"
          right={<StatusBadge tone="gray" label={`${ov?.tasks?.total ?? 0} 个任务`} />}
        />
      </SectionCard>
    </div>
  );
}
