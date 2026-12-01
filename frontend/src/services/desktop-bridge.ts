import type {
  AgentHandConfig,
  AppUpdateInstallResult,
  AppUpdateProgress,
  AppUpdateResult,
  CloudflaredInfo,
  CloudflaredUpdateResult,
  DesktopSnapshot,
  DirectoryKind,
  EndpointTestResult,
  ExtensionDetails,
  PermissionSnapshot,
  RuntimeAnalytics,
  TunnelMode,
  TunnelStatus,
} from '../types/desktop';

/** Wails 运行时注入的 Go 绑定接口声明 */
interface WailsDesktopBinding {
  GetSnapshot: () => Promise<DesktopSnapshot>;
  GetAnalytics: () => Promise<RuntimeAnalytics>;
  StartService: () => Promise<DesktopSnapshot>;
  StopService: () => Promise<DesktopSnapshot>;
  RestartService: () => Promise<DesktopSnapshot>;
  SaveAndApplyConfig: (cfg: AgentHandConfig) => Promise<DesktopSnapshot>;
  StartTunnel: (mode: string, token: string, publicURL: string) => Promise<TunnelStatus>;
  StopTunnel: () => Promise<TunnelStatus>;
  GenerateAuthToken: () => Promise<string>;
  RegenerateCredential: (kind: string) => Promise<DesktopSnapshot>;
  RefreshCloudflared: () => Promise<CloudflaredInfo>;
  CheckAndUpdateCloudflared: () => Promise<CloudflaredUpdateResult>;
  InstallCloudflared: () => Promise<CloudflaredInfo>;
  UninstallCloudflared: () => Promise<CloudflaredInfo>;
  TestPublicEndpoint: (rawURL: string) => Promise<EndpointTestResult>;
  SetAutoStart: (enabled: boolean) => Promise<boolean>;
  OpenDirectory: (kind: string) => Promise<void>;
  GetExtensionDetails: () => Promise<ExtensionDetails>;
  DeleteRecallEntry: (path: string) => Promise<void>;
  DeleteTask: (id: string) => Promise<void>;
  GetPermissions: () => Promise<PermissionSnapshot>;
  SetAdminMode: (enabled: boolean) => Promise<void>;
  OpenSystemPermission: (pane: string) => Promise<void>;
  CheckAppUpdate: () => Promise<AppUpdateResult>;
  ApplyAppUpdate: () => Promise<AppUpdateInstallResult>;
  OpenExternalURL: (rawURL: string) => Promise<void>;
  QuitApp: () => Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        DesktopApp?: WailsDesktopBinding;
      };
    };
    runtime?: {
      EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => () => void;
    };
  }
}

/**
 * 获取 Wails 注入的后端绑定实例；纯浏览器预览模式下返回 null
 * @returns Wails 绑定实例或 null
 */
function getWailsApp(): WailsDesktopBinding | null {
  return window.go?.main?.DesktopApp ?? null;
}

const FALLBACK_SNAPSHOT: DesktopSnapshot = {
  running: true,
  starting: false,
  version: '0.0.0-preview',
  commit: 'local',
  os: 'windows',
  arch: 'amd64',
  local_mcp_url: 'http://127.0.0.1:8765/mcp',
  connection_mode: 'local',
  auth_mode: 'token',
  auto_start: false,
  cloudflared: { installed: false, managed: false },
  tunnel: { running: false, mode: 'none' },
  config: {
    host: '127.0.0.1',
    port: 8765,
    oauth_enabled: false,
    log_level: 'info',
    browser_enabled: false,
    browser_reuse_existing_cdp: false,
    tunnel_mode: 'none',
  },
  overview: {
    tools_count: 23,
    browser_enabled: false,
    skills: { count: 0 },
    plugins: { count: 0, available: true },
    mcp: { count: 0 },
    recall: { count: 0, store_dir: '~/.agenthand/recall' },
    tasks: { active: 0, total: 0 },
  },
  paths: {
    home_dir: '~/.agenthand',
    default_dir: '~/AgentHand',
    recall_dir: '~/.agenthand/recall',
    logs_dir: '~/.agenthand/logs',
    config_file: '~/.agenthand/config.json',
  },
};

