//go:build darwin

package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// IsProcessElevated 在 macOS 上检查是否为 root 权限。
func IsProcessElevated() bool {
	return os.Geteuid() == 0
}

// GetPermissionSnapshot 返回 macOS 所需系统隐私权限清单及标准目录访问检测状态。
func GetPermissionSnapshot() PermissionSnapshot {
	home, _ := os.UserHomeDir()
	items := []MacPermissionItem{
		{
			ID:          "full_disk",
			Title:       "完全磁盘访问权限",
			Description: "允许 AgentHand 无障碍读写受系统保护的目录与项目文件。",
			Status:      "manual",
			StatusLabel: "前往系统设置确认",
			SettingsKey: "Privacy_AllFiles",
		},
		checkMacDirPermission("desktop", "桌面文件夹（Desktop）", filepath.Join(home, "Desktop"), "Privacy_FilesAndFolders"),
		checkMacDirPermission("documents", "文稿文件夹（Documents）", filepath.Join(home, "Documents"), "Privacy_FilesAndFolders"),
		checkMacDirPermission("downloads", "下载文件夹（Downloads）", filepath.Join(home, "Downloads"), "Privacy_FilesAndFolders"),
		{
			ID:          "accessibility",
			Title:       "辅助功能（Accessibility）",
			Description: "用于键盘、鼠标及受系统保护的桌面界面自动化操作。",
			Status:      "manual",
			StatusLabel: "前往系统设置确认",
			SettingsKey: "Privacy_Accessibility",
		},
		{
			ID:          "screen_recording",
			Title:       "屏幕录制（Screen Recording）",
			Description: "用于屏幕截图与读取屏幕界面内容。",
			Status:      "manual",
			StatusLabel: "前往系统设置确认",
			SettingsKey: "Privacy_ScreenCapture",
		},
		{
			ID:          "automation",
			Title:       "自动化（System Events / Finder）",
			Description: "用于通过 Apple Events 与 Finder 及系统事件交互。",
			Status:      "manual",
			StatusLabel: "前往系统设置确认",
			SettingsKey: "Privacy_Automation",
		},
	}
	return PermissionSnapshot{
		Platform:   "darwin",
		IsElevated: IsProcessElevated(),
		MacItems:   items,
	}
}

func checkMacDirPermission(id, title, dirPath, pane string) MacPermissionItem {
	info, err := os.Stat(dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			return MacPermissionItem{
				ID: id, Title: title, Description: dirPath,
				Status: "missing", StatusLabel: "目录不存在", SettingsKey: pane,
			}
		}
		if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			return MacPermissionItem{
				ID: id, Title: title, Description: dirPath,
				Status: "denied", StatusLabel: "未授权", SettingsKey: pane,
			}
		}
	}
	if info == nil || !info.IsDir() {
		return MacPermissionItem{
			ID: id, Title: title, Description: dirPath,
			Status: "missing", StatusLabel: "目录不存在", SettingsKey: pane,
		}
	}
	if _, readErr := os.ReadDir(dirPath); readErr != nil {
		return MacPermissionItem{
			ID: id, Title: title, Description: dirPath,
			Status: "denied", StatusLabel: "未授权", SettingsKey: pane,
		}
	}
	return MacPermissionItem{
		ID: id, Title: title, Description: dirPath,
		Status: "granted", StatusLabel: "可访问", SettingsKey: pane,
	}
}

// RelaunchWithAdminMode 在 macOS 上不使用 UAC 提权模式。
func RelaunchWithAdminMode(_ bool) (bool, error) {
	return false, errors.New("macOS 请直接在下方隐私设置中授予对应系统权限。")
}

// OpenSystemPermissionPane 打开 macOS 系统设置的对应隐私与安全面板。
func OpenSystemPermissionPane(pane string) error {
	allowed := map[string]bool{
		"Privacy_AllFiles":        true,
		"Privacy_FilesAndFolders": true,
		"Privacy_Accessibility":   true,
		"Privacy_ScreenCapture":   true,
		"Privacy_Automation":      true,
	}
	if !allowed[pane] {
		return errors.New("不支持的系统权限设置页。")
	}
	target := "x-apple.systempreferences:com.apple.preference.security?" + pane
	return exec.Command("open", target).Start()
}
