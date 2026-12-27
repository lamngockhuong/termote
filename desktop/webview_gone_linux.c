//go:build linux && cgo && !gtk3 && !android && !server && !purego

// The window's WebKitWebView, which Wails does not hand out, and its end
// (webview_gone_linux.go).

#include <webkit/webkit.h>
#include "_cgo_export.h"

// Wails builds window > box > web view; a few levels more are allowed for a
// later Wails, never a walk without end.
#define TERMOTE_VIEW_DEPTH 8

// Also called by drive_dev_linux.c.

WebKitWebView *termote_find_webview(GtkWidget *w, int depth) {
	if (w == NULL) {
		return NULL;
	}
	if (WEBKIT_IS_WEB_VIEW(w)) {
		return WEBKIT_WEB_VIEW(w);
	}
	if (depth >= TERMOTE_VIEW_DEPTH) {
		return NULL;
	}
	for (GtkWidget *c = gtk_widget_get_first_child(w); c != NULL; c = gtk_widget_get_next_sibling(c)) {
		WebKitWebView *v = termote_find_webview(c, depth + 1);
		if (v != NULL) {
			return v;
		}
	}
	return NULL;
}

static void termote_on_terminated(WebKitWebView *view, WebKitWebProcessTerminationReason reason, gpointer data) {
	termoteWebProcessTerminated(GPOINTER_TO_UINT(data), (int)reason);
}

static void termote_on_destroy(GtkWidget *widget, gpointer data) {
	termoteWebviewGone(GPOINTER_TO_UINT(data));
}

static void termote_on_finalized(gpointer data, GObject *gone) {
	termoteWebviewGone(GPOINTER_TO_UINT(data));
}

// termote_watch_webview finds window's web view and connects its end, its
// destroy and its finalization to window id: the view, or NULL when none was
// found.
void *termote_watch_webview(void *window, unsigned int id) {
	if (window == NULL || !GTK_IS_WIDGET(window)) {
		return NULL;
	}
	WebKitWebView *view = termote_find_webview(GTK_WIDGET(window), 0);
	if (view == NULL) {
		return NULL;
	}
	g_signal_connect(view, "web-process-terminated", G_CALLBACK(termote_on_terminated), GUINT_TO_POINTER(id));
	g_signal_connect(view, "destroy", G_CALLBACK(termote_on_destroy), GUINT_TO_POINTER(id));
	g_object_weak_ref(G_OBJECT(view), termote_on_finalized, GUINT_TO_POINTER(id));
	return view;
}

// termote_reload_webview reloads view's page, its URL kept; view is one
// still watched (neither destroyed nor finalized).
void termote_reload_webview(void *view) {
	if (view != NULL) {
		webkit_web_view_reload(WEBKIT_WEB_VIEW(view));
	}
}

// termote_find_webview_check builds, in GTK, a window holding a box holding a
// web view as Wails does, and one whose view sits deeper than the walk goes:
// 1 when the first is found and the second is not, 0 otherwise, -1 without a
// display. For the test only (a _test.go file cannot use cgo).
int termote_find_webview_check(void) {
	if (!gtk_init_check()) {
		return -1;
	}
	GtkWidget *window = gtk_window_new();
	GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
	GtkWidget *view = GTK_WIDGET(g_object_new(WEBKIT_TYPE_WEB_VIEW, NULL));
	gtk_window_set_child(GTK_WINDOW(window), box);
	gtk_box_append(GTK_BOX(box), view);
	int ok = termote_find_webview(window, 0) == WEBKIT_WEB_VIEW(view);

	GtkWidget *deep = gtk_window_new();
	GtkWidget *parent = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
	gtk_window_set_child(GTK_WINDOW(deep), parent);
	for (int i = 0; i < TERMOTE_VIEW_DEPTH; i++) {
		GtkWidget *child = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
		gtk_box_append(GTK_BOX(parent), child);
		parent = child;
	}
	gtk_box_append(GTK_BOX(parent), GTK_WIDGET(g_object_new(WEBKIT_TYPE_WEB_VIEW, NULL)));
	ok = ok && termote_find_webview(deep, 0) == NULL && termote_watch_webview(NULL, 1) == NULL;

	gtk_window_destroy(GTK_WINDOW(window));
	gtk_window_destroy(GTK_WINDOW(deep));
	return ok;
}
