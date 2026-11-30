//go:build darwin

package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

extern void goMacTrayOnShow(void);
extern void goMacTrayOnRestart(void);
extern void goMacTrayOnQuit(void);

@interface AgentHandTrayTarget : NSObject
- (void)onShow:(id)sender;
- (void)onRestart:(id)sender;
- (void)onQuit:(id)sender;
@end

@implementation AgentHandTrayTarget
- (void)onShow:(id)sender {
    goMacTrayOnShow();
}
- (void)onRestart:(id)sender {
    goMacTrayOnRestart();
}
- (void)onQuit:(id)sender {
    goMacTrayOnQuit();
}
@end

static NSStatusItem *gStatusItem = nil;
static AgentHandTrayTarget *gTrayTarget = nil;

static void macTraySetup(const void *iconBytes, int iconLen) {
    NSData *iconData = nil;
    if (iconBytes != NULL && iconLen > 0) {
        iconData = [NSData dataWithBytes:iconBytes length:(NSUInteger)iconLen];
    }
    dispatch_async(dispatch_get_main_queue(), ^{
        // 隐藏底部程序坞 Dock 图标，保持纯菜单栏应用形态。
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];

        if (gStatusItem != nil) {
            return;
        }
        gTrayTarget = [[AgentHandTrayTarget alloc] init];
        gStatusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];

        if (gStatusItem.button != nil) {
            gStatusItem.button.toolTip = @"AgentHand - 本地 MCP 运行时";
            if (iconData != nil) {
                NSImage *img = [[NSImage alloc] initWithData:iconData];
                if (img != nil) {
                    [img setSize:NSMakeSize(18, 18)];
                    [img setTemplate:NO];
                    gStatusItem.button.image = img;
                    [img release];
                }
            }
            if (gStatusItem.button.image == nil) {
                gStatusItem.button.title = @"AH";
            }
        }

        NSMenu *menu = [[NSMenu alloc] initWithTitle:@"AgentHand"];

        NSMenuItem *showItem = [[NSMenuItem alloc] initWithTitle:@"打开 AgentHand 控制台"
                                                          action:@selector(onShow:)
                                                   keyEquivalent:@""];
        [showItem setTarget:gTrayTarget];
        [menu addItem:showItem];
        [showItem release];

        NSMenuItem *restartItem = [[NSMenuItem alloc] initWithTitle:@"重启本地 MCP 服务"
                                                             action:@selector(onRestart:)
                                                      keyEquivalent:@""];
        [restartItem setTarget:gTrayTarget];
        [menu addItem:restartItem];
        [restartItem release];

        [menu addItem:[NSMenuItem separatorItem]];

        NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"退出 AgentHand"
                                                          action:@selector(onQuit:)
                                                   keyEquivalent:@"q"];
        [quitItem setTarget:gTrayTarget];
        [menu addItem:quitItem];
        [quitItem release];

        gStatusItem.menu = menu;
        [menu release];
    });
}

static void macTrayActivateApp(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp activateIgnoringOtherApps:YES];
    });
}

static void macTrayTeardown(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) {
            [[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
            [gStatusItem release];
            gStatusItem = nil;
        }
        if (gTrayTarget != nil) {
            [gTrayTarget release];
            gTrayTarget = nil;
        }
    });
}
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
func startSystemTray(onShow, onRestart, onQuit func()) func() {
	macTrayMu.Lock()
	macTrayOnShow = onShow
	macTrayOnRestart = onRestart
	macTrayOnQuit = onQuit
	macTrayMu.Unlock()

	if len(appIconPNG) > 0 {
		C.macTraySetup(unsafe.Pointer(&appIconPNG[0]), C.int(len(appIconPNG)))
	} else {
		C.macTraySetup(nil, 0)
	}
	return func() {
		C.macTrayTeardown()
	}
}

// activateNativeWindow 在 LSUIElement 模式下将主窗口前置到最顶层。
func activateNativeWindow() {
	C.macTrayActivateApp()
}
