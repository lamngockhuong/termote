//go:build darwin && cgo

package core

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework UserNotifications
#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#include <stdlib.h>

// Registers the categories of json ([{id, actions: [{id, title}], reply:
// {button, placeholder}}]), each button and reply field (TEXT_REPLY, as
// Wails' delegate reads it) needing the computer unlocked (Wails' have no
// such option) and
// the body replaced by placeholder on the lock screen, keeping every other
// category registered (Wails'). 1 done, 0 not (no bundle: no notification
// center).
static int termote_register_categories(const char *json, const char *placeholder) {
	if ([[NSBundle mainBundle] bundleIdentifier] == nil) return 0;
	@autoreleasepool {
		NSData *data = [NSData dataWithBytes:json length:strlen(json)];
		NSArray *cats = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
		if (![cats isKindOfClass:[NSArray class]]) return 0;
		NSString *ph = [NSString stringWithUTF8String:placeholder];
		NSMutableSet *mine = [NSMutableSet set];
		NSMutableSet *ids = [NSMutableSet set];
		for (NSDictionary *c in cats) {
			NSMutableArray *actions = [NSMutableArray array];
			for (NSDictionary *a in c[@"actions"]) {
				[actions addObject:[UNNotificationAction actionWithIdentifier:a[@"id"] title:a[@"title"]
					options:UNNotificationActionOptionAuthenticationRequired]];
			}
			NSDictionary *reply = c[@"reply"];
			if ([reply isKindOfClass:[NSDictionary class]]) {
				[actions addObject:[UNTextInputNotificationAction actionWithIdentifier:@"TEXT_REPLY" title:reply[@"button"]
					options:UNNotificationActionOptionAuthenticationRequired textInputButtonTitle:reply[@"button"]
					textInputPlaceholder:reply[@"placeholder"]]];
			}
			UNNotificationCategory *cat;
			if (@available(macOS 10.14, *)) {
				cat = [UNNotificationCategory categoryWithIdentifier:c[@"id"] actions:actions intentIdentifiers:@[]
					hiddenPreviewsBodyPlaceholder:ph options:UNNotificationCategoryOptionNone];
			} else {
				cat = [UNNotificationCategory categoryWithIdentifier:c[@"id"] actions:actions intentIdentifiers:@[]
					options:UNNotificationCategoryOptionNone];
			}
			[mine addObject:cat];
			[ids addObject:c[@"id"]];
		}
		UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		// The handler runs on a queue of the center's, never this thread:
		// waiting for it keeps mine and ids alive until it is done.
		[center getNotificationCategoriesWithCompletionHandler:^(NSSet<UNNotificationCategory *> *existing) {
			NSMutableSet *all = [NSMutableSet set];
			for (UNNotificationCategory *e in existing) {
				if (![ids containsObject:e.identifier]) [all addObject:e];
			}
			[all unionSet:mine];
			[center setNotificationCategories:all];
			dispatch_semaphore_signal(done);
		}];
		dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
		dispatch_release(done);
	}
	return 1;
}
*/
import "C"

import (
	"encoding/json"
	"unsafe"
)

// RegisterNativeCategories registers the categories of the buttons with
// macOS' notification center, in lang: false when it cannot (the app runs
// outside its bundle). Call it off the main thread.
func RegisterNativeCategories(lang string) bool {
	cj, ph := C.CString(categoriesJSON(lang)), C.CString(NativeText(lang, "notify.answer.hiddenPreview"))
	defer C.free(unsafe.Pointer(cj))
	defer C.free(unsafe.Pointer(ph))
	return C.termote_register_categories(cj, ph) == 1
}

// categoriesJSON is AnswerCategories(lang) and ReplyCategoryIn(lang) as
// the C side reads them.
func categoriesJSON(lang string) string {
	type action struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	type reply struct {
		Button      string `json:"button"`
		Placeholder string `json:"placeholder"`
	}
	type category struct {
		ID      string   `json:"id"`
		Actions []action `json:"actions"`
		Reply   *reply   `json:"reply,omitempty"`
	}
	var out []category
	for _, c := range AnswerCategories(lang) {
		cat := category{ID: c.ID}
		for _, a := range c.Actions {
			cat.Actions = append(cat.Actions, action{a.ID, a.Title})
		}
		out = append(out, cat)
	}
	rc := ReplyCategoryIn(lang)
	out = append(out, category{ID: rc.ID, Actions: []action{}, Reply: &reply{rc.Button, rc.Placeholder}})
	b, _ := json.Marshal(out)
	return string(b)
}
