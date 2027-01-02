package core

import "fmt"

// The app's native dialogs and menu speak the language the page chose
// (Prefs.Locale), as its notifications do (texts in notify.go). What a CLI
// or a server answers (an error, a question of machine add) stays as it was
// written.

// nativeTexts are the words of the native dialogs and menu, in each
// language of the app. A text with verbs takes the same arguments, in the
// same order, in every language.
var nativeTexts = map[string]map[string]string{
	"en": {
		// Buttons every dialog shares.
		"cancel": "Cancel",

		// Unsaved changes only a window's page holds.
		"unsaved.title.quit":    "Quit without saving?",
		"unsaved.title.close":   "Close without saving?",
		"unsaved.title.restart": "Restart without saving?",
		"unsaved.message":       "A file you are editing has unsaved changes. They will be lost.",
		"unsaved.yes.quit":      "Quit Anyway",
		"unsaved.yes.close":     "Close Anyway",
		"unsaved.yes.restart":   "Restart Anyway",

		// This computer's target, standing alone and inside a sentence.
		"target.local":       "This computer",
		"target.localInText": "This computer",

		// The Termote menu (the menu bar, or the tray icon's).
		"menu.target":         "Target",
		"menu.web":            "Web access",
		"menu.openWeb":        "Open in Browser",
		"menu.copyWeb":        "Copy %s",
		"menu.copyWebNone":    "Copy Web Address",
		"menu.version":        "Server version %s",
		"menu.versionUnknown": "Server version unknown",
		"menu.reload":         "Reload",
		"menu.openLogs":       "Open Logs Folder",
		"menu.quit":           "Quit Termote",
		"menu.show":           "Open Termote",
		// The View menu (macOS, and Linux without a tray host): the
		// interface size of every window, and full screen.
		"menu.view":       "View",
		"menu.zoomReset":  "Actual Size",
		"menu.zoomIn":     "Zoom In",
		"menu.zoomOut":    "Zoom Out",
		"menu.fullscreen": "Toggle Full Screen",
		// Keeping the computer awake while agents work (awake.go).
		"menu.awake":           "Keep Computer Awake While Agents Work",
		"menu.awakeBattery":    "Also on Battery",
		"menu.awakeHoldingOne": "Keeping this computer awake: 1 agent working",
		"menu.awakeHolding":    "Keeping this computer awake: %d agents working",
		"menu.awakePending":    "Keeping this computer awake: more work is about to run",
		"tray.tooltipAwake":    "Termote: %s",
		// The waiting agents of the target's server (waiting.go).
		"menu.waiting":           "Waiting Agents (%d)",
		"menu.waitingNone":       "No agent is waiting",
		"menu.waitingBlocked":    "needs you",
		"menu.waitingDone":       "finished",
		"menu.waitingMore":       "%d more…",
		"menu.waitingHidden":     "%d in hidden workspaces",
		"menu.waitingTooltip":    "%d agents waiting",
		"menu.waitingTooltipOne": "1 agent waiting",

		// The notice sent once, the first time the main window hides
		// instead of quitting (tray: Windows and Linux; dock: macOS).
		"background.title":     "Termote is still running",
		"background.body.tray": "Notifications and the count of waiting agents go on. To quit, choose Quit Termote in the tray icon's menu.",
		"background.body.dock": "Notifications and the count on the Dock icon go on. To quit, press Cmd+Q or choose Quit in the Dock icon's menu.",
		// A global shortcut kept that the OS refused at start
		// (global_shortcuts.go).
		"shortcut.failedTitle": "A Termote shortcut is not working",
		"shortcut.failedBody":  "%s is used by another app or by the system. Choose another key in Settings > Desktop app.",
		// Another copy of the app holds its lock but never answered
		// (primary.go).
		"instance.title":    "Termote is already running",
		"instance.noAnswer": "Another copy of Termote is running but does not answer. Quit it from its tray icon or Dock icon (or end termote-desktop in the system's task manager), then open Termote again.",
		"instance.ok":       "OK",

		// The choice of target.
		// A termote:// link to a pane of another target than the one open.
		"link.switchTitle": "Open a pane of another target?",
		"link.switchBody":  "This link opens a pane of %s. Switch to it?",
		"link.switch":      "Switch",

		"pick.title":   "Choose a Termote",
		"pick.message": "Which Termote should the app open? The choice is kept; change it later in the Termote menu (the tray icon on Windows and Linux).",

		// Server control.
		"server.title.start":   "Start Termote",
		"server.title.stop":    "Stop Termote",
		"server.title.restart": "Restart Termote",
		"server.yes.start":     "Start",
		"server.yes.stop":      "Stop",
		"server.yes.restart":   "Restart",
		"server.confirm.start": "Start Termote on %s?\n\nThe first start registers it as a service of your account, without a web port: " +
			"it starts again at each login. Turn web access on later from the Termote menu.",
		"server.confirm.startWith": "Start Termote on %s with %s?\n\nThe first start registers it as a service of your account, without a web port: " +
			"it starts again at each login. Change the backend later in Settings.",
		// The first start's choice of terminal backend (MuxChoiceText).
		"server.confirm.mux": "Start Termote on %s? Choose its terminal backend:\n\n%s\n\n" +
			"The first start registers it as a service of your account, without a web port: it starts again at each login. " +
			"Change the backend later in Settings.",
		"mux.tmux":   "one tmux session, its windows shown as tabs",
		"mux.psmux":  "one psmux session, its windows shown as tabs",
		"mux.herdr":  "Herdr workspaces; Termote starts Herdr when it does not run",
		"mux.zellij": "Zellij sessions",
		"mux.hc":     "the terminals herdr-app shows; Termote starts the core when it does not run",
		"server.confirm.stop": "Stop Termote on %s?\n\nEvery device connected to it (browsers, phones, this app) loses its terminals until it starts again. " +
			"The programs running in the terminals keep running.",
		"server.confirm.restart": "Restart Termote on %s?\n\nEvery device connected to it reconnects after a moment. " +
			"The programs running in the terminals keep running.",

		// Install.
		"install.title":         "Install Termote",
		"install.title.backend": "Install and start",
		"install.yes":           "Install",
		"install.confirm": "Install Termote on %s?\n\nThe app runs Termote's installer, the copy it carries of " +
			"https://termote.ohnice.app/%s: it downloads the newest release from GitHub, checks its checksum and " +
			"signature, and puts it in %s, without administrator rights. Then it starts Termote as a service of " +
			"your account, without a web port: it starts again at each login.",
		// What the install adds (withBackendText, BackendConfirmText): a
		// backend's name, then its note.
		"install.confirm.withNone": "Termote also needs a program that keeps your terminals open. When none is there, the app installs %s too. %s",
		"install.confirm.with":     "The app installs %s too, unless it is there already, and Termote uses it. %s",
		"switch.title":             "Terminal backend",
		"switch.yes":               "Move to %s",
		"switch.yes.back":          "Go back to %s",
		"switch.ask.move":          "Move from %s to %s on %s?",
		"switch.ask.back":          "Go back from %s to %s on %s?",
		"switch.ask.resume":        "Go on with the move to %s on %s?",
		"switch.makes":             "Made there: workspaces %d, tabs %d, panes %d, with their names and folders and about the same splits.",
		"switch.kept":              "Workspaces the last move made that are not made again while they are still there: %d.",
		"switch.back":              "Your workspaces in %s are still there. Nothing is made again.",
		"switch.stay":              "Workspaces that are only in %s: %d. You see them again when you move to it.",
		"switch.asTabs":            "This backend cannot split panes there. Panes that become a tab in the same workspace: %d.",
		"switch.skipped":           "Skipped, because the folder is gone or cannot be opened:",
		"switch.stays":             "Programs that run, their output and the agents' conversations stay in %s, which is not stopped or changed. Jobs and questions of those agents wait until you go back.",
		"switch.stays.some":        "Programs that run, their output and the agents that do not come along stay in %s, which is not stopped. Jobs and questions of those agents wait until you go back.",
		"switch.running":           "Still running there, and not seen in Termote until you go back:",
		"switch.more":              "and %d more",
		"switch.install":           "%s is not there yet and is installed first. %s",
		"switch.drop":              "Termote restarts: every connected device drops for a moment.",
		"switch.yes.agents":        "%s with agents (%d)",
		"switch.agents":            "Idle agents that can come along, if you choose that, else they stay: %d. Each is ended in %s and its conversation goes on in %s:",
		"switch.agents.mode":       "They start again in their default permission mode, which may not be the one they ran in.",
		"switch.agents.stay":       "Agents that cannot come along now: %d. They stay in %s.",
		"switch.agents.windows":    "Agents cannot come along on Windows: there is no clean way to end one. They stay where they run.",
		"switch.agents.ask":        "Take the idle agents along too?",
		"backend.confirm": "Install %s on %s, then start Termote?\n\n%s\n\nThe first start registers Termote as a service of your account, " +
			"without a web port: it starts again at each login.",
		"backend.note.hc": "Termote runs the copy it carries of herdr-core's installer: it downloads the release from releases.herdr.dev, " +
			"checks its SHA-256 and puts it in %s, for your account only. herdr-core is an early version.",
		"backend.note.hc.linux": "Termote runs the copy it carries of herdr-core's installer: it downloads the release from releases.herdr.dev, " +
			"checks its SHA-256 and puts it in %s, for your account only. herdr-core is an early version, and its files are not signed. " +
			"When it starts it turns on systemd linger for your account: your services then keep running after you log out.",
		"backend.note.hc.windows": "Termote runs the copy it carries of herdr-core's installer: it downloads the release from releases.herdr.dev, " +
			"checks its SHA-256 and puts it in %s, for your account only. herdr-core is an early version, and its files are not signed.",
		"backend.note.herdr": "Termote runs the copy it carries of Herdr's installer: it downloads the release that herdr.dev names, " +
			"checks its SHA-256 and puts it in %s, for your account only.",
		"backend.note.command": "Termote runs: %s",
		"backend.note.winget":  "This accepts the agreements of winget's source and of the package.",

		// Web access.
		"web.title":      "Web access",
		"web.notRunning": "The Termote server is not running.",
		"web.yes.on":     "Turn on",
		"web.yes.off":    "Turn off",
		"web.confirm.on": "Turn web access on?\n\ntermote restarts and listens on port %d again, on this computer only " +
			"unless LAN, Tailscale or Cloudflare is set: a browser can then open it with the password or a paired device. " +
			"Open terminals reconnect; anyone signed in with the password, this app too, has to sign in again (a paired device stays signed in).",
		"web.confirm.onMoved": "Turn web access on?\n\nPort %d is in use by another program, so termote restarts and " +
			"listens on port %d instead, on this computer only, and keeps that port: a browser that opened the old address " +
			"has to open the new one. Open terminals reconnect; anyone signed in with the password, this app too, has to " +
			"sign in again (a paired device stays signed in).",
		"web.moved":      "Web access is on. Port %d was in use, so Termote now answers at %s.",
		"web.yes.offAll": "Turn all off",
		"web.confirm.offExposed": "Termote is open beyond this computer right now:\n%s\n\nTurning web access off turns " +
			"these off too: phones, browsers and other computers that reach Termote through them lose access. termote " +
			"restarts without a TCP port (%d); this app and the Termote command keep working. Open terminals reconnect; " +
			"anyone signed in with the password, this app too, has to sign in again (a paired device stays signed in).",
		"web.open.lan":        "LAN (other devices on your network)",
		"web.open.tailscale":  "Tailscale",
		"web.open.cloudflare": "Cloudflare Tunnel",
		"web.open.proxy":      "Behind a proxy, client address from the header",
		"web.offExposed.tunnel": "Then stop the tunnel or reverse proxy you run that points at port %d (cloudflared, " +
			"ngrok, a web server): nothing holds that port any more.",
		"web.offExposed.remembered": "The app remembers them, and offers to open them again when you turn web access on from the menu. Settings keeps their names.",
		// Turning it on again with what turning it off cleared.
		"web.yes.asBefore": "As before",
		"web.yes.here":     "This computer only",
		"web.confirm.restore": "Turn web access on as before?\n\nWhen you turned it off, these went off too. As before, they open " +
			"again, and other devices can reach Termote through them:\n%s\n\nFor this computer only, they stay off. " +
			"Either way termote restarts and listens on port %d. Open terminals reconnect; anyone signed in with the " +
			"password, this app too, has to sign in again (a paired device stays signed in).",
		"web.restore.moved": "Port %d is in use by another program, so Termote listens on port %d instead, and keeps that " +
			"port: links to the old one stop working.",
		"web.restore.trust": "The app does not trust the network this computer is on now. If you have not trusted it, " +
			"Termote warns you, or refuses other devices if you block them on such networks (termote network).",
		"web.restore.tunnel":  "As before, also start the tunnel or reverse proxy you run again, pointing at port %d (cloudflared, ngrok, a web server).",
		"web.restore.yesNo":   "Yes opens them again. No asks about turning web access on for this computer only.",
		"web.restore.refused": "Web access cannot be turned on as before: %s\n\nYou can turn it on for this computer only, and the rest in Settings later.",
		"web.confirm.off": "Turn web access off?\n\ntermote restarts without a TCP port (%d): no browser, on this computer or " +
			"another, can reach it any more. This app and the Termote command keep working. Open terminals reconnect; " +
			"anyone signed in with the password, this app too, has to sign in again (a paired device stays signed in).",

		// Updates.
		"update.title":        "Update Termote",
		"update.titleApp":     "Update the app",
		"update.yes":          "Update",
		"update.yesBoth":      "Update server and app",
		"update.yesAppOnly":   "App only",
		"update.from":         " from v%s",
		"update.withBrew":     " with Homebrew (brew upgrade termote, then termote restart)",
		"update.confirm":      "Update Termote on %s%s to the newest release%s? The server restarts; open terminals reconnect. When the new Termote is much newer, the desktop app may need an update too.",
		"update.storeWarn":    "\n\nThe Microsoft Store updates this app: until it does, the app may not open the new version of Termote.",
		"update.brewTitle":    "Update with Homebrew",
		"update.brewYes":      "Update with Homebrew",
		"update.brewConfirm":  "Termote on %s was installed with Homebrew. Update it with brew upgrade termote, then termote restart?",
		"update.selfBoth":     "Update Termote on %s%s to the newest release, then this app (v%s) to the same version? The server restarts first: open terminals, browsers and phones connected to it reconnect after a moment.",
		"update.selfApp":      "Update this app from v%s to v%s, the version of Termote on %s?",
		"update.selfAppNew":   "Update this app from v%s to v%s, the newest release?",
		"update.selfAlso":     "Choose “%s” to update only this app, to v%s.",
		"update.selfAhead":    "Termote on %s stays on its current version: some new features may work only once it is updated, and if it becomes too old for the app, the app shows how to update it.",
		"update.selfAlsoPast": "Choose “%s” to update only this app, to v%s; Termote on %s then stays on its current version and may need an update for some new features.",
		"update.selfAfter":    "The app then downloads it in the background and asks you to restart when it is ready, or installs it when you quit; close its other windows before that. Your settings and sign-ins stay.",

		// Start options.
		"options.title":        "Termote options",
		"options.yes":          "Apply",
		"options.confirm":      "Change the options of Termote on %s?",
		"options.noAuth":       "Sign-in turns off: anyone who can reach port %d controls your terminals without a password.",
		"options.webNoAuth":    "The web port opens without sign-in: anyone who can reach port %d controls your terminals without a password.",
		"options.lan":          "Every device on your network can open Termote at this computer's address, port %d.",
		"options.trustNetwork": "The networks this computer is on when Termote restarts become trusted, if Termote can identify them. On a network that is not trusted, Termote warns you while LAN access is on.",
		"options.tailscale":    "Every device of your tailnet can open Termote at https://%s.",
		"options.cloudflare":   "The Internet can reach Termote through your Cloudflare Tunnel at https://%s: put Cloudflare Access in front of it.",
		"options.host":         "A browser that opens Termote as %s is let in.",
		"options.localUser":    "The account %s on this computer gets a shell with your rights.",
		"options.socketNoAuth": "Every program of yours can control the terminals through the backend's socket, without a password.",
		"options.proxyHeader":  "Termote takes the client's address from %s: right only when Termote sits behind that proxy; otherwise anyone can fake their address.",
		"options.signOut":      "Every phone, other computer and this app has to pair again; the app pairs itself again.",
		"options.path":         "%s shows in Files for every paired device.",
		"options.mux":          "The open tabs belong to %s: they keep running, but show again only once you switch back to it.",
		"options.port":         "Links to port %d stop working; Termote answers on port %d.",
		"options.fresh":        "A new password is set, a random one. Termote does not store it, so it is never shown.",
		"options.ownPassword":  "The password you typed becomes the new password.",
		"options.warning":      "Termote says: %s",
		"options.restarts":     "Termote on %s restarts: other devices lose their connection for a few seconds.",
		"options.starts":       "Termote on %s starts with these options.",

		// Pairing a device.
		"phone.title":       "Pair a device",
		"phone.yes":         "Make the code",
		"phone.accessView":  "view only: it sees your terminals but cannot type in them",
		"phone.accessFull":  "full access",
		"phone.lasts":       "for %s",
		"phone.lastsNever":  "with no time limit",
		"phone.expires.1d":  "1 day",
		"phone.expires.7d":  "7 days",
		"phone.expires.30d": "30 days",
		"phone.expires.90d": "90 days",
		"phone.confirm":     "Make a pairing code for a device named %q, with %s, signed in %s?\n\nThe QR code opens %s on Termote on %s. It works once, within 5 minutes.",
		"phone.fullWarn":    "⚠ Whoever scans it can type in every terminal and change your files, as you can. Show it only to your own phone.",

		// Logs.
		"logs.cleanTitle":   "Empty the logs",
		"logs.cleanYes":     "Empty them",
		"logs.cleanConfirm": "Empty the logs of Termote on %s?\n\nWhat they hold now is gone for good: save them first if you may need them. Termote keeps logging into them.",

		// Machines.
		"machine.connectTitle": "Add a machine",
		"machine.connectYes":   "Connect",
		"machine.connect": "Connect to %s to add it to Termote on %s?\n\nTermote runs your own ssh (your ~/.ssh/config, a jump host too) to read the machine's host key. " +
			"It does not log in yet, and changes nothing there.",
		"machine.keyTitle":        "Host key of %s",
		"machine.keyYes":          "It is %s",
		"machine.keyHead":         "Is this machine %s?\n\nThe host key it offers:",
		"machine.keyKnown":        "(in your known_hosts)",
		"machine.keyVia":          "It is reached through %s.",
		"machine.keyTrusted":      "Your ssh already trusts it for this host.",
		"machine.keyCompare":      "Compare it with the machine's own (on it: ssh-keygen -lf on the matching /etc/ssh/ssh_host_*_key.pub).",
		"machine.keyOnly":         "Termote trusts only this key for it: a machine that offers another one is refused.",
		"machine.addTitle":        "Add %s",
		"machine.yes":             "Yes",
		"machine.allowKeyYes":     "Install the key",
		"machine.allowKey":        "Your ssh adds one line to ~/.ssh/authorized_keys there: Termote's key, which can only run 'termote bridge' (no shell, no forwarding).",
		"machine.allowInstallYes": "Install",
		"machine.allowInstall":    "Your ssh runs the online installer there (it checks the release's checksum and signature), then starts Termote.",
		"machine.allowUpdateYes":  "Update",
		"machine.allowUpdate":     "Every terminal connected to that Termote reconnects.",
		"machine.removeTitle":     "Remove %s",
		"machine.remove": "Remove %s from Termote on %s?\n\nTermote's key can also be taken off the machine (your ssh removes its line from ~/.ssh/authorized_keys there), " +
			"or stay there for when you add it again.",
		"machine.removeWithKey": "Remove, and its key there",
		"machine.removeKeepKey": "Remove, keep its key there",
		"machine.userKeyTitle":  "Create an SSH key",
		"machine.userKeyYes":    "Create the key",
		"machine.userKey": "Create an SSH key for you on %s?\n\nssh-keygen makes ~/.ssh/id_ed25519 without a passphrase: anyone who can read your files can use it to log in " +
			"wherever you add it. To protect it with a passphrase, make it yourself (ssh-keygen -t ed25519) and load it into your ssh-agent, then check again.",

		// Notifications.
		// A blocked notification's buttons (notify_answer.go), and the
		// notice of a click that was not answered.
		"notify.action.allowOnce":     "Allow once",
		"notify.action.deny":          "Deny",
		"notify.answer.typeInPane":    "Open the pane to type another answer",
		"notify.answer.hiddenPreview": "Agent needs you",
		"notify.answer.locked":        "Unlock the computer to answer from a notification",
		"notify.answer.stale":         "This notification is out of date; open the pane to answer",
		"notify.answer.changed":       "The question changed; open the pane to answer",
		"notify.answer.viewOnly":      "This device can only view",
		"notify.answer.refused":       "That answer is only given in the pane",
		"notify.answer.notConfirmed":  "Answer sent, but the dialog is still open",
		"notify.answer.failed":        "Termote could not send the answer",
		"notify.reply.placeholder":    "Message the agent",
		"notify.reply.send":           "Send",
		"notify.reply.open":           "Reply",
		"notify.reply.draft":          "The agent's input box has a draft. Your message was kept; open the pane to send it",
		"notify.reply.sessionChanged": "The agent moved to another session. Your message was kept",
		"notify.reply.shell":          "A message starting with \"!\" is not sent from a notification. It was kept",
		"notify.reply.notReady":       "The agent cannot take a message now. Your message was kept",
		"notify.reply.tooLong":        "The message is longer than 16 KB. It was kept",
		"notify.reply.stale":          "This notification is out of date. Your message was kept",
		"notify.reply.failed":         "Termote could not send the message. It was kept",
		"notify.reply.locked":         "Unlock the computer to send from a notification. Your message was kept",
		"notify.reply.lost":           "This notification is out of date; open the pane to send your message",
		"notify.title":                "Notifications",
		"notify.cannot":               "Termote cannot show notifications: %s",
		"notify.noService": "Termote cannot show notifications: no notification service answers on this desktop's session bus " +
			"(org.freedesktop.Notifications). Start one (your desktop's, or dunst or mako), then restart the app.",
	},
	"vi": {
		"cancel": "Hủy",

		"unsaved.title.quit":    "Thoát mà không lưu?",
		"unsaved.title.close":   "Đóng mà không lưu?",
		"unsaved.title.restart": "Khởi động lại mà không lưu?",
		"unsaved.message":       "Có file bạn đang sửa chưa được lưu. Các thay đổi đó sẽ mất.",
		"unsaved.yes.quit":      "Vẫn thoát",
		"unsaved.yes.close":     "Vẫn đóng",
		"unsaved.yes.restart":   "Vẫn khởi động lại",

		"target.local":       "Máy này",
		"target.localInText": "máy này",

		"menu.target":            "Chọn Termote",
		"menu.web":               "Truy cập web",
		"menu.openWeb":           "Mở trong trình duyệt",
		"menu.copyWeb":           "Sao chép %s",
		"menu.copyWebNone":       "Sao chép địa chỉ web",
		"menu.version":           "Phiên bản server %s",
		"menu.versionUnknown":    "Chưa rõ phiên bản server",
		"menu.reload":            "Tải lại",
		"menu.openLogs":          "Mở thư mục log",
		"menu.quit":              "Thoát Termote",
		"menu.show":              "Mở Termote",
		"menu.view":              "Xem",
		"menu.zoomReset":         "Cỡ thật",
		"menu.zoomIn":            "Phóng to",
		"menu.zoomOut":           "Thu nhỏ",
		"menu.fullscreen":        "Bật/tắt toàn màn hình",
		"menu.awake":             "Không cho máy ngủ khi agent đang làm việc",
		"menu.awakeBattery":      "Cả khi dùng pin",
		"menu.awakeHoldingOne":   "Đang giữ máy không ngủ: 1 agent đang làm việc",
		"menu.awakeHolding":      "Đang giữ máy không ngủ: %d agent đang làm việc",
		"menu.awakePending":      "Đang giữ máy không ngủ: còn việc sắp chạy tiếp",
		"tray.tooltipAwake":      "Termote: %s",
		"menu.waiting":           "Agent đang chờ (%d)",
		"menu.waitingNone":       "Không có agent nào đang chờ",
		"menu.waitingBlocked":    "cần bạn",
		"menu.waitingDone":       "đã xong",
		"menu.waitingMore":       "%d agent khác…",
		"menu.waitingHidden":     "%d agent trong workspace ẩn",
		"menu.waitingTooltip":    "%d agent đang chờ",
		"menu.waitingTooltipOne": "1 agent đang chờ",

		"background.title":     "Termote vẫn đang chạy",
		"background.body.tray": "Bạn vẫn nhận thông báo và thấy số agent đang chờ. Muốn thoát hẳn, chọn Thoát Termote trong menu của biểu tượng ở khay hệ thống.",
		"background.body.dock": "Bạn vẫn nhận thông báo và thấy số đếm trên biểu tượng Dock. Muốn thoát hẳn, bấm Cmd+Q hoặc chọn Thoát trong menu của biểu tượng Dock.",
		"shortcut.failedTitle": "Một phím tắt của Termote không hoạt động",
		"shortcut.failedBody":  "%s đang được ứng dụng khác hoặc hệ thống dùng. Hãy chọn phím khác trong Cài đặt > Ứng dụng desktop.",
		"instance.title":       "Termote đã chạy sẵn",
		"instance.noAnswer":    "Một bản Termote khác đang chạy nhưng không phản hồi. Hãy thoát nó từ biểu tượng ở khay hệ thống hoặc Dock (hoặc kết thúc termote-desktop trong trình quản lý tác vụ của hệ thống), rồi mở lại Termote.",
		"instance.ok":          "OK",

		"link.switchTitle": "Mở pane của một Termote khác?",
		"link.switchBody":  "Link này mở một pane của %s. Chuyển sang đó?",
		"link.switch":      "Chuyển",

		"pick.title":   "Chọn Termote",
		"pick.message": "Ứng dụng nên mở Termote nào? Lựa chọn này được lưu lại; muốn đổi thì vào menu Termote (biểu tượng ở khay hệ thống trên Windows và Linux).",

		"server.title.start":   "Khởi động Termote",
		"server.title.stop":    "Dừng Termote",
		"server.title.restart": "Khởi động lại Termote",
		"server.yes.start":     "Khởi động",
		"server.yes.stop":      "Dừng",
		"server.yes.restart":   "Khởi động lại",
		"server.confirm.start": "Khởi động Termote trên %s?\n\nLần khởi động đầu tiên đăng ký Termote làm dịch vụ của tài khoản bạn và không mở cổng web; " +
			"từ đó mỗi lần bạn đăng nhập máy, Termote sẽ tự chạy. Muốn bật truy cập web thì vào menu Termote.",
		"server.confirm.startWith": "Khởi động Termote trên %s với %s?\n\nLần khởi động đầu tiên đăng ký Termote làm dịch vụ của tài khoản bạn và không mở cổng web; " +
			"từ đó mỗi lần bạn đăng nhập máy, Termote sẽ tự chạy. Sau này muốn đổi backend thì vào Cài đặt.",
		"server.confirm.mux": "Khởi động Termote trên %s? Hãy chọn backend terminal:\n\n%s\n\n" +
			"Lần khởi động đầu tiên đăng ký Termote làm dịch vụ của tài khoản bạn và không mở cổng web; " +
			"từ đó mỗi lần bạn đăng nhập máy, Termote sẽ tự chạy. Sau này muốn đổi backend thì vào Cài đặt.",
		"mux.tmux":   "một phiên tmux, mỗi cửa sổ là một tab",
		"mux.psmux":  "một phiên psmux, mỗi cửa sổ là một tab",
		"mux.herdr":  "các workspace của Herdr; Herdr chưa chạy thì Termote tự mở",
		"mux.zellij": "các phiên Zellij",
		"mux.hc":     "các terminal mà herdr-app hiển thị; core chưa chạy thì Termote tự mở",
		"server.confirm.stop": "Dừng Termote trên %s?\n\nMọi thiết bị đang kết nối (trình duyệt, điện thoại, ứng dụng này) sẽ mất terminal cho tới khi Termote chạy lại. " +
			"Các chương trình trong terminal vẫn tiếp tục chạy.",
		"server.confirm.restart": "Khởi động lại Termote trên %s?\n\nMọi thiết bị đang kết nối sẽ kết nối lại sau giây lát. " +
			"Các chương trình trong terminal vẫn tiếp tục chạy.",

		"install.title":         "Cài Termote",
		"install.title.backend": "Cài và khởi động",
		"install.yes":           "Cài đặt",
		"install.confirm": "Cài Termote trên %s?\n\nỨng dụng chạy trình cài đặt của Termote (bản sao của " +
			"https://termote.ohnice.app/%s đi kèm ứng dụng): trình cài đặt tải bản phát hành mới nhất từ GitHub, kiểm tra checksum và " +
			"chữ ký, rồi đặt vào %s mà không cần quyền quản trị. Sau đó ứng dụng khởi động Termote làm dịch vụ của " +
			"tài khoản bạn và không mở cổng web; từ đó mỗi lần bạn đăng nhập máy, Termote sẽ tự chạy.",
		"install.confirm.withNone": "Termote còn cần một chương trình để giữ các terminal của bạn luôn mở. Nếu máy chưa có, ứng dụng sẽ cài thêm %s. %s",
		"install.confirm.with":     "Ứng dụng sẽ cài thêm %s nếu máy chưa có, và Termote sẽ dùng backend này. %s",
		"switch.title":             "Backend terminal",
		"switch.yes":               "Chuyển sang %s",
		"switch.yes.back":          "Quay lại %s",
		"switch.ask.move":          "Chuyển từ %s sang %s trên %s?",
		"switch.ask.back":          "Chuyển từ %s về lại %s trên %s?",
		"switch.ask.resume":        "Chuyển nốt sang %s trên %s?",
		"switch.makes":             "Termote sẽ tạo ở đó %d workspace, %d tab và %d pane: giữ nguyên tên và thư mục, cách chia pane gần như cũ.",
		"switch.kept":              "Số workspace đã tạo ở lần chuyển trước, nếu vẫn còn thì không tạo lại: %d.",
		"switch.back":              "Các workspace của bạn trong %s vẫn còn nguyên, Termote không phải tạo lại gì.",
		"switch.stay":              "Số workspace chỉ có trong %s: %d. Khi chuyển về đó, bạn sẽ thấy lại chúng.",
		"switch.asTabs":            "Ở đó, backend này không chia được pane. Số pane sẽ chuyển thành tab trong cùng workspace: %d.",
		"switch.skipped":           "Bỏ qua vì thư mục không còn hoặc không mở được:",
		"switch.stays":             "Chương trình đang chạy, nội dung đã in ra và hội thoại của các agent sẽ ở lại trong %s; backend này không bị dừng hay thay đổi. Việc và câu hỏi của các agent đó sẽ chờ đến khi bạn quay lại.",
		"switch.stays.some":        "Chương trình đang chạy, nội dung đã in ra và các agent không chuyển theo sẽ ở lại trong %s; backend này không bị dừng. Việc và câu hỏi của các agent đó sẽ chờ đến khi bạn quay lại.",
		"switch.running":           "Vẫn chạy ở đó, nhưng không hiện trong Termote cho đến khi bạn quay lại:",
		"switch.more":              "và %d mục khác",
		"switch.install":           "Ở đó chưa có %s nên Termote sẽ cài trước. %s",
		"switch.drop":              "Termote sẽ khởi động lại: mọi thiết bị đang kết nối sẽ mất kết nối trong giây lát.",
		"switch.yes.agents":        "%s cùng %d agent",
		"switch.agents":            "Số agent đang rảnh có thể chuyển theo nếu bạn chọn, không thì ở lại: %d. Mỗi agent sẽ được tắt trong %s rồi tiếp tục hội thoại của mình trong %s:",
		"switch.agents.mode":       "Các agent này sẽ chạy lại ở chế độ quyền mặc định, có thể khác với chế độ trước đó.",
		"switch.agents.stay":       "Số agent hiện chưa chuyển theo được: %d. Các agent này ở lại trong %s.",
		"switch.agents.windows":    "Trên Windows, agent không chuyển theo được vì không có cách tắt an toàn. Các agent vẫn ở lại chỗ cũ.",
		"switch.agents.ask":        "Chuyển luôn cả các agent đang rảnh?",
		"backend.confirm": "Cài %s trên %s rồi khởi động Termote?\n\n%s\n\nLần khởi động đầu tiên đăng ký Termote làm dịch vụ của tài khoản bạn " +
			"và không mở cổng web; từ đó mỗi lần bạn đăng nhập máy, Termote sẽ tự chạy.",
		"backend.note.hc": "Termote chạy trình cài đặt của herdr-core (bản sao đi kèm Termote): trình cài đặt tải bản phát hành từ releases.herdr.dev, " +
			"kiểm tra SHA-256 rồi đặt vào %s, chỉ dành cho tài khoản của bạn. herdr-core còn ở giai đoạn đầu phát triển.",
		"backend.note.hc.linux": "Termote chạy trình cài đặt của herdr-core (bản sao đi kèm Termote): trình cài đặt tải bản phát hành từ releases.herdr.dev, " +
			"kiểm tra SHA-256 rồi đặt vào %s, chỉ dành cho tài khoản của bạn. herdr-core còn ở giai đoạn đầu phát triển và các file của nó không có chữ ký. " +
			"Khi khởi động, herdr-core bật systemd linger cho tài khoản của bạn, nên các dịch vụ của bạn vẫn chạy sau khi bạn đăng xuất.",
		"backend.note.hc.windows": "Termote chạy trình cài đặt của herdr-core (bản sao đi kèm Termote): trình cài đặt tải bản phát hành từ releases.herdr.dev, " +
			"kiểm tra SHA-256 rồi đặt vào %s, chỉ dành cho tài khoản của bạn. herdr-core còn ở giai đoạn đầu phát triển và các file của nó không có chữ ký.",
		"backend.note.herdr": "Termote chạy trình cài đặt của Herdr (bản sao đi kèm Termote): trình cài đặt tải bản phát hành mà herdr.dev công bố, " +
			"kiểm tra SHA-256 rồi đặt vào %s, chỉ dành cho tài khoản của bạn.",
		"backend.note.command": "Termote chạy: %s",
		"backend.note.winget":  "Cài đặt nghĩa là bạn đồng ý với điều khoản của nguồn winget và của gói này.",

		"web.title":      "Truy cập web",
		"web.notRunning": "Server Termote chưa chạy.",
		"web.yes.on":     "Bật",
		"web.yes.off":    "Tắt",
		"web.confirm.on": "Bật truy cập web?\n\nTermote sẽ khởi động lại và mở cổng %d, chỉ máy này vào được, trừ khi đã bật " +
			"LAN, Tailscale hoặc Cloudflare: khi đó trình duyệt mở được Termote bằng mật khẩu hoặc từ thiết bị đã ghép. " +
			"Các terminal đang mở sẽ kết nối lại; ai đăng nhập bằng mật khẩu, kể cả ứng dụng này, phải đăng nhập lại (thiết bị đã ghép vẫn giữ đăng nhập).",
		"web.confirm.onMoved": "Bật truy cập web?\n\nChương trình khác đang dùng cổng %d, nên Termote khởi động lại và " +
			"mở cổng %d thay thế, chỉ máy này vào được, và giữ cổng đó cho các lần sau: trình duyệt đã mở địa chỉ cũ phải " +
			"mở địa chỉ mới. Các terminal đang mở sẽ kết nối lại; ai đăng nhập bằng mật khẩu, kể cả ứng dụng này, phải " +
			"đăng nhập lại (thiết bị đã ghép vẫn giữ đăng nhập).",
		"web.moved":      "Đã bật truy cập web. Cổng %d đã có chương trình khác dùng nên giờ địa chỉ của Termote là %s.",
		"web.yes.offAll": "Tắt tất cả",
		"web.confirm.offExposed": "Termote đang truy cập được từ bên ngoài máy này:\n%s\n\nTắt truy cập web sẽ tắt luôn những cách " +
			"này: điện thoại, trình duyệt và máy khác đang vào Termote qua đó sẽ mất quyền truy cập. Termote khởi động " +
			"lại mà không mở cổng TCP (%d); ứng dụng này và lệnh termote vẫn hoạt động. Các terminal đang mở sẽ kết nối " +
			"lại; ai đăng nhập bằng mật khẩu, kể cả ứng dụng này, phải đăng nhập lại (thiết bị đã ghép vẫn giữ đăng nhập).",
		"web.open.lan":        "LAN (các thiết bị khác trong mạng của bạn)",
		"web.open.tailscale":  "Tailscale",
		"web.open.cloudflare": "Cloudflare Tunnel",
		"web.open.proxy":      "Sau proxy, địa chỉ client lấy từ header",
		"web.offExposed.tunnel": "Sau đó hãy dừng tunnel hoặc reverse proxy mà bạn chạy để trỏ vào cổng %d (cloudflared, " +
			"ngrok, web server): cổng đó không còn chương trình nào lắng nghe nữa.",
		"web.offExposed.remembered": "Ứng dụng ghi nhớ những cách này; khi bạn bật lại truy cập web từ menu, ứng dụng sẽ hỏi bạn có muốn mở lại chúng không. Các tên đã nhập vẫn còn trong Cài đặt.",
		"web.yes.asBefore":          "Như trước",
		"web.yes.here":              "Chỉ máy này",
		"web.confirm.restore": "Bật truy cập web như trước?\n\nKhi bạn tắt truy cập web, những cách dưới đây cũng tắt theo. Nếu bật " +
			"như trước, chúng sẽ mở lại và thiết bị khác vào được Termote qua đó:\n%s\n\nNếu chỉ bật cho máy này, chúng vẫn " +
			"tắt. Dù chọn cách nào, Termote cũng khởi động lại và mở cổng %d. Các terminal đang mở sẽ kết nối lại; ai đăng " +
			"nhập bằng mật khẩu, kể cả ứng dụng này, phải đăng nhập lại (thiết bị đã ghép vẫn giữ đăng nhập).",
		"web.restore.moved": "Chương trình khác đang dùng cổng %d, nên Termote mở cổng %d thay thế và giữ cổng đó cho các " +
			"lần sau: các link tới cổng cũ sẽ không dùng được nữa.",
		"web.restore.trust": "Ứng dụng không tự thêm mạng máy này đang kết nối vào danh sách mạng tin cậy. Nếu bạn chưa tin cậy mạng này, Termote " +
			"sẽ cảnh báo bạn, hoặc từ chối thiết bị khác nếu bạn đã bật chặn ở mạng chưa tin cậy (termote network).",
		"web.restore.tunnel":  "Nếu bật như trước, bạn cũng cần chạy lại tunnel hoặc reverse proxy của mình, trỏ vào cổng %d (cloudflared, ngrok, web server).",
		"web.restore.yesNo":   "Chọn Yes (Có) để mở lại. Chọn No (Không) thì ứng dụng sẽ hỏi bạn có muốn chỉ bật cho máy này không.",
		"web.restore.refused": "Không thể bật truy cập web như trước: %s\n\nBạn có thể chỉ bật cho máy này, những phần còn lại thì bật sau trong Cài đặt.",
		"web.confirm.off": "Tắt truy cập web?\n\nTermote khởi động lại mà không mở cổng TCP (%d): không trình duyệt nào, trên máy này hay " +
			"máy khác, vào được nữa. Ứng dụng này và lệnh termote vẫn hoạt động. Các terminal đang mở sẽ kết nối lại; " +
			"ai đăng nhập bằng mật khẩu, kể cả ứng dụng này, phải đăng nhập lại (thiết bị đã ghép vẫn giữ đăng nhập).",

		"update.title":        "Cập nhật Termote",
		"update.titleApp":     "Cập nhật ứng dụng",
		"update.yes":          "Cập nhật",
		"update.yesBoth":      "Cập nhật server và ứng dụng",
		"update.yesAppOnly":   "Chỉ ứng dụng",
		"update.from":         " từ v%s",
		"update.withBrew":     " bằng Homebrew (brew upgrade termote, rồi termote restart)",
		"update.confirm":      "Cập nhật Termote trên %s%s lên bản phát hành mới nhất%s? Server sẽ khởi động lại; các terminal đang mở sẽ kết nối lại. Nếu Termote mới hơn nhiều, có thể ứng dụng desktop cũng cần cập nhật.",
		"update.storeWarn":    "\n\nỨng dụng này được cập nhật qua Microsoft Store: cho tới lúc đó, ứng dụng có thể chưa mở được Termote bản mới.",
		"update.brewTitle":    "Cập nhật bằng Homebrew",
		"update.brewYes":      "Cập nhật bằng Homebrew",
		"update.brewConfirm":  "Termote trên %s được cài bằng Homebrew. Cập nhật bằng brew upgrade termote, rồi termote restart?",
		"update.selfBoth":     "Cập nhật Termote trên %s%s lên bản phát hành mới nhất, rồi cập nhật ứng dụng này (v%s) lên cùng phiên bản? Server khởi động lại trước: các terminal, trình duyệt và điện thoại đang kết nối sẽ kết nối lại sau giây lát.",
		"update.selfApp":      "Cập nhật ứng dụng này từ v%s lên v%s, phiên bản của Termote trên %s?",
		"update.selfAppNew":   "Cập nhật ứng dụng này từ v%s lên v%s (bản phát hành mới nhất)?",
		"update.selfAlso":     "Chọn “%s” để chỉ cập nhật ứng dụng này lên v%s.",
		"update.selfAhead":    "Termote trên %s vẫn ở phiên bản hiện tại: một vài tính năng mới có thể chỉ dùng được sau khi cập nhật Termote, và nếu Termote quá cũ so với ứng dụng, ứng dụng sẽ hướng dẫn cách cập nhật.",
		"update.selfAlsoPast": "Chọn “%s” để chỉ cập nhật ứng dụng này lên v%s; khi đó Termote trên %s vẫn ở phiên bản hiện tại và có thể cần cập nhật để dùng một vài tính năng mới.",
		"update.selfAfter":    "Sau đó ứng dụng tải bản mới ở chế độ nền, tải xong sẽ hỏi bạn khởi động lại, hoặc tự cài khi bạn thoát; trước lúc đó hãy đóng các cửa sổ khác của ứng dụng. Cài đặt và thông tin đăng nhập vẫn được giữ.",

		"options.title":        "Tùy chọn Termote",
		"options.yes":          "Áp dụng",
		"options.confirm":      "Đổi tùy chọn của Termote trên %s?",
		"options.noAuth":       "Đăng nhập sẽ tắt: ai vào được cổng %d đều điều khiển terminal của bạn mà không cần mật khẩu.",
		"options.webNoAuth":    "Cổng web mở mà không cần đăng nhập: ai vào được cổng %d đều điều khiển terminal của bạn mà không cần mật khẩu.",
		"options.lan":          "Mọi thiết bị trong mạng của bạn đều mở được Termote qua địa chỉ của máy này, cổng %d.",
		"options.trustNetwork": "Khi Termote khởi động lại, các mạng máy này đang kết nối sẽ được tin cậy, nếu Termote nhận ra được. Nếu LAN đang bật ở một mạng chưa tin cậy, Termote sẽ cảnh báo bạn.",
		"options.tailscale":    "Mọi thiết bị trong tailnet của bạn đều mở được Termote tại https://%s.",
		"options.cloudflare":   "Từ Internet có thể vào Termote qua Cloudflare Tunnel của bạn tại https://%s: hãy đặt Cloudflare Access phía trước.",
		"options.host":         "Trình duyệt mở Termote bằng tên %s sẽ được chấp nhận.",
		"options.localUser":    "Tài khoản %s trên máy này được dùng shell với quyền của bạn.",
		"options.socketNoAuth": "Mọi chương trình của bạn đều điều khiển được terminal qua socket của backend mà không cần mật khẩu.",
		"options.proxyHeader":  "Termote lấy địa chỉ client từ %s: chỉ đúng khi Termote đứng sau proxy đó; nếu không, ai cũng có thể giả mạo địa chỉ của mình.",
		"options.signOut":      "Mọi điện thoại, máy tính khác và ứng dụng này phải ghép cặp lại; ứng dụng sẽ tự ghép lại.",
		"options.path":         "%s sẽ hiện trong Files cho mọi thiết bị đã ghép.",
		"options.mux":          "Các tab đang mở thuộc về %s: chúng vẫn chạy, nhưng chỉ hiện lại khi bạn chuyển về backend đó.",
		"options.port":         "Các link tới cổng %d sẽ không dùng được nữa; Termote nhận kết nối ở cổng %d.",
		"options.fresh":        "Termote sẽ đặt một mật khẩu ngẫu nhiên mới. Termote không lưu mật khẩu nên không thể hiện lại.",
		"options.ownPassword":  "Mật khẩu bạn vừa nhập sẽ thành mật khẩu mới.",
		"options.warning":      "Termote báo: %s",
		"options.restarts":     "Termote trên %s sẽ khởi động lại: các thiết bị khác mất kết nối vài giây.",
		"options.starts":       "Termote trên %s sẽ khởi động với các tùy chọn này.",

		"phone.title":       "Ghép cặp thiết bị",
		"phone.yes":         "Tạo mã",
		"phone.accessView":  "chỉ được xem: thấy terminal của bạn nhưng không gõ vào được",
		"phone.accessFull":  "có toàn quyền",
		"phone.lasts":       "trong %s",
		"phone.lastsNever":  "không giới hạn thời gian",
		"phone.expires.1d":  "1 ngày",
		"phone.expires.7d":  "7 ngày",
		"phone.expires.30d": "30 ngày",
		"phone.expires.90d": "90 ngày",
		"phone.confirm":     "Tạo mã ghép cặp cho thiết bị tên %q, %s, giữ đăng nhập %s?\n\nMã QR mở địa chỉ %s của Termote trên %s. Mã chỉ dùng được một lần, trong vòng 5 phút.",
		"phone.fullWarn":    "⚠ Ai quét được mã này sẽ gõ được vào mọi terminal và sửa được file của bạn như chính bạn. Chỉ cho điện thoại của chính bạn quét.",

		"logs.cleanTitle":   "Làm trống log",
		"logs.cleanYes":     "Làm trống",
		"logs.cleanConfirm": "Làm trống log của Termote trên %s?\n\nNội dung hiện có sẽ mất hẳn: nếu có thể cần đến, hãy lưu lại trước. Termote vẫn tiếp tục ghi log vào đó.",

		"machine.connectTitle": "Thêm máy",
		"machine.connectYes":   "Kết nối",
		"machine.connect": "Kết nối tới %s để thêm máy này vào Termote trên %s?\n\nTermote chạy chính ssh của bạn (theo ~/.ssh/config, kể cả jump host) để đọc host key của máy. " +
			"Bước này chưa đăng nhập và không thay đổi gì trên máy đó.",
		"machine.keyTitle":        "Host key của %s",
		"machine.keyYes":          "Đúng là %s",
		"machine.keyHead":         "Đây có đúng là máy %s?\n\nHost key máy này đưa ra:",
		"machine.keyKnown":        "(có trong known_hosts của bạn)",
		"machine.keyVia":          "Máy được kết nối qua %s.",
		"machine.keyTrusted":      "ssh của bạn đã tin cậy host key này cho host này.",
		"machine.keyCompare":      "Hãy so với host key của chính máy đó (trên máy đó: ssh-keygen -lf với file /etc/ssh/ssh_host_*_key.pub tương ứng).",
		"machine.keyOnly":         "Termote chỉ tin host key này cho máy đó: máy nào đưa ra host key khác sẽ bị từ chối.",
		"machine.addTitle":        "Thêm %s",
		"machine.yes":             "Đồng ý",
		"machine.allowKeyYes":     "Cài khóa",
		"machine.allowKey":        "ssh của bạn thêm một dòng vào ~/.ssh/authorized_keys trên máy đó: khóa của Termote, chỉ chạy được 'termote bridge' (không có shell, không chuyển tiếp cổng).",
		"machine.allowInstallYes": "Cài đặt",
		"machine.allowInstall":    "ssh của bạn chạy trình cài đặt trực tuyến trên máy đó (trình cài đặt kiểm tra checksum và chữ ký của bản phát hành), rồi khởi động Termote.",
		"machine.allowUpdateYes":  "Cập nhật",
		"machine.allowUpdate":     "Mọi terminal đang kết nối với Termote đó sẽ kết nối lại.",
		"machine.removeTitle":     "Xóa %s",
		"machine.remove": "Xóa %s khỏi Termote trên %s?\n\nCó thể gỡ luôn khóa của Termote khỏi máy đó (ssh của bạn xóa dòng tương ứng trong ~/.ssh/authorized_keys), " +
			"hoặc để lại cho lần thêm máy sau.",
		"machine.removeWithKey": "Xóa, gỡ cả khóa trên máy đó",
		"machine.removeKeepKey": "Xóa, giữ khóa trên máy đó",
		"machine.userKeyTitle":  "Tạo khóa SSH",
		"machine.userKeyYes":    "Tạo khóa",
		"machine.userKey": "Tạo khóa SSH cho bạn trên %s?\n\nssh-keygen tạo ~/.ssh/id_ed25519 không có passphrase: ai đọc được file của bạn cũng dùng được khóa này để đăng nhập " +
			"vào mọi nơi bạn thêm nó. Muốn bảo vệ bằng passphrase thì hãy tự tạo khóa (ssh-keygen -t ed25519), nạp vào ssh-agent, rồi kiểm tra lại.",

		"notify.action.allowOnce":     "Cho phép lần này",
		"notify.action.deny":          "Từ chối",
		"notify.answer.typeInPane":    "Mở pane để gõ câu trả lời khác",
		"notify.answer.hiddenPreview": "Agent cần bạn",
		"notify.answer.locked":        "Mở khóa máy rồi trả lời từ thông báo",
		"notify.answer.stale":         "Thông báo này đã cũ; mở pane để trả lời",
		"notify.answer.changed":       "Câu hỏi đã đổi; mở pane để trả lời",
		"notify.answer.viewOnly":      "Thiết bị này chỉ được xem",
		"notify.answer.refused":       "Câu trả lời này chỉ chọn được trong pane",
		"notify.answer.notConfirmed":  "Đã gửi câu trả lời nhưng hộp thoại vẫn mở",
		"notify.answer.failed":        "Termote không gửi được câu trả lời",
		"notify.reply.placeholder":    "Nhắn cho agent",
		"notify.reply.send":           "Gửi",
		"notify.reply.open":           "Trả lời",
		"notify.reply.draft":          "Ô soạn tin của agent đang có bản nháp. Đã giữ lại tin nhắn của bạn; mở pane để gửi",
		"notify.reply.sessionChanged": "Agent đã sang phiên khác. Đã giữ lại tin nhắn của bạn",
		"notify.reply.shell":          "Tin nhắn bắt đầu bằng \"!\" không gửi được từ thông báo. Đã giữ lại tin nhắn",
		"notify.reply.notReady":       "Agent chưa nhận tin nhắn được lúc này. Đã giữ lại tin nhắn của bạn",
		"notify.reply.tooLong":        "Tin nhắn dài quá 16 KB. Đã giữ lại tin nhắn",
		"notify.reply.stale":          "Thông báo này đã cũ. Đã giữ lại tin nhắn của bạn",
		"notify.reply.failed":         "Termote không gửi được tin nhắn. Đã giữ lại tin nhắn",
		"notify.reply.locked":         "Mở khóa máy rồi gửi từ thông báo. Đã giữ lại tin nhắn của bạn",
		"notify.reply.lost":           "Thông báo này đã cũ; mở pane để gửi tin nhắn của bạn",
		"notify.title":                "Thông báo",
		"notify.cannot":               "Termote không hiện được thông báo: %s",
		"notify.noService": "Termote không hiện được thông báo: không có dịch vụ thông báo nào trả lời trên session bus của desktop này " +
			"(org.freedesktop.Notifications). Hãy khởi động một dịch vụ (của môi trường desktop, hoặc dunst hay mako), rồi khởi động lại ứng dụng.",
	},
}

// localLabel is this computer's target label (NativeTarget), in English:
// the app's own words, unlike a WSL distro's name.
const localLabel = "This computer"

// NativeText is the text key of the native dialogs and menu in lang
// (English when lang has none), formatted with a when given. An argument
// that is this computer's label takes lang's words for it inside a sentence.
func NativeText(lang, key string, a ...any) string {
	s, ok := nativeTexts[lang][key]
	if !ok {
		s = nativeTexts["en"][key]
	}
	if len(a) == 0 {
		return s
	}
	for i, v := range a {
		if v == localLabel {
			a[i] = NativeText(lang, "target.localInText")
		}
	}
	return fmt.Sprintf(s, a...)
}

// TargetName is a target's label in lang standing alone (a menu item, a
// button): this computer's in lang's words, a WSL distro's as it is.
func TargetName(lang, label string) string {
	if label == localLabel {
		return NativeText(lang, "target.local")
	}
	return label
}

// langOf is the language lang reports; English when nil.
func langOf(lang func() string) string {
	if lang == nil {
		return "en"
	}
	return lang()
}
