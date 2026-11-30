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
	LocalMCPURL     string          `json:"local_mcp_url"`
	PublicMCPURL    string          `json:"public_mcp_url,omitempty"`
	AuthMode        string          `json:"auth_mode"`
	AutoStart       bool            `json:"auto_start"`
	CloudflaredPath string          `json:"cloudflared_path,omitempty"`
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
	running      bool
	starting     bool
	startedAt    time.Time
	lastError    string
	cancelServer context.CancelFunc
	serverDone   chan struct{}
}

// NewManager 加载配置并初始化桌面服务管理器（不立即启动网络监听）。
func NewManager() (*Manager, error) {
	cfg, err := config.FromEnv()
	if err != nil {
		return nil, err
	}
	if err := cfg.Normalize(); err != nil {
		return nil, err
	}
	return &Manager{
		cfg:       cfg,
		tunnelMgr: tunnel.NewManager(cfg.AgentHandHome),
	}, nil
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
	m.mu.Unlock()

	if err := cfg.Normalize(); err != nil {
		m.failStart(err)
		return wrapUserError(err)
	}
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

	// 若用户启用了隧道模式，则异步启动 Cloudflare Tunnel，不阻塞核心本地 MCP 就绪。
	if cfg.TunnelMode != config.TunnelModeNone {
		go func(tCfg config.Config) {
			if _, tErr := m.tunnelMgr.Start(runCtx, tCfg); tErr != nil {
				slog.Warn("desktop tunnel auto-start failed", "mode", tCfg.TunnelMode, "error", tErr)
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
	if err := next.ValidateAuth(); err != nil {
		return m.Snapshot(), wrapUserError(err)
	}
	if err := config.SavePersisted(next); err != nil {
		return m.Snapshot(), wrapUserError(err)
	}

	m.mu.Lock()
	m.cfg = next
	m.tunnelMgr = tunnel.NewManager(next.AgentHandHome)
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
	if strings.TrimSpace(token) != "" {
		cfg.TunnelToken = strings.TrimSpace(token)
	}
	if strings.TrimSpace(publicURL) != "" {
		cfg.TunnelPublicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	}
	m.cfg = cfg
	tMgr := m.tunnelMgr
	m.mu.Unlock()

	_ = config.SavePersisted(cfg)
	status, startErr := tMgr.Start(ctx, cfg)
	if status.LastError != "" {
		status.LastError = formatUserError(errors.New(status.LastError))
	}
	return status, wrapUserError(startErr)
}

// StopTunnel 停止当前运行的 Cloudflare Tunnel 并将持久化模式切回 none。
func (m *Manager) StopTunnel() (tunnel.Status, error) {
	m.mu.Lock()
	cfg := m.cfg
	cfg.TunnelMode = config.TunnelModeNone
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
	return tMgr.Status(), nil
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
	m.mu.RUnlock()

	var tunnelStatus tunnel.Status
	if tMgr != nil {
		tunnelStatus = tMgr.Status()
		if tunnelStatus.LastError != "" {
			tunnelStatus.LastError = formatUserError(errors.New(tunnelStatus.LastError))
		}
	}
	cloudflaredPath, _ := tunnel.ResolveBinary(cfg.TunnelCloudflaredPath, cfg.AgentHandHome)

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
		AuthMode:        authMode,
		AutoStart:       autoStart,
		CloudflaredPath: cloudflaredPath,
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
	case "logs":
		target = filepath.Join(cfg.AgentHandHome, "logs")
	default:
		return fmt.Errorf("unknown directory kind: %q", kind)
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return err
	}
	return openPathInFileManager(target)
}
