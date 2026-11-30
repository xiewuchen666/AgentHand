import { Copy, Eye, EyeOff, Globe, KeyRound, Play, RefreshCw, Square } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import { StatusBadge } from '../components/StatusBadge';
import type { AgentHandConfig, DesktopSnapshot, TunnelMode } from '../types/desktop';

interface ConnectionsPageProps {
  snapshot: DesktopSnapshot;
  busyAction: string | null;
  onSaveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  onStartTunnel: (mode: TunnelMode, token: string, publicURL: string) => Promise<void>;
  onStopTunnel: () => Promise<void>;
  onGenerateToken: () => Promise<string | null>;
}

/**
 * 连接页：管理本机 MCP 地址、Bearer Token 凭据、Cloudflare Quick/Named Tunnel 与自有域名反代
 * @param props 当前快照与连接配置回调
 * @returns 连接页组件
 */
export function ConnectionsPage({
  snapshot,
  busyAction,
  onSaveConfig,
  onStartTunnel,
  onStopTunnel,
  onGenerateToken,
}: ConnectionsPageProps) {
  const [authToken, setAuthToken] = useState(snapshot.config.auth_token ?? '');
  const [showToken, setShowToken] = useState(false);
  const [serverURL, setServerURL] = useState(snapshot.config.oauth_server_url ?? '');
  const [namedToken, setNamedToken] = useState(snapshot.config.tunnel_token ?? '');
  const [namedPublicURL, setNamedPublicURL] = useState(snapshot.config.tunnel_public_url ?? '');
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  useEffect(() => {
    setAuthToken(snapshot.config.auth_token ?? '');
    setServerURL(snapshot.config.oauth_server_url ?? '');
    setNamedToken(snapshot.config.tunnel_token ?? '');
    setNamedPublicURL(snapshot.config.tunnel_public_url ?? '');
  }, [
    snapshot.config.auth_token,
    snapshot.config.oauth_server_url,
    snapshot.config.tunnel_token,
    snapshot.config.tunnel_public_url,
  ]);

  const copyText = useCallback(async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(null), 1800);
    } catch {
      // 忽略剪贴板权限异常
    }
  }, []);

  const mcpSnippet = useMemo(() => {
    const endpoint = snapshot.public_mcp_url || snapshot.local_mcp_url;
    const serverConfig: Record<string, unknown> = { url: endpoint };
    if (authToken.trim()) {
      serverConfig.headers = { Authorization: `Bearer ${authToken.trim()}` };
    }
    return JSON.stringify({ mcpServers: { agenthand: serverConfig } }, null, 2);
  }, [snapshot.local_mcp_url, snapshot.public_mcp_url, authToken]);

  const handleGenerateToken = useCallback(async () => {
    const generated = await onGenerateToken();
    if (generated) {
      setAuthToken(generated);
      setShowToken(true);
    }
  }, [onGenerateToken]);

  const handleSaveCredentials = useCallback(async () => {
    await onSaveConfig({
      ...snapshot.config,
      auth_token: authToken.trim(),
      oauth_server_url: serverURL.trim(),
    });
  }, [onSaveConfig, snapshot.config, authToken, serverURL]);

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-[20px] font-semibold tracking-tight">连接</h1>
        <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
          通过本机地址、Cloudflare Tunnel 或自有域名反向代理让 AI 客户端直连这台设备。
        </p>
      </header>

      <SectionCard title="本机 MCP 直连">
        <SettingRow
          label="Local MCP Endpoint"
          description={snapshot.local_mcp_url}
          right={
            <button
              type="button"
              onClick={() => void copyText('local', snapshot.local_mcp_url)}
              className="inline-flex h-7 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] px-2.5 text-[12px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
            >
              <Copy className="h-3.5 w-3.5" />
              {copiedKey === 'local' ? '已复制' : '复制地址'}
            </button>
          }
        />
        <div className="px-3.5 py-3 space-y-2">
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-slate-500 dark:text-slate-400">
              MCP 客户端配置片段（ChatGPT / Claude / Cursor）
            </span>
            <button
              type="button"
              onClick={() => void copyText('snippet', mcpSnippet)}
              className="inline-flex items-center gap-1 text-[12px] font-medium text-blue-600 hover:underline dark:text-blue-400 cursor-pointer"
            >
              <Copy className="h-3 w-3" />
              {copiedKey === 'snippet' ? '已复制 JSON' : '复制 JSON'}
            </button>
          </div>
          <pre className="overflow-x-auto rounded-[8px] border border-[var(--border-subtle)] bg-slate-50 dark:bg-slate-900/70 p-3 font-mono text-[11.5px] leading-relaxed select-text">
            {mcpSnippet}
          </pre>
        </div>
      </SectionCard>

      <SectionCard
        title="访问凭据与自有域名反代"
        description="开启公网访问（Cloudflare Tunnel 或反代）前，强烈建议配置 Bearer Token。"
      >
        <div className="px-3.5 py-3 space-y-3">
          <div className="space-y-1.5">
            <label className="text-[12.5px] font-medium text-slate-700 dark:text-slate-200 flex items-center gap-1.5">
              <KeyRound className="h-3.5 w-3.5 text-slate-400" />
              Bearer Token
            </label>
            <div className="flex items-center gap-2">
              <input
                type={showToken ? 'text' : 'password'}
                value={authToken}
                onChange={(e) => setAuthToken(e.target.value)}
                placeholder="留空则仅允许本机无认证访问"
                className="h-8 flex-1 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12.5px] outline-none focus:border-blue-500 select-text"
              />
              <button
                type="button"
                onClick={() => setShowToken((prev) => !prev)}
                className="inline-flex h-8 w-8 items-center justify-center rounded-[7px] border border-[var(--border-subtle)] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                aria-label={showToken ? '隐藏令牌' : '显示令牌'}
              >
                {showToken ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              </button>
              <button
                type="button"
                onClick={() => void handleGenerateToken()}
                className="inline-flex h-8 items-center gap-1 rounded-[7px] border border-[var(--border-subtle)] px-2.5 text-[12px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                <RefreshCw className="h-3.5 w-3.5" />
                随机生成
              </button>
            </div>
          </div>

          <div className="space-y-1.5">
            <label className="text-[12.5px] font-medium text-slate-700 dark:text-slate-200 flex items-center gap-1.5">
              <Globe className="h-3.5 w-3.5 text-slate-400" />
              自有域名公网 Origin（可选，反代场景）
            </label>
            <input
              type="url"
              value={serverURL}
              onChange={(e) => setServerURL(e.target.value)}
              placeholder="例如 https://hand.yourdomain.com"
              className="h-8 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 text-[12.5px] outline-none focus:border-blue-500 select-text"
            />
          </div>

          <div className="flex justify-end pt-1">
            <button
              type="button"
              disabled={busyAction !== null}
              onClick={() => void handleSaveCredentials()}
              className="inline-flex h-8 items-center rounded-[7px] bg-blue-600 px-3.5 text-[12.5px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
            >
              保存并应用凭据
            </button>
          </div>
        </div>
      </SectionCard>

      <SectionCard
        title="Cloudflare Tunnel 公网穿透"
        description={
          snapshot.cloudflared_path
            ? `已检测到 cloudflared：${snapshot.cloudflared_path}`
            : '未检测到本机 cloudflared，请先安装 cloudflared 或将其放入 ~/.agenthand/bin'
        }
      >
        <SettingRow
          label="隧道运行状态"
          description={
            snapshot.tunnel.running && snapshot.tunnel.public_url
              ? `${snapshot.tunnel.public_url}/mcp`
              : snapshot.tunnel.last_error || '未启动公网隧道'
          }
          right={
            <div className="flex items-center gap-2">
              {snapshot.tunnel.running && snapshot.tunnel.public_url && (
                <button
                  type="button"
                  onClick={() => void copyText('public', `${snapshot.tunnel.public_url}/mcp`)}
                  className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-2 text-[12px] hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
                >
                  <Copy className="h-3 w-3" />
                  {copiedKey === 'public' ? '已复制' : '复制'}
                </button>
              )}
              {snapshot.tunnel.running ? (
                <StatusBadge tone="green" label="运行中" />
              ) : (
                <StatusBadge tone="gray" label="未运行" />
              )}
            </div>
          }
        />

        <SettingRow
          label="临时公网地址（Quick Tunnel）"
          description="无需注册账号，一键生成临时 *.trycloudflare.com HTTPS 入口"
          right={
            snapshot.tunnel.running && snapshot.tunnel.mode === 'quick' ? (
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void onStopTunnel()}
                className="inline-flex h-7 items-center gap-1.5 rounded-[6px] bg-slate-900 px-3 text-[12px] font-medium text-white dark:bg-slate-100 dark:text-slate-900 disabled:opacity-50 cursor-pointer"
              >
                <Square className="h-3 w-3" />
                停止隧道
              </button>
            ) : (
              <button
                type="button"
                disabled={busyAction !== null || !snapshot.cloudflared_path}
                onClick={() => void onStartTunnel('quick', '', '')}
                className="inline-flex h-7 items-center gap-1.5 rounded-[6px] bg-blue-600 px-3 text-[12px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
              >
                <Play className="h-3 w-3" />
                启动临时隧道
              </button>
            )
          }
        />

        <div className="px-3.5 py-3 space-y-2.5">
          <div className="text-[13px] font-medium">固定域名隧道（Named Tunnel）</div>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <input
              type="password"
              value={namedToken}
              onChange={(e) => setNamedToken(e.target.value)}
              placeholder="Cloudflare Tunnel Token"
              className="h-8 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12px] outline-none focus:border-blue-500 select-text"
            />
            <input
              type="url"
              value={namedPublicURL}
              onChange={(e) => setNamedPublicURL(e.target.value)}
              placeholder="绑定的固定域名（如 https://hand.example.com）"
              className="h-8 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 text-[12px] outline-none focus:border-blue-500 select-text"
            />
          </div>
          <div className="flex justify-end gap-2">
            {snapshot.tunnel.running && snapshot.tunnel.mode === 'named' && (
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void onStopTunnel()}
                className="inline-flex h-7 items-center gap-1 rounded-[6px] border border-[var(--border-subtle)] px-3 text-[12px] font-medium hover:bg-slate-50 dark:hover:bg-slate-800 cursor-pointer"
              >
                停止隧道
              </button>
            )}
            <button
              type="button"
              disabled={busyAction !== null || !snapshot.cloudflared_path || !namedToken.trim()}
              onClick={() => void onStartTunnel('named', namedToken.trim(), namedPublicURL.trim())}
              className="inline-flex h-7 items-center gap-1 rounded-[6px] bg-blue-600 px-3 text-[12px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
            >
              启动固定隧道
            </button>
          </div>
        </div>
      </SectionCard>
    </div>
  );
}
