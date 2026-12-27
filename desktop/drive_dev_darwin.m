//go:build !production

// The drive's part in WKWebView (drive_dev.go): the web view's own API runs an
// async function in the page and gives back what it returns.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"

// Wails' windows hold their web view in this property.
@protocol TermoteWebViewWindow
- (WKWebView *)webView;
@end

// WebKit stops drawing a window that others cover, and the page then counts as
// hidden: what is measured is the window as shown, so the detection goes off
// (WebKit's own selector for tests; a minimized window is still hidden).
static void termote_drive_keep_drawing(WKWebView *view) {
	SEL sel = NSSelectorFromString(@"_setWindowOcclusionDetectionEnabled:");
	if ([view respondsToSelector:sel]) {
		((void (*)(id, SEL, BOOL))[view methodForSelector:sel])(view, sel, NO);
	}
}

int termote_drive_eval(void *window, uint64_t call, const char *body) {
	NSWindow *w = (NSWindow *)window;
	if (![w respondsToSelector:@selector(webView)]) {
		return 0;
	}
	WKWebView *view = [(id<TermoteWebViewWindow>)w webView];
	if (view == nil) {
		return 0;
	}
	termote_drive_keep_drawing(view);
	[view callAsyncJavaScript:[NSString stringWithUTF8String:body]
		arguments:nil
		inFrame:nil
		inContentWorld:WKContentWorld.pageWorld
		completionHandler:^(id value, NSError *error) {
			if (error != nil) {
				NSString *why = error.userInfo[@"WKJavaScriptExceptionMessage"];
				termoteDriveAnswer(call, NULL, (char *)[(why != nil ? why : error.localizedDescription) UTF8String]);
				return;
			}
			termoteDriveAnswer(call, (char *)([value isKindOfClass:NSString.class] ? [value UTF8String] : ""), NULL);
		}];
	return 1;
}

char *termote_drive_webkit(void) {
	@autoreleasepool {
		NSString *v = [NSBundle bundleForClass:WKWebView.class].infoDictionary[@"CFBundleVersion"];
		return strdup(v != nil ? v.UTF8String : "");
	}
}
