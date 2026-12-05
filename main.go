package main

import (
	"embed"
	"fmt"
	"os"
	"runtime"
	"slices"
	"time"

	"agenthand/internal/desktop"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var frontendAssets embed.FS

//go:embed assets/agenthand-appicon-1024.png
var appIconPNG []byte

//go:embed assets/agenthand-tray-template.png
var macTrayIconPNG []byte

func main() {
	if runtime.GOOS == "windows" && desktop.IsProcessElevated() {
		fmt.Fprintln(os.Stderr, "请以普通权限启动 AgentHand 桌面应用，并在设置中启用本机管理员核心。")
		return
	}
	// 更新重启时给旧进程留出释放单实例锁与端口的缓冲时间。
	if slices.Contains(os.Args[1:], "--relaunch") {
		time.Sleep(700 * time.Millisecond)
	}
	background := slices.Contains(os.Args[1:], "--background")
	desktopApp, err := NewDesktopApp(background)
	if err != nil {
		fmt.Fprintf(os.Stderr, "agenthand desktop init failed: %v\n", err)
		os.Exit(1)
	}

	err = wails.Run(&options.App{
		Title:             "AgentHand",
		Width:             1060,
		Height:            720,
		MinWidth:          900,
		MinHeight:         620,
		StartHidden:       background,
		HideWindowOnClose: true,
		AssetServer: &assetserver.Options{
			Assets: frontendAssets,
		},
		BackgroundColour: &options.RGBA{R: 245, G: 246, B: 248, A: 255},
		OnStartup:        desktopApp.startup,
		OnBeforeClose:    desktopApp.beforeClose,
		OnShutdown:       desktopApp.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.agenthand.desktop.singleinstance",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				desktopApp.ShowWindow()
			},
		},
		Bind: []any{
			desktopApp,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.SystemDefault,
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarDefault(),
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			About: &mac.AboutInfo{
				Title:   "AgentHand",
				Message: "赋予AI一双万能的手",
				Icon:    appIconPNG,
			},
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "agenthand desktop error: %v\n", err)
		os.Exit(1)
	}
}
