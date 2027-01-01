//go:build darwin

package ui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdbool.h>
#include <stdlib.h>

extern void obTerminate(void);
static void obWatchTerminate(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		[[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationWillTerminateNotification
			object:nil queue:nil usingBlock:^(NSNotification *n) { obTerminate(); }];
	});
}

// 메뉴 막대: 종료(⌘Q), 편집(⌘C/⌘V 등 — 주소 입력칸 붙여넣기), 윈도우(⌘W, ⌘M)
// quitByClose: ⌘Q 도 창 닫기를 거치게 한다 (끄기 전에 물어볼 것이 있는 프로그램)
static void obMenu(const char *title, void *window, bool quitByClose) {
	NSString *name = [NSString stringWithUTF8String:title];
	NSMenu *bar = [[NSMenu alloc] init];
	NSMenuItem *appItem = [[NSMenuItem alloc] init];
	[bar addItem:appItem];
	NSMenu *app = [[NSMenu alloc] init];
	[app addItemWithTitle:[name stringByAppendingString:@" 가리기"] action:@selector(hide:) keyEquivalent:@"h"];
	[app addItem:[NSMenuItem separatorItem]];
	NSMenuItem *quit = [app addItemWithTitle:[name stringByAppendingString:@" 종료"]
		action:quitByClose ? @selector(performClose:) : @selector(terminate:) keyEquivalent:@"q"];
	if (quitByClose) [quit setTarget:(NSWindow *)window];
	[appItem setSubmenu:app];

	NSMenuItem *editItem = [[NSMenuItem alloc] init];
	[bar addItem:editItem];
	NSMenu *edit = [[NSMenu alloc] initWithTitle:@"편집"];
	[edit addItemWithTitle:@"실행 취소" action:@selector(undo:) keyEquivalent:@"z"];
	[edit addItemWithTitle:@"실행 복귀" action:@selector(redo:) keyEquivalent:@"Z"];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItemWithTitle:@"오려두기" action:@selector(cut:) keyEquivalent:@"x"];
	[edit addItemWithTitle:@"복사하기" action:@selector(copy:) keyEquivalent:@"c"];
	[edit addItemWithTitle:@"붙여넣기" action:@selector(paste:) keyEquivalent:@"v"];
	[edit addItemWithTitle:@"전체 선택" action:@selector(selectAll:) keyEquivalent:@"a"];
	[editItem setSubmenu:edit];

	NSMenuItem *winItem = [[NSMenuItem alloc] init];
	[bar addItem:winItem];
	NSMenu *win = [[NSMenu alloc] initWithTitle:@"윈도우"];
	[win addItemWithTitle:@"닫기" action:@selector(performClose:) keyEquivalent:@"w"];
	[win addItemWithTitle:@"최소화" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
	[winItem setSubmenu:win];
	[NSApp setWindowsMenu:win];
	[NSApp setMainMenu:bar];
}

static void obSetup(void *p) {
	NSWindow *w = (NSWindow *)p;
	[w setContentMinSize:NSMakeSize(860, 560)];
	[w center];
}

static void obFront(void *p) {
	NSWindow *w = (NSWindow *)p;
	[NSApp activateIgnoringOtherApps:YES];
	if ([w isMiniaturized]) [w deminiaturize:nil];
	[w makeKeyAndOrderFront:nil];
}
*/
import "C"

import (
	"unsafe"

	webview "github.com/webview/webview_go"
)

var onTerminate func()

func (o Window) native(url string) bool {
	w := webview.New(false)
	if w == nil {
		return false
	}
	defer w.Destroy()
	w.SetTitle(o.Title)
	w.SetSize(1000, 680, webview.HintNone)
	title := C.CString(o.Title)
	defer C.free(unsafe.Pointer(title))
	onTerminate = o.Terminate
	C.obWatchTerminate()
	win := w.Window()
	C.obMenu(title, win, C.bool(o.Terminate != nil))
	C.obSetup(win)
	C.obFront(win)
	setFront(func() { w.Dispatch(func() { C.obFront(win) }) })
	defer setFront(nil)
	w.Navigate(url)
	w.Run()
	return true
}
