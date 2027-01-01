---
title: "Welcome screen and tour"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Welcome screen and tour

The first time a browser opens Termote, a welcome screen says what this install is (the backend,
how many sessions run, which agents wait, whether this device can type), suggests at most two next
steps and lists the parts of the app this device can use. From it, or from Settings, a short tour dims
the app and lights four of its parts one at a time, with a line on what each does. Both are there so a
new user on a phone or a desktop finds their way without reading the docs.

Related: [settings.md](settings.md), [interface-language.md](interface-language.md),
[gestures.md](gestures.md), [virtual-keyboard.md](virtual-keyboard.md),
[device-pairing.md](device-pairing.md), [deep-links.md](deep-links.md),
[open-in-windows.md](open-in-windows.md).

## Where it is reached

| Entry point                                      | Who                                              | Note                                                                                                         |
| ------------------------------------------------ | ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| Opens by itself on the first visit               | A browser that has not seen this welcome version | `pwa/src/components/welcome-host.tsx#WelcomeHost`                                                            |
| Settings → About → **Show welcome screen**       | Any user                                         | Closes Settings first (`pwa/src/components/settings-modal.tsx#SettingsModal`, `pwa/src/App.tsx#showWelcome`) |
| **Take the 1-minute tour** on the welcome screen | Any user                                         | `pwa/src/components/welcome-sheet.tsx#tour`, `pwa/src/components/welcome-host.tsx#OpenWelcomeHost`           |
| Settings → About → **Take the tour**             | Any user                                         | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                        |

Neither entry exists in a window opened with "Open in new window" (focus window): there the welcome
screen never opens and both About buttons and the tour are absent (`pwa/src/App.tsx#SettingsModal`,
`#WelcomeHost`).

## Behaviour

### When the welcome screen opens by itself

- It opens when the browser's saved welcome version is below the current one, which is 1. The
  version is raised only when what the screen states changes, so each browser sees it once more then
  (`pwa/src/utils/welcome.ts#WELCOME_VERSION`, `#shouldShowWelcome`).
- It waits until the first session list and the server's capabilities are in and the server is
  reachable. If that takes more than 5 s it gives up for this visit and tries at the next one
  (`pwa/src/components/welcome-host.tsx#WELCOME_READY_MS`, `#WelcomeHost`,
  `pwa/src/App.tsx#WelcomeHost`).
- It does not open, and is not marked seen, when the page was opened on a link to a pane (a
  notification), except on a reload of such a page, or in a focus window
  (`pwa/src/utils/welcome.ts#openedOnLink`, `pwa/src/App.tsx#pendingLinkRef`, `#linkedAtStart`,
  `#WelcomeHost`, `pwa/src/components/welcome-host.tsx#WelcomeHost`).
- It is marked seen the moment it opens, so an unstable connection does not bring it back at every
  visit (`pwa/src/components/welcome-host.tsx#WelcomeHost`).
- The decision is made once per page load (`pwa/src/components/welcome-host.tsx#WelcomeHost`).

### What the welcome screen shows

- Layout: a bottom sheet on a phone, a two-column dialog on desktop
  (`pwa/src/components/welcome-sheet.tsx#layout`, `#OpenWelcome`). Its language is the welcome and
  tour language (`pwa/src/components/welcome-sheet.tsx#t`).
- Intro: version, host (or "this computer" in the desktop app) and backend name
  (`pwa/src/components/welcome-sheet.tsx#intro`,
  `pwa/src/components/welcome-host.tsx#OpenWelcomeHost`).
- **Your setup**: backend; sessions and panes, or none; agents waiting when there are any; whether
  this device can type or only watch; notifications on or off unless the browser cannot notify; on
  desktop, whether sign-in is on (`pwa/src/components/welcome-sheet.tsx#setup`).
- **Next**: at most two actions, taken in this order from those that apply: open the first waiting
  agent; start a session (no session, full rights); turn on notifications (off, full rights); add
  the app to the home screen (the browser offers a prompt, or on iPhone and iPad a line saying where
  to tap in Safari's Share menu, with no button) (`pwa/src/utils/welcome.ts#InstallOffer`,
  `#candidates`, `pwa/src/components/welcome-sheet.tsx#ActionCard`); pair a phone (desktop, none
  paired yet, device may pair) (`pwa/src/utils/welcome.ts#buildWelcomeFacts`,
  `pwa/src/components/welcome-host.tsx#OpenWelcomeHost`).
- "Start a session" opens a new tab; on a backend with workspaces and none there yet (herdr-core's other
  terminals are no workspace), it opens the New workspace dialog instead, as the palette's New tab does
  (`pwa/src/App.tsx#startSession`).
- **What you can do here**: Terminal and Gestures on a phone, always; Chat, Files, Tasks and Panes
  (desktop) when the server offers them; Files and Tasks not on a view-only device, and Tasks not
  when the Tasks view is turned off; a note on a view-only device
  (`pwa/src/components/welcome-sheet.tsx#areaList`, `pwa/src/App.tsx#tasksHidden`, `#WelcomeHost`).
- On desktop, the keys of the command palette and Go to file
  (`pwa/src/components/welcome-sheet.tsx#keyRows`, `#keyList`).
