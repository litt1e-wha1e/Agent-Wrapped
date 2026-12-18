//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import "_cgo_export.h"

// Wails treats closing a window and quitting the app as the same request.
// Intercept just this window's close action. Cmd+Q, Dock Quit and menu-bar
// Quit still run the standard application delegate and Wails shutdown path.
@interface AWMenuBar : NSObject <NSWindowDelegate>
@property(nonatomic, strong) NSWindow *window;
@property(nonatomic, strong) id<NSWindowDelegate> original;
@property(nonatomic, strong) NSStatusItem *item;
@property(nonatomic, strong) NSMenuItem *summary;
@property(nonatomic, strong) NSMenuItem *closeItem;
@end

@implementation AWMenuBar
- (BOOL)respondsToSelector:(SEL)sel {
    return [super respondsToSelector:sel] || [self.original respondsToSelector:sel];
}

- (id)forwardingTargetForSelector:(SEL)sel {
    if ([self.original respondsToSelector:sel]) return self.original;
    return [super forwardingTargetForSelector:sel];
}

- (BOOL)windowShouldClose:(NSWindow *)sender {
    if (awMenuShouldHide()) {
        [NSApp hide:nil];
        return NO;
    }
    return [self.original windowShouldClose:sender];
}

- (void)openWindow:(id)sender { awMenuOpen(); }
- (void)didUnhide:(NSNotification *)note { awMenuUnhidden(); }
- (void)quit:(id)sender { [NSApp terminate:nil]; }
@end

static AWMenuBar *bar;

void awMenuInstall(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (bar) return;
        NSWindow *window = nil;
        // The self-test window may be hidden and have no key status.
        for (NSWindow *candidate in NSApp.windows) {
            if ([candidate.title isEqualToString:@"Agent Wrapped"] &&
                [candidate.delegate respondsToSelector:@selector(windowShouldClose:)]) {
                window = candidate;
                break;
            }
        }
        if (!window) return;
        NSStatusBar *status = [NSStatusBar systemStatusBar];
        NSStatusItem *item = [status statusItemWithLength:NSVariableStatusItemLength];
        if (!item.button) {
            if (item) [status removeStatusItem:item];
            return;
        }

        bar = [AWMenuBar new];
        bar.window = window;
        bar.original = window.delegate;
        bar.item = item;
        window.delegate = bar;
        [[NSNotificationCenter defaultCenter] addObserver:bar selector:@selector(didUnhide:)
            name:NSApplicationDidUnhideNotification object:NSApp];

        if (@available(macOS 11.0, *)) {
            item.button.image = [NSImage imageWithSystemSymbolName:@"chart.bar.fill"
                                          accessibilityDescription:@"Agent Wrapped"];
        }
        if (!item.button.image) item.button.title = @"AW";
        item.button.toolTip = @"Agent Wrapped";
        NSMenu *menu = [[NSMenu alloc] initWithTitle:@"Agent Wrapped"];
        menu.autoenablesItems = NO;
        [menu addItemWithTitle:@"打开 Agent Wrapped" action:@selector(openWindow:) keyEquivalent:@""].target = bar;
        bar.summary = [menu addItemWithTitle:@"正在同步…" action:NULL keyEquivalent:@""];
        bar.summary.enabled = NO;
        [menu addItem:[NSMenuItem separatorItem]];
        [menu addItemWithTitle:@"退出 Agent Wrapped" action:@selector(quit:) keyEquivalent:@""].target = bar;
        item.menu = menu;

        // Wails' standard Window menu contains Minimize but omits Close.
        for (NSMenuItem *entry in NSApp.mainMenu.itemArray) {
            NSMenu *submenu = entry.submenu;
            if (!submenu || [submenu indexOfItemWithTarget:nil andAction:@selector(performMiniaturize:)] < 0) continue;
            if ([submenu indexOfItemWithTarget:nil andAction:@selector(performClose:)] < 0) {
                bar.closeItem = [submenu insertItemWithTitle:@"关闭窗口" action:@selector(performClose:)
                                              keyEquivalent:@"w" atIndex:0];
            }
            break;
        }
        awMenuReady();
    });
}

void awMenuUpdate(const char *text) {
    // Copy before returning to Go. The dispatched block retains the string.
    NSString *title = [[NSString alloc] initWithUTF8String:text];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!bar || !title) return;
        bar.summary.title = title;
        bar.item.button.toolTip = [@"Agent Wrapped\n" stringByAppendingString:title];
    });
}

void awMenuRemove(void) {
    // Wails calls OnShutdown on the main thread after [NSApp run] returns.
    // Dispatching synchronously there would deadlock.
    if (![NSThread isMainThread] || !bar) return;
    [[NSNotificationCenter defaultCenter] removeObserver:bar];
    if (bar.window.delegate == bar) bar.window.delegate = bar.original;
    [bar.closeItem.menu removeItem:bar.closeItem];
    [[NSStatusBar systemStatusBar] removeStatusItem:bar.item];
    bar = nil;
}

void awStartupError(void) {
    if (![NSThread isMainThread]) return;
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"无法启动 Agent Wrapped";
        alert.informativeText = @"请检查当前用户的数据目录是否可写，然后重新打开应用。";
        [alert runModal];
    }
}
