import { ChevronDown, ChevronRight, Eye, EyeOff, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { ConfirmModal } from '../components/ConfirmModal';
import { SectionCard } from '../components/SectionCard';
import { SettingRow } from '../components/SettingRow';
import type {
  AgentHandConfig,
  DesktopSnapshot,
  EndpointTestResult,
  TunnelMode,
} from '../types/desktop';

type PendingConfirmAction =
  | { kind: 'regen-token' }
  | { kind: 'regen-oauth_password' }
  | { kind: 'uninstall-cf' }
  | null;

interface ConnectionsPageProps {
  snapshot: DesktopSnapshot;
  busyAction: string | null;
  onStartService: () => Promise<void>;
  onSaveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  onStartTunnel: (mode: TunnelMode, token: string, publicURL: string) => Promise<void>;
  onStopTunnel: () => Promise<void>;
  onRegenerateCredential: (kind: 'token' | 'oauth_password') => Promise<void>;
  onCheckAndUpdateCloudflared: () => Promise<void>;
  onUninstallCloudflared: () => Promise<void>;
  onTestPublicEndpoint: (rawURL: string) => Promise<EndpointTestResult>;
}

const MASK_DOTS = '••••••••••••••';

/**
 * 连接页：按 Local MCP / 访问凭据 / Cloudflare Tunnel 三段清爽分组管理连接与组件更新
 * @param props 状态快照与连接配置回调
 * @returns 连接页组件
 */
export function ConnectionsPage({
  snapshot,
  busyAction,
  onStartService,
  onSaveConfig,
  onStartTunnel,
  onStopTunnel,
  onRegenerateCredential,
  onCheckAndUpdateCloudflared,
  onUninstallCloudflared,
  onTestPublicEndpoint,
}: ConnectionsPageProps) {
  const [portExpanded, setPortExpanded] = useState(false);
  const [customPort, setCustomPort] = useState(String(snapshot.config.port));
  const [revealToken, setRevealToken] = useState(false);
  const [revealOAuth, setRevealOAuth] = useState(false);
  const [fixedDomain, setFixedDomain] = useState(
    snapshot.config.tunnel_public_url || snapshot.config.oauth_server_url || '',
  );
  const [fixedToken, setFixedToken] = useState(snapshot.config.tunnel_token || '');
  const [fixedDirty, setFixedDirty] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [testResult, setTestResult] = useState<EndpointTestResult | null>(null);
  const [pendingConfirm, setPendingConfirm] = useState<PendingConfirmAction>(null);

  useEffect(() => {
    // 用户展开编辑自定义端口期间不因轮询覆盖正在输入的值
    if (!portExpanded) {
      setCustomPort(String(snapshot.config.port));
    }
  }, [portExpanded, snapshot.config.port]);

  useEffect(() => {
    if (!fixedDirty) {
      setFixedDomain(snapshot.config.tunnel_public_url || snapshot.config.oauth_server_url || '');
      setFixedToken(snapshot.config.tunnel_token || '');
    }
  }, [
    fixedDirty,
    snapshot.config.tunnel_public_url,
    snapshot.config.oauth_server_url,
    snapshot.config.tunnel_token,
  ]);

  const copyText = useCallback(async (key: string, text: string) => {
    if (!text) {
      return;
    }
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(null), 1600);
    } catch {
      // 忽略剪贴板受限异常
    }
  }, []);

  const handleApplyPort = useCallback(async () => {
    const parsed = Number.parseInt(customPort, 10);
    if (Number.isNaN(parsed) || parsed < 1 || parsed > 65535) {
      return;
    }
    const ok = await onSaveConfig({ ...snapshot.config, port: parsed });
    if (ok) {
      setPortExpanded(false);
    }
  }, [customPort, onSaveConfig, snapshot.config]);

  const handleApplyFixedDomain = useCallback(async () => {
    const cleanDomain = fixedDomain.trim().replace(/\/+$/, '');
    const cleanToken = fixedToken.trim();
    if (!cleanToken) {
      return;
    }
    await onStartTunnel('named', cleanToken, cleanDomain);
    setFixedDirty(false);
  }, [fixedDomain, fixedToken, onStartTunnel]);

  const handleConfirmAction = useCallback(async () => {
    if (!pendingConfirm) {
      return;
    }
    const action = pendingConfirm;
    setPendingConfirm(null);
    if (action.kind === 'regen-token') {
      await onRegenerateCredential('token');
    } else if (action.kind === 'regen-oauth_password') {
      await onRegenerateCredential('oauth_password');
    } else if (action.kind === 'uninstall-cf') {
      await onUninstallCloudflared();
    }
  }, [onRegenerateCredential, onUninstallCloudflared, pendingConfirm]);

  const confirmDialogCopy = (() => {
    if (!pendingConfirm) {
      return null;
    }
    switch (pendingConfirm.kind) {
      case 'regen-token':
        return {
          title: '确认重新生成认证令牌？',
          description:
            '重新生成后，旧的 Bearer Token 将立即失效，所有使用旧令牌直连的本地或远程 MCP 客户端需要更新为新令牌。',
          confirmLabel: '确认重置',
        };
      case 'regen-oauth_password':
        return {
          title: '确认重新生成 OAuth 密码？',
          description:
            '重新生成后，后续通过浏览器进行 MCP OAuth 授权登录时需要使用新密码，请及时保存。',
          confirmLabel: '确认重置',
        };
      case 'uninstall-cf':
        return {
          title: '确认卸载 Cloudflare Tunnel 组件？',
          description:
            '卸载会先停止当前公网隧道并移除由 AgentHand 托管的 cloudflared 可执行文件，之后如需公网直连需重新安装。',
          confirmLabel: '确认卸载',
        };
    }
  })();

  const handleTestPublic = useCallback(async () => {
    const target = snapshot.public_mcp_url || '';
    const res = await onTestPublicEndpoint(target);
    setTestResult(res);
  }, [onTestPublicEndpoint, snapshot.public_mcp_url]);

  const cf = snapshot.cloudflared;
  const cfStatusText = cf.installed
    ? cf.version
      ? `组件已就绪 · v${cf.version}（用于自托管公网直连）`
      : '组件已就绪（用于自托管公网直连）'
    : '组件未安装，点击右侧按钮一键安装后即可开启公网隧道';

  const authToken = snapshot.config.auth_token ?? '';
  const oauthPassword = snapshot.config.oauth_password ?? '';
  const publicEndpoint = snapshot.public_mcp_url || '';

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-[20px] font-semibold tracking-tight">连接</h1>
        <p className="mt-1 text-[12.5px] text-slate-500 dark:text-slate-400">
          本地 MCP、访问凭据与公网直连。
        </p>
      </header>

      {/* 1. Local MCP */}
      <SectionCard title="Local MCP">
        <SettingRow
          label={
            <span className="inline-flex items-center gap-2">
              <span>本地地址</span>
              {snapshot.running ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300">
                  <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  运行中
                </span>
              ) : snapshot.starting ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-950/60 dark:text-amber-300">
                  <span className="h-1.5 w-1.5 rounded-full bg-amber-500 animate-pulse" />
                  启动中
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                  <span className="h-1.5 w-1.5 rounded-full bg-slate-400" />
                  未运行
                </span>
              )}
            </span>
          }
          description={snapshot.local_mcp_url}
          right={
            <div className="flex items-center gap-1.5">
              {!snapshot.running && (
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => void onStartService()}
                  className="inline-flex h-7 items-center rounded-[6px] bg-blue-600 px-3 text-[12px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
                >
                  启用本地连接
                </button>
              )}
              <button
                type="button"
                onClick={() => void copyText('local', snapshot.local_mcp_url)}
                className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 cursor-pointer"
              >
                {copiedKey === 'local' ? '已复制' : '复制'}
              </button>
            </div>
          }
        />

        <div>
          <button
            type="button"
            onClick={() => setPortExpanded((prev) => !prev)}
            className="flex w-full items-center gap-1.5 px-3.5 py-2.5 text-left text-[13px] font-medium text-slate-700 hover:bg-slate-50 dark:text-slate-200 dark:hover:bg-slate-800/40 cursor-pointer"
          >
            {portExpanded ? (
              <ChevronDown className="h-4 w-4 text-slate-400" />
            ) : (
              <ChevronRight className="h-4 w-4 text-slate-400" />
            )}
            自定义端口
          </button>
          {portExpanded && (
            <div className="flex items-center gap-2 border-t border-[var(--border-subtle)] px-4 py-3">
              <input
                type="number"
                min={1}
                max={65535}
                value={customPort}
                onChange={(e) => setCustomPort(e.target.value)}
                className="h-8 w-32 rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-2.5 font-mono text-[12.5px] outline-none focus:border-blue-500 select-text"
              />
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void handleApplyPort()}
                className="inline-flex h-8 items-center rounded-[7px] bg-blue-600 px-3.5 text-[12px] font-medium text-white hover:bg-blue-700 disabled:opacity-50 cursor-pointer"
              >
                应用端口
              </button>
              <span className="text-[11.5px] text-slate-400">更改后将自动重启本机服务</span>
            </div>
          )}
        </div>
      </SectionCard>

      {/* 2. 访问凭据 */}
      <SectionCard title="访问凭据">
        <SettingRow
          label="认证令牌"
          description={revealToken ? authToken || '未生成' : MASK_DOTS}
          right={
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={() => setRevealToken((prev) => !prev)}
                className="inline-flex h-7 w-7 items-center justify-center rounded-[6px] border border-[var(--border-subtle)] text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
                title={revealToken ? '隐藏认证令牌' : '显示认证令牌'}
              >
                {revealToken ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              </button>
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => setPendingConfirm({ kind: 'regen-token' })}
                className="inline-flex h-7 w-7 items-center justify-center rounded-[6px] border border-[var(--border-subtle)] text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
                title="重新生成认证令牌"
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 ${busyAction === 'regen-token' ? 'animate-spin' : ''}`}
                />
              </button>
              <button
                type="button"
                disabled={!authToken}
                onClick={() => void copyText('token', authToken)}
                className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-40 cursor-pointer"
              >
                {copiedKey === 'token' ? '已复制' : '复制'}
              </button>
            </div>
          }
        />

        <SettingRow
          label="OAuth 密码"
          description={revealOAuth ? oauthPassword || '未生成' : MASK_DOTS}
          right={
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={() => setRevealOAuth((prev) => !prev)}
                className="inline-flex h-7 w-7 items-center justify-center rounded-[6px] border border-[var(--border-subtle)] text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
                title={revealOAuth ? '隐藏 OAuth 密码' : '显示 OAuth 密码'}
              >
                {revealOAuth ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              </button>
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => setPendingConfirm({ kind: 'regen-oauth_password' })}
                className="inline-flex h-7 w-7 items-center justify-center rounded-[6px] border border-[var(--border-subtle)] text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
                title="重新生成 OAuth 密码"
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 ${
                    busyAction === 'regen-oauth_password' ? 'animate-spin' : ''
                  }`}
                />
              </button>
              <button
                type="button"
                disabled={!oauthPassword}
                onClick={() => void copyText('oauth', oauthPassword)}
                className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-40 cursor-pointer"
              >
                {copiedKey === 'oauth' ? '已复制' : '复制'}
              </button>
            </div>
          }
        />
      </SectionCard>

      {/* 3. Cloudflare Tunnel（合并组件状态/自动更新 + 隧道配置） */}
      <SectionCard title="Cloudflare Tunnel">
        <SettingRow
          label="组件状态"
          description={cfStatusText}
          right={
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                disabled={busyAction !== null}
                onClick={() => void onCheckAndUpdateCloudflared()}
                className={`inline-flex h-7 items-center rounded-[6px] px-3 text-[12px] font-medium disabled:opacity-50 cursor-pointer ${
                  cf.installed
                    ? 'border border-[var(--border-subtle)] bg-slate-100/70 hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700'
                    : 'bg-blue-600 text-white hover:bg-blue-700'
                }`}
              >
                {busyAction === 'update-cf'
                  ? cf.installed
                    ? '检查更新中...'
                    : '安装中...'
                  : cf.installed
                    ? '检查更新'
                    : '安装'}
              </button>
              {cf.installed && cf.managed && (
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => setPendingConfirm({ kind: 'uninstall-cf' })}
                  className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-50 cursor-pointer"
                >
                  {busyAction === 'uninstall-cf' ? '卸载中...' : '卸载'}
                </button>
              )}
            </div>
          }
        />

        <SettingRow
          label={
            <span className="inline-flex items-center gap-2">
              <span>公网地址</span>
              {snapshot.tunnel.running ? (
                <span
                  className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                    snapshot.tunnel.connected
                      ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'
                      : 'bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300'
                  }`}
                >
                  <span
                    className={`h-1.5 w-1.5 rounded-full ${
                      snapshot.tunnel.connected ? 'bg-emerald-500' : 'bg-amber-500 animate-pulse'
                    }`}
                  />
                  {snapshot.tunnel.connected ? '已连接' : '连接中'}
                </span>
              ) : (
                publicEndpoint && (
                  <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                    <span className="h-1.5 w-1.5 rounded-full bg-slate-400" />
                    未运行
                  </span>
                )
              )}
            </span>
          }
          description={
            publicEndpoint || '未启用公网地址，请在下方生成临时地址或配置固定域名。'
          }
          right={
            <div className="flex items-center gap-1.5">
              {snapshot.tunnel.running && (
                <button
                  type="button"
                  disabled={busyAction !== null}
                  onClick={() => void onStopTunnel()}
                  className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] px-3 text-[12px] font-medium text-rose-600 hover:bg-rose-50 dark:text-rose-400 dark:hover:bg-rose-950/40 disabled:opacity-50 cursor-pointer"
                >
                  {busyAction === 'tunnel-stop' ? '停用中...' : '停用'}
                </button>
              )}
              <button
                type="button"
                disabled={!publicEndpoint || busyAction !== null}
                onClick={() => void handleTestPublic()}
                className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-40 cursor-pointer"
              >
                {busyAction === 'test-endpoint' ? '测试中...' : '测试'}
              </button>
              <button
                type="button"
                disabled={!publicEndpoint}
                onClick={() => void copyText('public', publicEndpoint)}
                className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-40 cursor-pointer"
              >
                {copiedKey === 'public' ? '已复制' : '复制'}
              </button>
            </div>
          }
        />

        {snapshot.tunnel.last_error && (
          <div className="bg-rose-50/70 px-3.5 py-2 text-[12px] text-rose-700 dark:bg-rose-950/40 dark:text-rose-300">
            隧道状态异常：{snapshot.tunnel.last_error}
          </div>
        )}

        {testResult && (
          <div
            className={`px-3.5 py-2 text-[12px] ${
              testResult.ok
                ? 'bg-emerald-50/70 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300'
                : 'bg-rose-50/70 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300'
            }`}
          >
            测试结果：{testResult.message}
          </div>
        )}

        <SettingRow
          label="临时域名"
          description="无需配置域名，直接生成一个临时公网地址。"
          right={
            <button
              type="button"
              disabled={busyAction !== null || !cf.installed}
              onClick={() => void onStartTunnel('quick', '', '')}
              className="inline-flex h-7 items-center rounded-[6px] border border-[var(--border-subtle)] bg-slate-100/70 px-3 text-[12px] font-medium hover:bg-slate-200/70 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-40 cursor-pointer"
            >
              {busyAction === 'tunnel-quick' ? '生成中...' : '生成临时地址'}
            </button>
          }
        />

        <div className="space-y-2.5 px-3.5 py-3.5">
          <div>
            <div className="text-[13px] font-medium text-slate-800 dark:text-slate-100">
              固定域名
            </div>
            <p className="mt-0.5 text-[12px] text-slate-500 dark:text-slate-400">
              使用自己的 HTTPS 域名和 Cloudflare Tunnel Token 建立固定公网入口。
            </p>
          </div>
          <input
            type="url"
            value={fixedDomain}
            onChange={(e) => {
              setFixedDomain(e.target.value);
              setFixedDirty(true);
            }}
            placeholder="https://hand.yourdomain.com"
            className="h-9 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-3 text-[12.5px] outline-none focus:border-blue-500 select-text"
          />
          <input
            type="password"
            value={fixedToken}
            onChange={(e) => {
              setFixedToken(e.target.value);
              setFixedDirty(true);
            }}
            placeholder="Cloudflare Tunnel Token"
            className="h-9 w-full rounded-[7px] border border-[var(--border-subtle)] bg-transparent px-3 font-mono text-[12.5px] outline-none focus:border-blue-500 select-text"
          />
          <div className="pt-0.5">
            <button
              type="button"
              disabled={busyAction !== null || !cf.installed || !fixedToken.trim()}
              onClick={() => void handleApplyFixedDomain()}
              className="inline-flex h-8 items-center rounded-[7px] border border-[var(--border-subtle)] bg-slate-100/80 px-3.5 text-[12.5px] font-medium hover:bg-slate-200/80 dark:bg-slate-800 dark:hover:bg-slate-700 disabled:opacity-40 cursor-pointer"
            >
              {busyAction === 'tunnel-named' ? '连接中...' : '应用固定域名'}
            </button>
          </div>
        </div>
      </SectionCard>

      <ConfirmModal
        open={Boolean(confirmDialogCopy)}
        title={confirmDialogCopy?.title ?? ''}
        description={confirmDialogCopy?.description ?? ''}
        confirmLabel={confirmDialogCopy?.confirmLabel}
        busy={busyAction !== null}
        onConfirm={() => void handleConfirmAction()}
        onCancel={() => setPendingConfirm(null)}
      />
    </div>
  );
}
