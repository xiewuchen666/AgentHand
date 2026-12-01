package desktop

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"agenthand/internal/buildinfo"
)

var githubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

const maxUpdatePackageBytes = 256 << 20 // 单个更新包上限 256 MB

// AppUpdateResult 描述通过 GitHub Releases 检测软件更新的结果。
type AppUpdateResult struct {
	HasUpdate      bool   `json:"has_update"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version,omitempty"`
	ReleaseURL     string `json:"release_url,omitempty"`
	DownloadURL    string `json:"download_url,omitempty"`
	AssetName      string `json:"asset_name,omitempty"`
	CanAutoUpdate  bool   `json:"can_auto_update"`
	Repo           string `json:"repo,omitempty"`
	Message        string `json:"message"`
}

// AppUpdateProgress 描述应用内自动更新的阶段与下载进度。
type AppUpdateProgress struct {
	Stage           string `json:"stage"`
	Percent         int    `json:"percent"`
	DownloadedBytes int64  `json:"downloaded_bytes,omitempty"`
	TotalBytes      int64  `json:"total_bytes,omitempty"`
	Message         string `json:"message"`
}

// AppUpdateInstallResult 描述应用内下载并启动热替换更新的执行结果。
type AppUpdateInstallResult struct {
	Started       bool   `json:"started"`
	TargetVersion string `json:"target_version,omitempty"`
	Message       string `json:"message"`
}

