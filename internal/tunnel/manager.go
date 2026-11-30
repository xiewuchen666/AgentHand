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

	targetURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
	args, expectedPublicURL, err := m.buildArgs(cfg, targetURL)
	if err != nil {
		m.setError(cfg.TunnelMode, err)
		return m.Status(), err
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	runCtx, cancel := context.WithCancel(parentCtx)
	cmd := exec.CommandContext(runCtx, binaryPath, args...)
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

	m.mu.Lock()
	m.cancel = cancel
	m.done = done
	m.status = Status{
		Running:         true,
		Mode:            cfg.TunnelMode,
		PublicURL:       expectedPublicURL,
		TargetURL:       targetURL,
		CloudflaredPath: binaryPath,
		StartedAt:       time.Now().UTC().Format(time.RFC3339),
	}
	m.mu.Unlock()

	go scanQuickURL(stdoutPipe, urlCh)
	go scanQuickURL(stderrPipe, urlCh)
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
			if waitErr != nil && runCtx.Err() == nil {
				m.status.LastError = waitErr.Error()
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
	m.mu.Unlock()
	return nil
}

func (m *Manager) setError(mode config.TunnelMode, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Running = false
	m.status.Mode = mode
	if err != nil {
		m.status.LastError = err.Error()
	}
}

func (m *Manager) buildArgs(cfg config.Config, targetURL string) ([]string, string, error) {
	tunnelDir := filepath.Join(m.homeDir, "tunnel")
	if err := os.MkdirAll(tunnelDir, 0o700); err != nil {
		return nil, "", fmt.Errorf("create tunnel dir: %w", err)
	}
	// 强制隔离 ~/.cloudflared/config.yml，避免用户本机其他隧道配置干扰 AgentHand。
	configPath := filepath.Join(tunnelDir, "cloudflared-isolated.yml")
	if err := os.WriteFile(configPath, []byte(isolatedCloudflaredConfig), 0o600); err != nil {
		return nil, "", fmt.Errorf("write isolated cloudflared config: %w", err)
	}

	baseArgs := []string{"--config", configPath, "tunnel", "--no-autoupdate"}
	switch cfg.TunnelMode {
	case config.TunnelModeQuick:
		return append(baseArgs, "--url", targetURL), "", nil
	case config.TunnelModeNamed:
		if strings.TrimSpace(cfg.TunnelToken) == "" {
			return nil, "", errors.New("named tunnel requires tunnel_token")
		}
		return append(baseArgs, "run", "--token", cfg.TunnelToken), cfg.TunnelPublicURL, nil
	default:
		return nil, "", fmt.Errorf("unsupported tunnel mode: %s", cfg.TunnelMode)
	}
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
