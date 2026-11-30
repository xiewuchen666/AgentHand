package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"agenthand/internal/app"
	"agenthand/internal/buildinfo"
	"agenthand/internal/config"
	"agenthand/internal/httpx"
	"agenthand/internal/mcp"
	"agenthand/internal/tunnel"
)

// Snapshot 是桌面控制面板轮询消费的聚合状态快照，所有页面共享同一事实来源。
type Snapshot struct {
	Running         bool            `json:"running"`
	Starting        bool            `json:"starting"`
	LastError       string          `json:"last_error,omitempty"`
	StartedAt       string          `json:"started_at,omitempty"`
	Version         string          `json:"version"`
	Commit          string          `json:"commit"`
	OS              string          `json:"os"`
	Arch            string          `json:"arch"`
	LocalMCPURL     string                `json:"local_mcp_url"`
	PublicMCPURL    string                `json:"public_mcp_url,omitempty"`
	ConnectionMode  config.ConnectionMode `json:"connection_mode"`
	AuthMode        string                `json:"auth_mode"`
	AutoStart       bool            `json:"auto_start"`
	CloudflaredPath string          `json:"cloudflared_path,omitempty"`
	Cloudflared     CloudflaredInfo `json:"cloudflared"`
	Tunnel          tunnel.Status   `json:"tunnel"`
	Config          config.Config   `json:"config"`
	Overview        map[string]any  `json:"overview,omitempty"`
	Capabilities    map[string]any  `json:"capabilities,omitempty"`
	Paths           DirectoryPaths  `json:"paths"`
}

// DirectoryPaths 提供前端「打开目录」按钮对应的真实路径。
type DirectoryPaths struct {
	HomeDir    string `json:"home_dir"`
	DefaultDir string `json:"default_dir"`
	RecallDir  string `json:"recall_dir"`
	LogsDir    string `json:"logs_dir"`
	ConfigFile string `json:"config_file"`
}

// Manager 负责在桌面应用进程内托管 AgentHand MCP Core 与 Cloudflare Tunnel。
type Manager struct {
	mu           sync.RWMutex
	cfg          config.Config
	rt           *app.Runtime
	mcpServer    *mcp.Server
	tunnelMgr    *tunnel.Manager
	cloudflared  CloudflaredInfo
	running      bool
	starting     bool
	startedAt    time.Time
	lastError    string
	cancelServer context.CancelFunc
	serverDone   chan struct{}
}

// NewManager 加载配置、自动补齐首次访问凭据并初始化桌面服务管理器。
func NewManager() (*Manager, error) {
	cfg, err := config.FromEnv()
	if err != nil {
		return nil, err
	}
	if err := cfg.Normalize(); err != nil {
		return nil, err
	}
	ensureDefaultCredentials(&cfg)
	syncOAuthEnv(cfg)
	return &Manager{
		cfg:         cfg,
		tunnelMgr:   tunnel.NewManager(cfg.AgentHandHome),
		cloudflared: InspectCloudflared(cfg.TunnelCloudflaredPath, cfg.AgentHandHome),
	}, nil
}

// ensureDefaultCredentials 在首次运行时自动生成强随机认证令牌与 OAuth 密码并落盘，开箱即用。
func ensureDefaultCredentials(cfg *config.Config) {
	dirty := false
	if strings.TrimSpace(cfg.AuthToken) == "" {
		if tok, err := GenerateAuthToken(); err == nil {
			cfg.AuthToken = tok
			dirty = true
		}
	}
	if strings.TrimSpace(cfg.OAuthPassword) == "" {
		if pwd, err := GenerateOAuthPassword(); err == nil {
			cfg.OAuthPassword = pwd
			dirty = true
		}
	}
	if strings.TrimSpace(cfg.OAuthTokenSecret) == "" {
		if sec, err := generateRandomHex(32); err == nil {
			cfg.OAuthTokenSecret = sec
			dirty = true
		}
	}
	if dirty {
		_ = config.SavePersisted(*cfg)
	}
}

