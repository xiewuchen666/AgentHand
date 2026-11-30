//go:build windows

package desktop

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	permShell32       = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW = permShell32.NewProc("ShellExecuteW")
)

// IsProcessElevated 检查当前 Windows 进程是否拥有管理员权限。
func IsProcessElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// GetPermissionSnapshot 返回 Windows 当前权限状态。
func GetPermissionSnapshot() PermissionSnapshot {
	return PermissionSnapshot{
		Platform:   "windows",
		IsElevated: IsProcessElevated(),
	}
}

// RelaunchWithAdminMode 切换 Windows 管理员权限并拉起新实例；返回 true 表示新实例已启动、当前实例应退出。
func RelaunchWithAdminMode(enableAdmin bool) (bool, error) {
	current := IsProcessElevated()
	if current == enableAdmin {
		return false, nil
	}
	exePath, err := os.Executable()
	if err != nil {
		return false, wrapUserError(err)
	}

	if enableAdmin {
		verb, _ := syscall.UTF16PtrFromString("runas")
		file, _ := syscall.UTF16PtrFromString(exePath)
		args, _ := syscall.UTF16PtrFromString("--relaunch")
		ret, _, callErr := procShellExecuteW.Call(
			0,
			uintptr(unsafe.Pointer(verb)),
			uintptr(unsafe.Pointer(file)),
			uintptr(unsafe.Pointer(args)),
			0,
			1, // SW_SHOWNORMAL
		)
		// ShellExecuteW 返回值 <= 32 表示调用失败或用户取消了 UAC 弹窗。
		if ret <= 32 {
			if errors.Is(callErr, syscall.Errno(1223)) {
				return false, errors.New("已取消管理员权限授权。")
			}
			return false, errors.New("请求管理员权限失败，请确认 UAC 提示已允许。")
		}
		return true, nil
	}

	// 从管理员权限降回普通用户权限：交由非提权桌面外壳 explorer.exe 启动新实例。
	if err := exec.Command("explorer.exe", exePath).Start(); err != nil {
		return false, errors.New("切换为普通权限启动失败，请手动退出后重新打开应用。")
	}
	return true, nil
}

// OpenSystemPermissionPane 在 Windows 下不适用。
func OpenSystemPermissionPane(_ string) error {
	return errors.New("当前系统为 Windows，请直接通过上方开关切换管理员运行权限。")
}
