package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"agenthand/internal/config"
	"agenthand/internal/process"
)

const (
	isolatedCloudflaredConfig = "{}\n"
	quickTunnelReadyTimeout   = 30 * time.Second
)

var tryCloudflareURLPattern = regexp.MustCompile(`https://[a-zA-Z0-9-]+\.trycloudflare\.com`)

// Status 描述当前 Cloudflare Tunnel 的运行状态，供 CLI 与桌面端消费。
type Status struct {
	Running         bool              `json:"running"`
	Connected       bool              `json:"connected"`
	Mode            config.TunnelMode `json:"mode"`
	PublicURL       string            `json:"public_url,omitempty"`
	TargetURL       string            `json:"target_url,omitempty"`
	CloudflaredPath string            `json:"cloudflared_path,omitempty"`
	StartedAt       string            `json:"started_at,omitempty"`
	LastError       string            `json:"last_error,omitempty"`
}

// Manager 负责在进程内托管单个 cloudflared 子进程（支持 Quick Tunnel 与 Named Tunnel）。
type Manager struct {
	mu      sync.RWMutex
	homeDir string
	status  Status
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewManager 创建绑定到指定 AgentHandHome 的隧道管理器。
func NewManager(homeDir string) *Manager {
	return &Manager{
		homeDir: homeDir,
		status:  Status{Mode: config.TunnelModeNone},
	}
}

// Status 返回当前隧道状态快照。
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// SanitizeTunnelToken 容错清洗用户输入的 Token：若直接粘贴了完整安装/运行命令则提取末尾 Token。
func SanitizeTunnelToken(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 1 {
		return strings.Trim(fields[0], `"'`)
	}
	// 优先查找 --token= / --token 后的参数，否则取最后一个非 flag 字段（兼容 cloudflared service install <token>）。
	for i := 0; i < len(fields); i++ {
		if strings.HasPrefix(fields[i], "--token=") {
			return strings.Trim(strings.TrimPrefix(fields[i], "--token="), `"'`)
		}
		if (fields[i] == "--token" || fields[i] == "-t") && i+1 < len(fields) {
			return strings.Trim(fields[i+1], `"'`)
		}
	}
	for i := len(fields) - 1; i >= 0; i-- {
		cand := strings.Trim(fields[i], `"'`)
		if cand != "" && !strings.HasPrefix(cand, "-") {
			return cand
		}
	}
	return trimmed
}

// ResolveBinary 查找可用的 cloudflared 可执行文件路径。
func ResolveBinary(configuredPath, homeDir string) (string, error) {
	if trimmed := strings.TrimSpace(configuredPath); trimmed != "" {
		if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
			return trimmed, nil
		}
		return "", fmt.Errorf("configured cloudflared binary not found: %s", trimmed)
	}
	candidates := []string{
		filepath.Join(homeDir, "bin", "cloudflared"),
		filepath.Join(homeDir, "bin", "cloudflared.exe"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	if path, err := exec.LookPath("cloudflared"); err == nil {
		return path, nil
	}
	return "", errors.New("cloudflared binary not found; install cloudflared or configure tunnel_cloudflared_path")
}

// Start 根据配置启动 Quick 或 Named Tunnel；若已有隧道在运行，先停止旧实例。
func (m *Manager) Start(parentCtx context.Context, cfg config.Config) (Status, error) {
	if cfg.TunnelMode == config.TunnelModeNone || cfg.TunnelMode == "" {
		_ = m.Stop()
		return m.Status(), nil
	}
	if err := m.Stop(); err != nil {
		return m.Status(), err
	}

	binaryPath, err := ResolveBinary(cfg.TunnelCloudflaredPath, m.homeDir)
	if err != nil {
		m.setError(cfg.TunnelMode, err)
		return m.Status(), err
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}

	// 若系统 DNS 无法解析 Cloudflare SRV 记录（常见于代理 TUN/FakeDNS），改用 DoH 解析边缘 IP 并探测物理网卡直连源地址。
	var fallbackEdges []string
	var edgeBindIP string
	if needsEdgeDiscoveryFallback(parentCtx) {
		fallbackEdges = resolveEdgeAddrsViaDoH(parentCtx)
		if strings.TrimSpace(os.Getenv("TUNNEL_EDGE_BIND_ADDRESS")) == "" {
			edgeBindIP = detectDirectPhysicalBindIP(parentCtx, fallbackEdges)
		}
	}

	targetURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
	args, expectedPublicURL, cleanToken, err := m.buildArgs(cfg, targetURL, fallbackEdges, edgeBindIP)
	if err != nil {
		m.setError(cfg.TunnelMode, err)
		return m.Status(), err
	}

	runCtx, cancel := context.WithCancel(parentCtx)
	cmd := exec.CommandContext(runCtx, binaryPath, args...)
	cmd.Env = buildCloudflaredEnv(os.Environ(), cleanToken)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return m.Status(), fmt.Errorf("open cloudflared stdout: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return m.Status(), fmt.Errorf("open cloudflared stderr: %w", err)
	}

	process.Configure(cmd)
	if err := cmd.Start(); err != nil {
		cancel()
		m.setError(cfg.TunnelMode, err)
		return m.Status(), fmt.Errorf("start cloudflared: %w", err)
	}
	ctrl, attachErr := process.Attach(cmd)
	if attachErr != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		cancel()
		m.setError(cfg.TunnelMode, attachErr)
		return m.Status(), fmt.Errorf("attach cloudflared process controller: %w", attachErr)
	}

	done := make(chan struct{})
	urlCh := make(chan string, 1)

	var errLineMu sync.Mutex
	var lastErrLine string
	recordErrLine := func(line string) {
		errLineMu.Lock()
		lastErrLine = line
		errLineMu.Unlock()
		// 若尚未连上边缘节点且出现明确的阻断/认证错误，实时同步给前端状态以便用户排障。
		m.mu.Lock()
		if m.done == done && !m.status.Connected {
			m.status.LastError = line
		}
		m.mu.Unlock()
	}
	readErrLine := func() string {
		errLineMu.Lock()
		defer errLineMu.Unlock()
		return lastErrLine
	}

	m.mu.Lock()
	m.cancel = cancel
	m.done = done
	m.status = Status{
		Running:         true,
		Connected:       false,
		Mode:            cfg.TunnelMode,
		PublicURL:       expectedPublicURL,
		TargetURL:       targetURL,
		CloudflaredPath: binaryPath,
		StartedAt:       time.Now().UTC().Format(time.RFC3339),
	}
	m.mu.Unlock()

	onConnected := func() {
		m.mu.Lock()
		if m.done == done {
			m.status.Connected = true
			m.status.LastError = ""
		}
		m.mu.Unlock()
	}

	go m.scanOutput(stdoutPipe, urlCh, onConnected, recordErrLine)
	go m.scanOutput(stderrPipe, urlCh, onConnected, recordErrLine)
	go func() {
		defer close(done)
		waitErr := cmd.Wait()
		if ctrl != nil {
			_ = ctrl.Close()
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.done == done {
			m.status.Running = false
			m.status.Connected = false
			if runCtx.Err() == nil {
				if detail := strings.TrimSpace(readErrLine()); detail != "" {
					m.status.LastError = detail
				} else if waitErr != nil {
					m.status.LastError = waitErr.Error()
				}
			}
			m.cancel = nil
			m.done = nil
		}
	}()

	// Quick Tunnel 需要等待 cloudflared 输出临时 trycloudflare.com 公网域名。
	if cfg.TunnelMode == config.TunnelModeQuick {
		timer := time.NewTimer(quickTunnelReadyTimeout)
		defer timer.Stop()
		select {
		case publicURL := <-urlCh:
			m.mu.Lock()
			m.status.PublicURL = publicURL
			m.mu.Unlock()
		case <-done:
			status := m.Status()
			if status.LastError != "" {
				return status, errors.New(status.LastError)
			}
			return status, errors.New("cloudflared exited before publishing a quick tunnel URL")
		case <-timer.C:
			_ = m.Stop()
			return m.Status(), errors.New("timed out waiting for cloudflared quick tunnel URL")
		case <-parentCtx.Done():
			_ = m.Stop()
			return m.Status(), parentCtx.Err()
		}
	} else {
		// Named Tunnel 短暂观察进程是否立即因 Token 无效等参数问题退出。
		select {
		case <-done:
			status := m.Status()
			if status.LastError != "" {
				return status, errors.New(status.LastError)
			}
			return status, errors.New("cloudflared exited unexpectedly")
		case <-time.After(1200 * time.Millisecond):
		}
	}

	return m.Status(), nil
}

// Stop 优雅停止当前运行的 cloudflared 进程并等待退出。
func (m *Manager) Stop() error {
	m.mu.Lock()
	cancel := m.cancel
	done := m.done
	m.cancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			return errors.New("timed out stopping cloudflared tunnel")
		}
	}
	m.mu.Lock()
	m.status.Running = false
	m.status.Connected = false
	m.mu.Unlock()
	return nil
}