func syncOAuthEnv(cfg config.Config) {
	if strings.TrimSpace(cfg.OAuthPassword) != "" {
		_ = os.Setenv("AGENTHAND_OAUTH_PASSWORD", cfg.OAuthPassword)
	}
	if strings.TrimSpace(cfg.OAuthTokenSecret) != "" {
		_ = os.Setenv("AGENTHAND_OAUTH_TOKEN_SECRET", cfg.OAuthTokenSecret)
	}
}

// ShouldAutoStartRuntime 返回桌面端启动时是否应自动拉起内嵌服务。
// 仅当用户已明确选择过本地连接或隧道连接后才在启动时自动运行。
func (m *Manager) ShouldAutoStartRuntime() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.ConnectionMode != config.ConnectionModeUnset || m.cfg.TunnelMode != config.TunnelModeNone
}

// EnsureDefaultAutoStart 在首次启动时默认开启系统开机自启，并标记已初始化，后续完全尊重用户自行开关。
func (m *Manager) EnsureDefaultAutoStart() {
	m.mu.Lock()
	if m.cfg.AutoStartInitialized {
		m.mu.Unlock()
		return
	}
	cfg := m.cfg
	cfg.AutoStartInitialized = true
	m.cfg = cfg
	m.mu.Unlock()

	if enabled, err := IsAutoStartEnabled(); err == nil && !enabled {
		if setErr := SetAutoStart(true); setErr != nil {
			slog.Warn("enable default auto-start failed", "error", setErr)
		}
	}
	_ = config.SavePersisted(cfg)
}

// Start 启动内嵌 MCP Runtime、HTTP Server 以及（如配置启用）Cloudflare Tunnel。
func (m *Manager) Start(parentCtx context.Context) error {
	m.mu.Lock()
	if m.running || m.starting {
		m.mu.Unlock()
		return nil
	}
	m.starting = true
	m.lastError = ""
	cfg := m.cfg
	// 用户手动触发启动且尚未选过连接方式时，记住「本地连接」作为默认连接方式。
	connDirty := false
	if cfg.ConnectionMode == config.ConnectionModeUnset {
		switch cfg.TunnelMode {
		case config.TunnelModeNamed:
			cfg.ConnectionMode = config.ConnectionModeNamed
		case config.TunnelModeQuick:
			cfg.ConnectionMode = config.ConnectionModeQuick
		default:
			cfg.ConnectionMode = config.ConnectionModeLocal
		}
		m.cfg.ConnectionMode = cfg.ConnectionMode
		connDirty = true
	}
	m.mu.Unlock()
	if connDirty {
		_ = config.SavePersisted(cfg)
	}

	if err := cfg.Normalize(); err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}
	// 启动时若已配置公网固定域名隧道但尚未同步 OAuthServerURL，自动补齐使公网 MCP 与 OAuth 立即可用。
	if cfg.TunnelMode == config.TunnelModeNamed && strings.TrimSpace(cfg.TunnelPublicURL) != "" && strings.TrimSpace(cfg.OAuthServerURL) == "" {
		applyPublicOriginToConfig(&cfg, cfg.TunnelPublicURL)
		_ = config.SavePersisted(cfg)
		m.mu.Lock()
		m.cfg = cfg
		m.mu.Unlock()
	}
	syncOAuthEnv(cfg)
	if err := cfg.ValidateAuth(); err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}

	rt, err := app.NewRuntime(cfg)
	if err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}
	server := mcp.NewServer(rt, cfg)

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	runCtx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})

	m.mu.Lock()
	m.rt = rt
	m.mcpServer = server
	m.cancelServer = cancel
	m.serverDone = done
	m.running = true
	m.starting = false
	m.startedAt = time.Now().UTC()
	m.lastError = ""
	m.mu.Unlock()

	go func() {
		defer close(done)
		serveErr := httpx.Serve(runCtx, server, rt, cfg)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.serverDone == done {
			m.running = false
			if serveErr != nil && runCtx.Err() == nil {
				m.lastError = formatUserError(serveErr)
				slog.Error("desktop embedded HTTP server stopped with error", "error", serveErr)
			}
		}
	}()

	// 若用户启用了隧道模式，则异步启动 Cloudflare Tunnel（绑定 parentCtx，避免 HTTP 热重载误停隧道）。
	if cfg.TunnelMode != config.TunnelModeNone {
		go func(tCfg config.Config) {
			st, tErr := m.tunnelMgr.Start(parentCtx, tCfg)
			if tErr != nil {
				slog.Warn("desktop tunnel auto-start failed", "mode", tCfg.TunnelMode, "error", tErr)
				return
			}
			// Quick Tunnel 启动后才拿到动态域名，自动同步并热重载 HTTP/MCP 服务。
			if tCfg.TunnelMode == config.TunnelModeQuick && strings.TrimSpace(st.PublicURL) != "" {
				m.mu.Lock()
				next := m.cfg
				applyPublicOriginToConfig(&next, st.PublicURL)
				m.cfg = next
				m.mu.Unlock()
				_ = config.SavePersisted(next)
				_ = m.reloadHTTPServer(parentCtx)
			}
		}(cfg)
	}

	return nil
}