- An EN / VI switch; see [interface-language.md](interface-language.md)
  (`pwa/src/components/welcome-sheet.tsx#language`).

### Leaving the welcome screen

- The main button opens the pane of the first waiting agent, or else the Terminal view with focus in
  the terminal (`pwa/src/components/welcome-sheet.tsx#primary`,
  `pwa/src/components/welcome-host.tsx#OpenWelcomeHost`, `pwa/src/App.tsx#WelcomeHost`).
- A next action closes the screen, then acts: opens the pane, starts a session, or opens Settings at
  Notifications or Devices. "Add to home screen" runs the browser's prompt and leaves the screen
  open; the iPhone and iPad card has no button
  (`pwa/src/components/welcome-host.tsx#OpenWelcomeHost`).
- Close (desktop), Skip (phone), Esc, or a press that starts and ends on the dimmed backdrop close
  it (`pwa/src/components/welcome-sheet.tsx#OpenWelcome`, `#BrandMark`). A line tells where to see
  it again (`pwa/src/components/welcome-sheet.tsx#again`).

### The tour

- Starting it closes Settings, the sidebar, Help, About and the palette, and switches to the
  Terminal view (`pwa/src/App.tsx#startTour`, `#endTour`).
- Four steps per layout, chosen when it starts (`pwa/src/utils/tour-steps.ts#MOBILE_STEPS`,
  `#DESKTOP_STEPS`):

| Layout  | Step 1       | Step 2                               | Step 3                      | Step 4                         |
| ------- | ------------ | ------------------------------------ | --------------------------- | ------------------------------ |
| Phone   | Session chip | View menu, with five views           | Key toolbar                 | Gestures on the terminal       |
| Desktop | Sidebar      | View switcher and side panel toggles | Pane strip and session tabs | Command palette, with its keys |

- With the toolbar on the right bar, the desktop views and palette steps are lit from their left and
  the palette text names the bar's button (`pwa/src/utils/tour-steps.ts#desktopSteps`).
- A step whose first part is not on screen when the tour starts (a collapsed sidebar, a single pane)
  is left out; when none can show, the tour ends at once (`pwa/src/utils/tour-steps.ts#stepRect`,
  `#visibleSteps`, `pwa/src/components/spotlight-tour.tsx#SpotlightTour`).
- The bubble sits on the preferred side of the lit part, else the opposite one, else the other two,
  else over it, always 16 px inside the screen; on a phone it keeps above the on-screen keyboard
  (`pwa/src/utils/tour-steps.ts#EDGE`, `pwa/src/components/spotlight-tour.tsx#viewport`, `#lit`,
  `#place`).
- Controls: Next (Done on the last step), Back from step 2, and Skip tour except on the last step.
  Keys: → or Enter next, ← back, Esc ends; Tab stays among the bubble's buttons. Other keys never
  reach the app behind; keys with Ctrl, Alt or ⌘ are left to the browser
  (`pwa/src/components/spotlight-tour.tsx#SpotlightTour`, `#Extra`, `#trapTab`).
- A tap on the dimmed area does nothing, as it is easy to hit by mistake on a phone
  (`pwa/src/components/spotlight-tour.tsx#SpotlightTour`).

## Permissions

| Role               | May                                   | May not                                                                                                                                                                    |
| ------------------ | ------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-rights device | See every row and action that applies | —                                                                                                                                                                          |
| View-only device   | See the screen and take the tour      | Get "start a session" or "turn on notifications"; see Files or Tasks in the areas (`pwa/src/utils/welcome.ts#candidates`, `pwa/src/components/welcome-sheet.tsx#areaList`) |
| Focus window       | —                                     | See the welcome screen or the tour (`pwa/src/App.tsx#SettingsModal`, `#WelcomeHost`)                                                                                       |

## Validation and messages

- A saved welcome version that is not a whole number from 0 reads as 0
  (`pwa/src/hooks/use-settings.ts#resolveSeenVersion`).
- Texts: `welcome.*` and `tour.*` in `pwa/src/i18n/messages/en/welcome.ts` and `tour.ts`, read in
  the welcome and tour language; `settings.showWelcome`, `settings.takeTour`.

## Data touched

`welcomeSeenVersion` in the browser's `termote-settings`, device-only, so never exported or proposed
(`pwa/src/hooks/use-settings.ts#Settings.welcomeSeenVersion`, `#DEVICE_ONLY_KEYS`). The paired
device list is read from the server only while the screen shows on desktop
(`pwa/src/components/welcome-host.tsx#OpenWelcomeHost`).

## Known limits

- The phone tour's view list always names five views, whatever the server offers
  (`pwa/src/components/spotlight-tour.tsx#Extra`).
- The welcome screen's EN / VI switch has no Auto; Auto is only in Settings.

## Open questions

1. The phone tour lists Chat, Files, Changes and Tasks even when the server or role does not offer
   them, while the welcome screen hides such areas. Should the tour follow the same rules? — Lam Ngoc Khuong
2. The user doc says the welcome screen "shows once per device"
   (`website/src/content/docs/usage/settings.mdx#welcome-screen-and-tour`); it is per browser
   storage, and shows again when the welcome version is raised
   (`pwa/src/utils/welcome.ts#WELCOME_VERSION`). Should the doc say so? — Lam Ngoc Khuong
