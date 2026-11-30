//go:build darwin

package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Cocoa

extern void macTraySetup(const void *iconBytes, int iconLen, int startHidden);
extern void macTrayActivateApp(void);
extern void macTrayTeardown(void);
*/
import "C"
import (
	"sync"
	"unsafe"
)

var (
	macTrayMu        sync.RWMutex
	macTrayOnShow    func()
	macTrayOnRestart func()
	macTrayOnQuit    func()
)

//export goMacTrayOnShow
func goMacTrayOnShow() {
	macTrayMu.RLock()
	fn := macTrayOnShow
	macTrayMu.RUnlock()
	if fn != nil {
		go fn()
	}
}

//export goMacTrayOnRestart
func goMacTrayOnRestart() {
	macTrayMu.RLock()
	fn := macTrayOnRestart
	macTrayMu.RUnlock()
	if fn != nil {
		go fn()
	}
}

//export goMacTrayOnQuit
func goMacTrayOnQuit() {
	macTrayMu.RLock()
	fn := macTrayOnQuit
	macTrayMu.RUnlock()
	if fn != nil {
		go fn()
	}
}

// startSystemTray 初始化 macOS 顶部状态栏图标并隐藏底部程序坞 Dock 图标。
func startSystemTray(startHidden bool, onShow, onRestart, onQuit func()) func() {
	macTrayMu.Lock()
	macTrayOnShow = onShow
	macTrayOnRestart = onRestart
	macTrayOnQuit = onQuit
	macTrayMu.Unlock()

	hiddenFlag := C.int(0)
	if startHidden {
		hiddenFlag = C.int(1)
	}
	if len(macTrayIconPNG) > 0 {
		C.macTraySetup(unsafe.Pointer(&macTrayIconPNG[0]), C.int(len(macTrayIconPNG)), hiddenFlag)
	} else {
		C.macTraySetup(nil, 0, hiddenFlag)
	}
	return func() {
		C.macTrayTeardown()
	}
}

// activateNativeWindow 在 LSUIElement 模式下将主窗口前置到最顶层。
func activateNativeWindow() {
	C.macTrayActivateApp()
}