func (m *Manager) failStart(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.starting = false
	m.running = false
	if err != nil {
		m.lastError = formatUserError(err)
	}
}

// Stop 优雅关闭 Tunnel、HTTP Server 与 Runtime（释放所有子进程和浏览器）。
func (m *Manager) Stop() error {
	m.mu.Lock()
	cancel := m.cancelServer
	done := m.serverDone
	rt := m.rt
	tMgr := m.tunnelMgr
	m.cancelServer = nil
	m.serverDone = nil
	m.rt = nil
	m.mcpServer = nil
	m.running = false
	m.starting = false
	m.mu.Unlock()

	var errs []error
	if tMgr != nil {
		if err := tMgr.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			errs = append(errs, errors.New("timed out waiting for HTTP server shutdown"))
		}
	}
	if rt != nil {
		if err := rt.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Restart 重启内嵌核心服务以使新配置生效。
func (m *Manager) Restart(ctx context.Context) error {
	if err := m.Stop(); err != nil {
		slog.Warn("stop before restart returned error", "error", err)
	}
	return m.Start(ctx)
}

// SaveAndApplyConfig 持久化新配置到 ~/.agenthand/config.json；若服务正在运行则自动重启生效。
func (m *Manager) SaveAndApplyConfig(ctx context.Context, next config.Config) (Snapshot, error) {
	m.mu.RLock()
	wasRunning := m.running
	prevHome := m.cfg.AgentHandHome
	prevDefault := m.cfg.AgentHandDefaultDir
	m.mu.RUnlock()

	if strings.TrimSpace(next.AgentHandHome) == "" {
		next.AgentHandHome = prevHome
	}
	if strings.TrimSpace(next.AgentHandDefaultDir) == "" {
		next.AgentHandDefaultDir = prevDefault
	}
	if err := next.Normalize(); err != nil {
		return m.Snapshot(), wrapUserError(err)
	}
	syncOAuthEnv(next)
	if err := next.ValidateAuth(); err != nil {
		return m.Snapshot(), wrapUserError(err)
	}
	if err := config.SavePersisted(next); err != nil {
		return m.Snapshot(), wrapUserError(err)
	}

	m.mu.Lock()
	m.cfg = next
	m.tunnelMgr = tunnel.NewManager(next.AgentHandHome)
	m.cloudflared = InspectCloudflared(next.TunnelCloudflaredPath, next.AgentHandHome)
	m.mu.Unlock()

	if wasRunning {
		if err := m.Restart(ctx); err != nil {
			return m.Snapshot(), err
		}
	}
	return m.Snapshot(), nil
}

// StartTunnel 按当前配置启动 Cloudflare Tunnel。
func (m *Manager) StartTunnel(ctx context.Context, mode string, token, publicURL string) (tunnel.Status, error) {
	parsedMode, err := config.ParseTunnelMode(mode)
	if err != nil {
		return tunnel.Status{}, err
	}
	if parsedMode == config.TunnelModeNone {
		parsedMode = config.TunnelModeQuick
	}

	m.mu.Lock()
	cfg := m.cfg
	cfg.TunnelMode = parsedMode
	if parsedMode == config.TunnelModeNamed {
		cfg.ConnectionMode = config.ConnectionModeNamed
	} else {
		cfg.ConnectionMode = config.ConnectionModeQuick
	}
	if strings.TrimSpace(token) != "" {
		cfg.TunnelToken = strings.TrimSpace(token)
	}
	if strings.TrimSpace(publicURL) != "" {
		cfg.TunnelPublicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	}
	if parsedMode == config.TunnelModeNamed && cfg.TunnelPublicURL != "" {
		applyPublicOriginToConfig(&cfg, cfg.TunnelPublicURL)
	}
	m.cfg = cfg
	tMgr := m.tunnelMgr
	wasRunning := m.running
	m.mu.Unlock()

	_ = config.SavePersisted(cfg)
	// 若此前处于未配置/未启动状态，先确保本地核心 MCP HTTP 服务已运行，再拉起隧道。
	if !wasRunning {
		if err := m.startHTTPOnly(ctx); err != nil {
			return tunnel.Status{}, err
		}
	}
	status, startErr := tMgr.Start(ctx, cfg)
	if startErr == nil {
		// 同步公网域名（含 Quick Tunnel 动态域名）并毫秒级热重载 HTTP/MCP，放行公网 Host 与 OAuth，不中断已建隧道。
		resolvedPublic := strings.TrimRight(strings.TrimSpace(status.PublicURL), "/")
		if resolvedPublic == "" && parsedMode == config.TunnelModeNamed {
			resolvedPublic = cfg.TunnelPublicURL
		}
		if resolvedPublic != "" {
			m.mu.Lock()
			next := m.cfg
			applyPublicOriginToConfig(&next, resolvedPublic)
			m.cfg = next
			m.mu.Unlock()
			_ = config.SavePersisted(next)
		}
		if reloadErr := m.reloadHTTPServer(ctx); reloadErr != nil {
			slog.Warn("reload HTTP server after tunnel start failed", "error", reloadErr)
		}
	}
	if status.LastError != "" {
		status.LastError = formatUserError(errors.New(status.LastError))
	}
	return status, wrapUserError(startErr)
}

// StopTunnel 停止当前运行的 Cloudflare Tunnel 并将持久化连接方式切回本地连接。
func (m *Manager) StopTunnel() (tunnel.Status, error) {
	m.mu.Lock()
	cfg := m.cfg
	cfg.TunnelMode = config.TunnelModeNone
	cfg.ConnectionMode = config.ConnectionModeLocal
	applyPublicOriginToConfig(&cfg, "")
	m.cfg = cfg
	tMgr := m.tunnelMgr
	m.mu.Unlock()

	_ = config.SavePersisted(cfg)
	if err := tMgr.Stop(); err != nil {
		st := tMgr.Status()
		if st.LastError != "" {
			st.LastError = formatUserError(errors.New(st.LastError))
		}
		return st, wrapUserError(err)
	}
	if reloadErr := m.reloadHTTPServer(context.Background()); reloadErr != nil {
		slog.Warn("reload HTTP server after tunnel stop failed", "error", reloadErr)
	}
	return tMgr.Status(), nil
}

func applyPublicOriginToConfig(cfg *config.Config, publicBase string) {
	trimmed := strings.TrimRight(strings.TrimSpace(publicBase), "/")
	if trimmed == "" {
		cfg.OAuthServerURL = ""
		cfg.OAuthEnabled = false
		return
	}
	cfg.OAuthServerURL = trimmed
	if strings.TrimSpace(cfg.OAuthPassword) != "" && strings.TrimSpace(cfg.OAuthTokenSecret) != "" {
		cfg.OAuthEnabled = true
	}
}

// startHTTPOnly 仅启动内嵌 MCP Runtime 与 HTTP Server（不触发异步隧道拉起，供 StartTunnel 同步前置调用）。
func (m *Manager) startHTTPOnly(parentCtx context.Context) error {
	m.mu.Lock()
	if m.running || m.starting {
		m.mu.Unlock()
		return nil
	}
	m.starting = true
	m.lastError = ""
	cfg := m.cfg
	m.mu.Unlock()

	if err := cfg.Normalize(); err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}
	syncOAuthEnv(cfg)
	if err := cfg.ValidateAuth(); err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}

	rt, err := app.NewRuntime(cfg)
	if err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}
	server := mcp.NewServer(rt, cfg)
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	runCtx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})

	m.mu.Lock()
	m.rt = rt
	m.mcpServer = server
	m.cancelServer = cancel
	m.serverDone = done
	m.running = true
	m.starting = false
	m.startedAt = time.Now().UTC()
	m.lastError = ""
	m.mu.Unlock()

	go func() {
		defer close(done)
		serveErr := httpx.Serve(runCtx, server, rt, cfg)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.serverDone == done {
			m.running = false
			if serveErr != nil && runCtx.Err() == nil {
				m.lastError = formatUserError(serveErr)
				slog.Error("desktop embedded HTTP server stopped with error", "error", serveErr)
			}
		}
	}()
	return nil
}

