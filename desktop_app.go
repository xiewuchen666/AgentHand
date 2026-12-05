package main

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"agenthand/internal/config"
	"agenthand/internal/desktop"
	"agenthand/internal/tunnel"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// DesktopApp 是暴露给 React 前端的 Wails Bindings 宿主对象。
type DesktopApp struct {
	ctx            context.Context
	manager        *desktop.Manager
	quitting       atomic.Bool
	stopTray       func()
	stopAdminWatch context.CancelFunc
	background     bool
}

// NewDesktopApp 初始化内嵌桌面服务管理器。
func NewDesktopApp(background bool) (*DesktopApp, error) {
	mgr, err := desktop.NewManager()
	if err != nil {
		return nil, err
	}
	return &DesktopApp{
		manager:    mgr,
		background: background,
	}, nil
}

func (a *DesktopApp) startup(ctx context.Context) {
	a.ctx = ctx
	watchCtx, stopAdminWatch := context.WithCancel(ctx)
	a.stopAdminWatch = stopAdminWatch
	go desktop.WatchAdminMode(watchCtx)
	// 首次运行默认开启开机自启（后续由用户在设置中自行开关，不再覆盖用户选择）。
	go a.manager.EnsureDefaultAutoStart()
	// 仅在用户已确认过连接方式后才在启动时自动拉起服务；全新安装保持待配置状态等待用户选择。
	if a.manager.ShouldAutoStartRuntime() {
		go func() {
			if err := a.manager.Start(ctx); err != nil {
				slog.Error("auto-start embedded AgentHand runtime failed", "error", err)
			}
		}()
	}
	a.stopTray = startSystemTray(
		a.background,
		func() { a.ShowWindow() },
		func() { _, _ = a.RestartService() },
		func() { a.QuitApp() },
	)
}

func (a *DesktopApp) beforeClose(ctx context.Context) (prevent bool) {
	// 仅在点击「退出应用」时真正退出；点击窗口右上角关闭时最小化到系统托盘保持 MCP 服务在线。
	if a.quitting.Load() {
		return false
	}
	wailsruntime.WindowHide(ctx)
	return true
}

func (a *DesktopApp) shutdown(_ context.Context) {
	if a.stopAdminWatch != nil {
		a.stopAdminWatch()
	}
	if a.stopTray != nil {
		a.stopTray()
	}
	if err := a.manager.Stop(); err != nil {
		slog.Warn("shutdown embedded runtime returned error", "error", err)
	}
}

// ShowWindow 显示并置顶主窗口（供托盘/状态栏与单实例二次唤醒调用）。
func (a *DesktopApp) ShowWindow() {
	if a.ctx == nil {
		return
	}
	activateNativeWindow()
	wailsruntime.WindowUnminimise(a.ctx)
	wailsruntime.WindowShow(a.ctx)
}

