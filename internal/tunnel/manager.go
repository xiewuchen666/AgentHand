package tunnel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"agenthand/internal/config"
	"agenthand/internal/process"
)

const (
	isolatedCloudflaredConfig = "{}\n"
	quickTunnelReadyTimeout   = 30 * time.Second
	namedStartGracePeriod     = 40 * time.Second
	namedDisconnectGrace      = 30 * time.Second
	namedProbeInterval        = 4 * time.Second
	namedStableResetPeriod    = 2 * time.Minute
	namedRetryInitialDelay    = 3 * time.Second
	namedRetryMaxDelay        = 20 * time.Second
)

var tryCloudflareURLPattern = regexp.MustCompile(`https://[a-zA-Z0-9-]+\.trycloudflare\.com`)

// Status 描述当前 Cloudflare Tunnel 的运行状态，供 CLI 与桌面端消费。
type Status struct {
	Running          bool              `json:"running"`
	Connected        bool              `json:"connected"`
	ReadyConnections int               `json:"ready_connections,omitempty"`
	Mode             config.TunnelMode `json:"mode"`
	PublicURL        string            `json:"public_url,omitempty"`
	TargetURL        string            `json:"target_url,omitempty"`
	CloudflaredPath  string            `json:"cloudflared_path,omitempty"`
	StartedAt        string            `json:"started_at,omitempty"`
	LastError        string            `json:"last_error,omitempty"`
}

// Manager 负责在进程内托管单个 cloudflared 子进程（支持 Quick Tunnel 与带自愈守护的 Named Tunnel）。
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
	if cfg.TunnelMode == config.TunnelModeNamed && SanitizeTunnelToken(cfg.TunnelToken) == "" {
		err := errors.New("named tunnel requires tunnel_token")
		m.setError(cfg.TunnelMode, err)
		return m.Status(), err
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	runCtx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})
	targetURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
	expectedPublicURL := ""
	if cfg.TunnelMode == config.TunnelModeNamed {
		expectedPublicURL = strings.TrimRight(strings.TrimSpace(cfg.TunnelPublicURL), "/")
	}

	m.mu.Lock()
	m.cancel = cancel
	m.done = done
	m.status = Status{
		Running:          true,
		Connected:        false,
		ReadyConnections: 0,
		Mode:             cfg.TunnelMode,
		PublicURL:        expectedPublicURL,
		TargetURL:        targetURL,
		CloudflaredPath:  binaryPath,
		StartedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	m.mu.Unlock()

	if cfg.TunnelMode == config.TunnelModeQuick {
		return m.startQuick(runCtx, done, binaryPath, cfg, targetURL)
	}
	return m.startNamedSupervised(runCtx, done, binaryPath, cfg, targetURL)
}

func (m *Manager) startQuick(runCtx context.Context, done chan struct{}, binaryPath string, cfg config.Config, targetURL string) (Status, error) {
	urlCh := make(chan string, 1)
	child, err := m.launchChild(runCtx, done, binaryPath, cfg, targetURL, urlCh)
	if err != nil {
		close(done)
		m.clearHandleIfCurrent(done, err.Error())
		return m.Status(), err
	}

	go func() {
		defer close(done)
		waitErr := child.wait()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.done == done {
			m.status.Running = false
			m.status.Connected = false
			m.status.ReadyConnections = 0
			if runCtx.Err() == nil {
				if detail := child.lastError(); detail != "" {
					m.status.LastError = detail
				} else if waitErr != nil {
					m.status.LastError = waitErr.Error()
				}
			}
			m.cancel = nil
			m.done = nil
		}
	}()

	timer := time.NewTimer(quickTunnelReadyTimeout)
	defer timer.Stop()
	select {
	case publicURL := <-urlCh:
		m.mu.Lock()
		if m.done == done {
			m.status.PublicURL = publicURL
		}
		m.mu.Unlock()
		return m.Status(), nil
	case <-done:
		status := m.Status()
		if status.LastError != "" {
			return status, errors.New(status.LastError)
		}
		return status, errors.New("cloudflared exited before publishing a quick tunnel URL")
	case <-timer.C:
		_ = m.Stop()
		return m.Status(), errors.New("timed out waiting for cloudflared quick tunnel URL")
	case <-runCtx.Done():
		_ = m.Stop()
		return m.Status(), runCtx.Err()
	}
}

