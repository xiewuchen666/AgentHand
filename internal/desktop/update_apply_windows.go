//go:build windows

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const winCreateNoWindow = 0x08000000

func resolvePlatformReleaseAsset(version string) (string, bool) {
	if runtime.GOARCH != "amd64" {
		return "", false
	}
	return fmt.Sprintf("AgentHand-v%s-windows-amd64.zip", version), true
}

func validateAutoUpdateTarget() error {
	exePath, err := os.Executable()
	if err != nil {
		return wrapUserError(err)
	}
	installDir := filepath.Dir(exePath)
	if err := checkDirWritable(installDir); err != nil {
		return errors.New("当前安装目录没有写入权限，请先在「设置 → 权限」开启管理员模式，或点击「前往 GitHub」手动更新。")
	}
	return nil
}

func escapePowerShellSingleQuote(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func prepareAndScheduleUpdate(_ context.Context, archivePath, stageDir, workRoot string) error {
	exePath, err := os.Executable()
	if err != nil {
		return wrapUserError(err)
	}
	installDir := filepath.Dir(exePath)
	if err := checkDirWritable(installDir); err != nil {
		return errors.New("当前安装目录没有写入权限，请先在「设置 → 权限」开启管理员模式，或点击「前往 GitHub」手动更新。")
	}

	if err := extractZipSafe(archivePath, stageDir); err != nil {
		return err
	}

	newGUIPath := filepath.Join(stageDir, "AgentHand.exe")
	info, err := os.Stat(newGUIPath)
	if err != nil || info.IsDir() || info.Size() < 512*1024 {
		return errors.New("更新包内容校验失败：未找到有效的 AgentHand.exe。")
	}

	pid := os.Getpid()
	scriptPath := filepath.Join(workRoot, "apply-update.ps1")

	// 使用 UTF-8 BOM 写入脚本，保证 Windows PowerShell 5.1 正确解析中文路径。
	scriptContent := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$oldPid = %d
$targetExe = '%s'
$installDir = '%s'
$stageDir = '%s'
$workRoot = '%s'

# 1. 等待旧版本进程彻底退出，释放 exe 文件锁
for ($i = 0; $i -lt 100; $i++) {
    if (-not (Get-Process -Id $oldPid -ErrorAction SilentlyContinue)) {
        break
    }
    Start-Sleep -Milliseconds 200
}
Start-Sleep -Milliseconds 300

function Copy-WithRetry([string]$src, [string]$dst) {
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        try {
            Copy-Item -LiteralPath $src -Destination $dst -Force
            return $true
        } catch {
            Start-Sleep -Milliseconds 350
        }
    }
    return $false
}

# 2. 替换主程序及随包分发的 CLI / WSL Helper
$newGui = Join-Path $stageDir 'AgentHand.exe'
$copied = Copy-WithRetry $newGui $targetExe
if (-not $copied) {
    exit 1
}

foreach ($extra in @('agenthand-cli.exe', 'agenthand-admin-host.exe', 'agenthand-wsl-helper')) {
    $srcExtra = Join-Path $stageDir $extra
    if (Test-Path -LiteralPath $srcExtra) {
        $dstExtra = Join-Path $installDir $extra
        [void](Copy-WithRetry $srcExtra $dstExtra)
    }
}

# 3. 启动新版主程序（携带 --relaunch 给单实例锁留出缓冲时间）
Start-Process -FilePath $targetExe -ArgumentList '--relaunch' -WorkingDirectory $installDir

# 4. 清理临时解压与安装包目录
Start-Sleep -Seconds 2
Remove-Item -LiteralPath $workRoot -Recurse -Force -ErrorAction SilentlyContinue
`,
		pid,
		escapePowerShellSingleQuote(exePath),
		escapePowerShellSingleQuote(installDir),
		escapePowerShellSingleQuote(stageDir),
		escapePowerShellSingleQuote(workRoot),
	)

	bom := []byte{0xEF, 0xBB, 0xBF}
	if err := os.WriteFile(scriptPath, append(bom, []byte(scriptContent)...), 0o600); err != nil {
		return wrapUserError(err)
	}

	cmd := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-WindowStyle", "Hidden",
		"-File", scriptPath,
	)
	// Windows PowerShell can exit before running -File with DETACHED_PROCESS.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
	if err := cmd.Start(); err != nil {
		return errors.New("启动自动更新替换程序失败，请点击「前往 GitHub」手动更新。")
	}
	return nil
}
