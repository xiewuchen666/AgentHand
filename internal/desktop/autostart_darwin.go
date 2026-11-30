//go:build darwin

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
)

const macLaunchAgentLabel = "com.agenthand.desktop"

func macLaunchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", macLaunchAgentLabel+".plist"), nil
}

// IsAutoStartEnabled 检查 macOS LaunchAgent 是否存在。
func IsAutoStartEnabled() (bool, error) {
	plistPath, err := macLaunchAgentPath()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(plistPath)
	return err == nil, nil
}

// SetAutoStart 写入或移除 macOS 用户级 LaunchAgent 配置。
func SetAutoStart(enabled bool) error {
	plistPath, err := macLaunchAgentPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>--background</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
</dict>
</plist>
`, macLaunchAgentLabel, exePath)
	return os.WriteFile(plistPath, []byte(plist), 0o644)
}