// reloadHTTPServer 仅重启内嵌 HTTP/MCP Server 以应用新公网域名与认证策略，不中断已建立的隧道与运行时。
func (m *Manager) reloadHTTPServer(parentCtx context.Context) error {
	m.mu.Lock()
	if !m.running || m.rt == nil {
		m.mu.Unlock()
		return nil
	}
	cfg := m.cfg
	rt := m.rt
	oldCancel := m.cancelServer
	oldDone := m.serverDone
	m.cancelServer = nil
	m.serverDone = nil
	m.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}
	if oldDone != nil {
		select {
		case <-oldDone:
		case <-time.After(6 * time.Second):
			return errors.New("timed out waiting for HTTP server shutdown")
		}
	}

	syncOAuthEnv(cfg)
	if err := cfg.ValidateAuth(); err != nil {
		return wrapUserError(err)
	}
	server := mcp.NewServer(rt, cfg)
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	runCtx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})

	m.mu.Lock()
	m.mcpServer = server
	m.cancelServer = cancel
	m.serverDone = done
	m.running = true
	m.lastError = ""
	m.mu.Unlock()

	go func() {
		defer close(done)
		serveErr := httpx.Serve(runCtx, server, rt, cfg)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.serverDone == done {
			m.running = false
			if serveErr != nil && runCtx.Err() == nil {
				m.lastError = formatUserError(serveErr)
				slog.Error("desktop embedded HTTP server stopped with error", "error", serveErr)
			}
		}
	}()
	return nil
}

