//go:build windows

package desktop

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	windowsRunValName = "AgentHand"
)

// IsAutoStartEnabled 检查当前用户登录自启是否已启用。
func IsAutoStartEnabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, windowsRunKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()
	val, _, err := key.GetStringValue(windowsRunValName)
	if err != nil {
		return false, nil
	}
	return strings.TrimSpace(val) != "", nil
}

// SetAutoStart 配置或移除当前用户的 Windows 登录自启项（无需管理员权限）。
func SetAutoStart(enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open startup registry key: %w", err)
	}
	defer key.Close()

	if !enabled {
		err = key.DeleteValue(windowsRunValName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	return key.SetStringValue(windowsRunValName, fmt.Sprintf(`"%s" --background`, exePath))
}
