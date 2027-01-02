// Settings (components/settings-modal.tsx) and its groups, the pairing sheet
// and About
export default {
  'settings.language': 'Language',
  'settings.languageDesc': 'Auto follows the browser',
  'settings.languageAuto': 'Auto',
  'settings.takeTour': 'Take the tour',
  'settings.showWelcome': 'Show welcome screen',
  // The groups, in the desktop rail (a list on a phone) and as headings
  'settings.groups': 'Settings groups',
  // A phone's back button from a group to the list
  'settings.back': 'Back to Settings',
  // The search box at the top of Settings (components/settings-search.tsx)
  'settings.search': 'Search settings',
  'settings.searchEmpty': 'No settings match',
  // The button over a group's results that opens it
  'settings.searchOpenGroup': 'Open {group}',
  // Other words a row is looked for by, beside its title and hint: never
  // shown, only searched (in English too when the app is not)
  'settings.keywords.style': 'look, theme',
  'settings.keywords.accent': 'colour, color, highlight',
  'settings.keywords.markdownStyle':
    'markdown, chat, reply, headings, inline code, colors, editorial, tinted, colorful, plain',
  'settings.keywords.chatWidth':
    'chat, width, column, wide screen, line length, narrow, wide, full, max-width',
  'settings.keywords.chatRunningChip':
    'chat, background, shell, monitor, workflow, subagent, running, chip, composer, run_in_background',
  'settings.keywords.chatLayout':
    'chat, layout, bubbles, cards, classic, timeline, messages, steps',
  'settings.keywords.theme': 'theme, dark mode, light mode, colour mode, night',
  'settings.keywords.colorTheme': 'color scheme, colour scheme, palette',
  'settings.keywords.yourThemes':
    'custom theme, import theme, color scheme, colour scheme, Windows Terminal, JSON',
  'settings.keywords.language': 'locale, translation, Vietnamese, English',
  'settings.keywords.font': 'typeface, Nerd Font',
  'settings.keywords.fontSize': 'text size, zoom',
  'settings.keywords.copyOnSelect': 'clipboard, highlight',
  'settings.keywords.chatWritingPreview':
    'chat, writing, streaming, live, preview, reply, Claude Code',
  'settings.keywords.gpuRenderer': 'WebGL, hardware acceleration, performance',
  'settings.keywords.notify': 'alerts, push notifications',
  'settings.keywords.poll': 'refresh, interval, sync',
  'settings.keywords.excluded': 'ignore, node_modules',
  'settings.keywords.data':
    'Export & import, export, import, backup, command history, clear',
  'settings.keywords.about':
    'Data & help, help, updates, version, upgrade, release, welcome, tour',
  'settings.keywords.layout': 'sessions, sidebar, tab groups, header',
  'settings.keywords.notifications':
    'alerts, badge, push, stuck, webhook, ntfy, slack, discord, telegram',
  'settings.keywords.usage': 'plan limits, cost, tokens, context',
  'settings.keywords.devices':
    'pair, signed-in browsers, log out, sign out, pair again, another user, clear this device',
  'settings.keywords.server':
    'logs, start options, service, terminal backend, switch, move, go back, tmux, psmux, Zellij, Herdr, herdr-core, port, web access, LAN, Tailscale, Cloudflare Tunnel, proxy header, password',
  'settings.keywords.lan':
    'wifi, wi-fi, trusted networks, block, other devices, unknown network',
  'settings.cluster.agents': 'Agents',
  'settings.cluster.connections': 'Connections',
  'settings.keywords.claudeQuestions':
    'hook, AskUserQuestion, settings.json, answer',
  'settings.keywords.automation':
    'automation dispatcher run approve start jobs queue gate cpu memory plan limits',
  'settings.group.appearance': 'Appearance',
  'settings.group.keyboard': 'Keyboard',
  'settings.group.shortcuts': 'Shortcuts',
  'settings.group.layout': 'Sidebar & tabs',
  'settings.group.chat': 'Chat',
  'settings.group.notifications': 'Notifications',
  'settings.group.permissions': 'Permissions',
  'settings.keywords.permissions':
    'start mode, permission mode, agents start, orchestrator, plan, accept edits, auto, bypass permissions, read only, workspace write, auto-approve, sandbox',
  'settings.group.agentStart': 'Starting agents',
  'settings.keywords.agentStart': 'extra flags, flags, start flags, model',
  'settings.group.usage': 'Usage',
  'settings.group.devices': 'Devices & sign-in',
  'settings.group.about': 'About',
  'settings.devices.title': 'Paired devices',
  'settings.signins.title': 'Signed-in browsers',
  'settings.group.templates': 'Prompt templates',
  'settings.group.server': 'Termote on this computer',
  // Settings > Termote on this computer (components/server-section.tsx),
  // the desktop app only
  'settings.server.intro':
    'The Termote this app reaches. Stop and Restart ask first: every device connected to it loses its terminals for a moment.',
  'settings.server.running': 'Running · v{version} · {backend}',
  'settings.server.notRunning': 'Not running',
  'settings.server.unknown': 'The app cannot read the state of this Termote.',
  'settings.server.webOn': 'Web access on, port {port}',
  'settings.server.webOff': 'Web access off: no TCP port',
  'settings.server.start': 'Start',
  'settings.server.stop': 'Stop',
  'settings.server.restart': 'Restart',
  'settings.server.working': 'Working…',
  'settings.server.busy':
    'Another change of this Termote is in progress. Try again once it ends.',
  'settings.server.failed': 'It did not work: {message}',
  'settings.server.failedPlain': 'It did not work.',
  'settings.server.done.start': 'Termote started.',
  'settings.server.done.stop': 'Termote stopped.',
  'settings.server.done.restart': 'Termote restarted.',
  // Settings > Termote on this computer, its options
  // (components/start-options-section.tsx), the desktop app only
  'settings.options.intro':
    'The options this Termote runs with. Changes apply together, with one restart; if Termote does not come back up, the app puts the old options back.',
  'settings.options.access': 'Access',
  'settings.options.port': 'Port',
  'settings.options.web': 'Web access (a TCP port)',
  'settings.options.lan': 'Reachable from your network (LAN)',
  'settings.options.tailscale': 'Tailscale name',
  'settings.options.tailscaleOn': 'Open over Tailscale',
  'settings.options.tailscaleHint':
    'Publish over Tailscale HTTPS, such as box.tailnet.ts.net. The name stays here while the switch is off.',
  'settings.options.cloudflare': 'Cloudflare Tunnel hostname',
  'settings.options.cloudflareOn': 'Use the Cloudflare Tunnel',
  'settings.options.cloudflareHint':
    'The public name of a tunnel you run, such as term.example.com. The name stays here while the switch is off.',
  'settings.options.proxyHeader': 'Client address header',
  'settings.options.proxyHeaderOn': 'Read the client address from the header',
  'settings.options.proxyHeaderHint':
    'Only behind a proxy that sets it, such as X-Forwarded-For. The name stays here while the switch is off.',
  'settings.options.noAuth': 'Turn sign-in off',
  'settings.options.noAuthWarn':
    'Anyone who can reach this port controls your terminals without a password.',
  'settings.options.backend': 'Backend',
  'settings.options.mux': 'Terminal backend',
  'settings.options.herdrNoAuth': 'Allow herdr without sign-in',
  'settings.options.hcNoAuth': 'Allow herdr-core without sign-in',
  'settings.options.places': 'Places',
  'settings.options.paths': 'Folders offered in Files',
  'settings.options.onePerLine': 'One per line.',
  'settings.options.hosts': 'Allowed hosts',
  'settings.options.hostsLabel': 'Other names browsers open Termote as',
  'settings.options.account': 'Account',
  'settings.options.user': 'Username',
  'settings.options.localUsers': 'Other accounts of this computer',
  'settings.options.localUsersHint':
    'Their programs may connect from this computer, such as a reverse proxy. One per line.',
  'settings.options.fresh': 'Set a new password',
  'settings.options.passwordMode': 'New password',
  'settings.options.passwordGenerate': 'Generate one',
  'settings.options.passwordOwn': 'Type my own',
  'settings.options.passwordGeneratedHint':
    'Termote makes a random one and never shows it, since it keeps no copy of the password. To sign in with a password yourself, choose Type my own.',
  'settings.options.password': 'Password',
  'settings.options.passwordConfirm': 'Type it again',
  'settings.options.passwordShort': 'At least {min} characters.',
  'settings.options.passwordMismatch': 'The two passwords differ.',
  'settings.options.apply': 'Apply and restart',
  'settings.options.pending_one': '{count} change not applied yet',
  'settings.options.pending_other': '{count} changes not applied yet',
  'settings.options.revert': 'Put back: {label}',
  'settings.options.webOff':
    'Off: only this computer reaches Termote, so the LAN, Tailscale and Cloudflare cannot be turned on.',
  'settings.options.cloudflareHeld': 'Not available while sign-in is off.',
  'settings.options.noAuthHeld': 'Turn the Cloudflare Tunnel off first.',
  'settings.options.herdrNoAuthNeeded':
    'Turn this on to run herdr with sign-in off.',
  'settings.options.hcNoAuthNeeded':
    'Turn this on to run herdr-core with sign-in off.',
  'settings.options.reset': 'Reset',
  'settings.options.badPort': 'The port must be a number from 1 to 65535.',
  'settings.options.nameEmpty': 'Type a name, or turn the switch off.',
  'settings.options.badHost': 'This is not a host name.',
  'settings.options.badHeader': 'This is not a header name.',
  'settings.options.applied': 'Termote runs with the new options.',
  'settings.options.appliedPaired':
    'Termote runs with the new options. Paired devices have to pair again; this app paired itself again.',
  'settings.options.appliedNotPaired':
    'Termote runs with the new options, but this app could not pair itself again ({code}): pair it from the sign-in screen.',
  'settings.options.old':
    'This Termote is too old to change its options from the app. Update it first.',
  'settings.options.openUpdates': 'Open About',
  // Settings > Devices & sign-in > Pair a device in the desktop app
  // (components/phone-section.tsx)
  'settings.phone.intro':
    'Pick an address the other device reaches, then scan a QR code that pairs it. The app asks before it makes a code.',
  'settings.phone.notRunning': 'Termote is not running: start it first.',
  'settings.phone.noAddress':
    'No other device can reach this Termote yet: it answers only on this computer. Publish it with Tailscale, or a Cloudflare Tunnel, in Termote on this computer.',
  'settings.phone.openOptions': 'Open Termote on this computer',
  'settings.phone.wslNat':
    'Termote runs in WSL in NAT mode, which no phone reaches. Set WSL to mirrored mode (networkingMode=mirrored in .wslconfig), restart WSL, then come back.',
  'settings.phone.wslNatLink': 'How to turn on mirrored mode',
  'settings.phone.wslNatSome':
    'Its network addresses are left out: WSL runs in NAT mode, which no phone reaches.',
  'settings.phone.hidden_one':
    '{count} address of a virtual network (Docker, a VM, a VPN) is left out.',
  'settings.phone.hidden_other':
    '{count} addresses of virtual networks (Docker, a VM, a VPN) are left out.',
  'settings.phone.address': 'Address',
  'settings.phone.firewall':
    'The phone has to be on the same network. If it cannot open it, the firewall of this computer may block the port.',
  'settings.phone.kind.lan': 'Your network',
  'settings.phone.kind.lanOn': 'Your network · {iface}',
  'settings.phone.kind.tailnet': 'Tailscale address',
  'settings.phone.kind.tailnetOn': 'Tailscale address · {iface}',
  'settings.phone.kind.tailscale': 'Tailscale',
  'settings.phone.kind.cloudflare': 'Cloudflare Tunnel',
  'settings.phone.how': 'How the phone signs in',
  'settings.phone.howPair': 'Pair it',
  'settings.phone.howPlain': 'Link only',
  'settings.phone.noAuth':
    'Sign-in is off: the link opens Termote without a password.',
  'settings.phone.plainQr': 'QR code of the address',
  'settings.phone.plainHint':
    'The phone then signs in with the password you set: Termote does not store it, so it cannot show it. Pairing is safer: a paired device can be signed out alone.',
  'settings.phone.scan': 'Scan it with the phone, or open the link there.',
  'settings.phone.fullWarn':
    'Whoever scans it can type in every terminal and change your files, as you can. Show it only to your own phone.',
  'settings.phone.namePlaceholder': 'Phone',
  'settings.phone.make': 'Make the QR code',
  'settings.phone.error.not_full':
    'This app is signed in as a view-only device, which may not make codes. Pair it with full access first.',
  'settings.phone.error.signed_out':
    'This app is not signed in to Termote. Sign in first.',
  'settings.phone.error.signin_off':
    'Sign-in is off: there is no code to make.',
  'settings.phone.error.busy':
    'The app is already asking. Answer its dialog first.',
  'settings.phone.error.limit':
    'Too many codes were made just now. Wait a few minutes and try again.',
  'settings.phone.error.container':
    'Termote runs in a container there: make the code in a terminal with termote pair.',
  'settings.group.data': 'Data',
  // Appearance
  'settings.style': 'Interface style',
  'settings.styleDesc': 'Applies at once.',
  'settings.style.neutral': 'Neutral',
  'settings.style.terminal': 'Terminal',
  'settings.style.native': 'Native',
  'settings.lightTheme': 'Light theme',
  'settings.darkTheme': 'Dark theme',
  'settings.colorTheme.auto': 'Follow style',
  'settings.colorTheme.inUse': 'In use now',
  'settings.colorTheme.whenLight': 'Shows when the app is in light mode',
  'settings.colorTheme.whenDark': 'Shows when the app is in dark mode',
  'settings.colorTheme.licenses': 'Sources and licenses',
  // Settings > Appearance, the user's own themes (components/your-themes.tsx,
  // theme-import-dialog.tsx, utils/theme-problem-text.ts)
  'settings.yourThemes': 'Your themes',
  'settings.yourThemesDesc':
    'Import a Termote theme or a Windows Terminal color scheme. Your themes stay in this browser.',
  'settings.themes.importFile': 'Import a file…',
  'settings.themes.fileLabel': 'Theme file to import',
  'settings.themes.paste': 'Paste JSON',
  'settings.themes.pasteLabel': 'A theme as JSON',
  'settings.themes.preview': 'Preview',
  'settings.themes.sample': 'Download a sample',
  'settings.themes.more': 'More themes',
  'settings.themes.format': 'File format',
  'settings.themes.list': 'Your themes in this browser',
  'settings.themes.export': 'Export {name}',
  'settings.themes.delete': 'Delete {name}',
  'settings.themes.deleteTitle': 'Delete {name}?',
  'settings.themes.deleteBody':
    'This cannot be undone. Export the theme first to keep a copy.',
  'settings.themes.deleteInUse':
    'It is in use: the app goes back to the colors of the interface style.',
  'settings.themes.deleteConfirm': 'Delete',
  'settings.themes.deleted': 'Deleted {name}',
  'settings.themes.saved': 'Saved {name}',
  'settings.themes.readFailed': 'The file could not be read',
  'settings.themes.exportFailed': 'The file could not be saved',
  'settings.themes.storageFailed':
    "This browser's storage is full or blocked: nothing was changed",
  'settings.themes.partial':
    "This browser's storage refused part of the change. Check your themes and the theme of each mode.",
  'settings.themes.full': 'You already have {max} themes. Delete one first.',
  'settings.themes.previewTitle': 'Theme preview',
  'settings.themes.previewText': 'Text',
  'settings.themes.previewMuted': 'Muted text',
  'settings.themes.previewButton': 'Button',
  'settings.themes.fitted':
    'Made lighter or darker where needed, so that they are readable: {colors}',
  'settings.themes.faint': 'Hard to read on the dark background: {colors}',
  'settings.themes.usedDark': 'The app will use it in dark mode.',
  'settings.themes.usedLight': 'The app will use it in light mode.',
  'settings.themes.usedBoth': 'The app will use it in light and dark mode.',
  'settings.themes.replaces':
    'You already have a theme called {name}. Saving replaces it.',
  'settings.themes.losesLight':
    'Light mode uses it, and goes back to the colors of the interface style.',
  'settings.themes.losesDark':
    'Dark mode uses it, and goes back to the colors of the interface style.',
  'settings.themes.saveUse': 'Save and use',
  'settings.themes.replaceUse': 'Replace and use',
  'settings.themes.error.tooLarge': 'This is larger than {size} KiB',
  'settings.themes.error.json': 'This is not JSON',
  'settings.themes.error.format':
    'This is neither a Termote theme nor a Windows Terminal color scheme',
  'settings.themes.error.version':
    'This theme comes from a newer Termote: update this one first',
  'settings.themes.error.name':
    '"name" must be 1 to {max} characters, none of them hidden',
  'settings.themes.error.noSide': 'The theme needs "dark", "light" or both',
  'settings.themes.error.missing': '"{field}" is missing',
  'settings.themes.error.color': '"{field}" is not a color such as #1a2b3c',
  'settings.themes.error.unknown': '"{field}" is not a field of a theme',
  'settings.themes.error.sideDark':
    'The "dark" side must have a background darker than its text',
  'settings.themes.error.sideLight':
    'The "light" side must have a background lighter than its text',
  'settings.themes.error.text':
    "The dark side's text is too close to its background: contrast {ratio}:1, at least {min}:1 needed",
  'settings.themes.error.ground':
    "The light side's background is too dark: black text has a contrast of only {ratio}:1 on it, at least {min}:1 needed",
  'settings.accent': 'Accent color',
  'settings.accentDesc':
    "Buttons, links, the selected item and the terminal cursor. Follow style keeps each style's own color.",
  'settings.accentDescTheme':
    "Buttons, links, the selected item and the terminal cursor. Follow theme takes the color of the chosen theme; a mode without a theme keeps the style's own.",
  'settings.accent.auto': 'Follow style',
  'settings.accent.autoTheme': 'Follow theme',
  'settings.accent.indigo': 'Indigo',
  'settings.accent.blue': 'Blue',
  'settings.accent.teal': 'Teal',
  'settings.accent.green': 'Green',
  'settings.accent.orange': 'Orange',
  'settings.accent.pink': 'Pink',
  'settings.accent.violet': 'Violet',
  'settings.markdownStyle': 'Markdown',
  'settings.markdownStyleDesc':
    "How an agent's replies in Chat and Markdown previews in Files look: headings, lists, quotes and inline code.",
  'settings.markdownStyle.plain': 'Plain',
  'settings.markdownStyle.editorial': 'Editorial',
  'settings.markdownStyle.tinted': 'Tinted',
  'settings.markdownStyle.colorful': 'Colorful',
  'settings.chatWidth': 'Chat width',
  'settings.chatWidthDesc':
    'On a wide screen, how wide the conversation and the message box are, centered. Full uses the whole view.',
  'settings.chatWidth.narrow': 'Narrow',
  'settings.chatWidth.default': 'Default',
  'settings.chatWidth.wide': 'Wide',
  'settings.chatWidth.full': 'Full',
  'settings.newTabView': 'New tabs open on',
  'settings.newTabViewDesc':
    'The view a tab opens on the first time you show it here: Terminal (the default) or Chat, which offers to start Claude Code, Codex or another agent in a plain shell. A tab without Chat when it opens, and a pane split in a tab, open on Terminal. The header switches views any time, and a tab you left on a view comes back on it',
  'settings.keywords.newTabView':
    'default view, chat mode, terminal mode, new session, add tab',
  'settings.chatRunningChip': 'Running work in the composer',
  'settings.chatRunningChipDesc':
    'In Chat, a chip beside the message box buttons says what still runs: the commands a finished turn left running in the background and the subagents at work. Tap it for a card that names each one and how long it has run. Off, a row at the end of the conversation says how many commands still run and a strip above the message box lists the subagents.',
  'settings.shellChat': 'Run commands from Chat',
  'settings.shellChatDesc':
    "In a pane that shows only its shell, Chat's start box also offers Terminal: what you send runs as a command in that pane, and Chat shows its output, read from the pane's screen. Nothing is sent to an agent. Needs tmux, the default terminal backend: Chat offers no Terminal on another",
  // Keyboard
  'settings.ime': 'Text input send behavior',
  'settings.ime.sendOnly': 'Send text only',
  'settings.ime.sendOnlyDesc': 'Send text to terminal without Enter',
  'settings.ime.sendEnter': 'Send + Enter',
  'settings.ime.sendEnterDesc': 'Send text then press Enter automatically',
  'settings.chatLayout': 'Chat layout',
  'settings.chatLayoutDesc':
    'Classic shows everything on a line of dots. Cards puts each reply on one card. Bubbles shows each step of the agent as a message of its own, titled with its number and what it did',
  'settings.chatLayout.bubbles': 'Bubbles',
  'settings.chatLayout.cards': 'Cards',
  'settings.chatLayout.classic': 'Classic',
  'settings.chatSend': 'Send messages and comments with',
  // The mode each agent starts in (utils/agent-modes.ts)
  'settings.agentModeClaude': 'Claude Code starts in',
  'settings.agentModeCodex': 'Codex starts in',
  'settings.agentModeOpencode': 'OpenCode starts in',
  'settings.chatStarts': 'Started from the Chat',
  'settings.chatStartsDesc':
    'Only on this device. The chip in the composer changes the mode for one start.',
  'settings.cliStarts': 'Started from the CLI',
  'settings.cliStartsDesc':
    'When termote agents start names no mode. For every device that uses this server.',
  'settings.cliStartMode': 'Claude Code started from the CLI',
  'settings.cliStartModeDesc':
    'Also when an agent starts another one. Approved jobs, schedules and triggers keep the mode you approved.',
  // Extra flags, set in the desktop app only (agent-start-flags-section.tsx)
  'settings.startFlags': 'Extra flags when an agent starts',
  'settings.startFlagsDesc':
    'Added when you start or resume an agent from a browser or this app on this machine, never from the CLI. Separate flags with spaces and write a value with its flag, as in --model=opus. They cannot change permissions or the sandbox (use the mode), and they are not for secrets.',
  'settings.startFlagsSave': 'Save',
  'settings.startFlagsSaved': 'Saved',
  'settings.startFlagsBad': 'Flag {n} is not allowed: {flag}',
  'settings.startFlagsReadFailed': 'Could not read the extra flags',
  'settings.startFlagsReload': 'Read again',
  'settings.chatSend.ctrlEnter': 'Ctrl+Enter',
  'settings.chatSend.ctrlEnterDesc':
    'Enter starts a new line; Ctrl+Enter (Cmd+Enter on a Mac) sends',
  'settings.chatSend.enter': 'Enter',
  'settings.chatSend.enterDesc': 'Enter sends; Shift+Enter starts a new line',
  'settings.paste': 'Paste button source',
  'settings.paste.clipboard': 'System clipboard',
  'settings.paste.clipboardDesc': 'Paste from device clipboard (Ctrl+Shift+V)',
  'settings.paste.bufferDesc': 'Paste from the copy mode buffer',
  'settings.toolbarExpanded': 'Toolbar default expanded',
  'settings.toolbarExpandedDesc': 'Show all keys when toolbar loads',
  'settings.keyToolbar': 'Show key toolbar',
  'settings.keyToolbarDesc':
    'The keys under the terminal (desktop). Hidden, select text, command history, attach image, IME input and copy mode stay in the command palette',
  // Terminal
  'settings.font': 'Terminal font',
  'settings.fontDesc': 'A font installed on this device, such as a Nerd Font',
  'settings.contextMenu': 'Disable right-click menu',
  'settings.contextMenuDesc': 'Block context menu on terminal area',
  'settings.chatWritingPreview': 'Show the reply being written',
  'settings.chatWritingPreviewDesc':
    'In Chat, show the reply Claude Code is writing as its terminal draws it, before the conversation gets it. Only the terminal screen is read',
  'settings.copyOnSelect': 'Copy on select',
  'settings.copyOnSelectDesc':
    'Copy the text you select with the mouse as soon as you release the button. Where the program in the pane takes the mouse (vim with mouse=a, htop), hold Shift while dragging (Option on a Mac)',
  'settings.gpuRenderer': 'Draw the terminal with the GPU',
  'settings.gpuRendererDesc':
    'Faster on large output. Turn it off if text looks blurry, flickers or has the wrong colours on this device',
  'settings.fitPane': 'Fit herdr pane to this device',
  'settings.fitPaneDesc':
    "The pane on the computer takes this screen's size while you watch it",
  'settings.hcLayoutSource': 'Layout source',
  'settings.hcLayoutSourceDesc':
    'Who keeps the spaces, tabs and panes on this machine. Termote keeps its own layout; choose herdr-app if you use herdr-app here. Every Termote and herdr-app using this herdr-core follows the same choice',
  'settings.hcLayoutSourceTermote': 'Termote',
  'settings.hcLayoutSourceHerdrApp': 'herdr-app',
  'settings.hcLayoutSourceNotChangeable':
    'Change it from a browser signed in with the password or a paired device. A server started with --no-auth cannot change it',
  'settings.hcRestoreScreen': 'Restore screen after a lost terminal',
  'settings.hcRestoreScreenDesc':
    'When herdr-core brings a terminal back after it stopped, the terminal shows what was on its screen above the new shell. Takes effect from the next recovery. Saved in {path}, which herdr-app and hc read too',
  'settings.layoutView': 'Show herdr panes side by side',
  'settings.layoutViewDesc': "A tab of 2 to 4 panes shows herdr's own layout",
  // Sessions
  'settings.sidebarLayout': 'Sidebar layout',
  'settings.sidebarLayoutDesc':
    'Compact lists each workspace on one line, its tabs in the header and the running agents below (wide screens)',
  'settings.sidebarLayout.detailed': 'Detailed',
  'settings.sidebarLayout.compact': 'Compact',
  'settings.tabs': 'Show session tabs',
  'settings.tabsDesc': 'Display tab bar for quick session switching (desktop)',
  'settings.tabsForcedByCompact':
    'Always shown with the compact sidebar, which keeps the tabs there',
  'settings.tabGroups': 'Tab groups',
  'settings.tabGroupsDesc':
    'Group tabs named like review/PR 1 under a coloured name in the tab bar (desktop)',
  'settings.tabGroupsLayout': 'Tab groups layout',
  'settings.tabGroupsLayoutDesc':
    'Inline shows each group before its tabs in the tab bar. Row above lists the groups on a line above it and shows the tabs of the picked one (desktop)',
  'settings.tabGroupsLayout.inline': 'Inline',
  'settings.tabGroupsLayout.row': 'Row above',
  'settings.tabGroupsSort': 'Sort tabs in a group by name',
  'settings.tabGroupsSortDesc':
    'Show the tabs of a tab group in the order of their names (PR 2 before PR 10). A tab then cannot be moved within its group (desktop)',
  'settings.toolbarPosition': 'Toolbar position',
  'settings.toolbarPositionDesc':
    'Right bar moves the view, panel and pane buttons, fullscreen and the command palette to a bar down the right edge, leaving the header to the tabs (desktop)',
  'settings.toolbarPosition.header': 'Header',
  'settings.toolbarPosition.right': 'Right bar',
  'settings.blockedFirst': 'Blocked sessions first',
  'settings.blockedFirstDesc':
    'List sessions waiting on you at the top of each group',
  'settings.blockedFirstOffByCompact':
    'Not used by the compact sidebar, which lists no sessions to sort',
  'settings.notify': 'Notify when an agent needs me',
  'settings.notify.homeScreen':
    'iPhone/iPad: works only from the Home Screen app (iOS 16.4+)',
  'settings.notify.denied': 'Blocked in browser settings',
  'settings.notify.reload': 'Reload to turn on',
  'settings.notify.desc':
    'A dialog waits or a turn finished. On a phone, needs the installed app',
  'settings.inAppAlerts': 'Alert in the app',
  'settings.inAppAlerts.desc':
    'A banner when an agent in another pane needs you while you look at the app. Off: nothing tells you then',
  'settings.notifyDone': 'When a turn finishes',
  'settings.notifyDone.off': 'Off',
  'settings.notifyDone.long': 'Long turns',
  'settings.notifyDone.always': 'Always',
  'settings.notifyDone.desc':
    'Long turns: the agent worked 1 minute or more, not counting the time it waited for your answer. A turn of unknown length still notifies',
  'settings.appBadge': 'Count on the app icon',
  'settings.appBadgeDesc':
    'The installed app shows how many agents wait on you: blocked, or with a turn no one has seen',
  'settings.pageTitle': 'Tab in the page title',
  'settings.pageTitleDesc':
    'The browser tab and app window show the open tab, with ● first while an agent waits on you. Off keeps tab names out of the browser history',
  'settings.stuck': 'Stuck agent',
  'settings.stuckDesc':
    'Mark a working agent quiet for {minutes} min in the overview',
  'settings.stuckAfter': 'Stuck agent after',
  'settings.minutes': '{n} min',
  'settings.usage': 'Agent usage in the header',
  'settings.usageDesc':
    "Show how full the open pane's agent context is, and its Codex limits",
  'settings.cost': 'Estimated cost',
  'settings.costDesc':
    'Show the cost of agent tokens at API list prices beside the counts; a subscription is not billed by the token',
  'settings.planLimits': 'Plan limits',
  'settings.planLimitsDesc':
    'How the limits of your Claude and Codex plans show, everywhere: the share used, the share left, or not at all',
  'settings.planLimits.off': 'Off',
  'settings.planLimits.used': 'Used',
  'settings.planLimits.remaining': 'Remaining',
  'settings.planLimitsWindow': 'Limit in the sidebar',
  'settings.planLimitsWindowDesc':
    'The window the chip at the bottom of the sidebar shows',
  'settings.planLimitsWindow.weekly': 'Weekly',
  'settings.planLimitsWindow.session': 'Session',
  'settings.planLimitsRead': 'Read the sign-ins for plan limits',
  'settings.planLimitsReadDesc':
    "Termote reads the sign-in tokens of Claude Code and Codex on the server's machine and asks each provider's usage API. Off until you turn it on.",
  'settings.planLimitsFullOnly':
    'Only a device with full access can change this',
  'settings.planLimitsSignInOnly':
    'Only a browser signed in with the password or a paired device with full access can turn this on; this server runs without sign-in, so it can only be turned off here',
  'settings.planLimitsSignInOnlyMachine':
    'On another machine, only a browser signed in with the password or a paired device with full access can turn this on; here it can only be turned off',
  'settings.planLimitsFullOnlyMachine':
    'On another machine, only a browser signed in with the password or a paired device with full access can change this',
  'settings.planLimitsMachine':
    'The plan limits of {machine}, the machine open now: a change here is made there',
  'settings.planLimitsStatusline': "Read Claude's limits from its status line",
  'settings.planLimitsStatuslineDesc':
    "No sign-in is read: Termote becomes Claude Code's status line, runs yours as before and takes the limits Claude Code passes it.",
  'settings.planLimitsStatusline.native_only':
    'Only a native server can take the status line, not the container',
  'settings.planLimitsStatusline.unstable_install':
    'Only Termote installed with the installer or Homebrew, or run from a checkout, can be the status line',
  'settings.planLimitsStatusline.unavailable': 'Not available on this server',
  'settings.planLimitsStatusline.changed':
    'Not put back in {name}: the status line was changed after Termote set it',
  'settings.planLimitsStatusline.lastAt': 'Last report {ago}',
  'settings.planLimitsDocs': 'What is read, and the risks',
  'settings.planLimitsConsent.title':
    'Read the sign-ins of Claude Code and Codex?',
  'settings.planLimitsConsent.intro':
    'Termote will read the sign-in tokens on the machine that runs the server ({os}), here and nowhere else:',
  'settings.planLimitsConsent.introMachine':
    'Termote will read the sign-in tokens on {machine} ({os}), the machine open now, here and nowhere else:',
  'settings.planLimitsConsent.send':
    "The tokens go only to each provider's own usage API (api.anthropic.com, chatgpt.com). Termote does not save, log or renew them, and writes no sign-in file.",
  'settings.planLimitsConsent.risks': 'Risks:',
  'settings.planLimitsConsent.risk.server':
    'Whoever takes over the Termote server, or the account that runs it, can use the tokens too.',
  'settings.planLimitsConsent.risk.api':
    "These APIs are not public: they can change at any time, or go against the provider's terms.",
  'settings.planLimitsConsent.risk.keychain':
    'On macOS, choosing "Always Allow" in Keychain lets every program of yours read the token without asking: choose "Allow", or use the status line instead.',
  'settings.planLimitsConsent.risk.panes':
    'A directory an agent in a pane names is read only after you confirm it on its own.',
  'settings.planLimitsConsent.confirm': 'Read the sign-ins',
  'settings.planLimitsStatuslineConfirm.title':
    "Make Termote Claude Code's status line?",
  'settings.planLimitsStatuslineConfirm.body':
    "Termote will change statusLine in Claude Code's settings.json in {dirs}, keeping a copy as settings.json.termote-bak. Your status line still shows as before. termote uninstall puts it back; before brew uninstall, turn this off.",
  'settings.planLimitsStatuslineConfirm.machine':
    'This changes the files on {machine}, the machine open now.',
  'settings.planLimitsStatuslineConfirm.confirm': 'Change settings.json',
  'settings.group.claudeQuestions': 'Claude Code questions',
  'settings.group.automation': 'Automation',
  'settings.dispatch': 'Start approved jobs on their own',
  'settings.dispatchDesc':
    'Termote starts the agent of each job whose run you approved, one at a time, while the machine has room. Off by default.',
  'settings.dispatch.browserOnly':
    'Only a browser signed in to this server changes these',
  // A machine is open and the Termote the page came from has no sign-in
  'settings.dispatch.browserOnlyMachine':
    'Only a browser signed in to the Termote that opened this page changes these',
  // {machine}: the label of the machine open
  'settings.dispatch.machine':
    "These are {machine}'s settings, the machine open now",
  'settings.dispatch.confirm.title': 'Turn on Automation on {machine}?',
  'settings.dispatch.confirm.body':
    'Termote on {machine} will start the agent of each job there whose run you approved, on that machine.',
  'settings.dispatch.confirm.ok': 'Turn on',
  'settings.dispatch.readFailed': 'Could not read the Automation settings',
  'settings.dispatch.retry': 'Try again',
  // A save got no plain answer, and the settings were read again
  'settings.dispatch.reread':
    'The save was not confirmed. These are the settings now',
  'settings.dispatch.unknown':
    'No answer: it is not known whether this was saved',
  // {machine}: the label of the machine open, whose Termote lacks a feature
  'settings.machineTooOld':
    'Termote on {machine} is too old for this. Update it first',
  'settings.machineTooOld.open': 'Open its updates',
  'settings.dispatch.maxWorking': 'Job agents working at once',
  'settings.dispatch.cpu': 'Below CPU %',
  'settings.dispatch.memory': 'Below memory %',
  'settings.dispatch.plan': 'Below plan limit %',
  'settings.dispatch.save': 'Save',
  'settings.dispatch.saved': 'Saved',
  // The refresh while the section is open failed
  'settings.dispatch.stale':
    'Could not read this again: it may have changed since',
  // {value}: the saved value, changed elsewhere while the user typed another
  'settings.dispatch.moved': 'Changed elsewhere: now {value}',
  'settings.dispatch.nativeOnly':
    'Automation runs on a native server only, not in a container',
  'settings.dispatch.gate.open':
    'The machine has room: the next approved job may start',
  'settings.dispatch.gate.closed': 'No job starts now',
  'settings.dispatch.gate.off': 'Off: no job starts on its own',
  'settings.dispatch.gate.unmeasured':
    "The gate cannot measure the machine's load: no job starts",
  'settings.dispatch.gate.cpu': 'Waiting: CPU is at {cpu}%',
  'settings.dispatch.gate.memory': 'Waiting: memory is at {mem}%',
  'settings.dispatch.gate.working': 'Waiting: {working} job agents are working',
  'settings.dispatch.gate.plan': 'Waiting: a plan limit is at {plan}%',
  'settings.dispatch.planUnknown':
    'No plan limits reading: they are not checked before a start',
  'settings.dispatch.planStale':
    'The plan limits reading is old; Termote reads them again before a start when it can',
  'settings.claudeHook': 'Answer questions in Termote',
  'settings.claudeHookDesc':
    'Claude Code hands each question to Termote as data, so its card shows it whole however the terminal draws it. Permission dialogs are still read from the screen.',
  'settings.claudeHook.native_only':
    'Only a native server takes Claude Code questions',
  'settings.claudeHook.unstable_install':
    'Only a Termote installed with the installer or Homebrew, or run from a checkout, can take them',
  'settings.claudeHook.signInOnly':
    'Turned on from a browser signed in; here it can only be turned off.',
  'settings.claudeHook.fullOnly': 'Only a full device changes this.',
  'settings.claudeHook.dirs': 'On in {dirs}',
  'settings.claudeHook.pending': 'Claude Code in a pane uses {dir}',
  'settings.claudeHook.pendingAnon':
    'Claude Code in a pane uses another folder',
  'settings.claudeHook.confirmDir': 'Turn on there too',
  'settings.claudeHook.changed':
    "Left {name} alone: Termote's entries were changed after they were added",
  'settings.claudeHookConfirm.title':
    'Let Claude Code hand its questions to Termote?',
  'settings.claudeHookConfirm.what':
    "Termote will add three entries to the hooks of Claude Code's settings.json in {dirs}: PermissionRequest and PostToolUse for AskUserQuestion only, and Stop. A copy is kept as settings.json.termote-bak.",
  'settings.claudeHookConfirm.runs':
    'Every Claude Code run with these settings then starts termote claude-hook when it asks a question. Outside a Termote pane, or while Termote is stopped, it exits at once and the question is asked in the terminal as before.',
  'settings.claudeHookConfirm.undo':
    "Your own hooks keep running. Turning this off, or termote uninstall, removes only Termote's entries; if you remove Termote with brew uninstall, turn this off first.",
  'settings.claudeHookConfirm.machine':
    'These files are on {machine}, the machine open.',
  'settings.claudeHookConfirm.confirm': 'Change settings.json',
  'settings.hostChip': 'Host stats in the header',
  'settings.hostChipDesc':
    'Show the CPU, memory and battery of the machine running Termote',
  'settings.poll': 'Session poll interval',
  'settings.pollDesc': 'How often to sync session list ({interval})',
  'settings.pollSeconds': '{n}s',
  'settings.pollMinutes': '{n}m',
  // Files
  'settings.excluded': 'Excluded folders',
  'settings.excludedDesc':
    'Never searched for ignored files, and never outside a repository. Tracked files are always searched.',
  'settings.excluded.list': 'Folders never searched',
  'settings.excluded.remove': 'Remove {name}',
  'settings.excluded.placeholder': 'Folder name',
  'settings.excluded.add': 'Add',
  'settings.excluded.reset': 'Reset to defaults',
  'settings.excluded.listed': 'Already in the list',
  'settings.excluded.max': 'At most {max} folders',
  'settings.excluded.empty': 'Enter a folder name',
  'settings.excluded.notName': 'Not a folder name',
  'settings.excluded.path': 'One folder name, not a path',
  'settings.excluded.pattern': 'A name, not a pattern',
  'settings.excluded.tooLong': 'Name too long',
  'settings.wrap': 'Wrap lines',
  'settings.wrapDesc': 'Wrap long lines of a file at first, on desktop too',
  'settings.fontSize': 'Editor font size',
  'settings.fontSizeDesc': 'Desktop editor (a phone edits in a plain text box)',
  'settings.px': '{n} px',
  'settings.tabSize': 'Tab size',
  'settings.tabSizeDesc': 'Desktop editor: columns of a tab, and of one indent',
  'settings.vim': 'Vim mode',
  'settings.vimDesc': 'Desktop editor: Vim keys; :w saves',
  // Tasks
  'settings.tasksView': 'Show Tasks',
  'settings.tasksViewDesc':
    "The Tasks button beside the pane's other views, its command and its line in the welcome; off hides them",
  'settings.taskHistory': 'History read for Send to agent',
  'settings.taskHistoryDesc':
    "Lines of a task's tab searched for its run's output; only the run's own output is sent",
  'settings.taskLines': '{n} lines',
  // Data and About
  'settings.clearHistory': 'Clear Command History ({count})',

  // Words the groups share: a row's buttons, a list's state, a save refused
  'settings.edit': 'Edit',
  'settings.editName': 'Edit {name}',
  'settings.delete': 'Delete',
  'settings.deleteName': 'Delete {name}',
  'settings.deleteTitle': 'Delete {name}?',
  'settings.deleteAgain': 'Changed on another device: delete anyway?',
  'settings.deleted': 'Deleted {name}',
  'settings.deleteBody': 'Every device of this server loses {name}.',
  'settings.name': 'Name',
  'settings.save': 'Save',
  'settings.changedElsewhere': 'Changed on another device',
  'settings.deletedElsewhere': 'Deleted on another device',
  'settings.loadTheirs': 'Load theirs',
  'settings.keepMine': 'Keep mine',
  'settings.saveAsNew': 'Save as new',
  'settings.nameTooLong': 'The name is longer than {max} characters',
  'settings.nameHidden': 'The name contains hidden characters ({code})',
  'settings.notSaved': 'Not saved: {message}',
  'settings.viewOnly': 'This device is view only',
  'settings.tooLarge': 'Too large to save',
  'settings.used': 'used {ago}',
  'settings.paired': 'paired {ago}',
  'settings.copied': 'Copied',
  'settings.securityModel': 'Security model',
  'settings.newTab': '(opens in a new tab)',

  // Devices (components/devices-section.tsx)
  'settings.devices.intro':
    'A paired device signs in without the password. Changing the password (termote start --fresh) revokes every one.',
  'settings.devices.full': 'Full',
  'settings.devices.viewOnly': 'View only',
  'settings.devices.byPassword':
    'Paired with the password, kept when a browser signs out',
  'settings.devices.unknownOrigin': 'Unknown origin',
  'settings.devices.fromSignin': 'Paired from a signed-in browser ({id})',
  'settings.devices.pairedBy': 'Paired by {name}',
  'settings.devices.byRemoved': 'Paired by a removed device',
  'settings.devices.expired': 'Expired',
  'settings.devices.validUntil': 'Valid until {date}',
  'settings.devices.revoked': 'Revoked {name}',
  'settings.devices.revokedAlso':
    'Revoked {name}, and the devices it paired: {names}',
  'settings.devices.revokeFailed': 'Could not revoke {name}. Try again',
  'settings.devices.none': 'No device is paired yet.',
  'settings.devices.list': 'Paired devices',
  'settings.devices.thisDevice': 'This device',
  'settings.devices.revoke': 'Revoke',
  'settings.devices.revokeName': 'Revoke {name}',
  'settings.devices.pair': 'Pair a device',
  'settings.devices.confirmTitle': 'Revoke this device?',
  'settings.devices.confirmCurrent':
    'This is the device you are using: it is signed out at once.',
  'settings.devices.confirmOther':
    '{name} is signed out at its next request, and its open terminals close.',
  'settings.devices.confirmPaired':
    'The devices it paired are revoked with it: {names}.',
  'settings.devices.confirmFull':
    'A full device could open a terminal on this computer. Run <code>termote start --fresh</code> to set a new password and sign out every device and browser. That undoes nothing done in a terminal, such as an added SSH key: check that yourself.',

  // Signed-in browsers (components/signins-section.tsx)
  'settings.signins.intro':
    "Signing out ends the browser's cookie. If the password may be known, run <code>termote start --fresh</code>.",
  'settings.signins.viaForm': 'Sign-in form',
  'settings.signins.viaBasic': 'Basic auth',
  'settings.signins.viaLink': 'Link from the CLI',
  'settings.signins.browserOn': '{browser} on {system}',
  'settings.signins.aBrowserOn': 'A browser on {system}',
  'settings.signins.unknown': 'Unknown browser',
  'settings.signins.signedOutOthers_one': 'Signed out {count} other browser',
  'settings.signins.signedOutOthers_other': 'Signed out {count} other browsers',
  'settings.signins.signedOut': 'Signed out {name}',
  'settings.signins.keptOthers':
    'Signed out the other browsers, but the devices paired from them could not be revoked. Revoke them under Paired devices',
  'settings.signins.keptOne':
    'Signed out {name}, but the devices paired from it could not be revoked. Revoke them under Paired devices',
  'settings.signins.failedOthers':
    'Could not sign the other browsers out. Try again',
  'settings.signins.failedOne': 'Could not sign {name} out. Try again',
  'settings.signins.none': 'No browser is signed in with the password.',
  'settings.signins.thisBrowser': 'This browser',
  'settings.signins.signOut': 'Sign out',
  'settings.signins.signOutName': 'Sign out {name}',
  'settings.signins.signOutCurrent': 'Sign out {name} (this browser)',
  'settings.signins.signOutOthers': 'Sign out all others',
  'settings.signins.confirmOthersTitle': 'Sign out every other browser?',
  'settings.signins.confirmTitle': 'Sign out this browser?',
  'settings.signins.confirmOthers_one':
    '{count} browser is signed out at the next request, and their open terminals close. The devices paired from them are revoked too. This browser stays signed in.',
  'settings.signins.confirmOthers_other':
    '{count} browsers are signed out at the next request, and their open terminals close. The devices paired from them are revoked too. This browser stays signed in.',
  'settings.signins.confirmCurrent':
    'This is the browser you are using: it is signed out at once.',
  'settings.signins.confirmCurrentDevices':
    'This is the browser you are using: it is signed out at once. The devices paired from it are revoked too.',
  'settings.signins.confirmOther':
    '{name} is signed out at its next request, and its open terminals close. The devices paired from it are revoked too.',

  // Updates (components/updates-section.tsx, star-prompt-card.tsx)
  'settings.updates.howRelease':
    'Run in a terminal on the host (a Termote one works too):',
  'settings.updates.howContainer':
    'Run on the host, not in this container (a container built from a checkout: git pull, then termote container up --build):',
  'settings.updates.howCheckout':
    'This server runs from a git checkout: pull, rebuild and restart it there.',
  'settings.updates.howUnknown':
    'This server cannot tell how Termote was installed here: not by the installer, Homebrew, a git checkout or a container (perhaps a binary copied by hand). Install it again with the installer, in a terminal on the host, and follow what it prints. From then on, termote update updates it.',
  'settings.updates.reinstallUnix': 'Linux, macOS:',
  'settings.updates.reinstallWindows': 'Windows (PowerShell):',
  'settings.updates.failed': 'Could not reach GitHub to check for updates.',
  'settings.updates.failedDesktop':
    'Termote could not check for updates. Check again later.',
  'settings.updates.tooOld':
    'This Termote is too old to check for updates from the app. Update it: the update says when it is already on the newest release.',
  'settings.updates.checkingFor': 'Checking for updates…',
  'settings.updates.available': 'Version {version} is available.',
  'settings.updates.newest': 'You are on the newest version.',
  'settings.updates.running': 'Running v{version}',
  'settings.updates.checked': 'Newest v{version} · checked {ago}',
  'settings.updates.notChecked': 'Not checked yet',
  'settings.updates.checking': 'Checking…',
  'settings.updates.check': 'Check for updates',
  'settings.updates.stale': 'This page is v{page}; reload to use v{server}.',
  'settings.updates.reloading': 'Reloading…',
  'settings.updates.reload': 'Reload',
  'settings.updates.copy': 'Copy',
  'settings.updates.commandCopied': 'Command copied',
  'settings.updates.runInTab': 'Run in a new tab',
  'settings.updates.startingRun': 'Opening a tab…',
  'settings.updates.runInApp': 'Update Termote',
  'settings.updates.startingApp': 'Asking the app…',
  'settings.updates.appRefused': 'the desktop app could not start it',
  'settings.updates.versions': 'App v{app} · Server v{server}',
  'settings.updates.runWithApp': 'Update Termote and the app',
  'settings.updates.appOlder':
    'This app (v{app}) is older than Termote (v{server}).',
  'settings.updates.updateApp': 'Update the app to v{version}',
  'settings.updates.appAvailable': 'A newer app is available: v{version}.',
  'settings.updates.appPastServer':
    'Termote stays on v{server}; some new features may work only once it is updated.',
  'settings.updates.appAhead':
    'This app (v{app}) is newer than Termote (v{server}); some new features may work only once Termote is updated.',
  'settings.updates.appManual': 'Download the new app from its release page.',
  'settings.updates.appStore': 'The Microsoft Store updates this app.',
  'settings.updates.openStore': 'Update in the Microsoft Store',
  'settings.updates.runStarted':
    'Updating in tab {name}. The connection drops while the server restarts.',
  'settings.updates.runAlready': 'An update is already running',
  'settings.updates.runFailed': 'Could not start the update: {message}',
  'settings.updates.notes': 'Release notes for v{version}',
  // The open machine's update (components/machine-update-block.tsx)
  'settings.updates.machineTitle': 'Termote on {label}',
  'settings.updates.machineReading': 'Reading the Termote on {label}…',
  'settings.updates.machineFailed': 'Could not read the Termote on {label}.',
  'settings.updates.machineVersion': '{label} runs v{version}',
  'settings.updates.machineNewest': '{label} is on the newest version.',
  'settings.updates.machinePassesHere':
    'v{version} is newer than this Termote (v{here}): update this one too, or it may no longer reach {label}.',
  'settings.updates.machineHow':
    'Run in a terminal on {label} (a Termote one works too):',
  'settings.updates.machineCheckout':
    '{label} runs Termote from a git checkout: pull, rebuild and restart it there.',
  'settings.updates.machineUnknown':
    'Termote on {label} was not installed by the installer or Homebrew, so it cannot update itself. Install it again there with the installer; from then on, termote update updates it.',
  'settings.updates.machineRun': 'Update {label} in a new tab',
  'settings.updates.machineRunStarted':
    'Updating {label} in tab {name}. Its connection drops while it restarts.',
  'settings.updates.runningHere': 'This Termote runs v{version}',
  // The terminal backend's update (components/mux-update-block.tsx)
  'settings.backend.title': 'Terminal backend',
  'settings.backend.version': '{name} {version}',
  'settings.backend.noVersion': '{name}, version unknown',
  'settings.backend.checking': 'Reading the terminal backend…',
  'settings.backend.failed': 'Could not read the terminal backend.',
  'settings.backend.newer': 'Version {version} is available.',
  'settings.backend.current': 'This is the newest version.',
  'settings.backend.how': 'Run in a terminal on the host:',
  // Moving to another backend (components/backend-switch-card.tsx)
  'settings.backendSwitch.title': 'Move to {name}?',
  'settings.backendSwitch.why':
    '{from} only keeps terminals running. {to} is made for coding agents: it knows which one works, waits or needs you, and keeps workspaces with their tabs and panes.',
  'settings.backendSwitch.what':
    'Your workspaces and tabs are made again there, with their names, folders and splits. What runs stays in {from}, and you can go back.',
  'settings.backendSwitch.move': 'Move to {name}…',
  'settings.backendSwitch.back': 'Go back to {name}…',
  'settings.backendSwitch.backHint':
    'Your workspaces in {name} are still there. Nothing is made again.',
  'settings.backendSwitch.resume': 'Finish the move to {name}…',
  'settings.backendSwitch.resumeHint':
    'The last move did not make everything. Going on makes only what is missing.',
  'settings.backendSwitch.later': 'Not now',
  'settings.backendSwitch.how':
    'To move, run this in a terminal on the computer Termote runs on:',
  'settings.backendSwitch.howMachine':
    'To move, run this in a terminal on {label}:',
  'settings.backendSwitch.working':
    'Working on it: answer the question the app asks. Termote restarts, and every device drops for a moment.',
  'settings.backendSwitch.done': 'Termote now uses {name}.',
  'settings.backendSwitch.rolledBack':
    '{to} did not start, so Termote uses {from} again.',
  'settings.backendSwitch.cause': 'Reason: {cause}',
  'settings.backendSwitch.agents.moved':
    'Agents that came along: {count}. Each runs in its default permission mode, which may not be the one it ran in.',
  'settings.backendSwitch.agents.left': 'Agents that stayed where they ran:',
  'settings.backendSwitch.agents.failed':
    'Agents that were ended and did not start again:',
  'settings.backendSwitch.agents.byHand': 'Resume it by hand:',
  'settings.backendSwitch.agent.background':
    'it still has work in the background',
  'settings.backendSwitch.agent.changed': 'it changed since it was chosen',
  'settings.backendSwitch.agent.dialog': 'it waits for an answer',
  'settings.backendSwitch.agent.draft': 'its input box holds a draft',
  'settings.backendSwitch.agent.gone': 'it ended by itself',
  'settings.backendSwitch.agent.job': 'Termote works on a job of it',
  'settings.backendSwitch.agent.kind':
    "Termote cannot resume this agent's conversation",
  'settings.backendSwitch.agent.no_process':
    'its process is not known for sure',
  'settings.backendSwitch.agent.no_session': 'its conversation is not known',
  'settings.backendSwitch.agent.no_shell':
    'no shell in its new pane took the command',
  'settings.backendSwitch.agent.no_workspace':
    'its workspace is no longer in {to}',
  'settings.backendSwitch.agent.not_asked': 'the move went on without agents',
  'settings.backendSwitch.agent.not_ended': 'it was asked to end and did not',
  'settings.backendSwitch.agent.not_found': 'its conversation was not found',
  'settings.backendSwitch.agent.not_shown':
    'it could not come along when you were asked',
  'settings.backendSwitch.agent.not_started': 'it did not start again',
  'settings.backendSwitch.agent.self': 'it runs the move',
  'settings.backendSwitch.agent.session_live':
    'its conversation is open in another process',
  'settings.backendSwitch.agent.session_not_found':
    'its conversation was not found from its new pane',
  'settings.backendSwitch.agent.shared':
    'its conversation is open in another process too',
  'settings.backendSwitch.agent.skipped': 'it has no pane to go to',
  'settings.backendSwitch.agent.started_there':
    'it did not come along from {to}',
  'settings.backendSwitch.agent.status': 'its status is not known',
  'settings.backendSwitch.agent.target_busy':
    'its pane in {to} runs something else',
  'settings.backendSwitch.agent.unreachable':
    'the backend it runs in does not answer',
  'settings.backendSwitch.agent.unread': 'its input box could not be read',
  'settings.backendSwitch.agent.windows':
    'an agent cannot be ended cleanly on Windows',
  'settings.backendSwitch.agent.working': 'it works',
  'settings.backendSwitch.unfinished':
    'Termote now uses {name}, but not everything was made there.',
  'settings.backend.release': 'Release page',
  'settings.backend.run': 'Update {name} in a new tab',
  'settings.backend.runStarted': 'Updating {name} in tab {tab}.',
  'settings.backend.shellCannot':
    "This tab's shell cannot run it: run the command above in a terminal.",
  // The same on the machine open in the page ({label}), whose command is
  // never shown
  'settings.backend.machineTitle': 'Terminal backend on {label}',
  'settings.backend.machineHow':
    'Update it in a terminal on {label}, the way it was installed.',
  'settings.backend.machineRun': 'Update {name} on {label} in a new tab',
  'settings.backend.machineRunStarted':
    'Updating {name} on {label} in tab {tab}.',
  'settings.backend.machineShellCannot':
    "This tab's shell cannot run it: update it in a terminal on {label}.",
  'settings.backend.kind.homebrew': 'Installed with Homebrew.',
  'settings.backend.kind.herdr-installer': "Installed with Herdr's installer.",
  'settings.backend.kind.hc-installer':
    "Installed with herdr-core's installer.",
  'settings.backend.kind.cargo': 'Installed with cargo.',
  'settings.backend.kind.winget': 'Installed with winget.',
  'settings.backend.kind.winget-machine':
    'Installed with winget for every user.',
  'settings.backend.kind.scoop': 'Installed with Scoop.',
  'settings.backend.kind.scoop-global': 'Installed with Scoop for every user.',
  'settings.backend.kind.choco': 'Installed with Chocolatey.',
  'settings.backend.kind.psmux-setup': "Installed with psmux's setup.",
  'settings.backend.kind.nix': 'Installed with Nix.',
  'settings.backend.kind.mise': 'Installed with mise.',
  'settings.backend.kind.snap': 'Installed as a snap.',
  'settings.backend.kind.macports': 'Installed with MacPorts.',
  'settings.backend.kind.apt': 'Installed with apt.',
  'settings.backend.kind.dnf': 'Installed with dnf.',
  'settings.backend.kind.zypper': 'Installed with zypper.',
  'settings.backend.kind.pacman': 'Installed with pacman.',
  'settings.backend.kind.apk': 'Installed with apk.',
  'settings.backend.kind.container':
    "It comes with the container's image: updating Termote and making the container again updates it.",
  'settings.backend.kind.manual': 'Installed by hand.',
  'settings.backend.kind.not-found': 'Not found on this machine.',
  'settings.backend.warn.below_minimum':
    'The newer release is older than Termote supports: keep this one.',
  'settings.backend.warn.protocol_mismatch':
    'Termote cannot reach the newer release yet: update Termote first.',
  'settings.backend.warn.check_failed': 'Could not check for a newer version.',
  'settings.backend.warn.pinned':
    'Homebrew keeps this formula pinned: unpin it to update.',
  'settings.backend.warn.brew_not_writable':
    "Homebrew's folder is not this user's to change: update it as its owner.",
  'settings.backend.warn.elevated': "Run it in an administrator's terminal.",
  'settings.backend.warn.ends_sessions':
    "Stop psmux first: this ends every session, Termote's too.",
  'settings.backend.warn.restart_backend':
    'The running server is still {version}: it uses the new version once you restart it, which ends its sessions. Termote never restarts it.',
  'settings.star.prompt':
    'Updated to v{version}. If Termote helps you, a star on GitHub helps others find it.',
  'settings.star.link': 'Star on GitHub',
  'settings.star.decline': 'No thanks',

  // Shortcuts (components/shortcuts-section.tsx, utils/shortcuts.ts)
  'settings.shortcuts.intro':
    'Kept on this device. A key the browser handles first (such as {key}) never reaches the app.',
  'settings.shortcuts.filter': 'Filter shortcuts',
  'settings.shortcuts.filterPlaceholder': 'Filter by name or key',
  'settings.shortcuts.resetAll': 'Reset all shortcuts',
  'settings.shortcuts.none': 'No shortcut matches',
  'settings.shortcuts.resetAllTitle': 'Reset all shortcuts?',
  'settings.shortcuts.resetAllConfirm': 'Reset all',
  'settings.shortcuts.resetAllBody': 'Every command gets its default key back.',
  'settings.shortcuts.useMod': 'Use {mod} with a key',
  'settings.shortcuts.unusable': 'This key cannot be used',
  'settings.shortcuts.browserKeeps': 'The browser keeps this key',
  'settings.shortcuts.usedByEditor': 'Used by the editor',
  'settings.shortcuts.usedByTerminal': 'Used by the terminal',
  'settings.shortcuts.usedForText': 'Used to edit text',
  'settings.shortcuts.usedByApp': 'Used by the desktop app',
  'settings.shortcuts.alsoUsedBy': 'Also used by {name}',
  'settings.shortcuts.replacedBy': 'Replaced by your shortcut for {name}',
  'settings.shortcuts.noKey': 'No key',
  'settings.shortcuts.change': 'Change',
  'settings.shortcuts.changeName': 'Change the key of {name}',
  'settings.shortcuts.pressKeys': 'Press keys…',
  'settings.shortcuts.remove': 'Remove',
  'settings.shortcuts.removeName': 'Remove the key of {name}',
  'settings.shortcuts.reset': 'Reset',
  'settings.shortcuts.resetName': 'Reset the key of {name}',
  'settings.shortcuts.inTerminalName': '{name}: also in the terminal',
  'settings.shortcuts.terminalUses': 'The terminal uses this key',
  'settings.shortcuts.inTerminal': 'Also in the terminal',
  'settings.shortcuts.recording': 'Press the new key for {name}, or Escape',

  // Prompt templates (components/prompt-templates-section.tsx,
  // template-editor.tsx, utils/prompt-templates.ts)
  'settings.templates.intro':
    'Saved on this server, shared by every device that signs in to it. Insert one from the Chat: the Templates button, the / list or the command palette.',
  'settings.templates.viewOnly':
    'This device is view only: the templates can be read and exported.',
  'settings.templates.newer':
    'Saved by a newer Termote; update it to change templates.',
  'settings.templates.readFailed': 'Could not read the templates',
  'settings.templates.none': 'No templates yet.',
  'settings.templates.new': 'New template',
  'settings.templates.import': 'Import…',
  'settings.templates.export': 'Export',
  'settings.templates.exportFirst':
    'Export first to keep a copy: an import cannot be undone.',
  'settings.templates.file': 'Templates file to import',
  'settings.templates.deleteFailed': 'Could not delete the template',
  'settings.templates.exportFailed': 'Could not export the templates',
  'settings.templates.fileTooLarge': 'The file is larger than {size} MiB',
  'settings.templates.readFileFailed': 'Could not read the file',
  'settings.templates.imported': 'Imported: {added} added, {replaced} replaced',
  'settings.templates.at': 'Template {n}: {problem}',
  'settings.templates.importTitle': 'Import templates?',
  'settings.templates.importConfirm': 'Import',
  'settings.templates.added': 'New',
  'settings.templates.replaced': 'Replaces the existing template',
  'settings.templates.listCount': '{title} ({count})',
  'settings.templates.noUndo': 'An import cannot be undone.',
  'settings.templates.newTitle': 'New prompt template',
  'settings.templates.text': 'Text',
  'settings.templates.size': '{used} KiB of {max} KiB',
  'settings.templates.insertVariable': 'Insert a variable',
  'settings.templates.insert': 'Insert {token}: {hint}',
  'settings.templates.filledIn':
    'Filled in when the template is inserted into the Chat: {list}.',
  'settings.templates.varFile': 'the file shown in Files',
  'settings.templates.varSelection': 'the text selected last',
  'settings.templates.varBranch': 'the git branch',
  'settings.templates.varInput': 'typed when inserting',
  'settings.templates.nameIt': 'Name the template',
  'settings.templates.empty': 'The template is empty',
  'settings.templates.tooLarge': 'The template is larger than {max} KiB',
  'settings.templates.textHidden':
    'The template contains hidden characters ({code} at character {index})',
  'settings.templates.notJson': 'This is not a JSON file',
  'settings.templates.notTemplates': 'This is not a templates file',
  'settings.templates.otherVersion':
    'This file was made by another version of Termote',
  'settings.templates.fileEmpty': 'The file has no templates',
  'settings.templates.fileTooMany':
    'The file has {count} templates: up to {max}',
  'settings.templates.noNameOrText': 'Template {n} has no name or text',
  'settings.templates.sameNameAt':
    'Template {n}: another template has this name',
  'settings.templates.nameTaken': 'A template with this name exists',
  'settings.templates.tooMany': 'Up to {max} templates',
  'settings.templates.duplicateName':
    'Two templates in the file have the same name',
  'settings.templates.newerFormat':
    'Saved by a newer Termote; update it to change templates',
  'settings.templates.unavailable':
    'Templates are not available on this server',
  'settings.templates.busy':
    'The templates are being changed elsewhere; try again',
  'settings.templates.importChanged':
    'The templates changed since the check; check again',
  'settings.templates.saveFailed': 'Could not save the templates',

  // The user's tasks (components/user-tasks-section.tsx, user-task-editor.tsx,
  // utils/user-tasks.ts)
  'settings.tasks.intro':
    "Saved on this server, shared by every device. Each runs from a pane's Tasks view, in a tab at the pane's folder.",
  'settings.tasks.editorIntro':
    'Shared by every repository on this server, not only this one: it runs in a tab at the root of the pane you run it from.',
  'settings.tasks.newer':
    'Saved by a newer Termote; update it to change tasks.',
  'settings.tasks.readFailed': 'Could not read the tasks',
  'settings.tasks.none': 'No tasks yet.',
  'settings.tasks.new': 'New task',
  'settings.tasks.command': 'Command',
  'settings.tasks.commandHint':
    "Runs in the shell of a tab opened at the pane's folder (bash, zsh, sh, fish or pwsh), as if typed there.",
  'settings.tasks.nameIt': 'Name the task',
  'settings.tasks.enterCommand': 'Enter the command',
  'settings.tasks.oneLine': 'The command must be one line',
  'settings.tasks.commandTooLarge': 'The command is larger than {max} bytes',
  'settings.tasks.commandHidden':
    'The command contains hidden characters ({code})',
  'settings.tasks.nameTaken': 'A task with this name exists',
  'settings.tasks.tooMany': 'Up to {max} tasks',
  'settings.tasks.newerFormat':
    'Saved by a newer Termote; update it to change tasks',
  'settings.tasks.unavailable': 'Tasks are not available on this server',
  'settings.tasks.busy': 'The tasks are being changed elsewhere; try again',
  'settings.tasks.saveFailed': 'Could not save the tasks',

  // Pairing a device (components/pair-device-sheet.tsx)
  'settings.pair.viewHint':
    'Watches the terminal, Chat and Files; changes nothing.',
  'settings.pair.fullHint':
    'Everything this device can do: typing, files, agents, devices.',
  'settings.pair.days_one': '{count} day',
  'settings.pair.days_other': '{count} days',
  'settings.pair.never': 'Never',
  'settings.pair.noLimit': 'stays signed in with no time limit',
  'settings.pair.forDays_one': 'stays signed in for {count} day',
  'settings.pair.forDays_other': 'stays signed in for {count} days',
  'settings.pair.forHours_one': 'stays signed in for {count} hour',
  'settings.pair.forHours_other': 'stays signed in for {count} hours',
  'settings.pair.tooManyCodes':
    'Too many codes are waiting. Use one, or wait 5 minutes',
  'settings.pair.invalidName': 'Use a shorter name without special characters',
  'settings.pair.viewOnly': 'This device is view-only',
  'settings.pair.fullNeedsPassword':
    'A full device is paired from a password sign-in or the CLI',
  'settings.pair.creatorGone': 'This device can no longer pair devices',
  'settings.pair.invalidValidity':
    'Pick how long the new device stays signed in',
  'settings.pair.failed': 'Could not make a pairing code. Try again',
  'settings.pair.nameTooLong': 'Use a name of at most {max} characters',
  'settings.pair.expired': 'This code expired. Make a new one.',
  'settings.pair.howTo':
    'On the new device, scan the code or open the link. In the installed app, use “Have a pairing code?” on the sign-in page.',
  // The desktop app shows no link or QR code: its server's address opens
  // nowhere else
  'settings.pair.howToDesktop':
    'On the new device, open Termote’s sign-in page and use “Have a pairing code?” with this code.',
  'settings.pair.code': 'Pairing code',
  'settings.pair.qr': 'QR code of the pairing link',
  'settings.pair.expires': 'Expires in {left} · works once',
  'settings.pair.validFor': 'The new device {note}.',
  'settings.pair.copyLink': 'Copy link',
  'settings.pair.newCode': 'New code',
  'settings.pair.role': 'Role',
  'settings.pair.viewOnlyOnly':
    'View only. {hint} Full devices are paired from a password sign-in or <code>termote pair --role full</code>.',
  'settings.pair.trust':
    'A full device can do anything your user account can; a view device sees everything printed.',
  'settings.pair.validity': 'Stays signed in for',
  'settings.pair.outlast': "Can't outlast this device",
  'settings.pair.name': 'Name (optional; the new device can name itself)',
  'settings.pair.namePlaceholder': 'Phone',
  'settings.pair.make': 'Make code',

  // About (components/about-modal.tsx)
  'settings.about.title': 'About {name}',
  'settings.about.description':
    'Terminal + Remote — control CLI tools from anywhere',
  'settings.about.author': 'Author',
  'settings.about.available': 'v{version} available',
  'settings.about.docs': 'Documentation',
  'settings.about.changelog': 'Changelog',
  'settings.about.issue': 'Report an issue',
  'settings.about.apps': 'More from the author',
  'settings.about.apps.aiTeamKit':
    'Skills for Claude Code, Cursor and Codex that carry team work from intake to release',
  'settings.about.apps.githubFlex':
    'Browser extension that adds productivity features to GitHub',
  'settings.about.apps.specpin':
    'Pin living business specs onto the elements of your web UI',
  'settings.about.apps.tabRest':
    'Chrome extension that unloads inactive tabs to free memory',
  'settings.about.apps.all': 'See all projects',
  'settings.about.support': 'Support this project',
  'settings.about.sponsor': 'Sponsor',
  'settings.about.coffee': 'Coffee',
  'settings.transfer.intro':
    "Move this browser's settings to another one: export them, then import them there. Notifications and the app badge stay with each device.",
  'settings.transfer.save': 'Save to a file',
  'settings.transfer.copy': 'Copy',
  'settings.transfer.copied': 'Copied the settings',
  'settings.transfer.copyFailed': 'The settings could not be copied',
  'settings.transfer.saveFailed': 'The file could not be saved',
  'settings.transfer.importFile': 'Import a file…',
  'settings.transfer.fileLabel': 'Settings file to import',
  'settings.transfer.paste': 'Or paste exported settings',
  'settings.transfer.review': 'Review',
  'settings.transfer.readFailed': 'The file could not be read',
  'settings.transfer.error.json': 'This is not JSON',
  'settings.transfer.error.format': 'This is not an export of termote settings',
  'settings.transfer.error.version':
    'These settings come from a newer Termote: update this one first',
  'settings.transfer.error.tooLarge': 'This is larger than {size} KiB',
  'settings.transfer.applied_one': 'Applied {count} change',
  'settings.transfer.applied_other': 'Applied {count} changes',
  'settings.key.terminalFontSize': 'Terminal text size',
  'settings.key.sidebarFilter': 'Sessions the sidebar lists',
  'settings.key.sidebarWidth': 'Sidebar width',
  'settings.key.sidePanelWidth': 'Files panel width',
  'settings.key.filesTree': 'Show the files list beside an open file',
  'settings.key.filesTreeWidth': 'Files list width',
  'settings.key.markdownPreview': 'Show Markdown rendered',
  'settings.key.markdownOutline': 'Show Markdown headings beside it',
  'settings.key.markdownEditLayout': 'Markdown being edited',
  'settings.key.tablePreview': 'Show CSV and TSV as a table',
  'settings.key.svgPreview': 'Show SVG as an image',
  'settings.key.drawingPreview': 'Show Excalidraw files as a drawing',
  'settings.key.findIncludeIgnored': 'File search: ignored files too',
  'settings.key.searchCase': 'Content search: match case',
  'settings.key.searchWord': 'Content search: whole word',
  'settings.key.searchRegex': 'Content search: regular expression',
  'settings.key.pasteBuffer': 'Paste buffer',
  'settings.key.shortcut': 'Shortcut: {command}',
  'settings.diff.titleProposal': 'Settings an agent proposes',
  'settings.diff.titleImport': 'Import settings',
  'settings.diff.intro': 'Only this browser changes.',
  'settings.diff.stale':
    'The agent proposed something newer. Close this and review the new proposal.',
  'settings.diff.gone':
    'This proposal expired or is no longer on the server. Ask the agent to propose it again.',
  'settings.diff.nothing': 'Nothing would change in this browser.',
  'settings.diff.setting': 'Setting',
  'settings.diff.before': 'Now',
  'settings.diff.after': 'New',
  'settings.diff.apply': 'Apply',
  'settings.diff.default': 'default',
  'settings.diff.unset': 'not set',
  'settings.diff.none': 'none',
  'settings.diff.empty': 'empty',
  'settings.diff.on': 'on',
  'settings.diff.off': 'off',
  'settings.diff.inTerminal': 'in the terminal too',
  'settings.diff.skip.unknown': 'Skipped: this version does not know it',
  'settings.diff.skip.invalid': 'Skipped: not a value it can take',
  'settings.diff.skip.device': 'Skipped: not usable on this device',
  'settings.diff.skip.deviceOnly': 'Skipped: set on each device',
  'settings.diff.skip.noTheme':
    'Skipped: this browser has no such theme for that mode',
  'settings.diff.skip.themesFull': 'Skipped: there are already {max} themes',
  'settings.diff.colorTheme': 'Your theme',
  'settings.diff.themeNew': 'none',
  'settings.diff.themeInUse': 'in use',
  'settings.diff.changed':
    'Your themes changed in another tab, so nothing was applied. Check the list again.',
  'settings.diff.failed':
    "This browser's storage is full or blocked: nothing was applied.",
  // Settings > Machines, Skills and Termote on this computer's logs (components/machines-section.tsx,
  // logs-section.tsx, skills-section.tsx), the desktop app only
  'settings.tools.error.unreachable': 'The app cannot reach this Termote.',
  // Settings > LAN network (components/lan-network-section.tsx)
  'settings.group.lan': 'LAN network',
  'settings.lan.access': 'Other devices',
  'settings.lan.block': 'Block other devices on unknown networks',
  'settings.lan.blockDesc':
    'With this on, only devices in the same subnet as a trusted network get in. Everything else on the network is refused, a VPN and another Wi-Fi included. This computer always gets in.',
  'settings.lan.served':
    'Only devices in {subnets} can connect over the LAN now.',
  'settings.lan.noEffect':
    'Not in effect: this system does not show Termote the networks it is on.',
  'settings.lan.fileUnusable':
    'The saved networks cannot be read, so none is trusted and blocking counts as on. Turning this switch off starts a new list; the old file is kept beside it.',
  'settings.lan.trusted': 'Trusted networks',
  'settings.lan.none': 'No trusted network yet.',
  'settings.lan.inUse': 'In use',
  'settings.lan.added': 'Added {date}',
  'settings.lan.forget': 'Stop trusting',
  'settings.lan.forgetNamed': 'Stop trusting {subnet}',
  'settings.lan.unidentified': 'Not identified',
  'settings.lan.unidentifiedDesc':
    'Network cards on a network whose router does not answer, as with most VPNs. Such a network cannot be trusted.',
  'settings.lan.cutTitle': 'This page may lose its connection',
  'settings.lan.cutBlock': 'Block',
  'settings.lan.cutBlockBody':
    'You opened this page from another device, which Termote may refuse once blocking is on. To undo it, open Termote on the computer it runs on, or run there: termote network block off',
  'settings.lan.cutForgetBody':
    'You opened this page from another device. If blocking is on and this device is on this network, Termote refuses it once the network is no longer trusted. To undo it, open Termote on the computer it runs on, or run there: termote network trust',
  'settings.lan.lost':
    'The connection closed before Termote answered. The change has most likely been made, and this device may now be blocked.',
  'settings.lan.noAnswer':
    'Termote did not answer, so the change may not have been made. Check again once it is connected.',
  'settings.lan.undone':
    'The connection dropped and nothing changed. Try again.',
  'settings.group.machines': 'Machines',
  'settings.machines.intro':
    'Other computers this Termote reaches over SSH, listed in the sidebar. Adding one runs your own ssh (your ~/.ssh/config, a jump host too); the app asks before it connects, shows the host key the machine offers, and asks again before it installs anything there.',
  'settings.machines.viewIntro':
    'Other computers this Termote reaches over SSH. Open one from the sidebar.',
  'settings.machines.viewManage':
    'To add, disable or remove one, use Settings > Machines of the desktop app, or run on the computer Termote runs on:',
  'settings.machines.none': 'No machine yet.',
  'settings.machines.remove': 'Remove',
  'settings.machines.disable': 'Disable',
  'settings.machines.enable': 'Enable',
  'settings.machines.disableNamed': 'Disable {name}',
  'settings.machines.enableNamed': 'Enable {name}',
  'settings.machines.disabled':
    '{name} disabled: Termote no longer connects to it.',
  'settings.machines.retryOnline': '{name} is online again.',
  'settings.machines.retryStill': '{name} is still not reachable: {status}.',
  'settings.machines.retryFailed': 'Could not retry {name}.',
  'settings.machines.removeNamed': 'Remove {name}',
  'settings.machines.removed': '{name} removed, and Termote’s key with it.',
  'settings.machines.removedKeyKept':
    '{name} removed. Termote’s key stays on that machine.',
  'settings.machines.add': 'Add a machine',
  'settings.machines.alias': 'SSH alias or host name',
  'settings.machines.aliasPlaceholder': 'pi',
  'settings.machines.aliasHint':
    'A Host of your ~/.ssh/config, or a host name: letters, digits, dots, dashes and underscores.',
  'settings.machines.sshHosts': 'From your ~/.ssh/config:',
  'settings.machines.connect': 'Connect',
  'settings.machines.pending':
    'Adding {alias} was left halfway: go on from its check, or cancel it.',
  'settings.machines.continue': 'Go on',
  'settings.machines.checked': 'Checked {alias}.',
  'settings.machines.found': 'Termote {version} runs there.',
  'settings.machines.notFound': 'Termote is not on that machine yet.',
  'settings.machines.questions':
    'Adding it asks each of these in a dialog of the app:',
  'settings.machines.label': 'Name in the sidebar (optional)',
  'settings.machines.addIt': 'Add it',
  'settings.machines.added': '{name} added: it shows in the sidebar.',
  'settings.machines.noLogin':
    'Your ssh cannot log in to that machine without a password. The app never types an SSH password: put your own public key on the machine, then try again.',
  'settings.machines.showKey': 'Show my public key',
  'settings.machines.noKey':
    'You have no SSH key yet. The app can make one (ed25519) in ~/.ssh, after it asks you.',
  'settings.machines.makeKey': 'Make a key',
  'settings.machines.keyCreated': 'Key made: {path}',
  'settings.machines.keyIs': 'Your public key ({path}, {fingerprint}):',
  'settings.machines.copyKey': 'Copy the key',
  'settings.machines.step.login':
    'Log in to the machine as you always do (with its password).',
  'settings.machines.step.unix':
    'On Linux or macOS, run this there: it adds the key to ~/.ssh/authorized_keys.',
  'settings.machines.step.unixByHand':
    'On Linux or macOS, add the key as one line at the end of ~/.ssh/authorized_keys (chmod 700 ~/.ssh, chmod 600 the file).',
  'settings.machines.step.windows':
    'On Windows (OpenSSH), the same file is %USERPROFILE%\\.ssh\\authorized_keys; for an administrator account it is C:\\ProgramData\\ssh\\administrators_authorized_keys.',
  'settings.machines.step.again': 'Then press Try again.',
  'settings.machines.tryAgain': 'Try again',
  'settings.machines.error.bad_alias':
    'Not an alias: use a Host of ~/.ssh/config or a host name (letters, digits, ., _, -), at most 64 characters.',
  'settings.machines.error.bad_label':
    'The name is 1 to 64 characters, without spaces around it.',
  'settings.machines.error.no_pending':
    'No machine is being added any more: start again.',
  'settings.machines.error.no_login':
    'Your ssh still cannot log in to that machine without a password.',
  'settings.machines.error.no_host_key': 'The machine offered no host key.',
  'settings.machines.error.not_found':
    'That machine is not in the list any more.',
  'settings.machines.error.old':
    'This Termote is too old to add machines from the app. Update it first.',
  'settings.machines.error.oldDisable':
    'This Termote is too old to disable a machine. Update it first.',
  'settings.logs.title': 'Logs',
  'settings.logs.intro':
    'The end of the logs of this Termote. They stay in the app unless you save them.',
  'settings.logs.which': 'Which logs',
  'settings.logs.server': 'Server',
  'settings.logs.all': 'All',
  'settings.logs.lines': 'Lines',
  'settings.logs.lastLines': 'Last {n} lines',
  'settings.logs.follow': 'Follow',
  'settings.logs.text': 'Logs',
  'settings.logs.empty': 'The logs are empty.',
  'settings.logs.cut': 'Only their end is shown.',
  'settings.logs.refresh': 'Read again',
  'settings.logs.save': 'Save as a file',
  'settings.logs.saved': 'Logs saved.',
  'settings.logs.saveFailed': 'The logs could not be saved.',
  'settings.logs.clean': 'Empty the logs',
  'settings.logs.cleaned': 'Logs emptied.',
  'settings.logs.old':
    'This Termote is too old to empty its logs from the app. Update it first.',
  'settings.signOut.title': 'Sign out',
  'settings.signOut.logout': 'Log out',
  'settings.signOut.logoutDesc':
    'Signs this app out of the server. Its sign-in page then offers Pair automatically, or another user with a pairing code or the password.',
  'settings.signOut.logoutClear': 'Log out and clear this device',
  'settings.signOut.logoutClearDesc':
    'For a shared computer: also removes the tabs, drafts, hidden workspaces and command history this app keeps.',
  'settings.signOut.logoutClearButton': 'Log out and clear',
  'settings.group.desktopApp': 'Desktop app',
  'settings.keywords.desktopApp':
    'tray, background, close the window, quit, dock, keep awake, sleep, battery, global shortcut, hotkey, zoom, interface size, text size, scale, log in, login, startup, autostart, start at login, update, auto update, download updates',
  'settings.desktopApp.closeToBackground':
    'Keep running in the background when the window closes',
  'settings.desktopApp.closeToBackgroundDesc.tray':
    "Notifications and the count of waiting agents go on. To quit, choose Quit Termote in the tray icon's menu.",
  'settings.desktopApp.closeToBackgroundDesc.dock':
    "Notifications and the count on the Dock icon go on. To quit, press Cmd+Q or choose Quit in the Dock icon's menu.",
  'settings.desktopApp.autoDownloadUpdates': 'Download updates automatically',
  'settings.desktopApp.autoDownloadUpdatesDesc':
    'A new version of the app is downloaded and checked in the background, then waits for you to restart. Quitting the app also installs it. The server is never updated without you.',
  'settings.desktopApp.debug': 'Debug mode',
  'settings.desktopApp.debugDesc':
    "Adds to the app's log the tray icon's clicks, how long the menu waited to be rebuilt, and each window shown, hidden, focused, minimised or closed, by its number only: never a title, a link or text. Turns off by itself after 24 hours.",
  'settings.desktopApp.debugRunEnv':
    'On for this run anyway: the app was started with TERMOTE_DESKTOP_DEBUG=1, which this switch does not turn off.',
  'settings.desktopApp.debugRunFlag':
    'On for this run anyway: the app was started with --debug, which this switch does not turn off.',
  'settings.desktopApp.noTray':
    'Your desktop shows no tray icon, so closing the window quits Termote.',
  'settings.desktopApp.launchAtLogin': 'Open Termote when you log in',
  'settings.desktopApp.launchAtLoginDesc.tray':
    'It starts hidden in the tray: notifications and the count of waiting agents work at once.',
  'settings.desktopApp.launchAtLoginDesc.dock':
    'It starts hidden in the Dock: notifications and the count on its icon work at once.',
  'settings.desktopApp.launchAtLoginDesc.minimised':
    'It starts minimised: your desktop shows no tray icon.',
  'settings.desktopApp.launchAtLogin.disabled.windows':
    "Turned off in Windows' startup apps. Turn it on there.",
  'settings.desktopApp.launchAtLogin.disabled.linux':
    "Turned off in your desktop's autostart settings. Turn it on there.",
  'settings.desktopApp.launchAtLogin.unverified':
    'macOS may turn it off in System Settings > General > Login Items.',
  'settings.desktopApp.launchAtLogin.managedByPolicy':
    'Your organization manages this setting.',
  'settings.desktopApp.launchAtLogin.openSettings': 'Open startup settings',
  'settings.desktopApp.linkHandler': 'termote:// links',
  'settings.desktopApp.linkHandlerDesc':
    'A termote:// link opens its tab or pane in this app, on this device only.',
  'settings.desktopApp.linkHandlerUse': 'Open termote:// links with this copy',
  'settings.desktopApp.linkHandlerRemove': 'Stop opening them',
  'settings.desktopApp.linkHandlerThis': 'This copy opens them.',
  'settings.desktopApp.linkHandlerOther': 'Another app opens them now.',
  'settings.desktopApp.linkHandlerInstalled': 'Set up by the installer.',
  'settings.desktopApp.launchAtLogin.reason.dev':
    'Not available in a development build.',
  'settings.desktopApp.launchAtLogin.reason.dmg':
    'Move Termote out of the disk image first.',
  'settings.desktopApp.launchAtLogin.reason.translocated':
    'Run Termote from the Applications folder first.',
  'settings.desktopApp.launchAtLogin.reason.extracted':
    'Run the AppImage itself, not its extracted files.',
  'settings.desktopApp.launchAtLogin.reason.temp':
    'Move Termote out of the temporary folder first.',
  'settings.desktopApp.launchAtLogin.reason.store':
    'Not available in the Microsoft Store version yet.',
  'settings.desktopApp.error': 'The desktop app did not answer. Try again.',
  'settings.desktopApp.log.title': 'Desktop app log',
  'settings.desktopApp.log.intro':
    'What the desktop app itself logs. It stays on this computer unless you save it; look it over before you attach it to a bug report.',
  'settings.desktopApp.log.folder': 'Folder:',
  'settings.desktopApp.log.crash':
    'The app crashed once: {file} in the logs folder holds what it wrote.',
  'settings.desktopApp.log.readFailed': 'The log could not be read.',
  'settings.desktopApp.log.openFolder': 'Open logs folder',
  'settings.desktopApp.log.openFailed': 'The logs folder could not be opened.',
  'settings.desktopApp.log.openUnavailable':
    'This system has no file manager the app can open.',
  'settings.desktopApp.log.dump': 'Write a goroutine dump',
  'settings.desktopApp.log.dumped':
    'Wrote {file} in the logs folder. When the app hangs, attach it to the bug report with the log.',
  'settings.desktopApp.log.dumpBusy':
    'A dump is being written. Try again in a moment.',
  'settings.desktopApp.log.dumpTooFast':
    'A dump was written a few seconds ago. Try again in a moment.',
  'settings.desktopApp.log.dumpFailed': 'The dump could not be written.',
  'settings.desktopApp.zoom.title': 'Interface size',
  'settings.desktopApp.zoom.desc':
    '{mod} + and {mod} − change it in every window, {mod} 0 sets it back.',
  'settings.desktopApp.zoom.smaller': 'Smaller interface',
  'settings.desktopApp.zoom.larger': 'Larger interface',
  'settings.desktopApp.zoom.reset': 'Reset',
  'settings.desktopApp.awake.title': 'Keep this computer awake',
  'settings.desktopApp.awake.whileWorking':
    'Keep the computer awake while agents work',
  'settings.desktopApp.awake.desc':
    'While an agent of this Termote works, and for up to about an hour while more work is about to run (the next job, a check, a wakeup an agent set, a command in the background), the computer does not go to sleep on its own. The display can still turn off, and closing a laptop still puts it to sleep.',
  'settings.desktopApp.awake.onBattery': 'Also on battery',
  'settings.desktopApp.awake.status.holding_one':
    'Keeping this computer awake: {count} agent working',
  'settings.desktopApp.awake.status.holding_other':
    'Keeping this computer awake: {count} agents working',
  'settings.desktopApp.awake.status.holdingPending':
    'Keeping this computer awake: more work is about to run',
  'settings.desktopApp.awake.status.battery': 'Paused: on battery',
  'settings.desktopApp.awake.status.noAgents': 'No agent is working now',
  'settings.desktopApp.awake.status.unreachable':
    'Waiting: the Termote server cannot be reached',
  'settings.desktopApp.awake.status.unsupported':
    'Not available on this desktop',
  'settings.desktopApp.awake.status.failed':
    "The system refused; see the app's log",
  'settings.desktopApp.shortcuts.title': 'Global shortcuts',
  'settings.desktopApp.shortcuts.desc':
    'They work while another app is in front or Termote is hidden. None is set until you choose a key.',
  'settings.desktopApp.shortcuts.toggle': 'Show or hide Termote',
  'settings.desktopApp.shortcuts.nextWaiting': 'Next waiting agent',
  'settings.desktopApp.shortcuts.notSet': 'Not set',
  'settings.desktopApp.shortcuts.needsModifier':
    'Use {mod} or {meta} with a key',
  'settings.desktopApp.shortcuts.portal':
    'Your desktop decides the final key: confirm or change it in the system keyboard settings.',
  'settings.desktopApp.shortcuts.unsupported':
    'This desktop does not let apps have global shortcuts.',
  'settings.desktopApp.shortcuts.status.taken':
    'Another app or the system uses this key. Choose another.',
  'settings.desktopApp.shortcuts.status.refused':
    'Your desktop did not grant this shortcut.',
  'settings.desktopApp.shortcuts.error.taken':
    'Another app uses this key; the previous key stays.',
  'settings.desktopApp.shortcuts.error.bad':
    'This key cannot be a global shortcut.',
  'settings.group.skills': 'Skills',
  'settings.skills.intro':
    'The orchestrator skill Termote carries lets Claude Code and Codex follow and drive the agents in your other panes. It goes only into a folder of its own; removing it removes nothing else.',
  'settings.skills.installed': 'Installed · v{version}',
  'settings.skills.outdated': 'Installed, an older version · v{version}',
  'settings.skills.notInstalled': 'Not installed',
  'settings.skills.notConfigured':
    'Not set up on this computer: install the agent first.',
  'settings.skills.foreign':
    'A skill of that name Termote did not write is there: Termote leaves it alone.',
  'settings.skills.plugin':
    'The Termote plugin, which carries the same skill, is installed too.',
  'settings.skills.install': 'Install',
  'settings.skills.installFor': 'Install for {name}',
  'settings.skills.update': 'Update',
  'settings.skills.uninstall': 'Remove',
  'settings.skills.uninstallFor': 'Remove for {name}',
  'settings.skills.old':
    'This Termote is too old to install its skill from the app. Update it first.',
  'settings.alertWebhook': 'Also send to',
  'settings.alertWebhook.desc':
    'Send agent and job alerts to another service too, from this server',
  'settings.alertWebhook.keywords':
    'webhook, ntfy, slack, discord, telegram, json, chat, phone',
  'settings.alertWebhook.preset.off': 'Off',
  'settings.alertWebhook.preset.ntfy': 'ntfy',
  'settings.alertWebhook.preset.slack': 'Slack',
  'settings.alertWebhook.preset.discord': 'Discord',
  'settings.alertWebhook.preset.telegram': 'Telegram',
  'settings.alertWebhook.preset.json': 'JSON to any URL',
  'settings.alertWebhook.warning':
    'Messages carry the names of this machine, its workspaces, tabs and panes, and job titles, to this service in plain text. Send them only to a private channel or chat of yours.',
  'settings.alertWebhook.url': 'Webhook URL',
  'settings.alertWebhook.token': 'Bot token',
  'settings.alertWebhook.chatId': 'Chat ID',
  'settings.alertWebhook.keep': 'Leave empty to keep the saved one',
  'settings.alertWebhook.ntfyHint':
    'An ntfy server with a password takes ?auth=… in the URL. Prefer https://.',
  'settings.alertWebhook.saved': 'Saved: {target}',
  'settings.alertWebhook.save': 'Save',
  'settings.alertWebhook.test': 'Send a test',
  'settings.alertWebhook.sent': 'Sent',
  'settings.alertWebhook.lastError': 'Last send failed: {error} ({ago})',
  'settings.alertWebhook.unreachable':
    'The links in the messages open on this computer only. Open Termote at its LAN or Tailscale address and save again.',
  'settings.alertWebhook.noLink':
    'The messages carry no link: no address other devices can open is saved for this server. Open Termote at its LAN or Tailscale address and save again.',
  'settings.alertWebhook.blocked': 'Needs you',
  'settings.alertWebhook.done': 'Finished turns',
  'settings.alertWebhook.jobReview': 'Job ready for review',
  'settings.alertWebhook.jobCiFailed': 'Checks failed',
  'settings.alertWebhook.jobMerged': 'Pull requests merged',
  'settings.alertWebhook.jobPrReview': 'New review on a pull request',
  'settings.alertWebhook.jobDispatchFailed': 'Termote could not start a job',
  'settings.alertWebhook.scheduleMissed': 'A scheduled run did not start',
  'settings.alertWebhook.link': 'Link to the pane',
  'settings.alertWebhook.offTitle': 'Stop sending alerts?',
  'settings.alertWebhook.offBody':
    'The saved {preset} destination is removed from this server.',
  'settings.alertWebhook.offConfirm': 'Stop sending',
} as const
