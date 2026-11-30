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

void macTraySetup(const void *iconBytes, int iconLen) {
    NSData *iconData = nil;
    if (iconBytes != NULL && iconLen > 0) {
        iconData = [NSData dataWithBytes:iconBytes length:(NSUInteger)iconLen];
    }
    dispatch_async(dispatch_get_main_queue(), ^{
        // 隐藏底部程序坞 Dock 图标，保持纯菜单栏常驻形态。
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

void macTrayActivateApp(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp activateIgnoringOtherApps:YES];
    });
}

void macTrayTeardown(void) {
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
