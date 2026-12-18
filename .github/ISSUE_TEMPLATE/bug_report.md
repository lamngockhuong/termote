---
name: Bug report
about: Report a bug with Termote
title: "[BUG] "
labels: "bug"
assignees: ""
---

**Describe the bug**
A clear and concise description of what the bug is.

**Deployment Mode**

- [ ] Container (Docker/Podman)
- [ ] Native (macOS/Linux)
- [ ] Native (Windows with psmux)

**Environment**

- Termote version: [e.g., 1.0.0]
- Host OS: [e.g., Ubuntu 22.04, macOS 14, Windows 11]
- Container runtime (if applicable): [e.g., podman 5.x, docker 24.x]
- Mux backend (native only): [tmux/psmux or herdr]

**Client Information**

- Device: [e.g., iPhone 15, Desktop PC]
- OS: [e.g., iOS 17, Windows 11, Android 14]
- Browser: [e.g., Chrome 120, Safari 17]
- PWA installed: [Yes/No]
- Desktop app (if used): [version, and zip, setup, Store, DMG, deb, rpm or AppImage]

**To Reproduce**

1. Deploy with '...'
2. Open terminal at '...'
3. Perform action '...'
4. See error

**Expected behavior**
What you expected to happen.

**Actual behavior**
What actually happened.

**Screenshots/Logs**
If applicable, add screenshots or relevant logs.

```
# Paste logs here if available
# docker logs termote / podman logs termote
# termote health
```

For a desktop app bug, attach `desktop.log` from the app's logs folder (Settings > Desktop app >
Desktop app log > Open logs folder; `desktop.log.1` and `crash.txt` too when there are), and, if the app
hangs, a goroutine dump taken while it does (Write a goroutine dump in the same section, or
`termote-desktop --dump`). The log holds no password, token or URL, but read it over before you attach it.
See [When something goes wrong](https://termote.ohnice.app/installation/desktop/#when-something-goes-wrong).

**Component affected**

- [ ] PWA/Frontend
- [ ] Terminal (xterm.js stream, tmux/psmux/Herdr backend)
- [ ] Gestures/Touch
- [ ] Keyboard toolbar
- [ ] Session management
- [ ] Server / CLI (Go)
- [ ] WebSocket proxy
- [ ] Authentication
- [ ] Connection/Reconnect
- [ ] Command history
- [ ] Quick actions
- [ ] Settings
- [ ] Update checker
- [ ] Deployment scripts (termote.sh/termote.ps1)
- [ ] Online installer (get.sh/get.ps1)
- [ ] Desktop app (window, tray or menu, notifications)
- [ ] Other: \_\_\_

**Additional context**
Any other context about the problem.