// startNamedSupervised 启动带 /ready 真实探活与断线自动重连的 Named Tunnel 守护循环。
func (m *Manager) startNamedSupervised(runCtx context.Context, done chan struct{}, binaryPath string, cfg config.Config, targetURL string) (Status, error) {
	firstResult := make(chan error, 1)

	go func() {
		defer close(done)
		probeClient := newLoopbackProbeClient()
		defer probeClient.CloseIdleConnections()

		retryDelay := namedRetryInitialDelay
		firstAttempt := true

		for runCtx.Err() == nil {
			childCtx, childCancel := context.WithCancel(runCtx)
			child, launchErr := m.launchChild(childCtx, done, binaryPath, cfg, targetURL, nil)
			if launchErr != nil {
				childCancel()
				if firstAttempt {
					firstAttempt = false
					firstResult <- launchErr
				}
				m.recordTransientError(done, launchErr.Error())
				if isFatalTunnelError(launchErr.Error()) {
					m.clearHandleIfCurrent(done, launchErr.Error())
					return
				}
				if !sleepContext(runCtx, retryDelay) {
					break
				}
				retryDelay = min(retryDelay*2, namedRetryMaxDelay)
				continue
			}

			waitCh := make(chan error, 1)
			go func() {
				waitCh <- child.wait()
			}()

			startedAt := time.Now()
			var connectedOnce bool
			var healthySince time.Time
			var disconnectedSince time.Time
			earlyTimer := time.NewTimer(1200 * time.Millisecond)
			probeTicker := time.NewTicker(namedProbeInterval)

			fatalErr := ""
			exited := false
			for !exited {
				select {
				case <-runCtx.Done():
					childCancel()
					<-waitCh
					exited = true
				case waitErr := <-waitCh:
					childCancel()
					exited = true
					detail := child.lastError()
					if detail == "" && waitErr != nil {
						detail = waitErr.Error()
					}
					if firstAttempt {
						firstAttempt = false
						if detail != "" {
							firstResult <- errors.New(detail)
						} else {
							firstResult <- errors.New("cloudflared exited unexpectedly")
						}
					}
					if runCtx.Err() == nil {
						m.markDisconnected(done, detail)
						if isFatalTunnelError(detail) {
							fatalErr = detail
						}
					}
				case <-earlyTimer.C:
					if firstAttempt {
						firstAttempt = false
						firstResult <- nil
					}
				case <-probeTicker.C:
					readyCount := 0
					if child.metricsPort > 0 {
						readyCount, _ = probeCloudflaredReady(childCtx, probeClient, child.metricsPort)
					}
					now := time.Now()
					if readyCount > 0 {
						connectedOnce = true
						disconnectedSince = time.Time{}
						if healthySince.IsZero() {
							healthySince = now
						}
						if now.Sub(healthySince) >= namedStableResetPeriod {
							retryDelay = namedRetryInitialDelay
						}
						m.markConnected(done, readyCount)
					} else {
						healthySince = time.Time{}
						if connectedOnce {
							if disconnectedSince.IsZero() {
								disconnectedSince = now
							}
							m.markDisconnected(done, "")
							if now.Sub(disconnectedSince) >= namedDisconnectGrace {
								// 已建立的连接持续断线超时，主动重建子进程并刷新网卡/边缘节点探测。
								childCancel()
								<-waitCh
								exited = true
							}
						} else if now.Sub(startedAt) >= namedStartGracePeriod {
							// 启动超过宽限期仍无任何可用连接，主动重建并重新探测物理网卡与边缘 IP。
							childCancel()
							<-waitCh
							exited = true
						}
					}
				}
			}
			earlyTimer.Stop()
			probeTicker.Stop()
			childCancel()

			if fatalErr != "" {
				m.clearHandleIfCurrent(done, fatalErr)
				return
			}
			if runCtx.Err() != nil {
				break
			}
			if !sleepContext(runCtx, retryDelay) {
				break
			}
			retryDelay = min(retryDelay*2, namedRetryMaxDelay)
		}

		m.mu.Lock()
		if m.done == done {
			m.status.Running = false
			m.status.Connected = false
			m.status.ReadyConnections = 0
			m.cancel = nil
			m.done = nil
		}
		m.mu.Unlock()
	}()

	select {
	case err := <-firstResult:
		if err != nil {
			return m.Status(), err
		}
		return m.Status(), nil
	case <-done:
		st := m.Status()
		if st.LastError != "" {
			return st, errors.New(st.LastError)
		}
		return st, errors.New("cloudflared exited unexpectedly")
	case <-runCtx.Done():
		return m.Status(), runCtx.Err()
	}
}

type managedChild struct {
	cmd         *exec.Cmd
	ctrl        *process.Controller
	metricsPort int
	errMu       sync.Mutex
	errLine     string
}

func (c *managedChild) recordError(line string) {
	c.errMu.Lock()
	c.errLine = line
	c.errMu.Unlock()
}

func (c *managedChild) lastError() string {
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return strings.TrimSpace(c.errLine)
}

func (c *managedChild) wait() error {
	waitErr := c.cmd.Wait()
	if c.ctrl != nil {
		_ = c.ctrl.Close()
	}
	return waitErr
}

