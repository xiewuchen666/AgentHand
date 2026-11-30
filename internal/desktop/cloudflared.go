package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"agenthand/internal/process"
	"agenthand/internal/tunnel"
)

var cloudflaredVersionPattern = regexp.MustCompile(`version\s+([0-9]+\.[0-9]+\.[0-9]+)`)

// CloudflaredInfo 描述本机 cloudflared 组件的安装与版本状态。
type CloudflaredInfo struct {
	Installed bool   `json:"installed"`
	Managed   bool   `json:"managed"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
}

// EndpointTestResult 描述公网 MCP 入口连通性测试结果。
type EndpointTestResult struct {
	OK         bool   `json:"ok"`
	StatusCode int    `json:"status_code,omitempty"`
	LatencyMS  int64  `json:"latency_ms"`
	Message    string `json:"message"`
}

// CloudflaredUpdateResult 描述检查并更新 cloudflared 的结果。
type CloudflaredUpdateResult struct {
	Info           CloudflaredInfo `json:"info"`
	LatestVersion  string          `json:"latest_version,omitempty"`
	Updated        bool            `json:"updated"`
	Message        string          `json:"message"`
}

func managedCloudflaredPath(homeDir string) string {
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name = "cloudflared.exe"
	}
	return filepath.Join(homeDir, "bin", name)
}

// InspectCloudflared 检测 cloudflared 是否可用并提取版本号。
func InspectCloudflared(configuredPath, homeDir string) CloudflaredInfo {
	binPath, err := tunnel.ResolveBinary(configuredPath, homeDir)
	if err != nil || strings.TrimSpace(binPath) == "" {
		return CloudflaredInfo{Installed: false}
	}
	managedPath := managedCloudflaredPath(homeDir)
	managed := strings.EqualFold(filepath.Clean(binPath), filepath.Clean(managedPath))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, "--version")
	process.Configure(cmd)
	out, _ := cmd.CombinedOutput()
	version := ""
	if m := cloudflaredVersionPattern.FindStringSubmatch(string(out)); len(m) == 2 {
		version = m[1]
	}
	return CloudflaredInfo{
		Installed: true,
		Managed:   managed,
		Path:      binPath,
		Version:   version,
	}
}

// InstallCloudflared 从 Cloudflare 官方 GitHub Releases 下载对应平台可执行文件至 ~/.agenthand/bin。
func InstallCloudflared(ctx context.Context, homeDir string) (CloudflaredInfo, error) {
	downloadURL, isArchive, err := cloudflaredDownloadURL()
	if err != nil {
		return CloudflaredInfo{}, wrapUserError(err)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	dlCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return CloudflaredInfo{}, wrapUserError(err)
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return CloudflaredInfo{}, errors.New("下载 cloudflared 失败，请检查当前网络连接或代理设置。")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CloudflaredInfo{}, fmt.Errorf("下载 cloudflared 失败（HTTP %d）。", resp.StatusCode)
	}

	targetPath := managedCloudflaredPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return CloudflaredInfo{}, wrapUserError(err)
	}

	// macOS 官方发布包为 .tgz，Windows 为直接可执行 .exe。
	if isArchive {
		tmpArchive := targetPath + ".tgz"
		f, err := os.OpenFile(tmpArchive, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return CloudflaredInfo{}, wrapUserError(err)
		}
		_, copyErr := io.Copy(f, io.LimitReader(resp.Body, 128<<20))
		_ = f.Close()
		defer os.Remove(tmpArchive)
		if copyErr != nil {
			return CloudflaredInfo{}, errors.New("保存 cloudflared 安装包失败，请重试。")
		}
		extractCmd := exec.CommandContext(dlCtx, "tar", "-xzf", tmpArchive, "-C", filepath.Dir(targetPath))
		if out, extractErr := extractCmd.CombinedOutput(); extractErr != nil {
			return CloudflaredInfo{}, fmt.Errorf("解压 cloudflared 失败：%s", strings.TrimSpace(string(out)))
		}
		_ = os.Chmod(targetPath, 0o755)
	} else {
		tmpPath := targetPath + ".tmp"
		f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
		if err != nil {
			return CloudflaredInfo{}, wrapUserError(err)
		}
		_, copyErr := io.Copy(f, io.LimitReader(resp.Body, 128<<20))
		_ = f.Close()
		if copyErr != nil {
			_ = os.Remove(tmpPath)
			return CloudflaredInfo{}, errors.New("写入 cloudflared 文件失败，请检查磁盘空间后重试。")
		}
		if err := os.Rename(tmpPath, targetPath); err != nil {
			_ = os.Remove(tmpPath)
			return CloudflaredInfo{}, wrapUserError(err)
		}
	}

	info := InspectCloudflared("", homeDir)
	if !info.Installed {
		return info, errors.New("cloudflared 已下载但校验未通过，请重试。")
	}
	return info, nil
}

// UninstallCloudflared 仅移除 ~/.agenthand/bin 下由 AgentHand 托管安装的 cloudflared。
func UninstallCloudflared(homeDir string) error {
	targetPath := managedCloudflaredPath(homeDir)
	if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
		return errors.New("卸载 cloudflared 失败，请先停止正在运行的隧道后重试。")
	}
	return nil
}

// FetchLatestCloudflaredVersion 通过 GitHub Release 重定向提取最新版本号，避免匿名 API 限流。
func FetchLatestCloudflaredVersion(ctx context.Context) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, "https://github.com/cloudflare/cloudflared/releases/latest", nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("检查 cloudflared 最新版本失败，请检查网络连接。")
	}
	defer resp.Body.Close()

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if idx := strings.LastIndex(loc, "/tag/"); idx >= 0 {
		tag := strings.TrimPrefix(strings.TrimSpace(loc[idx+len("/tag/"):]), "v")
		if tag != "" {
			return tag, nil
		}
	}
	return "", errors.New("无法解析 cloudflared 最新版本号，请稍后重试。")
}

// compareVersionSegments 按点分数字比较版本号，a > b 返回 1，a < b 返回 -1，相等返回 0。
func compareVersionSegments(a, b string) int {
	clean := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if idx := strings.IndexAny(v, "-+"); idx >= 0 {
			v = v[:idx]
		}
		parts := strings.Split(v, ".")
		nums := make([]int, len(parts))
		for i, p := range parts {
			n := 0
			for _, ch := range p {
				if ch >= '0' && ch <= '9' {
					n = n*10 + int(ch-'0')
				} else {
					break
				}
			}
			nums[i] = n
		}
		return nums
	}
	va, vb := clean(a), clean(b)
	maxLen := len(va)
	if len(vb) > maxLen {
		maxLen = len(vb)
	}
	for i := 0; i < maxLen; i++ {
		na, nb := 0, 0
		if i < len(va) {
			na = va[i]
		}
		if i < len(vb) {
			nb = vb[i]
		}
		if na > nb {
			return 1
		}
		if na < nb {
			return -1
		}
	}
	return 0
}

func cloudflaredDownloadURL() (string, bool, error) {
	const base = "https://github.com/cloudflare/cloudflared/releases/latest/download/"
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "arm64" {
			return base + "cloudflared-windows-amd64.exe", false, nil
		}
		return base + "cloudflared-windows-amd64.exe", false, nil
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return base + "cloudflared-darwin-arm64.tgz", true, nil
		}
		return base + "cloudflared-darwin-amd64.tgz", true, nil
	default:
		return "", false, fmt.Errorf("当前系统 %s/%s 请手动安装 cloudflared", runtime.GOOS, runtime.GOARCH)
	}
}

// TestPublicEndpoint 向目标公网地址的 /healthz 发起真实请求，验证公网入口是否畅通。
func TestPublicEndpoint(ctx context.Context, rawURL string) EndpointTestResult {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return EndpointTestResult{OK: false, Message: "当前尚未配置或启动公网地址。"}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return EndpointTestResult{OK: false, Message: "公网地址格式无效，请检查是否以 https:// 开头。"}
	}
	healthURL := fmt.Sprintf("%s://%s/healthz", parsed.Scheme, parsed.Host)

	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, healthURL, nil)
	if err != nil {
		return EndpointTestResult{OK: false, Message: "构建测试请求失败。"}
	}

	startedAt := time.Now()
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	latency := time.Since(startedAt).Milliseconds()
	if err != nil {
		return EndpointTestResult{
			OK:        false,
			LatencyMS: latency,
			Message:   "公网地址无法连通，请确认隧道正在运行、域名已解析且网络畅通。",
		}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusOK && strings.Contains(string(body), `"agenthand"`) {
		return EndpointTestResult{
			OK:         true,
			StatusCode: resp.StatusCode,
			LatencyMS:  latency,
			Message:    fmt.Sprintf("公网连接正常（HTTP 200 · %d ms）", latency),
		}
	}
	return EndpointTestResult{
		OK:         false,
		StatusCode: resp.StatusCode,
		LatencyMS:  latency,
		Message:    fmt.Sprintf("已收到响应但未通过健康检查（HTTP %d · %d ms）", resp.StatusCode, latency),
	}
}

func generateRandomHex(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// GenerateOAuthPassword 生成 16 字符高熵 OAuth 登录密码。
func GenerateOAuthPassword() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	out := make([]byte, 16)
	for i, b := range raw {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}