// RegenerateCredential 重新生成认证令牌（token）或 OAuth 密码（oauth_password）并热重启生效。
func (m *Manager) RegenerateCredential(ctx context.Context, kind string) (Snapshot, error) {
	m.mu.RLock()
	next := m.cfg
	m.mu.RUnlock()

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "token":
		tok, err := GenerateAuthToken()
		if err != nil {
			return m.Snapshot(), wrapUserError(err)
		}
		next.AuthToken = tok
	case "oauth_password":
		pwd, err := GenerateOAuthPassword()
		if err != nil {
			return m.Snapshot(), wrapUserError(err)
		}
		next.OAuthPassword = pwd
	default:
		return m.Snapshot(), errors.New("不支持的凭据类型。")
	}
	return m.SaveAndApplyConfig(ctx, next)
}

// RefreshCloudflared 重新探测本机 cloudflared 安装状态与版本号。
func (m *Manager) RefreshCloudflared() CloudflaredInfo {
	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()
	info := InspectCloudflared(cfg.TunnelCloudflaredPath, cfg.AgentHandHome)
	m.mu.Lock()
	m.cloudflared = info
	m.mu.Unlock()
	return info
}

// CheckAndUpdateCloudflared 检测 cloudflared 最新版本；若未安装或存在新版本则直接下载更新。
func (m *Manager) CheckAndUpdateCloudflared(ctx context.Context) (CloudflaredUpdateResult, error) {
	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()

	current := InspectCloudflared(cfg.TunnelCloudflaredPath, cfg.AgentHandHome)
	latest, err := FetchLatestCloudflaredVersion(ctx)
	if err != nil {
		return CloudflaredUpdateResult{Info: current}, err
	}

	// 已安装且当前版本不低于远端最新版本时无需重复下载。
	if current.Installed && current.Version != "" && compareVersionSegments(current.Version, latest) >= 0 {
		m.mu.Lock()
		m.cloudflared = current
		m.mu.Unlock()
		return CloudflaredUpdateResult{
			Info:          current,
			LatestVersion: latest,
			Updated:       false,
			Message:       fmt.Sprintf("Cloudflare Tunnel 当前已是最新版本（%s）。", current.Version),
		}, nil
	}

	// 若当前正在运行隧道，先停止以免 Windows 替换可执行文件时被占用。
	wasTunnelRunning := m.tunnelMgr != nil && m.tunnelMgr.Status().Running
	if wasTunnelRunning {
		_ = m.tunnelMgr.Stop()
	}

	updatedInfo, installErr := InstallCloudflared(ctx, cfg.AgentHandHome)
	if installErr != nil {
		return CloudflaredUpdateResult{Info: current, LatestVersion: latest}, installErr
	}

	// 清空可能指向旧系统路径的覆盖项，确保立即使用 ~/.agenthand/bin 中的新版。
	if strings.TrimSpace(cfg.TunnelCloudflaredPath) != "" {
		cfg.TunnelCloudflaredPath = ""
		_ = config.SavePersisted(cfg)
		m.mu.Lock()
		m.cfg.TunnelCloudflaredPath = ""
		m.mu.Unlock()
	}

	m.mu.Lock()
	m.cloudflared = updatedInfo
	m.mu.Unlock()

	if wasTunnelRunning {
		go func(tCfg config.Config) {
			_, _ = m.tunnelMgr.Start(ctx, tCfg)
		}(cfg)
	}

	msg := fmt.Sprintf("已安装 Cloudflare Tunnel（%s）。", updatedInfo.Version)
	if current.Installed && current.Version != "" {
		msg = fmt.Sprintf("Cloudflare Tunnel 已更新：%s → %s。", current.Version, updatedInfo.Version)
	}
	return CloudflaredUpdateResult{
		Info:          updatedInfo,
		LatestVersion: latest,
		Updated:       true,
		Message:       msg,
	}, nil
}

