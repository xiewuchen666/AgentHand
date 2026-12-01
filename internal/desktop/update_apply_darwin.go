//go:build darwin

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func resolvePlatformReleaseAsset(version string) (string, bool) {
	return fmt.Sprintf("AgentHand-v%s-macos-universal.zip", version), true
}

func resolveCurrentAppBundlePath() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", wrapUserError(err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	// 标准 macOS .app 路径为 /Applications/AgentHand.app/Contents/MacOS/AgentHand
	marker := string(os.PathSeparator) + "Contents" + string(os.PathSeparator) + "MacOS" + string(os.PathSeparator)
	idx := strings.Index(exePath, marker)
	if idx < 0 {
		return "", errors.New("当前并非从 AgentHand.app 应用程序包启动，无法原地替换，请前往 GitHub 下载最新 .dmg 安装。")
	}
	bundlePath := exePath[:idx]
	if !strings.HasSuffix(bundlePath, ".app") {
		return "", errors.New("无法识别当前 .app 应用包路径，请前往 GitHub 下载最新 .dmg 安装。")
	}
	return bundlePath, nil
}

func validateAutoUpdateTarget() error {
	bundlePath, err := resolveCurrentAppBundlePath()
	if err != nil {
		return err
	}
	parentDir := filepath.Dir(bundlePath)
	if err := checkDirWritable(parentDir); err != nil {
		return errors.New("当前应用所在目录没有写入权限，请前往 GitHub 下载 .dmg 手动覆盖安装。")
	}
	return nil
}

func escapeShellSingleQuote(value string) string {
	return strings.ReplaceAll(value, "'", `'\''`)
}

func prepareAndScheduleUpdate(ctx context.Context, archivePath, stageDir, workRoot string) error {
	bundlePath, err := resolveCurrentAppBundlePath()
	if err != nil {
		return err
	}
	parentDir := filepath.Dir(bundlePath)
	if err := checkDirWritable(parentDir); err != nil {
		return errors.New("当前应用所在目录没有写入权限，请前往 GitHub 下载 .dmg 手动覆盖安装。")
	}

	// 使用 macOS 原生 ditto 解压，完整保留 .app 符号链接、资源分支与代码签名。
	extractCmd := exec.CommandContext(ctx, "ditto", "-x", "-k", archivePath, stageDir)
	if out, extractErr := extractCmd.CombinedOutput(); extractErr != nil {
		return fmt.Errorf("解压 macOS 更新包失败：%s", strings.TrimSpace(string(out)))
	}

	newAppPath := filepath.Join(stageDir, "AgentHand.app")
	if info, statErr := os.Stat(filepath.Join(newAppPath, "Contents", "MacOS")); statErr != nil || !info.IsDir() {
		return errors.New("更新包内容校验失败：未找到有效的 AgentHand.app。")
	}

	pid := os.Getpid()
	scriptPath := filepath.Join(workRoot, "apply-update.sh")
	backupPath := fmt.Sprintf("%s.backup.%d", bundlePath, pid)

	scriptContent := fmt.Sprintf(`#!/bin/sh
set -eu
OLD_PID=%d
TARGET_APP='%s'
BACKUP_APP='%s'
NEW_APP='%s'
WORK_ROOT='%s'

i=0
while [ $i -lt 100 ]; do
  if ! kill -0 "$OLD_PID" 2>/dev/null; then
    break
  fi
  sleep 0.2
  i=$((i + 1))
done
sleep 0.3

rm -rf "$BACKUP_APP"
mv "$TARGET_APP" "$BACKUP_APP"
if ! mv "$NEW_APP" "$TARGET_APP"; then
  mv "$BACKUP_APP" "$TARGET_APP" || true
  exit 1
fi
rm -rf "$BACKUP_APP"

xattr -dr com.apple.quarantine "$TARGET_APP" 2>/dev/null || true
open -n "$TARGET_APP" --args --relaunch

sleep 2
rm -rf "$WORK_ROOT"
`,
		pid,
		escapeShellSingleQuote(bundlePath),
		escapeShellSingleQuote(backupPath),
		escapeShellSingleQuote(newAppPath),
		escapeShellSingleQuote(workRoot),
	)

	if err := os.WriteFile(scriptPath, []byte(scriptContent), 0o700); err != nil {
		return wrapUserError(err)
	}

	cmd := exec.Command("/bin/sh", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return errors.New("启动自动更新安装脚本失败，请前往 GitHub 下载 .dmg 手动更新。")
	}
	return nil
}
