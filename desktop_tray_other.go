//go:build !windows

package main

// startSystemTray 在 macOS 等平台上由原生 Dock / 应用菜单栏负责窗口唤起与退出。
func startSystemTray(_, _, _ func()) func() {
	return func() {}
}
