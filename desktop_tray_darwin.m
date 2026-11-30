#import <Cocoa/Cocoa.h>
#include <stdlib.h>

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
    (void)sender;
    goMacTrayOnShow();
}
- (void)onRestart:(id)sender {
    (void)sender;
    goMacTrayOnRestart();
}
- (void)onQuit:(id)sender {
    (void)sender;
    goMacTrayOnQuit();
}
@end

static NSStatusItem *gStatusItem = nil;
static AgentHandTrayTarget *gTrayTarget = nil;
static id gDidFinishObserver = nil;

static void applyAccessoryPolicyAndFocus(BOOL bringWindowToFront) {
    // 隐藏底部程序坞 Dock 图标，保持纯顶部状态栏常驻形态。
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    if (bringWindowToFront) {
        [NSApp activateIgnoringOtherApps:YES];
        for (NSWindow *win in [NSApp windows]) {
            if ([win canBecomeKeyWindow]) {
                [win makeKeyAndOrderFront:nil];
                break;
            }
        }
    }
}

void macTraySetup(const void *iconBytes, int iconLen, int startHidden) {
    // 在非 ARC 模式下手动 alloc/init 并交由主线程 block 释放，避免跨线程 autorelease 悬空指针。
    NSData *iconData = nil;
    if (iconBytes != NULL && iconLen > 0) {
        iconData = [[NSData alloc] initWithBytes:iconBytes length:(NSUInteger)iconLen];
    }
    BOOL showInitialWindow = (startHidden == 0);

    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            applyAccessoryPolicyAndFocus(showInitialWindow);

            // Wails 内置 AppDelegate 的 applicationWillFinishLaunching 会重设为 Regular，
            // 在启动完成后再次确保回到 Accessory 策略并按需前置主窗口。
            if (gDidFinishObserver == nil) {
                gDidFinishObserver = [[[NSNotificationCenter defaultCenter]
                    addObserverForName:NSApplicationDidFinishLaunchingNotification
                                object:nil
                                 queue:[NSOperationQueue mainQueue]
                            usingBlock:^(NSNotification *note) {
                                (void)note;
                                applyAccessoryPolicyAndFocus(showInitialWindow);
                            }] retain];
            }

            // 保险延迟一次，防止 Wails 在下一轮 RunLoop 重置激活策略。
            dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(250 * NSEC_PER_MSEC)),
                           dispatch_get_main_queue(), ^{
                               applyAccessoryPolicyAndFocus(showInitialWindow);
                           });

            if (gStatusItem == nil) {
                gTrayTarget = [[AgentHandTrayTarget alloc] init];
                gStatusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];

                if (gStatusItem.button != nil) {
                    gStatusItem.button.toolTip = @"AgentHand - 本地 MCP 运行时";
                    if (iconData != nil) {
                        NSImage *img = [[NSImage alloc] initWithData:iconData];
                        if (img != nil) {
                            [img setSize:NSMakeSize(18, 18)];
                            // 开启 macOS 原生模板图标模式：深色菜单栏自动渲染纯白，浅色菜单栏自动渲染纯黑。
                            [img setTemplate:YES];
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
            }

            if (iconData != nil) {
                [iconData release];
            }
        }
    });
}

void macTrayActivateApp(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
            [NSApp activateIgnoringOtherApps:YES];
            for (NSWindow *win in [NSApp windows]) {
                if ([win canBecomeKeyWindow]) {
                    [win makeKeyAndOrderFront:nil];
                    break;
                }
            }
        }
    });
}

void macTrayTeardown(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            if (gDidFinishObserver != nil) {
                [[NSNotificationCenter defaultCenter] removeObserver:gDidFinishObserver];
                [gDidFinishObserver release];
                gDidFinishObserver = nil;
            }
            if (gStatusItem != nil) {
                [[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
                [gStatusItem release];
                gStatusItem = nil;
            }
            if (gTrayTarget != nil) {
                [gTrayTarget release];
                gTrayTarget = nil;
            }
        }
    });
}