// InstallCloudflaredComponent 下载并安装 cloudflared 到 ~/.agenthand/bin。
func (m *Manager) InstallCloudflaredComponent(ctx context.Context) (CloudflaredInfo, error) {
	m.mu.RLock()
	homeDir := m.cfg.AgentHandHome
	m.mu.RUnlock()
	info, err := InstallCloudflared(ctx, homeDir)
	if err != nil {
		return info, err
	}
	m.mu.Lock()
	m.cloudflared = info
	m.mu.Unlock()
	return info, nil
}

// UninstallCloudflaredComponent 停止隧道并卸载托管安装的 cloudflared。
func (m *Manager) UninstallCloudflaredComponent() (CloudflaredInfo, error) {
	_, _ = m.StopTunnel()
	m.mu.RLock()
	homeDir := m.cfg.AgentHandHome
	configuredPath := m.cfg.TunnelCloudflaredPath
	m.mu.RUnlock()
	if err := UninstallCloudflared(homeDir); err != nil {
		return m.RefreshCloudflared(), err
	}
	info := InspectCloudflared(configuredPath, homeDir)
	m.mu.Lock()
	m.cloudflared = info
	m.mu.Unlock()
	return info, nil
}

// TestPublicEndpoint 测试当前公网入口的连通性与延迟。
func (m *Manager) TestPublicEndpoint(ctx context.Context, rawURL string) EndpointTestResult {
	target := strings.TrimSpace(rawURL)
	if target == "" {
		target = m.Snapshot().PublicMCPURL
	}
	return TestPublicEndpoint(ctx, target)
}

// GenerateAuthToken 生成高熵随机 Bearer Token（带 ah_ 前缀便于识别）。
func GenerateAuthToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "ah_" + hex.EncodeToString(buf), nil
}

