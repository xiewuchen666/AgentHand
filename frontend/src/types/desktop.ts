/** 一级导航标识，顺序固定为主页 / 连接 / 能力 / 设置 */
export type NavTab = 'home' | 'connections' | 'capabilities' | 'settings';

/** 界面外观主题偏好 */
export type ThemeMode = 'system' | 'light' | 'dark';

/** Cloudflare Tunnel 运行模式 */
export type TunnelMode = 'none' | 'quick' | 'named';

/** 用户确认记住的默认连接方式（空字符串表示尚未配置） */
export type ConnectionMode = '' | 'local' | 'quick' | 'named';

/** AgentHand 持久化配置模型（与 Go internal/config.Config 对齐） */
export interface AgentHandConfig {
  agenthand_home?: string;
  agenthand_default_dir?: string;
  host: string;
  port: number;
  auth_token?: string;
  oauth_enabled: boolean;
  oauth_server_url?: string;
  oauth_password?: string;
  oauth_access_token_ttl_seconds?: number;
  oauth_access_token_never_expires?: boolean;
  log_level: 'debug' | 'info' | 'warn' | 'error';
  browser_enabled: boolean;
  browser_executable_path?: string;
  browser_cdp_url?: string;
  browser_reuse_existing_cdp: boolean;
  tunnel_mode?: TunnelMode;
  tunnel_token?: string;
  tunnel_public_url?: string;
  tunnel_cloudflared_path?: string;
  connection_mode?: ConnectionMode;
  autostart_initialized?: boolean;
  trusted_proxy_cidrs?: string[];
}

/** Cloudflare Tunnel 实时状态 */
export interface TunnelStatus {
  running: boolean;
  connected?: boolean;
  mode: TunnelMode;
  public_url?: string;
  target_url?: string;
  cloudflared_path?: string;
  started_at?: string;
  last_error?: string;
}

/** 数据与配置目录路径集合 */
export interface DirectoryPaths {
  home_dir: string;
  default_dir: string;
  recall_dir: string;
  logs_dir: string;
  config_file: string;
}

/** 扩展能力数量概览 */
export interface RuntimeOverview {
  tools_count?: number;
  browser_enabled?: boolean;
  skills?: { count: number };
  plugins?: { count: number; available: boolean };
  mcp?: { count: number };
  recall?: { count: number; store_dir: string };
  tasks?: { active?: number; blocked?: number; completed?: number; total?: number };
}

/** Cloudflare Tunnel 组件探测信息 */
export interface CloudflaredInfo {
  installed: boolean;
  managed: boolean;
  path?: string;
  version?: string;
}

/** 公网入口连通性测试结果 */
export interface EndpointTestResult {
  ok: boolean;
  status_code?: number;
  latency_ms: number;
  message: string;
}

/** Cloudflare Tunnel 组件检查与自动更新结果 */
export interface CloudflaredUpdateResult {
  info: CloudflaredInfo;
  latest_version?: string;
  updated: boolean;
  message: string;
}

/** 桌面控制面板聚合状态快照 */
export interface DesktopSnapshot {
  running: boolean;
  starting: boolean;
  last_error?: string;
  started_at?: string;
  version: string;
  commit: string;
  os: string;
  arch: string;
  local_mcp_url: string;
  public_mcp_url?: string;
  connection_mode: ConnectionMode;
  auth_mode: 'none' | 'token' | 'oauth' | 'oauth+token';
  auto_start: boolean;
  cloudflared_path?: string;
  cloudflared: CloudflaredInfo;
  tunnel: TunnelStatus;
  config: AgentHandConfig;
  overview?: RuntimeOverview;
  paths: DirectoryPaths;
}

/** 单个工具的调用统计指标（与 Go observability.ToolStats 对齐） */
export interface ToolStat {
  tool: string;
  count: number;
  error_count: number;
  error_rate?: number;
  p50_duration_ms?: number;
  p95_duration_ms?: number;
  p99_duration_ms?: number;
}

/** 单次工具调用的安全元数据记录（与 Go observability.ExecutionRecord 对齐） */
export interface RecentToolCall {
  id?: number;
  tool: string;
  source: string;
  started_at: string;
  duration_ms: number;
  success: boolean;
  error_code?: string;
  error_category?: string;
}

/** Go 进程运行资源指标（与 Go observability.ProcessSnapshot 对齐） */
export interface ProcessMetrics {
  heap_alloc_bytes?: number;
  heap_inuse_bytes?: number;
  heap_sys_bytes?: number;
  goroutines?: number;
  gc_cycles?: number;
  uptime_ms?: number;
}

/** 可通过系统文件管理器打开的目录标识 */
export type DirectoryKind = 'home' | 'default' | 'recall' | 'skills' | 'plugins' | 'logs';

/** 桌面端展示的单条本地 Recall 记忆摘要 */
export interface RecallItemSummary {
  path: string;
  kind: string;
  title?: string;
  tags?: string[];
  size_bytes: number;
  updated_at: string;
}

/** 受管 Skill 摘要 */
export interface SkillItemSummary {
  name: string;
  description?: string;
  source_type?: string;
  plugin_name?: string;
}

/** 已安装 Plugin 摘要 */
export interface PluginItemSummary {
  name: string;
  version?: string;
  description?: string;
  enabled: boolean;
}

/** 动态外部 MCP 服务摘要 */
export interface MCPServerSummary {
  name: string;
  transport?: string;
  enabled: boolean;
  status?: string;
}

/** 可恢复本地任务摘要 */
export interface TaskItemSummary {
  id: string;
  title: string;
  status: string;
  summary?: string;
  updated_at?: string;
}

/** 能力页扩展与本地记忆明细集合 */
export interface ExtensionDetails {
  recall: RecallItemSummary[];
  skills: SkillItemSummary[];
  plugins: PluginItemSummary[];
  mcp_servers: MCPServerSummary[];
  tasks: TaskItemSummary[];
}

/** macOS 单项系统或文件夹隐私权限状态 */
export interface MacPermissionItem {
  id: string;
  title: string;
  description: string;
  status: 'granted' | 'denied' | 'manual' | 'missing';
  status_label: string;
  settings_key: string;
}

/** 跨平台运行权限状态快照 */
export interface PermissionSnapshot {
  platform: string;
  is_elevated: boolean;
  admin_configured?: boolean;
  admin_disabled?: boolean;
  admin_legacy?: boolean;
  admin_error?: string;
  mac_items?: MacPermissionItem[];
}

/** GitHub Releases 检查更新结果 */
export interface AppUpdateResult {
  has_update: boolean;
  current_version: string;
  latest_version?: string;
  release_url?: string;
  download_url?: string;
  asset_name?: string;
  can_auto_update?: boolean;
  repo?: string;
  message: string;
}

/** 应用内自动更新实时进度 */
export interface AppUpdateProgress {
  stage: 'checking' | 'downloading' | 'verifying' | 'extracting' | 'installing' | string;
  percent: number;
  downloaded_bytes?: number;
  total_bytes?: number;
  message: string;
}

/** 应用内下载并触发自动替换更新结果 */
export interface AppUpdateInstallResult {
  started: boolean;
  target_version?: string;
  message: string;
}

/** 活动页实时分析数据 */
export interface RuntimeAnalytics {
  ok: boolean;
  started_at?: string;
  total_calls: number;
  total_errors: number;
  active_calls: number;
  window_calls?: number;
  tool_stats?: ToolStat[];
  recent_calls?: RecentToolCall[];
  process?: ProcessMetrics;
}