// CheckAppUpdate 查询内置官方 GitHub 仓库最新 Release 并对比当前版本号。
func (m *Manager) CheckAppUpdate(ctx context.Context) (AppUpdateResult, error) {
	repo := strings.TrimSpace(buildinfo.GitHubRepo)
	current := buildinfo.Version
	if repo == "" {
		return AppUpdateResult{
			CurrentVersion: current,
			Message:        "当前为本地开发构建，发布至 GitHub 仓库后将自动启用更新检测。",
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
	assetName, canAuto := resolvePlatformReleaseAsset(latestClean)
	downloadURL := ""
	if canAuto && assetName != "" {
		downloadURL = fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, latestTag, assetName)
	}

	currentClean := strings.TrimPrefix(current, "v")
	hasUpdate := compareVersionSegments(latestClean, currentClean) > 0
	if hasUpdate {
		msg := fmt.Sprintf("发现新版本 v%s（当前 v%s），可点击「立即更新」自动下载并重启升级。", latestClean, currentClean)
		if !canAuto {
			msg = fmt.Sprintf("发现新版本 v%s（当前 v%s），可前往 GitHub 下载更新。", latestClean, currentClean)
		}
		return AppUpdateResult{
			HasUpdate:      true,
			CurrentVersion: currentClean,
			LatestVersion:  latestClean,
			ReleaseURL:     releaseURL,
			DownloadURL:    downloadURL,
			AssetName:      assetName,
			CanAutoUpdate:  canAuto,
			Repo:           repo,
			Message:        msg,
		}, nil
	}
	return AppUpdateResult{
		HasUpdate:      false,
		CurrentVersion: currentClean,
		LatestVersion:  latestClean,
		ReleaseURL:     releaseURL,
		DownloadURL:    downloadURL,
		AssetName:      assetName,
		CanAutoUpdate:  canAuto,
		Repo:           repo,
		Message:        fmt.Sprintf("当前已是最新版本（v%s）。", currentClean),
	}, nil
}

// DownloadAndInstallUpdate 自动下载最新 Release 更新包、校验 SHA-256 并启动平台热替换安装器。
func (m *Manager) DownloadAndInstallUpdate(ctx context.Context, onProgress func(AppUpdateProgress)) (AppUpdateInstallResult, error) {
	emit := func(p AppUpdateProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	emit(AppUpdateProgress{
		Stage:   "checking",
		Percent: 0,
		Message: "正在检查最新版本...",
	})

	checkRes, err := m.CheckAppUpdate(ctx)
	if err != nil {
		return AppUpdateInstallResult{}, err
	}
	if !checkRes.HasUpdate {
		return AppUpdateInstallResult{
			Started:       false,
			TargetVersion: checkRes.CurrentVersion,
			Message:       checkRes.Message,
		}, nil
	}
	if !checkRes.CanAutoUpdate || checkRes.DownloadURL == "" || checkRes.AssetName == "" {
		return AppUpdateInstallResult{}, errors.New("当前系统暂不支持应用内自动更新，请点击「前往 GitHub」手动下载。")
	}

	// 下载前先校验当前安装位置是否支持覆盖替换，避免白白下载完再报错。
	if err := validateAutoUpdateTarget(); err != nil {
		return AppUpdateInstallResult{}, err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	dlCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()

	m.mu.RLock()
	homeDir := m.cfg.AgentHandHome
	m.mu.RUnlock()

	randSuffix, _ := generateRandomHex(4)
	if randSuffix == "" {
		randSuffix = fmt.Sprintf("%d", time.Now().Unix())
	}
	workRoot := filepath.Join(homeDir, "updates", fmt.Sprintf("v%s-%s", checkRes.LatestVersion, randSuffix))
	if err := os.MkdirAll(workRoot, 0o700); err != nil {
		return AppUpdateInstallResult{}, wrapUserError(err)
	}
	cleanupWorkRoot := true
	defer func() {
		if cleanupWorkRoot {
			_ = os.RemoveAll(workRoot)
		}
	}()

	archivePath := filepath.Join(workRoot, checkRes.AssetName)
	emit(AppUpdateProgress{
		Stage:   "downloading",
		Percent: 5,
		Message: fmt.Sprintf("正在下载 v%s 更新包...", checkRes.LatestVersion),
	})

	if err := downloadFileWithProgress(dlCtx, checkRes.DownloadURL, archivePath, func(downloaded, total int64) {
		pct := 5
		if total > 0 {
			pct = 5 + int((downloaded*70)/total)
			if pct > 75 {
				pct = 75
			}
		}
		msg := fmt.Sprintf("正在下载 v%s 更新包（%s）...", checkRes.LatestVersion, formatUpdateSize(downloaded))
		if total > 0 {
			msg = fmt.Sprintf("正在下载 v%s 更新包（%s / %s）...", checkRes.LatestVersion, formatUpdateSize(downloaded), formatUpdateSize(total))
		}
		emit(AppUpdateProgress{
			Stage:           "downloading",
			Percent:         pct,
			DownloadedBytes: downloaded,
			TotalBytes:      total,
			Message:         msg,
		})
	}); err != nil {
		return AppUpdateInstallResult{}, err
	}

	emit(AppUpdateProgress{
		Stage:   "verifying",
		Percent: 80,
		Message: "正在校验更新包完整性（SHA-256）...",
	})

	checksumURL := fmt.Sprintf(
		"https://github.com/%s/releases/download/v%s/SHA256SUMS.txt",
		checkRes.Repo,
		checkRes.LatestVersion,
	)
	if err := verifyArchiveWithReleaseChecksums(dlCtx, checksumURL, checkRes.AssetName, archivePath); err != nil {
		return AppUpdateInstallResult{}, err
	}

	emit(AppUpdateProgress{
		Stage:   "extracting",
		Percent: 88,
		Message: "正在解压并准备替换程序...",
	})

	stageDir := filepath.Join(workRoot, "stage")
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return AppUpdateInstallResult{}, wrapUserError(err)
	}

	if err := prepareAndScheduleUpdate(dlCtx, archivePath, stageDir, workRoot); err != nil {
		return AppUpdateInstallResult{}, err
	}

	// 独立替换脚本已成功拉起，保留工作目录交由脚本完成覆盖后自行清理。
	cleanupWorkRoot = false
	emit(AppUpdateProgress{
		Stage:   "installing",
		Percent: 100,
		Message: fmt.Sprintf("v%s 已就绪，正在退出并自动重启更新...", checkRes.LatestVersion),
	})

	return AppUpdateInstallResult{
		Started:       true,
		TargetVersion: checkRes.LatestVersion,
		Message:       fmt.Sprintf("已下载 v%s 并启动自动更新，应用即将重启完成升级。", checkRes.LatestVersion),
	}, nil
}

func downloadFileWithProgress(ctx context.Context, rawURL, destPath string, onChunk func(downloaded, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return wrapUserError(err)
	}
	client := &http.Client{Timeout: 8 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("下载更新包失败，请检查网络连接或代理设置后重试。")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return errors.New("该版本的安装包正在构建发布中，请稍等几分钟后再试。")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新包失败（HTTP %d），请稍后重试。", resp.StatusCode)
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return wrapUserError(err)
	}
	defer out.Close()

	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	lastEmit := time.Time{}

	limited := io.LimitReader(resp.Body, maxUpdatePackageBytes+1)
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			downloaded += int64(n)
			if downloaded > maxUpdatePackageBytes {
				return errors.New("更新包体积超出安全上限，已取消下载。")
			}
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return errors.New("写入更新包失败，请检查磁盘剩余空间。")
			}
			now := time.Now()
			if onChunk != nil && (lastEmit.IsZero() || now.Sub(lastEmit) >= 180*time.Millisecond) {
				lastEmit = now
				onChunk(downloaded, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return errors.New("下载更新包过程中网络中断，请重试。")
		}
	}
	if onChunk != nil {
		onChunk(downloaded, total)
	}
	if downloaded == 0 {
		return errors.New("下载到的更新包为空，请稍后重试。")
	}
	return nil
}

func verifyArchiveWithReleaseChecksums(ctx context.Context, checksumURL, assetName, archivePath string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return wrapUserError(err)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("获取更新包 SHA-256 校验文件失败，为保障安全已终止更新。")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("无法获取更新包 SHA-256 校验文件（HTTP %d），请稍后重试。", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return errors.New("读取 SHA-256 校验文件失败，请重试。")
	}
	sums := parseSHA256Sums(string(body))
	expected, ok := sums[assetName]
	if !ok || expected == "" {
		return fmt.Errorf("校验文件中未找到 %s 的 SHA-256 记录，已取消安装。", assetName)
	}
	return verifyFileSHA256(archivePath, expected)
}

func parseSHA256Sums(content string) map[string]string {
	result := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[len(fields)-1]), "*")
		name = filepath.Base(name)
		if len(sum) == 64 && name != "" {
			result[name] = sum
		}
	}
	return result
}

