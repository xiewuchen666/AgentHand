import { useCallback, useEffect, useState } from 'react';
import { desktopBridge } from '../services/desktop-bridge';
import type {
  AgentHandConfig,
  DesktopSnapshot,
  EndpointTestResult,
  TunnelMode,
} from '../types/desktop';

export interface DesktopRuntimeState {
  snapshot: DesktopSnapshot | null;
  loading: boolean;
  busyAction: string | null;
  notice: { kind: 'success' | 'error'; text: string } | null;
  refresh: () => Promise<void>;
  startService: () => Promise<void>;
  stopService: () => Promise<void>;
  restartService: () => Promise<void>;
  saveConfig: (cfg: AgentHandConfig) => Promise<boolean>;
  startTunnel: (mode: TunnelMode, token: string, publicURL: string) => Promise<void>;
  stopTunnel: () => Promise<void>;
  toggleAutoStart: (enabled: boolean) => Promise<void>;
  regenerateCredential: (kind: 'token' | 'oauth_password') => Promise<void>;
  installCloudflared: () => Promise<void>;
  uninstallCloudflared: () => Promise<void>;
  refreshCloudflared: () => Promise<void>;
  testPublicEndpoint: (rawURL: string) => Promise<EndpointTestResult>;
  openDirectory: (kind: 'home' | 'default' | 'recall' | 'logs') => Promise<void>;
  clearNotice: () => void;
}

const POLL_INTERVAL_MS = 2500;

/**
 * 统一管理桌面端与 Go Core 的状态轮询及运维操作
 * @returns 运行时状态快照与全部操作函数
 */
