package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"agenthand/internal/buildinfo"
)

var githubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// AppUpdateResult 描述通过 GitHub Releases 检测软件更新的结果。
type AppUpdateResult struct {
	HasUpdate      bool   `json:"has_update"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version,omitempty"`
	ReleaseURL     string `json:"release_url,omitempty"`
	Repo           string `json:"repo,omitempty"`
	Message        string `json:"message"`
}

// CheckAppUpdate 查询配置的 GitHub 仓库最新 Release 并对比当前版本号。
func (m *Manager) CheckAppUpdate(ctx context.Context) (AppUpdateResult, error) {
	m.mu.RLock()
	repo := strings.TrimSpace(m.cfg.UpdateRepo)
	m.mu.RUnlock()

	if repo == "" {
		repo = strings.TrimSpace(buildinfo.GitHubRepo)
	}
	current := buildinfo.Version
	if repo == "" {
		return AppUpdateResult{
			CurrentVersion: current,
			Message:        "尚未配置 GitHub 更新仓库，请先在下方填写仓库名（格式如 owner/AgentHand）。",
		}, nil
	}
	repo = strings.TrimPrefix(repo, "https://github.com/")
	repo = strings.TrimPrefix(repo, "http://github.com/")
	repo = strings.Trim(repo, "/")
	if !githubRepoPattern.MatchString(repo) {
		return AppUpdateResult{CurrentVersion: current, Repo: repo}, errors.New("GitHub 仓库格式无效，请使用 owner/repo 格式（例如 yourname/AgentHand）。")
	}

	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	latestEndpoint := fmt.Sprintf("https://github.com/%s/releases/latest", repo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, latestEndpoint, nil)
	if err != nil {
		return AppUpdateResult{CurrentVersion: current, Repo: repo}, wrapUserError(err)
	}
	client := &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return AppUpdateResult{CurrentVersion: current, Repo: repo}, errors.New("连接 GitHub 检测更新失败，请检查网络连接或代理设置。")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return AppUpdateResult{
			CurrentVersion: current,
			Repo:           repo,
			ReleaseURL:     fmt.Sprintf("https://github.com/%s/releases", repo),
			Message:        fmt.Sprintf("仓库 %s 暂未发布正式 Release。", repo),
		}, nil
	}

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	idx := strings.LastIndex(loc, "/tag/")
	if idx < 0 {
		return AppUpdateResult{
			CurrentVersion: current,
			Repo:           repo,
			ReleaseURL:     fmt.Sprintf("https://github.com/%s/releases", repo),
			Message:        fmt.Sprintf("仓库 %s 暂无可检测的 Release 版本。", repo),
		}, nil
	}
	latestTag := strings.TrimSpace(loc[idx+len("/tag/"):])
	latestClean := strings.TrimPrefix(latestTag, "v")
	releaseURL := fmt.Sprintf("https://github.com/%s/releases/tag/%s", repo, latestTag)

	hasUpdate := compareVersionSegments(latestClean, current) > 0
	if hasUpdate {
		return AppUpdateResult{
			HasUpdate:      true,
			CurrentVersion: current,
			LatestVersion:  latestClean,
			ReleaseURL:     releaseURL,
			Repo:           repo,
			Message:        fmt.Sprintf("发现新版本 v%s（当前 %s），可前往 GitHub 下载更新。", latestClean, current),
		}, nil
	}
	return AppUpdateResult{
		HasUpdate:      false,
		CurrentVersion: current,
		LatestVersion:  latestClean,
		ReleaseURL:     releaseURL,
		Repo:           repo,
		Message:        fmt.Sprintf("当前已是最新版本（%s）。", current),
	}, nil
}

// OpenExternalURL 使用系统默认浏览器打开 HTTPS 链接。
func OpenExternalURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(trimmed, "https://") && !strings.HasPrefix(trimmed, "http://") {
		return errors.New("仅允许打开 http/https 链接。")
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", trimmed).Start()
	case "darwin":
		return exec.Command("open", trimmed).Start()
	default:
		return exec.Command("xdg-open", trimmed).Start()
	}
}