func (m *Manager) setError(mode config.TunnelMode, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Running = false
	m.status.Connected = false
	m.status.Mode = mode
	if err != nil {
		m.status.LastError = err.Error()
	}
}

func (m *Manager) buildArgs(cfg config.Config, targetURL string, fallbackEdges []string, edgeBindIP string) ([]string, string, string, error) {
	tunnelDir := filepath.Join(m.homeDir, "tunnel")
	if err := os.MkdirAll(tunnelDir, 0o700); err != nil {
		return nil, "", "", fmt.Errorf("create tunnel dir: %w", err)
	}
	// 强制隔离 ~/.cloudflared/config.yml，避免用户本机其他隧道配置干扰 AgentHand。
	configPath := filepath.Join(tunnelDir, "cloudflared-isolated.yml")
	if err := os.WriteFile(configPath, []byte(isolatedCloudflaredConfig), 0o600); err != nil {
		return nil, "", "", fmt.Errorf("write isolated cloudflared config: %w", err)
	}

	baseArgs := []string{"--config", configPath, "tunnel", "--no-autoupdate"}
	if strings.TrimSpace(os.Getenv("TUNNEL_TRANSPORT_PROTOCOL")) == "" {
		baseArgs = append(baseArgs, "--protocol", "auto")
	}
	if trimmedBind := strings.TrimSpace(edgeBindIP); trimmedBind != "" {
		baseArgs = append(baseArgs, "--edge-bind-address", trimmedBind)
	}
	for _, edge := range fallbackEdges {
		if trimmed := strings.TrimSpace(edge); trimmed != "" {
			baseArgs = append(baseArgs, "--edge", trimmed)
		}
	}

	switch cfg.TunnelMode {
	case config.TunnelModeQuick:
		return append(baseArgs, "--url", targetURL), "", "", nil
	case config.TunnelModeNamed:
		cleanToken := SanitizeTunnelToken(cfg.TunnelToken)
		if cleanToken == "" {
			return nil, "", "", errors.New("named tunnel requires tunnel_token")
		}
		return append(baseArgs, "run"), cfg.TunnelPublicURL, cleanToken, nil
	default:
		return nil, "", "", fmt.Errorf("unsupported tunnel mode: %s", cfg.TunnelMode)
	}
}