func verifyFileSHA256(filePath, expectedHex string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return wrapUserError(err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return errors.New("计算更新包校验和失败，请重试。")
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, strings.TrimSpace(expectedHex)) {
		return errors.New("更新包完整性校验（SHA-256）不匹配，可能下载受损，请重试。")
	}
	return nil
}

// extractZipSafe 使用 Go 标准库安全解压 ZIP 并防范路径穿越（ZipSlip）。
func extractZipSafe(zipPath, destDir string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("解压更新包失败：压缩包格式无效或已损坏。")
	}
	defer reader.Close()

	cleanDest := filepath.Clean(destDir)
	prefix := cleanDest + string(os.PathSeparator)

	for _, entry := range reader.File {
		targetPath := filepath.Clean(filepath.Join(cleanDest, entry.Name))
		if targetPath != cleanDest && !strings.HasPrefix(targetPath, prefix) {
			return errors.New("更新包包含非法路径，已中止解压。")
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return wrapUserError(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return wrapUserError(err)
		}
		rc, err := entry.Open()
		if err != nil {
			return wrapUserError(err)
		}
		mode := entry.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
		if err != nil {
			_ = rc.Close()
			return wrapUserError(err)
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, maxUpdatePackageBytes))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return wrapUserError(copyErr)
		}
	}
	return nil
}

func checkDirWritable(dir string) error {
	probe := filepath.Join(dir, fmt.Sprintf(".agenthand-write-probe-%d", time.Now().UnixNano()))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return nil
}

func formatUpdateSize(bytes int64) string {
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.0f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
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
