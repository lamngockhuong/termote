//go:build !production && cgo && !gtk3 && !android && !server && !purego

// The drive's part in WebKitGTK (drive_dev.go): the web view's own API runs an
// async function in the page and gives back what it returns.

#include <stdint.h>
#include <webkit/webkit.h>
#include "_cgo_export.h"

// webview_gone_linux.c
WebKitWebView *termote_find_webview(GtkWidget *w, int depth);

static void termote_drive_done(GObject *view, GAsyncResult *result, gpointer data) {
	uint64_t call = *(uint64_t *)data;
	g_free(data);
	GError *error = NULL;
	JSCValue *value = webkit_web_view_call_async_javascript_function_finish(WEBKIT_WEB_VIEW(view), result, &error);
	if (value == NULL) {
		termoteDriveAnswer(call, NULL, error != NULL ? error->message : "no answer");
		g_clear_error(&error);
		return;
	}
	char *s = jsc_value_to_string(value);
	termoteDriveAnswer(call, s, NULL);
	g_free(s);
	g_object_unref(value);
}

int termote_drive_eval(void *window, uint64_t call, const char *body) {
	if (!GTK_IS_WIDGET(window)) {
		return 0;
	}
	WebKitWebView *view = termote_find_webview(GTK_WIDGET(window), 0);
	if (view == NULL) {
		return 0;
	}
	uint64_t *data = g_new(uint64_t, 1);
	*data = call;
	webkit_web_view_call_async_javascript_function(view, body, -1, NULL, NULL, NULL, NULL, termote_drive_done, data);
	return 1;
}