func buildCloudflaredEnv(base []string, token string) []string {
	out := make([]string, 0, len(base)+1)
	for _, entry := range base {
		if strings.HasPrefix(strings.ToUpper(entry), "TUNNEL_TOKEN=") {
			continue
		}
		out = append(out, entry)
	}
	if token != "" {
		out = append(out, "TUNNEL_TOKEN="+token)
	}
	return out
}

func (m *Manager) scanOutput(reader io.Reader, urlCh chan<- string, onConnected func(), onError func(string)) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if matched := tryCloudflareURLPattern.FindString(line); matched != "" {
			select {
			case urlCh <- matched:
			default:
			}
		}
		if strings.Contains(line, "Registered tunnel connection") {
			if onConnected != nil {
				onConnected()
			}
			continue
		}
		if isActionableCloudflaredError(line) && onError != nil {
			onError(line)
		}
	}
}

func isActionableCloudflaredError(line string) bool {
	lower := strings.ToLower(line)
	// 忽略 cloudflared 非致命提示与多行诊断帮助碎片，避免自动回退直连前误报红条。
	if strings.Contains(lower, "failed to fetch features") ||
		strings.Contains(lower, "please try the following") ||
		strings.Contains(lower, "ensure that") ||
		strings.Contains(lower, "run your system's equivalent") ||
		strings.Contains(lower, "see github issue") ||
		strings.Contains(lower, "for example, you could use") ||
		strings.Contains(lower, "developers.cloudflare.com/1.1.1.1") {
		return false
	}
	return strings.Contains(lower, "provided tunnel token is not valid") ||
		strings.Contains(lower, "http/2 connection is blocked") ||
		strings.Contains(lower, "allow outbound tcp on port 7844") ||
		strings.Contains(lower, "failed to dial a quic connection") ||
		strings.Contains(lower, "unable to establish connection") ||
		strings.Contains(lower, "error looking up cloudflare edge ips") ||
		strings.Contains(lower, "could not lookup srv records") ||
		strings.Contains(lower, "authentication error") ||
		strings.Contains(line, " ERR ")
}

func scanQuickURL(reader io.Reader, out chan<- string) {
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		if matched := tryCloudflareURLPattern.FindString(line); matched != "" {
			select {
			case out <- matched:
			default:
			}
		}
	}
}