/**
 * 封装对 Go 桌面宿主的全部 IPC 调用，屏蔽 Wails 绑定细节
 */
export const desktopBridge = {
  /** 获取桌面端状态快照 */
  async getSnapshot(): Promise<DesktopSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return FALLBACK_SNAPSHOT;
    }
    return app.GetSnapshot();
  },

  /** 获取实时工具调用与进程资源指标 */
  async getAnalytics(): Promise<RuntimeAnalytics> {
    const app = getWailsApp();
    if (!app) {
      return { ok: true, total_calls: 0, total_errors: 0, active_calls: 0, tool_stats: [], recent_calls: [] };
    }
    return app.GetAnalytics();
  },

  /** 启动本地 MCP 服务 */
  async startService(): Promise<DesktopSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return { ...FALLBACK_SNAPSHOT, running: true };
    }
    return app.StartService();
  },

  /** 停止本地 MCP 服务 */
  async stopService(): Promise<DesktopSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return { ...FALLBACK_SNAPSHOT, running: false };
    }
    return app.StopService();
  },

  /** 重启本地 MCP 服务 */
  async restartService(): Promise<DesktopSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return FALLBACK_SNAPSHOT;
    }
    return app.RestartService();
  },

  /** 保存配置并按需重启服务生效 */
  async saveAndApplyConfig(cfg: AgentHandConfig): Promise<DesktopSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return { ...FALLBACK_SNAPSHOT, config: cfg };
    }
    return app.SaveAndApplyConfig(cfg);
  },

  /** 启动 Cloudflare Tunnel */
  async startTunnel(mode: TunnelMode, token: string, publicURL: string): Promise<TunnelStatus> {
    const app = getWailsApp();
    if (!app) {
      return { running: true, mode, public_url: publicURL || 'https://preview.trycloudflare.com' };
    }
    return app.StartTunnel(mode, token, publicURL);
  },

  /** 停止 Cloudflare Tunnel */
  async stopTunnel(): Promise<TunnelStatus> {
    const app = getWailsApp();
    if (!app) {
      return { running: false, mode: 'none' };
    }
    return app.StopTunnel();
  },

  /** 生成随机高熵 Bearer Token */
  async generateAuthToken(): Promise<string> {
    const app = getWailsApp();
    if (!app) {
      return 'ah_preview_token_1234567890abcdef';
    }
    return app.GenerateAuthToken();
  },

  /** 重新生成认证令牌或 OAuth 密码并应用 */
  async regenerateCredential(kind: 'token' | 'oauth_password'): Promise<DesktopSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return FALLBACK_SNAPSHOT;
    }
    return app.RegenerateCredential(kind);
  },

  /** 重新探测 cloudflared 状态 */
  async refreshCloudflared(): Promise<CloudflaredInfo> {
    const app = getWailsApp();
    if (!app) {
      return { installed: false, managed: false };
    }
    return app.RefreshCloudflared();
  },

  /** 检查 cloudflared 最新版本，若有更新则直接下载安装 */
  async checkAndUpdateCloudflared(): Promise<CloudflaredUpdateResult> {
    const app = getWailsApp();
    if (!app) {
      return {
        info: { installed: true, managed: true, version: '2026.9.1' },
        latest_version: '2026.9.1',
        updated: false,
        message: 'Cloudflare Tunnel 当前已是最新版本（2026.9.1）。',
      };
    }
    return app.CheckAndUpdateCloudflared();
  },

  /** 一键安装 cloudflared 组件 */
  async installCloudflared(): Promise<CloudflaredInfo> {
    const app = getWailsApp();
    if (!app) {
      return { installed: true, managed: true, version: '2026.9.1' };
    }
    return app.InstallCloudflared();
  },

  /** 卸载托管安装的 cloudflared 组件 */
  async uninstallCloudflared(): Promise<CloudflaredInfo> {
    const app = getWailsApp();
    if (!app) {
      return { installed: false, managed: false };
    }
    return app.UninstallCloudflared();
  },

  /** 测试公网 MCP 地址连通性 */
  async testPublicEndpoint(rawURL: string): Promise<EndpointTestResult> {
    const app = getWailsApp();
    if (!app) {
      return { ok: true, status_code: 200, latency_ms: 85, message: '公网连接正常（HTTP 200 · 85 ms）' };
    }
    return app.TestPublicEndpoint(rawURL);
  },

  /** 设置系统登录开机自启 */
  async setAutoStart(enabled: boolean): Promise<boolean> {
    const app = getWailsApp();
    if (!app) {
      return enabled;
    }
    return app.SetAutoStart(enabled);
  },

  /** 打开本机指定目录 */
  async openDirectory(kind: DirectoryKind): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      return;
    }
    await app.OpenDirectory(kind);
  },

  /** 获取 5 类扩展与本地记忆的明细列表 */
  async getExtensionDetails(): Promise<ExtensionDetails> {
    const app = getWailsApp();
    if (!app) {
      return { recall: [], skills: [], plugins: [], mcp_servers: [], tasks: [] };
    }
    return app.GetExtensionDetails();
  },

  /** 删除单条本地 Recall 记忆 */
  async deleteRecallEntry(path: string): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      return;
    }
    await app.DeleteRecallEntry(path);
  },

  /** 删除单条本地可恢复任务 */
  async deleteTask(id: string): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      return;
    }
    await app.DeleteTask(id);
  },

  /** 获取当前平台权限快照 */
  async getPermissions(): Promise<PermissionSnapshot> {
    const app = getWailsApp();
    if (!app) {
      return { platform: 'windows', is_elevated: false };
    }
    return app.GetPermissions();
  },

  /** 切换 Windows 管理员权限并以新权限重启 */
  async setAdminMode(enabled: boolean): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      return;
    }
    await app.SetAdminMode(enabled);
  },

  /** 打开 macOS 对应隐私与安全系统设置面板 */
  async openSystemPermission(pane: string): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      return;
    }
    await app.OpenSystemPermission(pane);
  },

  /** 检查 GitHub Releases 最新版本 */
  async checkAppUpdate(): Promise<AppUpdateResult> {
    const app = getWailsApp();
    if (!app) {
      return {
        has_update: false,
        current_version: '0.0.0-preview',
        message: '当前为浏览器预览模式。',
      };
    }
    return app.CheckAppUpdate();
  },

  /** 在应用内下载最新版本、校验 SHA-256 并自动替换重启 */
  async applyAppUpdate(): Promise<AppUpdateInstallResult> {
    const app = getWailsApp();
    if (!app) {
      return {
        started: false,
        message: '当前为浏览器预览模式，无法执行本地替换。',
      };
    }
    return app.ApplyAppUpdate();
  },

  /** 订阅应用内自动更新进度事件 */
  onAppUpdateProgress(callback: (progress: AppUpdateProgress) => void): () => void {
    const eventsOn = window.runtime?.EventsOn;
    if (!eventsOn) {
      return () => {};
    }
    return eventsOn('app:update-progress', (payload) => {
      if (payload && typeof payload === 'object') {
        callback(payload as AppUpdateProgress);
      }
    });
  },

  /** 使用默认浏览器打开外部链接 */
  async openExternalURL(rawURL: string): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      window.open(rawURL, '_blank', 'noopener,noreferrer');
      return;
    }
    await app.OpenExternalURL(rawURL);
  },

  /** 彻底退出桌面应用 */
  async quitApp(): Promise<void> {
    const app = getWailsApp();
    if (!app) {
      return;
    }
    await app.QuitApp();
  },
};
