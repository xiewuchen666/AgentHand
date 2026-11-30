//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDestroy       = 0x0002
	wmCommand       = 0x0111
	wmUser          = 0x0400
	wmTrayCallback  = wmUser + 20
	wmLButtonDblClk = 0x0203
	wmLButtonUp     = 0x0202
	wmRButtonUp     = 0x0205

	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	idiApplication = 32512
	imageIcon      = 1

	trayMenuShow    = 2001
	trayMenuRestart = 2002
	trayMenuQuit    = 2003
)

var (
	trayUser32   = windows.NewLazySystemDLL("user32.dll")
	trayShell32  = windows.NewLazySystemDLL("shell32.dll")
	trayKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW   = trayUser32.NewProc("RegisterClassExW")
	procCreateWindowExW    = trayUser32.NewProc("CreateWindowExW")
	procDefWindowProcW     = trayUser32.NewProc("DefWindowProcW")
	procDestroyWindow      = trayUser32.NewProc("DestroyWindow")
	procPostMessageW       = trayUser32.NewProc("PostMessageW")
	procPostQuitMessage    = trayUser32.NewProc("PostQuitMessage")
	procGetMessageW        = trayUser32.NewProc("GetMessageW")
	procTranslateMessage   = trayUser32.NewProc("TranslateMessage")
	procDispatchMessageW   = trayUser32.NewProc("DispatchMessageW")
	procCreatePopupMenu    = trayUser32.NewProc("CreatePopupMenu")
	procAppendMenuW        = trayUser32.NewProc("AppendMenuW")
	procTrackPopupMenu     = trayUser32.NewProc("TrackPopupMenu")
	procDestroyMenu        = trayUser32.NewProc("DestroyMenu")
	procGetCursorPos       = trayUser32.NewProc("GetCursorPos")
	procSetForegroundWin   = trayUser32.NewProc("SetForegroundWindow")
	procLoadIconW          = trayUser32.NewProc("LoadIconW")
	procLoadImageW         = trayUser32.NewProc("LoadImageW")
	procShellNotifyIconW   = trayShell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW   = trayKernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

type trayCallbacks struct {
	onShow    func()
	onRestart func()
	onQuit    func()
}

var activeTrayCallbacks trayCallbacks

// startSystemTray 启动纯 Win32 系统托盘消息循环，免 CGo 依赖。
func startSystemTray(_ bool, onShow, onRestart, onQuit func()) func() {
	activeTrayCallbacks = trayCallbacks{
		onShow:    onShow,
		onRestart: onRestart,
		onQuit:    onQuit,
	}
	hwndCh := make(chan uintptr, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("AgentHandTrayWindowClass")
		title, _ := syscall.UTF16PtrFromString("AgentHandTray")

		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(trayWndProc),
			hInstance:     hInst,
			lpszClassName: className,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		hwnd, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(title)),
			0,
			0, 0, 0, 0,
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			hwndCh <- 0
			return
		}

		// 优先加载嵌入到 exe 资源中的 Wails 应用图标（资源 ID 3 / 1），失败回退默认图标。
		hIcon := loadEmbeddedTrayIcon(hInst)
		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hWnd = hwnd
		nid.uID = 1
		nid.uFlags = nifMessage | nifIcon | nifTip
		nid.uCallbackMessage = wmTrayCallback
		nid.hIcon = hIcon
		tipUTF16, _ := syscall.UTF16FromString("AgentHand - 本地 MCP 运行时")
		copy(nid.szTip[:], tipUTF16)

		_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
		hwndCh <- hwnd

		var msg winMsg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
		_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}()

	hwnd := <-hwndCh
	return func() {
		if hwnd != 0 {
			_, _, _ = procPostMessageW.Call(hwnd, wmDestroy, 0, 0)
		}
	}
}

func loadEmbeddedTrayIcon(hInst uintptr) uintptr {
	for _, resID := range []uintptr{3, 1, 2} {
		h, _, _ := procLoadImageW.Call(hInst, resID, imageIcon, 16, 16, 0)
		if h != 0 {
			return h
		}
	}
	h, _, _ := procLoadIconW.Call(0, idiApplication)
	return h
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTrayCallback:
		switch uint32(lParam) {
		case wmLButtonDblClk, wmLButtonUp:
			if activeTrayCallbacks.onShow != nil {
				go activeTrayCallbacks.onShow()
			}
		case wmRButtonUp:
			showTrayContextMenu(hwnd)
		}
		return 0
	case wmCommand:
		switch uint32(wParam & 0xffff) {
		case trayMenuShow:
			if activeTrayCallbacks.onShow != nil {
				go activeTrayCallbacks.onShow()
			}
		case trayMenuRestart:
			if activeTrayCallbacks.onRestart != nil {
				go activeTrayCallbacks.onRestart()
			}
		case trayMenuQuit:
			if activeTrayCallbacks.onQuit != nil {
				go activeTrayCallbacks.onQuit()
			}
		}
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func showTrayContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer func() { _, _, _ = procDestroyMenu.Call(menu) }()

	appendTrayMenuItem(menu, mfString, trayMenuShow, "打开 AgentHand 控制台")
	appendTrayMenuItem(menu, mfString, trayMenuRestart, "重启本地 MCP 服务")
	appendTrayMenuItem(menu, mfSeparator, 0, "")
	appendTrayMenuItem(menu, mfString, trayMenuQuit, "退出 AgentHand")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWin.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	if cmd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmCommand, cmd, 0)
	}
}

func appendTrayMenuItem(menu uintptr, flags uint32, id uintptr, label string) {
	if label == "" {
		_, _, _ = procAppendMenuW.Call(menu, uintptr(flags), id, 0)
		return
	}
	text, _ := syscall.UTF16PtrFromString(label)
	_, _, _ = procAppendMenuW.Call(menu, uintptr(flags), id, uintptr(unsafe.Pointer(text)))
}

func activateNativeWindow() {}