func (m *Manager) launchChild(runCtx context.Context, done chan struct{}, binaryPath string, cfg config.Config, targetURL string, urlCh chan<- string) (*managedChild, error) {
	// 若系统 DNS 无法解析 Cloudflare SRV 记录（常见于代理 TUN/FakeDNS），自动用 DoH 解析边缘 IP 并探测物理网卡源地址。
	var fallbackEdges []string
	var edgeBindIP string
	if needsEdgeDiscoveryFallback(runCtx) {
		fallbackEdges = resolveEdgeAddrsViaDoH(runCtx)
		if strings.TrimSpace(os.Getenv("TUNNEL_EDGE_BIND_ADDRESS")) == "" {
			edgeBindIP = detectDirectPhysicalBindIP(runCtx, fallbackEdges)
		}
	}
	metricsPort := pickLoopbackPort()
	args, _, cleanToken, err := m.buildArgs(cfg, targetURL, fallbackEdges, edgeBindIP, metricsPort)
	if err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(runCtx, binaryPath, args...)
	cmd.Env = buildCloudflaredEnv(os.Environ(), cleanToken)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open cloudflared stdout: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("open cloudflared stderr: %w", err)
	}

	process.Configure(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start cloudflared: %w", err)
	}
	ctrl, attachErr := process.Attach(cmd)
	if attachErr != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return nil, fmt.Errorf("attach cloudflared process controller: %w", attachErr)
	}

	child := &managedChild{
		cmd:         cmd,
		ctrl:        ctrl,
		metricsPort: metricsPort,
	}
	onConnected := func() {
		m.markConnected(done, 1)
	}
	onError := func(line string) {
		child.recordError(line)
		m.recordTransientError(done, line)
	}
	go m.scanOutput(stdoutPipe, urlCh, onConnected, onError)
	go m.scanOutput(stderrPipe, urlCh, onConnected, onError)
	return child, nil
}

// Stop 优雅停止当前运行的 cloudflared 守护循环与子进程并等待退出。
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
		case <-time.After(6 * time.Second):
			return errors.New("timed out stopping cloudflared tunnel")
		}
	}
	m.mu.Lock()
	m.status.Running = false
	m.status.Connected = false
	m.status.ReadyConnections = 0
	m.status.LastError = ""
	m.mu.Unlock()
	return nil
}

func (m *Manager) markConnected(done chan struct{}, readyCount int) {
	m.mu.Lock()
	if m.done == done {
		m.status.Connected = true
		if readyCount > m.status.ReadyConnections || readyCount > 0 {
			m.status.ReadyConnections = readyCount
		}
		m.status.LastError = ""
	}
	m.mu.Unlock()
}

func (m *Manager) markDisconnected(done chan struct{}, detail string) {
	m.mu.Lock()
	if m.done == done {
		m.status.Connected = false
		m.status.ReadyConnections = 0
		if strings.TrimSpace(detail) != "" {
			m.status.LastError = strings.TrimSpace(detail)
		}
	}
	m.mu.Unlock()
}

func (m *Manager) recordTransientError(done chan struct{}, detail string) {
	if strings.TrimSpace(detail) == "" {
		return
	}
	m.mu.Lock()
	if m.done == done && !m.status.Connected {
		m.status.LastError = strings.TrimSpace(detail)
	}
	m.mu.Unlock()
}

func (m *Manager) clearHandleIfCurrent(done chan struct{}, errText string) {
	m.mu.Lock()
	if m.done == done {
		m.status.Running = false
		m.status.Connected = false
		m.status.ReadyConnections = 0
		if strings.TrimSpace(errText) != "" {
			m.status.LastError = strings.TrimSpace(errText)
		}
		m.cancel = nil
		m.done = nil
	}
	m.mu.Unlock()
}

func (m *Manager) setError(mode config.TunnelMode, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Running = false
	m.status.Connected = false
	m.status.ReadyConnections = 0
	m.status.Mode = mode
	if err != nil {
		m.status.LastError = err.Error()
	}
}

func (m *Manager) buildArgs(cfg config.Config, targetURL string, fallbackEdges []string, edgeBindIP string, metricsPort int) ([]string, string, string, error) {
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
	if metricsPort > 0 {
		baseArgs = append(baseArgs, "--metrics", "127.0.0.1:"+strconv.Itoa(metricsPort))
	}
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

func pickLoopbackPort() int {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func newLoopbackProbeClient() *http.Client {
	return &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
}

func probeCloudflaredReady(ctx context.Context, client *http.Client, port int) (int, error) {
	return probeCloudflaredReadyURL(ctx, client, fmt.Sprintf("http://127.0.0.1:%d/ready", port))
}

func probeCloudflaredReadyURL(ctx context.Context, client *http.Client, endpoint string) (int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var payload struct {
		ReadyConnections int `json:"readyConnections"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK || payload.ReadyConnections <= 0 {
		return 0, nil
	}
	return payload.ReadyConnections, nil
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func isFatalTunnelError(line string) bool {
	lower := strings.ToLower(strings.TrimSpace(line))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "provided tunnel token is not valid") ||
		strings.Contains(lower, "named tunnel requires tunnel_token") ||
		strings.Contains(lower, "authentication error")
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
