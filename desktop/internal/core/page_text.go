package core

// pageTexts are the words of the pages the app makes itself (offline,
// install, server action, update, app too old, the app's own update) and of
// the status messages they show, in each language of the app. They join
// nativeTexts, whose rules they keep. A text holding markup is a constant:
// what fills it is escaped first. A message (*.msg.*) is stored, then
// escaped as it is shown: it holds no markup.
var pageTexts = map[string]map[string]string{
	"en": {
		"page.retry":         "Try again",
		"page.back":          "Back",
		"page.backToTermote": "Back to Termote",
		"page.open":          "Open Termote",
		"page.continue":      "Continue",
		"page.asksFirst":     "(the app asks first)",
		"page.answerDialog":  "Answer the app's dialog to go on.",
		"page.termoteSaid":   "Termote said:",
		"htmlFrame.gone":     "This preview is no longer available. Close it and preview the file again.",
		"htmlFrame.failed":   "The preview could not be loaded.",
		"crash.title":        "Termote stopped responding",
		"crash.body":         "The window's page stopped several times in a few minutes, so the app stopped reloading it.",
		"crash.reload":       "Reload",

		"offline.notRunning":    "Termote is not running on %s.",
		"offline.missing":       "Termote is not installed on %s.",
		"offline.old":           "Termote on %s (v%s) is older than %s, which the desktop app needs.",
		"offline.installButton": "Install Termote",
		"offline.startButton":   "Start Termote",
		"offline.updateButton":  "Update Termote",
		"offline.orInstall":     "Or install it there, then start it without a web port:",
		"offline.install":       "Install it, then start it without a web port:",
		"offline.installer":     "Update it with the installer, then start it again:",
		"offline.orUpdate":      "Or update it there:",
		"offline.update":        "Update it there:",
		"offline.homebrew":      "Installed with Homebrew:",
		"offline.orStart":       "Or start it there (without a web port, the desktop app needs none):",
		"offline.start":         "Start it there (without a web port, the desktop app needs none):",

		"install.page.confirming": "Install Termote on %s?",
		"install.page.running":    "Installing Termote on %s…",
		"install.page.runningNote": "The installer downloads the newest release and checks it. " +
			"The app never stops it.",
		"install.page.starting":   "Termote is installed on %s. Starting it…",
		"install.page.done":       "Termote is installed and running on %s.",
		"install.page.failed":     "Termote was not installed on %s.",
		"install.page.notStarted": "Termote is installed on %s, but it did not start.",
		"install.msg.stopped":     "The installer stopped; nothing was started. It said:",
		"install.msg.notStarted":  "Termote was installed, but it did not start: %s",
		// Why, when no backend was chosen after the install (Cancel, no answer).
		"install.msg.startCancelled": "no backend was chosen; start it from the page Termote shows when it is not running",

		"server.page.start":          "Starting Termote on %s…",
		"server.page.stop":           "Stopping Termote on %s…",
		"server.page.restart":        "Restarting Termote on %s…",
		"server.page.wait":           "This can take a few seconds.",
		"server.page.stopped":        "Termote on %s was stopped.",
		"server.page.running":        "Termote on %s is running.",
		"server.page.failed.start":   "Termote on %s did not start.",
		"server.page.failed.stop":    "Termote on %s did not stop.",
		"server.page.failed.restart": "Termote on %s did not restart.",
		"server.msg.path": "Termote started, but the PATH of your shell could not be read: the terminals may miss some of your tools. " +
			"To start it with your own PATH, run in a terminal there: termote stop, then termote start",

		"update.page.idle":         "No update is running.",
		"update.page.confirming":   "Update Termote on %s?",
		"update.page.running":      "Updating Termote on %s…",
		"update.page.slow":         "This is taking long. The app keeps waiting: it never stops an update, which rolls itself back when it fails.",
		"update.page.failed":       "Termote on %s was not updated.",
		"update.msg.failed":        "The update did not complete. Termote said:",
		"update.msg.brewCancelled": "Not updated: the brew update was cancelled.",
		"update.msg.noBrew":        "Homebrew's brew was not found beside Termote on %s. Update it there: brew upgrade termote && termote restart",
		"update.msg.brewFailed":    "The Homebrew update did not complete:",
		"update.msg.updated":       "Termote on %s was updated.",
		"update.msg.now":           "Termote on %s now runs v%s.",
		"update.msg.same":          "Termote on %s still runs v%s: it was already the newest release.",

		"appold.termoteOlder": "Termote on %s is older than this app.",
		"appold.termoteOlderBody": "Termote there speaks an older version of its API than the page this app carries. Update Termote there: " +
			"<code>termote update</code> (installed with Homebrew: <code>brew upgrade termote &amp;&amp; termote restart</code>).",
		"appold.appOlder": "This app is older than Termote on %s.",
		"appold.appOlderBody": "Termote there speaks a newer version of its API than the page this app carries. Update the desktop app; " +
			"its releases are at <code>%s</code>.",
		"appold.appOlderStoreBody": "Termote there speaks a newer version of its API than the page this app carries. " +
			"The Microsoft Store updates this app: open the Microsoft Store, go to Library and get its updates.",
		"appold.updateButton": "Update the app",

		"self.page.confirming":   "Update Termote and the app?",
		"self.page.server":       "Updating Termote on %s…",
		"self.page.serverNote":   "The app (v%s) follows once Termote there runs its new version.",
		"self.page.app":          "Updating the app from v%s to v%s…",
		"self.page.restarting":   "The app restarts as v%s.",
		"self.page.restartNote":  "Its windows close and open again in a moment.",
		"self.page.ready":        "v%s is ready: restart to update",
		"self.page.restartNow":   "Restart now",
		"self.page.onQuit":       "Or it installs when you quit Termote.",
		"self.page.cancelling":   "Cancelling the app's update…",
		"self.page.failed":       "The update did not complete.",
		"self.page.recheck":      "Check again",
		"self.doing.starting":    "Starting",
		"self.doing.signature":   "Checking the release's signature",
		"self.doing.current":     "Checking this copy of the app",
		"self.doing.download":    "Downloading %s",
		"self.doing.install":     "Installing",
		"self.msg.serverFailed":  "Termote on %s was not updated, so the app was not changed either.",
		"self.msg.noVersion":     "Termote on %s did not tell its version, so the app was not changed.",
		"self.msg.brewBehind":    "Termote on %s still runs v%s, not v%s (installed with Homebrew, it may not have that release yet). The app waits for the server and was not changed.",
		"self.msg.noNeed":        "Termote on %s now runs v%s; the app (v%s) needs no update.",
		"self.msg.noRead":        "Termote on %s was updated, but the app could not read its version yet. The app was not changed.",
		"self.msg.targetChanged": "The app's target changed while its update waited for Termote on %s, so the app was not changed.",
		"self.msg.noPackage":     "Release v%s has no desktop app for this computer, so the app stays v%s.",
		"self.msg.failed":        "The app was not updated: %s",
		"self.msg.restartOthers": "Not restarted: another copy of the app is running. Close every other Termote window (and any Termote process left without one), then Restart again.",
		"self.msg.otherCopies": "The app was not updated: another copy of it is running (another Termote window, or one left without a window). " +
			"Close every other Termote window, and end any other Termote process the Task Manager or Activity Monitor still lists, then update the app again in Settings.",
	},
	"vi": {
		"page.retry":         "Thử lại",
		"page.back":          "Quay lại",
		"page.backToTermote": "Quay lại Termote",
		"page.open":          "Mở Termote",
		"page.continue":      "Tiếp tục",
		"page.asksFirst":     "(ứng dụng sẽ hỏi trước)",
		"page.answerDialog":  "Hãy trả lời hộp thoại của ứng dụng để tiếp tục.",
		"page.termoteSaid":   "Termote báo:",
		"htmlFrame.gone":     "Bản xem trước này không còn dùng được. Hãy đóng lại rồi mở xem trước file lần nữa.",
		"htmlFrame.failed":   "Không tải được bản xem trước.",
		"crash.title":        "Termote ngừng phản hồi",
		"crash.body":         "Trang của cửa sổ dừng nhiều lần trong vài phút, nên ứng dụng thôi tự tải lại.",
		"crash.reload":       "Tải lại",

		"offline.notRunning":    "Termote chưa chạy trên %s.",
		"offline.missing":       "Termote chưa được cài trên %s.",
		"offline.old":           "Termote trên %s (v%s) cũ hơn phiên bản %s mà ứng dụng desktop cần.",
		"offline.installButton": "Cài Termote",
		"offline.startButton":   "Khởi động Termote",
		"offline.updateButton":  "Cập nhật Termote",
		"offline.orInstall":     "Hoặc cài trên máy đó, rồi khởi động mà không mở cổng web:",
		"offline.install":       "Hãy cài Termote, rồi khởi động mà không mở cổng web:",
		"offline.installer":     "Hãy cập nhật bằng trình cài đặt, rồi khởi động lại:",
		"offline.orUpdate":      "Hoặc cập nhật trên máy đó:",
		"offline.update":        "Hãy cập nhật trên máy đó:",
		"offline.homebrew":      "Nếu cài bằng Homebrew:",
		"offline.orStart":       "Hoặc khởi động trên máy đó (không cần cổng web vì ứng dụng desktop không dùng tới):",
		"offline.start":         "Hãy khởi động trên máy đó (không cần cổng web vì ứng dụng desktop không dùng tới):",

		"install.page.confirming": "Cài Termote trên %s?",
		"install.page.running":    "Đang cài Termote trên %s…",
		"install.page.runningNote": "Trình cài đặt tải bản phát hành mới nhất rồi kiểm tra. " +
			"Ứng dụng không bao giờ dừng nó giữa chừng.",
		"install.page.starting":      "Termote đã được cài trên %s. Đang khởi động…",
		"install.page.done":          "Termote đã được cài và đang chạy trên %s.",
		"install.page.failed":        "Termote chưa được cài trên %s.",
		"install.page.notStarted":    "Termote đã được cài trên %s nhưng chưa chạy.",
		"install.msg.stopped":        "Trình cài đặt đã dừng; chưa có gì được khởi động. Trình cài đặt báo:",
		"install.msg.notStarted":     "Termote đã được cài nhưng chưa chạy: %s",
		"install.msg.startCancelled": "chưa chọn backend nào; hãy khởi động Termote từ trang hiện ra khi nó chưa chạy",

		"server.page.start":          "Đang khởi động Termote trên %s…",
		"server.page.stop":           "Đang dừng Termote trên %s…",
		"server.page.restart":        "Đang khởi động lại Termote trên %s…",
		"server.page.wait":           "Có thể mất vài giây.",
		"server.page.stopped":        "Termote trên %s đã dừng.",
		"server.page.running":        "Termote trên %s đang chạy.",
		"server.page.failed.start":   "Termote trên %s không khởi động được.",
		"server.page.failed.stop":    "Termote trên %s không dừng được.",
		"server.page.failed.restart": "Termote trên %s không khởi động lại được.",
		"server.msg.path": "Termote đã khởi động, nhưng không đọc được PATH của shell: terminal có thể thiếu một số công cụ của bạn. " +
			"Muốn khởi động với PATH của bạn, hãy chạy trong một terminal trên máy đó: termote stop, rồi termote start",

		"update.page.idle":         "Không có bản cập nhật nào đang chạy.",
		"update.page.confirming":   "Cập nhật Termote trên %s?",
		"update.page.running":      "Đang cập nhật Termote trên %s…",
		"update.page.slow":         "Lần cập nhật này lâu hơn thường lệ. Ứng dụng vẫn đang chờ và không ngắt ngang bản cập nhật; nếu thất bại, Termote sẽ tự quay về bản cũ.",
		"update.page.failed":       "Termote trên %s chưa được cập nhật.",
		"update.msg.failed":        "Cập nhật không hoàn tất. Termote báo:",
		"update.msg.brewCancelled": "Chưa cập nhật: bạn đã hủy cập nhật bằng brew.",
		"update.msg.noBrew":        "Không tìm thấy lệnh brew của Homebrew cạnh Termote trên %s. Hãy cập nhật trên máy đó: brew upgrade termote && termote restart",
		"update.msg.brewFailed":    "Cập nhật bằng Homebrew không hoàn tất:",
		"update.msg.updated":       "Termote trên %s đã được cập nhật.",
		"update.msg.now":           "Termote trên %s giờ chạy v%s.",
		"update.msg.same":          "Termote trên %s vẫn chạy v%s: đây đã là bản phát hành mới nhất.",

		"appold.termoteOlder": "Termote trên %s cũ hơn ứng dụng này.",
		"appold.termoteOlderBody": "Termote trên máy đó dùng phiên bản API cũ hơn trang đi kèm ứng dụng này. Hãy cập nhật Termote trên máy đó: " +
			"<code>termote update</code> (nếu cài bằng Homebrew: <code>brew upgrade termote &amp;&amp; termote restart</code>).",
		"appold.appOlder": "Ứng dụng này cũ hơn Termote trên %s.",
		"appold.appOlderBody": "Termote trên máy đó dùng phiên bản API mới hơn trang đi kèm ứng dụng này. Hãy cập nhật ứng dụng desktop; " +
			"các bản phát hành có tại <code>%s</code>.",
		"appold.appOlderStoreBody": "Termote trên máy đó dùng phiên bản API mới hơn trang đi kèm ứng dụng này. " +
			"Microsoft Store cập nhật ứng dụng này: mở Microsoft Store, vào Thư viện rồi tải bản cập nhật.",
		"appold.updateButton": "Cập nhật ứng dụng",

		"self.page.confirming":   "Cập nhật Termote và ứng dụng?",
		"self.page.server":       "Đang cập nhật Termote trên %s…",
		"self.page.serverNote":   "Ứng dụng (v%s) sẽ cập nhật theo khi Termote trên máy đó chạy phiên bản mới.",
		"self.page.app":          "Đang cập nhật ứng dụng từ v%s lên v%s…",
		"self.page.restarting":   "Ứng dụng khởi động lại ở v%s.",
		"self.page.restartNote":  "Các cửa sổ của ứng dụng sẽ đóng rồi mở lại sau giây lát.",
		"self.page.ready":        "Bản v%s đã sẵn sàng: khởi động lại để cập nhật",
		"self.page.restartNow":   "Khởi động lại ngay",
		"self.page.onQuit":       "Hoặc bản mới sẽ tự cài khi bạn thoát Termote.",
		"self.page.cancelling":   "Đang hủy cập nhật ứng dụng…",
		"self.page.failed":       "Cập nhật không hoàn tất.",
		"self.page.recheck":      "Kiểm tra lại",
		"self.doing.starting":    "Đang bắt đầu",
		"self.doing.signature":   "Đang kiểm tra chữ ký của bản phát hành",
		"self.doing.current":     "Đang kiểm tra bản ứng dụng này",
		"self.doing.download":    "Đang tải %s",
		"self.doing.install":     "Đang cài đặt",
		"self.msg.serverFailed":  "Termote trên %s chưa được cập nhật, nên ứng dụng cũng chưa cập nhật.",
		"self.msg.noVersion":     "Termote trên %s không cho biết phiên bản, nên ứng dụng chưa cập nhật.",
		"self.msg.brewBehind":    "Termote trên %s vẫn chạy v%s, chưa phải v%s (cài bằng Homebrew thì có thể chưa có bản phát hành đó). Ứng dụng chờ server và chưa cập nhật.",
		"self.msg.noNeed":        "Termote trên %s giờ chạy v%s; ứng dụng (v%s) không cần cập nhật.",
		"self.msg.noRead":        "Termote trên %s đã được cập nhật, nhưng ứng dụng chưa đọc được phiên bản của nó. Ứng dụng chưa cập nhật.",
		"self.msg.targetChanged": "Ứng dụng đã chuyển sang Termote khác trong lúc chờ Termote trên %s cập nhật, nên ứng dụng chưa cập nhật.",
		"self.msg.noPackage":     "Bản phát hành v%s không có ứng dụng desktop cho máy này, nên ứng dụng vẫn ở v%s.",
		"self.msg.failed":        "Ứng dụng chưa được cập nhật: %s",
		"self.msg.restartOthers": "Chưa khởi động lại được vì vẫn còn một bản Termote khác đang chạy. Hãy đóng các cửa sổ Termote khác (và tiến trình Termote còn sót), rồi bấm Khởi động lại lần nữa.",
		"self.msg.otherCopies": "Chưa cập nhật được ứng dụng vì vẫn còn một bản Termote khác đang chạy (một cửa sổ khác, hoặc một tiến trình đã mất cửa sổ). " +
			"Hãy đóng các cửa sổ Termote khác, tắt tiến trình Termote còn sót trong Task Manager hoặc Activity Monitor, rồi cập nhật lại trong Cài đặt.",
	},
}

func init() {
	for lang, texts := range pageTexts {
		for k, v := range texts {
			if _, dup := nativeTexts[lang][k]; dup {
				panic("page text " + k + " is a native text already")
			}
			nativeTexts[lang][k] = v
		}
	}
}