// Snapshot 返回当前完整状态快照。
func (m *Manager) Snapshot() Snapshot {
	m.mu.RLock()
	cfg := m.cfg
	rt := m.rt
	running := m.running
	starting := m.starting
	startedAt := m.startedAt
	lastError := m.lastError
	tMgr := m.tunnelMgr
	cfInfo := m.cloudflared
	m.mu.RUnlock()

	var tunnelStatus tunnel.Status
	if tMgr != nil {
		tunnelStatus = tMgr.Status()
		if tunnelStatus.LastError != "" {
			tunnelStatus.LastError = formatUserError(errors.New(tunnelStatus.LastError))
		}
	}
	cloudflaredPath := cfInfo.Path

	localHost := cfg.Host
	if localHost == "" || localHost == "0.0.0.0" || localHost == "::" {
		localHost = "127.0.0.1"
	}
	localMCPURL := fmt.Sprintf("http://%s:%d/mcp", localHost, cfg.Port)

	publicBase := strings.TrimRight(strings.TrimSpace(cfg.OAuthServerURL), "/")
	if tunnelStatus.Running && tunnelStatus.PublicURL != "" {
		publicBase = strings.TrimRight(tunnelStatus.PublicURL, "/")
	} else if publicBase == "" && cfg.TunnelPublicURL != "" {
		publicBase = strings.TrimRight(cfg.TunnelPublicURL, "/")
	}
	publicMCPURL := ""
	if publicBase != "" {
		publicMCPURL = publicBase + "/mcp"
	}

	authMode := "none"
	switch {
	case cfg.OAuthEnabled && cfg.AuthToken != "":
		authMode = "oauth+token"
	case cfg.OAuthEnabled:
		authMode = "oauth"
	case cfg.AuthToken != "":
		authMode = "token"
	}

	var overview map[string]any
	var capabilities map[string]any
	if rt != nil {
		if ov, err := rt.RuntimeOverview(); err == nil {
			overview = map[string]any(ov)
		}
		if capRes, err := rt.RuntimeCapabilities(context.Background(), false); err == nil {
			capabilities = map[string]any(capRes)
		}
	}

	startedAtStr := ""
	if !startedAt.IsZero() && running {
		startedAtStr = startedAt.Format(time.RFC3339)
	}

	info := buildinfo.Current()
	autoStart, _ := IsAutoStartEnabled()

	return Snapshot{
		Running:         running,
		Starting:        starting,
		LastError:       lastError,
		StartedAt:       startedAtStr,
		Version:         info.Version,
		Commit:          info.Commit,
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		LocalMCPURL:     localMCPURL,
		PublicMCPURL:    publicMCPURL,
		ConnectionMode:  cfg.ConnectionMode,
		AuthMode:        authMode,
		AutoStart:       autoStart,
		CloudflaredPath: cloudflaredPath,
		Cloudflared:     cfInfo,
		Tunnel:          tunnelStatus,
		Config:          cfg,
		Overview:        overview,
		Capabilities:    capabilities,
		Paths: DirectoryPaths{
			HomeDir:    cfg.AgentHandHome,
			DefaultDir: cfg.AgentHandDefaultDir,
			RecallDir:  filepath.Join(cfg.AgentHandHome, "recall"),
			LogsDir:    filepath.Join(cfg.AgentHandHome, "logs"),
			ConfigFile: config.ConfigFilePath(cfg.AgentHandHome),
		},
	}
}

// Analytics 返回工具调用统计与 Go 运行资源指标。
func (m *Manager) Analytics() map[string]any {
	m.mu.RLock()
	rt := m.rt
	m.mu.RUnlock()
	if rt == nil {
		return map[string]any{
			"ok":           false,
			"total_calls":  0,
			"total_errors": 0,
			"active_calls": 0,
			"tool_stats":   []any{},
			"recent_calls": []any{},
		}
	}
	return map[string]any(rt.RuntimeAnalytics())
}

// OpenDirectory 使用系统文件管理器打开指定目录（home / default / recall / logs）。
func (m *Manager) OpenDirectory(kind string) error {
	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()

	var target string
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "home", "config":
		target = cfg.AgentHandHome
	case "default", "workspace":
		target = cfg.AgentHandDefaultDir
	case "recall":
		target = filepath.Join(cfg.AgentHandHome, "recall")
	case "skills":
		target = filepath.Join(cfg.AgentHandHome, "skills")
	case "plugins":
		target = filepath.Join(cfg.AgentHandHome, "plugins")
	case "logs":
		target = filepath.Join(cfg.AgentHandHome, "logs")
	default:
		return wrapUserError(fmt.Errorf("unknown directory kind: %q", kind))
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return err
	}
	return openPathInFileManager(target)
}