export function useDesktopRuntime(): DesktopRuntimeState {
  const [snapshot, setSnapshot] = useState<DesktopSnapshot | null>(null);
  const [loading, setLoading] = useState(true);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);

  const showNotice = useCallback((kind: 'success' | 'error', text: string) => {
    setNotice({ kind, text });
  }, []);

  const clearNotice = useCallback(() => {
    setNotice(null);
  }, []);

  const refresh = useCallback(async () => {
    try {
      const next = await desktopBridge.getSnapshot();
      setSnapshot(next);
    } catch (error) {
      showNotice('error', error instanceof Error ? error.message : String(error));
    } finally {
      setLoading(false);
    }
  }, [showNotice]);

  useEffect(() => {
    void refresh();
    const timer = window.setInterval(() => {
      void refresh();
    }, POLL_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [refresh]);

  useEffect(() => {
    if (!notice) {
      return;
    }
    const timer = window.setTimeout(() => setNotice(null), 4000);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const startService = useCallback(async () => {
    setBusyAction('start');
    try {
      const next = await desktopBridge.startService();
      setSnapshot(next);
      showNotice('success', 'AgentHand 本地服务已启动');
    } catch (error) {
      showNotice('error', `启动失败：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      setBusyAction(null);
    }
  }, [showNotice]);

  const stopService = useCallback(async () => {
    setBusyAction('stop');
    try {
      const next = await desktopBridge.stopService();
      setSnapshot(next);
      showNotice('success', 'AgentHand 本地服务已停止');
    } catch (error) {
      showNotice('error', `停止失败：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      setBusyAction(null);
    }
  }, [showNotice]);

  const restartService = useCallback(async () => {
    setBusyAction('restart');
    try {
      const next = await desktopBridge.restartService();
      setSnapshot(next);
      showNotice('success', '服务已重启');
    } catch (error) {
      showNotice('error', `重启失败：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      setBusyAction(null);
    }
  }, [showNotice]);

  const saveConfig = useCallback(
    async (cfg: AgentHandConfig): Promise<boolean> => {
      setBusyAction('saveConfig');
      try {
        const next = await desktopBridge.saveAndApplyConfig(cfg);
        setSnapshot(next);
        showNotice('success', '配置已保存并生效');
        return true;
      } catch (error) {
        showNotice('error', `保存配置失败：${error instanceof Error ? error.message : String(error)}`);
        return false;
      } finally {
        setBusyAction(null);
      }
    },
    [showNotice],
  );

  const startTunnel = useCallback(
    async (mode: TunnelMode, token: string, publicURL: string) => {
      setBusyAction('tunnel');
      try {
        await desktopBridge.startTunnel(mode, token, publicURL);
        await refresh();
        showNotice('success', mode === 'quick' ? 'Cloudflare 临时隧道已启动' : 'Cloudflare 固定域名隧道已启动');
      } catch (error) {
        showNotice('error', `启动隧道失败：${error instanceof Error ? error.message : String(error)}`);
      } finally {
        setBusyAction(null);
      }
    },
    [refresh, showNotice],
  );

  const stopTunnel = useCallback(async () => {
    setBusyAction('tunnel');
    try {
      await desktopBridge.stopTunnel();
      await refresh();
      showNotice('success', 'Cloudflare 隧道已停止');
    } catch (error) {
      showNotice('error', `停止隧道失败：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      setBusyAction(null);
    }
  }, [refresh, showNotice]);

  const toggleAutoStart = useCallback(
    async (enabled: boolean) => {
      setBusyAction('autostart');
      try {
        await desktopBridge.setAutoStart(enabled);
        await refresh();
        showNotice('success', enabled ? '已开启开机自动启动' : '已关闭开机自动启动');
      } catch (error) {
        showNotice('error', `更新开机启动失败：${error instanceof Error ? error.message : String(error)}`);
      } finally {
        setBusyAction(null);
      }
    },
    [refresh, showNotice],
  );

  const regenerateCredential = useCallback(
    async (kind: 'token' | 'oauth_password') => {
      setBusyAction(`regen-${kind}`);
      try {
        const next = await desktopBridge.regenerateCredential(kind);
        setSnapshot(next);
        showNotice('success', kind === 'token' ? '已重新生成认证令牌并生效' : '已重新生成 OAuth 密码并生效');
      } catch (error) {
        showNotice('error', `重置失败：${error instanceof Error ? error.message : String(error)}`);
      } finally {
        setBusyAction(null);
      }
    },
    [showNotice],
  );

  const installCloudflared = useCallback(async () => {
    setBusyAction('install-cf');
    try {
      await desktopBridge.installCloudflared();
      await refresh();
      showNotice('success', 'Cloudflare Tunnel 组件安装成功');
    } catch (error) {
      showNotice('error', error instanceof Error ? error.message : String(error));
    } finally {
      setBusyAction(null);
    }
  }, [refresh, showNotice]);

  const uninstallCloudflared = useCallback(async () => {
    setBusyAction('uninstall-cf');
    try {
      await desktopBridge.uninstallCloudflared();
      await refresh();
      showNotice('success', '已卸载托管的 Cloudflare Tunnel 组件');
    } catch (error) {
      showNotice('error', error instanceof Error ? error.message : String(error));
    } finally {
      setBusyAction(null);
    }
  }, [refresh, showNotice]);

  const refreshCloudflared = useCallback(async () => {
    setBusyAction('refresh-cf');
    try {
      await desktopBridge.refreshCloudflared();
      await refresh();
      showNotice('success', '已重新检测 Cloudflare Tunnel 组件状态');
    } catch (error) {
      showNotice('error', error instanceof Error ? error.message : String(error));
    } finally {
      setBusyAction(null);
    }
  }, [refresh, showNotice]);

  const testPublicEndpoint = useCallback(
    async (rawURL: string): Promise<EndpointTestResult> => {
      setBusyAction('test-endpoint');
      try {
        const res = await desktopBridge.testPublicEndpoint(rawURL);
        showNotice(res.ok ? 'success' : 'error', res.message);
        return res;
      } catch (error) {
        const msg = error instanceof Error ? error.message : String(error);
        showNotice('error', msg);
        return { ok: false, latency_ms: 0, message: msg };
      } finally {
        setBusyAction(null);
      }
    },
    [showNotice],
  );

  const openDirectory = useCallback(
    async (kind: 'home' | 'default' | 'recall' | 'logs') => {
      try {
        await desktopBridge.openDirectory(kind);
      } catch (error) {
        showNotice('error', `打开目录失败：${error instanceof Error ? error.message : String(error)}`);
      }
    },
    [showNotice],
  );

  return {
    snapshot,
    loading,
    busyAction,
    notice,
    refresh,
    startService,
    stopService,
    restartService,
    saveConfig,
    startTunnel,
    stopTunnel,
    toggleAutoStart,
    regenerateCredential,
    installCloudflared,
    uninstallCloudflared,
    refreshCloudflared,
    testPublicEndpoint,
    openDirectory,
    clearNotice,
  };
}