// QuitApp 彻底退出桌面应用并优雅停止后台服务。
func (a *DesktopApp) QuitApp() {
	a.quitting.Store(true)
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// GetSnapshot 返回当前运行状态、连接地址、配置与能力概览快照。
func (a *DesktopApp) GetSnapshot() desktop.Snapshot {
	return a.manager.Snapshot()
}

// GetAnalytics 返回实时工具调用统计与 Go 进程资源指标。
func (a *DesktopApp) GetAnalytics() map[string]any {
	return a.manager.Analytics()
}

// StartService 启动内嵌 MCP Core 服务。
func (a *DesktopApp) StartService() (desktop.Snapshot, error) {
	err := a.manager.Start(a.ctx)
	return a.manager.Snapshot(), err
}

// StopService 停止内嵌 MCP Core 与 Cloudflare Tunnel。
func (a *DesktopApp) StopService() (desktop.Snapshot, error) {
	err := a.manager.Stop()
	return a.manager.Snapshot(), err
}

// RestartService 重启内嵌服务。
func (a *DesktopApp) RestartService() (desktop.Snapshot, error) {
	err := a.manager.Restart(a.ctx)
	return a.manager.Snapshot(), err
}

// SaveAndApplyConfig 持久化配置并在服务运行时自动热重启生效。
func (a *DesktopApp) SaveAndApplyConfig(cfg config.Config) (desktop.Snapshot, error) {
	return a.manager.SaveAndApplyConfig(a.ctx, cfg)
}

// StartTunnel 启动 Cloudflare Quick 或 Named Tunnel。
func (a *DesktopApp) StartTunnel(mode, token, publicURL string) (tunnel.Status, error) {
	return a.manager.StartTunnel(a.ctx, mode, token, publicURL)
}

// StopTunnel 停止当前运行的 Cloudflare Tunnel。
func (a *DesktopApp) StopTunnel() (tunnel.Status, error) {
	return a.manager.StopTunnel()
}

// GenerateAuthToken 生成随机高熵 Bearer Token。
func (a *DesktopApp) GenerateAuthToken() (string, error) {
	return desktop.GenerateAuthToken()
}

// RegenerateCredential 重新生成认证令牌（token）或 OAuth 密码（oauth_password）。
func (a *DesktopApp) RegenerateCredential(kind string) (desktop.Snapshot, error) {
	return a.manager.RegenerateCredential(a.ctx, kind)
}

// RefreshCloudflared 重新探测本机 cloudflared 状态与版本。
func (a *DesktopApp) RefreshCloudflared() desktop.CloudflaredInfo {
	return a.manager.RefreshCloudflared()
}

// CheckAndUpdateCloudflared 检测 Cloudflare Tunnel 新版本并自动下载更新。
func (a *DesktopApp) CheckAndUpdateCloudflared() (desktop.CloudflaredUpdateResult, error) {
	return a.manager.CheckAndUpdateCloudflared(a.ctx)
}

// InstallCloudflared 下载并安装 cloudflared 组件至 ~/.agenthand/bin。
func (a *DesktopApp) InstallCloudflared() (desktop.CloudflaredInfo, error) {
	return a.manager.InstallCloudflaredComponent(a.ctx)
}

// UninstallCloudflared 卸载由 AgentHand 托管安装的 cloudflared 组件。
func (a *DesktopApp) UninstallCloudflared() (desktop.CloudflaredInfo, error) {
	return a.manager.UninstallCloudflaredComponent()
}

// TestPublicEndpoint 探测公网入口健康检查并返回延迟与中文状态。
func (a *DesktopApp) TestPublicEndpoint(rawURL string) desktop.EndpointTestResult {
	return a.manager.TestPublicEndpoint(a.ctx, rawURL)
}

// SetAutoStart 开启或关闭系统登录自动启动。
func (a *DesktopApp) SetAutoStart(enabled bool) (bool, error) {
	if err := desktop.SetAutoStart(enabled); err != nil {
		return false, err
	}
	return desktop.IsAutoStartEnabled()
}

// OpenDirectory 打开本机对应目录（home / default / recall / skills / plugins / logs）。
func (a *DesktopApp) OpenDirectory(kind string) error {
	return a.manager.OpenDirectory(kind)
}

// GetExtensionDetails 返回本地 Recall、Skills、Plugins、动态 MCP 与任务明细列表。
func (a *DesktopApp) GetExtensionDetails() desktop.ExtensionDetails {
	return a.manager.GetExtensionDetails(a.ctx)
}

// DeleteRecallEntry 删除指定的本地 Recall 记忆条目。
func (a *DesktopApp) DeleteRecallEntry(path string) error {
	return a.manager.DeleteRecallEntry(path)
}

// DeleteTask 删除指定的本地可恢复任务。
func (a *DesktopApp) DeleteTask(id string) error {
	return a.manager.DeleteTask(id)
}

// GetPermissions 返回当前系统平台的权限快照（Windows 管理员状态 / macOS 隐私权限项）。
func (a *DesktopApp) GetPermissions() desktop.PermissionSnapshot {
	return desktop.GetPermissionSnapshot()
}

// SetAdminMode 配置 Windows 本机管理员核心。
func (a *DesktopApp) SetAdminMode(enabled bool) error {
	return desktop.SetAdminMode(enabled)
}

// OpenSystemPermission 打开 macOS 对应隐私与安全系统设置面板。
func (a *DesktopApp) OpenSystemPermission(pane string) error {
	return desktop.OpenSystemPermissionPane(pane)
}

// CheckAppUpdate 查询 GitHub Releases 检测新版本。
func (a *DesktopApp) CheckAppUpdate() (desktop.AppUpdateResult, error) {
	return a.manager.CheckAppUpdate(a.ctx)
}

// ApplyAppUpdate 下载最新版本安装包、校验 SHA-256 并触发自动热替换与重启。
func (a *DesktopApp) ApplyAppUpdate() (desktop.AppUpdateInstallResult, error) {
	res, err := a.manager.DownloadAndInstallUpdate(a.ctx, func(progress desktop.AppUpdateProgress) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "app:update-progress", progress)
		}
	})
	if err != nil {
		return res, err
	}
	if res.Started {
		// 先停止本地 MCP 服务与隧道释放端口及子进程句柄，稍后退出主程序交由独立脚本覆盖并拉起新版。
		_ = a.manager.Stop()
		go func() {
			time.Sleep(350 * time.Millisecond)
			a.QuitApp()
		}()
	}
	return res, nil
}

// OpenExternalURL 使用系统默认浏览器打开外部链接（如 GitHub Release 下载页）。
func (a *DesktopApp) OpenExternalURL(rawURL string) error {
	return desktop.OpenExternalURL(rawURL)
}
