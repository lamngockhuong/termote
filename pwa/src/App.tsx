import {
  Suspense,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import {
  APP_VIEWS,
  type AppView,
  availableViews,
  CHANGES_VIEW_ID,
  CHAT_VIEW_ID,
  chatAvailable,
  FILES_VIEW_ID,
  type FileWindowTarget,
  type NotifyOptions,
  startOffered,
  TASKS_VIEW_ID,
  TERMINAL_VIEW_ID,
  type ViewContext,
  type ViewProps,
  viewLabel,
  viewPanelId,
} from './app-views'
import { chatAgent, chatInputAgent } from './chat-agents'
import { AboutModal } from './components/about-modal'
import { AgentBanner } from './components/agent-banner'
import {
  AgentHistorySheet,
  type HistoryTarget,
} from './components/agent-history-sheet'
import { AppHeader } from './components/app-header'
import { CatalogNotice } from './components/catalog-notice'
import { CommandHistoryDropdown } from './components/command-history-dropdown'
import type { CommandPaletteProps } from './components/command-palette'
import { type ConnectionState, isDown } from './components/connection-indicator'
import { EmptyMachine } from './components/empty-machine'
import {
  GroupDialog,
  type GroupKind,
  groupNoun as groupNounOf,
} from './components/group-dialog'
import { HeaderStatusMenu } from './components/header-status-menu'
import { HelpModal, type TabId as HelpTab } from './components/help-modal'
import { HeaderHostChip } from './components/host-chip'
import { KeyboardToolbar } from './components/keyboard-toolbar'
import { LanNetworkBanner } from './components/lan-network-banner'
import { LanguageNotice } from './components/language-notice'
import { LazyBoundary, LoadFailed } from './components/lazy-boundary'
import { LeaveDialog } from './components/leave-dialog'
import { LocalhostNotice } from './components/localhost-notice'
import { OverviewScreen } from './components/overview-screen'
import {
  PaneLayoutMenu,
  paneLayoutMessage,
  RESIZE_STEP,
} from './components/pane-layout-menu'
import { PaneRenameDialog } from './components/pane-rename-dialog'
import { PaneStrip } from './components/pane-strip'
import { PlanLimitsChip } from './components/plan-limits-chip'
import { ReadOnlyBar } from './components/read-only-bar'
import { SelectTextSheet } from './components/select-text-sheet'
import {
  type GroupActions,
  type HideActions,
  moveProblem,
  type ReorderActions,
  SessionSidebar,
} from './components/session-sidebar'
import { SettingsDiffDialog } from './components/settings-diff-dialog'
import type { SettingsGroupId } from './components/settings-modal'
import { SettingsModal } from './components/settings-modal'
import { SettingsProposalBar } from './components/settings-proposal-bar'
import { SidePanel } from './components/side-panel'
import {
  MachineListHeading,
  SidebarMachines,
} from './components/sidebar-machines'
import { SpotlightTour } from './components/spotlight-tour'
import { TemplateFillDialog } from './components/template-fill-dialog'
import { TerminalStack } from './components/terminal-stack'
import type { TerminalHandle } from './components/terminal-view'
import { Toast, type ToastAction, type ToastVariant } from './components/toast'
import { ToolbarRail } from './components/toolbar-rail'
import type { TouchedTarget } from './components/touched-files-list'
import { Banner } from './components/ui/banner'
import { Button } from './components/ui/button'
import { ConfirmDialog } from './components/ui/confirm-dialog'
import { UiDebugMark } from './components/ui-debug-mark'
import { UpdateProgressBar } from './components/update-progress-bar'
import { HeaderUsageChip } from './components/usage-chip'
import { WelcomeHost } from './components/welcome-host'
import {
  WorktreeDialog,
  type WorktreeRemoval,
  WorktreeRemoveDialog,
  worktreeProblem,
} from './components/worktree-dialog'
import { WorktreeSetupDiffDialog } from './components/worktree-setup-diff-dialog'
import { WorktreeSetupProposalBar } from './components/worktree-setup-proposal-bar'
import { setupRunText, setupRunTone } from './components/worktree-setup-status'
import {
  type OpenMachine,
  OpenMachineContext,
} from './contexts/open-machine-context'
import { useTheme } from './contexts/theme-context'
import { useActiveTheme, useApplyThemes } from './hooks/use-active-theme'
import {
  openBannerNotice,
  useAgentNotifications,
} from './hooks/use-agent-notifications'
import { useAppBadge } from './hooks/use-app-badge'
import { useChatHold } from './hooks/use-chat-hold'
import { useCommandHistory } from './hooks/use-command-history'
import { useConnectionGrace } from './hooks/use-connection-grace'
import { useDesktopHeldReply } from './hooks/use-desktop-held-reply'
import { useDesktopNextWaiting } from './hooks/use-desktop-next-waiting'
import { useDesktopUpdateStatus } from './hooks/use-desktop-update-status'
import { useDesktopWebAddress } from './hooks/use-desktop-web-address'
import { useExitTransition } from './hooks/use-exit-transition'
import { type DropSource, useFileDrop } from './hooks/use-file-drop'
import {
  FOLLOW_NOTICES,
  followInFiles,
  followPathInFiles,
  openInFiles,
  openOutsideInFiles,
  requestFilesFocus,
  usePlaces,
} from './hooks/use-files'
import { useFontSize } from './hooks/use-font-size'
import { useFullscreen } from './hooks/use-fullscreen'
import { useGestures } from './hooks/use-gestures'
import { openChangeFromLink } from './hooks/use-git-changes'
import { useHelpKey } from './hooks/use-help-key'
import { useHiddenWorkspaces } from './hooks/use-hidden-workspaces'
import {
  dropStaleViewerEntry,
  onViewerEntryGone,
  viewerOnTop,
} from './hooks/use-history-close'
import { useKeyboardVisible } from './hooks/use-keyboard-visible'
import { useLocalSessions } from './hooks/use-local-sessions'
import { useMachineList } from './hooks/use-machines'
import { useIsMobile, useMediaQuery } from './hooks/use-media-query'
import {
  type HistorySession,
  logout,
  onViewOnlyRefusal,
  RequestError,
  type ResumeWhere,
  retryMachine,
  runMuxUpdate,
  runTermoteUpdate,
  type SetupRunRef,
  selectTab,
  type WorktreeSetupProposal,
} from './hooks/use-mux-api'
import { usePushSubscription } from './hooks/use-push-subscription'
import { useSettings } from './hooks/use-settings'
import { useSettingsProposal } from './hooks/use-settings-proposal'
import { useSettingsReview } from './hooks/use-settings-review'
import { useKeymap, useShortcutDispatcher } from './hooks/use-shortcuts'
import { useSidebarCollapsed } from './hooks/use-sidebar-collapsed'
import { useStartAgent } from './hooks/use-start-agent'
import { useUiDebug } from './hooks/use-ui-debug'
import { availableUpdate, useUpdateCheck } from './hooks/use-update-check'
import { useSetupRunFollower } from './hooks/use-worktree-setup'
import {
  dismissSetupProposal,
  useWorktreeSetupProposal,
} from './hooks/use-worktree-setup-proposal'
import { LANGUAGES } from './i18n'
import { useT } from './i18n/i18n-context'
import type { MessageKey } from './i18n/messages/en'
import { Trans } from './i18n/trans'
import type { Translate } from './i18n/translate'
import { applyMarkdownStyle } from './markdown-style'
import type { Session, SessionPane } from './types/session'
import { applyUiAccent, applyUiStyle, syncThemeColor } from './ui-style'
import { agentModesOf } from './utils/agent-modes'
import { canResumeHere, resumeHereAgent } from './utils/agent-start'
import { currentMachine, machineURL, switchMachine } from './utils/api-base'
import { badgeCount } from './utils/app-badge'
import { buildAppCommands, type PaletteMode } from './utils/app-commands'
import { APP_INFO } from './utils/app-info'
import {
  checkOnShow,
  checkServerVersion,
  reloadToNewVersion,
  useAppUpdate,
} from './utils/app-update'
import { backendIsPaneStream } from './utils/backend'
import { requestDraftInsert } from './utils/chat-draft'
import { writeClipboard } from './utils/copy-text'
import {
  asksSettingsUpdates,
  type DeepLink,
  formatDeepLink,
  formatOverviewLink,
  OVERVIEW_HASH,
  parseDeepLink,
  parseScreenLink,
  SETTINGS_UPDATES_HASH,
} from './utils/deep-link'
import { isDesktop } from './utils/desktop'
import { onDesktopProgress } from './utils/desktop-progress'
import { machinesChanged } from './utils/desktop-tools'
import { APP_UPDATE_CODES, askAppUpdate } from './utils/desktop-update'
import {
  type DesktopWindowResult,
  openInMainDesktop,
} from './utils/desktop-windows'
import { hasControlChar, serverPath, shellQuotedPath } from './utils/file-drop'
import { signOutPage } from './utils/files-persist'
import { isFocusWindow } from './utils/focus-mode'
import { visibleGroups, visibleSessions } from './utils/hidden-workspaces'
import { lanLaterKey } from './utils/lan-network'
import {
  LARGE_PACKET_HELP_URL,
  onLargePacketLoss,
} from './utils/large-packet-loss'
import {
  layoutPanesOverLimit,
  layoutViewWanted,
  MAX_LAYOUT_PANES,
  throttle,
  zoomedPane,
} from './utils/layout-view'
import { lazyRetry } from './utils/lazy-retry'
import { confirmLeave, stayedOnPage } from './utils/leave-guard'
import type { PaneTarget } from './utils/next-waiting'
import {
  type OpenWindowEvent,
  openInWindow,
  openMachineInWindow,
} from './utils/open-window'
import { agentTitle, pageTitle } from './utils/page-title'
import { loadPaneView, savePaneMainView, savePaneView } from './utils/pane-view'
import { pickGroupTab } from './utils/pick-group-tab'
import { isApplePlatform } from './utils/platform'
import { formatRunning, uniqueNames } from './utils/running-commands'
import { errorKey, serverErrorText } from './utils/server-error'
import { matchesFilter } from './utils/session-filter'
import { diffSettings } from './utils/settings-registry'
import { formatChord } from './utils/shortcuts'
import { spareAllowed } from './utils/spare-stream-token'
import { tabName } from './utils/tab-auto-name'
import { tabGroupNewName } from './utils/tab-group'
import {
  attachImageToTerminal,
  blurTerminal,
  copyTerminalSelection,
  dragTerminal,
  focusTerminal,
  isTerminalDisconnected,
  overflowsHorizontally,
  type PasteErrorReason,
  type PasteResult,
  pasteTmuxBuffer,
  pasteToTerminal,
  readTerminalBufferText,
  scrollTerminal,
  scrollTmux,
  sendKeyToTerminal,
  sendTextToTerminal,
  terminalSelection,
  toggleTmuxCopyMode,
} from './utils/terminal-bridge'
import { desktopSteps, MOBILE_STEPS, type TourStep } from './utils/tour-steps'
import { takeUiDebugParam } from './utils/ui-debug'
import { visibleUnsafe } from './utils/unsafe-chars'
import {
  pickImageFile,
  UPLOAD_TIMEOUT_MS,
  uploadErrorMessage,
} from './utils/upload-image'
import { openedOnLink } from './utils/welcome'
import { ZELLIJ_DEFAULT_GROUP_ID } from './utils/zellij-group'

// Check if paste result should show an error toast
const shouldShowPasteError = (
  result: PasteResult,
): result is { ok: false; reason: PasteErrorReason } =>
  !result.ok && result.reason !== 'empty' && result.reason !== 'no-terminal'

// Error-specific clipboard messages
const getClipboardErrorMsg = (
  t: Translate<MessageKey>,
  reason: PasteErrorReason,
  isLongPress = false,
): string => {
  switch (reason) {
    case 'not-allowed':
      return isLongPress ? t('shell.paste.longPress') : t('shell.paste.denied')
    case 'not-secure':
      return t('shell.paste.notSecure')
    case 'not-supported':
      return t('shell.paste.unsupported')
    default:
      return t('shell.paste.failed')
  }
}

// A toast with an action stays long enough to reach the button.
// No workspace hidden from what is drawn (the hidden ones shown for a while)
const NO_IDS: ReadonlySet<string> = new Set()

const ACTION_TOAST_MS = 10000

// A desktop menu item's progress stays until the app says it ended: a
// change that has to be undone waits for the server twice, through CLI runs
// of a second or more each.
const DESKTOP_PROGRESS_MS = 300000

// An upload slower than this shows that it is running.
const SLOW_UPLOAD_MS = 300

// How many frames a new tab's or workspace's terminal is waited for to take
// the keys
const NEW_TERMINAL_FOCUS_FRAMES = 60

interface AppProps {
  // Views of the pane; tests register extra ones
  views?: AppView[]
  // View-only role: every way to change anything on the server is hidden.
  // The role the server reports (caps.role "view") sets it too.
  readOnly?: boolean
}

// The overview's address; the hash change opens it. A focus window keeps
// solo=1 in it, so a reload is a focus window again. True when the address
// changed, its hash change still to come.
function showOverviewAddress() {
  const hash = formatOverviewLink({ solo: isFocusWindow() })
  if (window.location.hash === hash) return false
  window.location.hash = hash
  return true
}

// The file a focus window was opened on: a file in the Files panel, or a
// side's diff in the Changes panel
type FocusFile = Required<Pick<DeepLink, 'view' | 'file'>> &
  Pick<DeepLink, 'staged' | 'orig' | 'place'>

// The hash of the main window for link: the same target, without solo
function mainWindowHash(link: string | null) {
  const parsed = link && parseDeepLink(link)
  return parsed
    ? formatDeepLink({ ...parsed, solo: undefined })
    : link
      ? OVERVIEW_HASH
      : ''
}

// The address of the main window for link
function mainWindowURL(link: string | null) {
  const { origin, pathname, search } = window.location
  return `${origin}${pathname}${search}${mainWindowHash(link)}`
}

// The window that opened this one, when it is this app's
function openerWindow(): Window | null {
  try {
    const w = window.opener as Window | null
    return w && !w.closed && w.location.origin === window.location.origin
      ? w
      : null
  } catch {
    // Another origin's window: not ours to drive
    return null
  }
}

export default function App({
  views = APP_VIEWS,
  readOnly: readOnlyProp = false,
}: AppProps = {}) {
  const { t, locale } = useT()
  const terminalRef = useRef<TerminalHandle>(null)
  // Stable, so the handlers that depend on it are not rebuilt every render;
  // it reads the ref at call time.
  const getTerminal = useCallback(() => terminalRef.current, [])
  // State, not a ref: the overlay leaves the page on a wide screen and comes
  // back as a new element (a phone turned sideways and back), which the
  // gestures have to follow.
  const [gestureEl, setGestureEl] = useState<HTMLDivElement | null>(null)
  const ctrlInputRef = useRef<HTMLInputElement>(null)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const { isCollapsed: sidebarCollapsed, toggle: toggleSidebarCollapsed } =
    useSidebarCollapsed()
  const [aboutOpen, setAboutOpen] = useState(false)
  // The session history open, on a pane
  const [historyTarget, setHistoryTarget] = useState<HistoryTarget | null>(null)
  const [helpOpen, setHelpOpen] = useState(false)
  // The tab ? opens the guide on; the menu opens it on the tab shown last
  const [helpTab, setHelpTab] = useState<HelpTab>()
  const [settingsOpen, setSettingsOpen] = useState(false)
  // Group Settings opens at; About's "Check for updates" asks for Updates
  const [settingsGroup, setSettingsGroup] = useState<SettingsGroupId>()
  // Settings › Show welcome screen asks for it again
  const [welcomeRequest, setWelcomeRequest] = useState(0)
  // The tour's steps while it runs, for the layout it started on
  const [tourSteps, setTourSteps] = useState<TourStep[] | null>(null)
  const [toast, setToast] = useState<{
    id: number
    message: string
    variant: ToastVariant
    action?: ToastAction
    duration?: number
  } | null>(null)
  // Each toast gets its own id, so the same message again starts afresh
  const toastIdRef = useRef(0)
  // Returns the toast's id, so its owner can close only that one.
  const showToast = useCallback(
    (
      message: string,
      variant: ToastVariant = 'info',
      action?: ToastAction,
      duration?: number,
    ) => {
      const id = ++toastIdRef.current
      setToast({ id, message, variant, action, duration })
      return id
    },
    [],
  )
  const onDriveLost = useCallback(
    (reason: 'taken-over' | 'failed') =>
      showToast(
        reason === 'taken-over'
          ? t('shell.drive.takenOver')
          : t('shell.drive.failed'),
        'warning',
      ),
    [showToast, t],
  )
  // A write the server refused as view-only (a control the UI missed).
  useEffect(
    () =>
      onViewOnlyRefusal(() =>
        showToast(t('shell.viewOnly.refused'), 'warning'),
      ),
    [showToast, t],
  )
  // State of the terminal stream, reported by TerminalView.
  const [streamState, setStreamState] = useState<ConnectionState>('connecting')
  // The same as shown: a loss reads as connecting at first. Kept by each
  // terminal, so a pane picked shows its own.
  const [streamShown, setStreamShown] = useState<ConnectionState>('connecting')
  const onStreamState = useCallback(
    (state: ConnectionState, shown: ConnectionState) => {
      setStreamState(state)
      setStreamShown(shown)
    },
    [],
  )
  const { settings, updateSetting } = useSettings()
  const [ctrlActive, setCtrlActive] = useState(false)
  const [imeMode, setImeMode] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  // The Select text sheet: the pane's text to select and copy
  const [selectTextOpen, setSelectTextOpen] = useState(false)
  const { history, addCommand, removeCommand, clearHistory } =
    useCommandHistory()
  const isMobile = useIsMobile()
  // Opened from "Open in new window": only the link's target, nothing kept
  const focus = isFocusWindow()
  // The machines this server reaches; the sidebar lists them above the tabs
  const { machines, lanNetwork: listedLan } = useMachineList()
  const openMachine = machines.find((m) => m.id === currentMachine())
  // A disabled machine is listed in Settings only, unless it is the one open
  const listedMachines = useMemo(
    () =>
      machines.filter(
        (m) => m.status !== 'disabled' || m.id === currentMachine(),
      ),
    [machines],
  )
  // Desktop: one line per workspace, its tabs always in the header's bar
  const compactSidebar = !isMobile && settings.sidebarLayout === 'compact'
  // Desktop only: the command palette, app shortcuts and other windows
  const finePointer = useMediaQuery('(pointer: fine)')
  const desktop = finePointer && !isMobile
  // Windows of their own (the desktop app's Go side opens them there)
  const otherWindows = desktop
  // What the desktop app said of a window it was asked to open: a double
  // click's second ask says nothing, the first window is opening
  const reportWindow = useCallback(
    (r: DesktopWindowResult) => {
      if (r === 'too_many') showToast(t('shell.tooManyWindows'), 'warning')
      else if (r === 'failed') showToast(t('shell.windowFailed'), 'danger')
    },
    [showToast, t],
  )
  // Desktop: a machine also opens in a window of its own, so the one open
  // here stays on screen; a phone has no second window to open
  const openMachineWindow = useCallback(
    (id: string, e: OpenWindowEvent) => {
      if (!openMachineInWindow(id, e.shiftKey, reportWindow))
        showToast(t('shell.popupBlocked'), 'warning')
    },
    [showToast, t, reportWindow],
  )
  const {
    isVisible: keyboardVisible,
    keyboardHeight,
    viewportHeight,
    viewportOffsetTop,
  } = useKeyboardVisible()
  // The hidden UI debug mode: layout measurements sent to this server
  const uiDebug = useUiDebug({
    keyboardVisible,
    keyboardHeight,
    onRefused: (err) =>
      showToast(
        t('shell.uiDebug.stopped', { reason: serverErrorText(err, t) }),
        'warning',
      ),
  })
  const turnUiDebugOnWithNote = useCallback(() => {
    uiDebug.turnOn()
    showToast(t('shell.uiDebug.on'), 'info')
  }, [uiDebug.turnOn, showToast, t])
  // ?debug-ui turns it on; the server refuses a device that may not send
  useEffect(() => {
    if (takeUiDebugParam()) turnUiDebugOnWithNote()
  }, [turnUiDebugOnWithNote])
  const {
    activeSession,
    sessions,
    groups = [],
    activeTabByGroup,
    switchSession,
    selectPane,
    addSession,
    removeSession,
    removePane,
    splitPane,
    zoomPane,
    swapPane,
    resizePane,
    renamePane,
    updateSession,
    createGroup,
    renameGroup,
    closeGroup,
    createWorktree,
    openWorktree,
    showGroup,
    removeWorktree,
    moveTab,
    moveGroup,
    moving,
    isReady,
    isServerReachable,
    refreshSessions,
    refreshAfterOutage,
    mux,
    capsLoaded,
    clockOffset,
    settingsProposal,
    worktreeSetupProposal,
    lanNetwork: ownLan,
  } = useLocalSessions(settings.pollInterval)
  // This server is on a network that is not trusted: its snapshot says so,
  // or its machines list while the snapshot is a machine's
  const lanNetwork = currentMachine() ? listedLan : ownLan
  const refreshLan = useCallback(async () => {
    if (currentMachine()) machinesChanged()
    else await refreshSessions()
  }, [refreshSessions])
  // Workspaces hidden on this browser. hiddenIds holds them whether or not
  // they are shown for a while (notifications leave their names out either
  // way); shownIds only while they are not, for what is drawn.
  const hidden = useHiddenWorkspaces(groups)
  const shownIds = hidden.revealed ? NO_IDS : hidden.hiddenIds
  const shownGroups = useMemo(
    () => visibleGroups(groups, shownIds),
    [groups, shownIds],
  )
  const shownSessions = useMemo(
    () => visibleSessions(sessions, shownIds),
    [sessions, shownIds],
  )
  // An agent's proposal of settings: shown until this browser applies or
  // dismisses it. The dialog keeps the proposal it opened on and applies
  // only that one.
  const proposal = useSettingsProposal(
    settingsProposal,
    !!mux.caps.settingsProposals && !currentMachine(),
    clockOffset,
  )
  // An agent's proposal of a repository's worktree setup, on this server or
  // the open machine, read by a full client; the dialog keeps the proposal it
  // opened on
  const setupProposal = useWorktreeSetupProposal(
    worktreeSetupProposal,
    !!mux.caps.worktreeSetup,
    clockOffset,
  )
  const [reviewingSetup, setReviewingSetup] =
    useState<WorktreeSetupProposal | null>(null)
  const dismissSetup = (p: WorktreeSetupProposal) => {
    dismissSetupProposal(p).then(
      () => setupProposal.markSeen(p.id),
      (err) =>
        showToast(
          err instanceof RequestError && err.code
            ? serverErrorText(err, t)
            : t('worktree.proposal.dismissFailed'),
          'danger',
        ),
    )
  }
  const proposalRows = proposal.proposal
    ? diffSettings(proposal.proposal.values)
    : []
  const proposalCount = proposalRows.filter((r) => !r.skip).length
  const settingsReview = useSettingsReview()
  const reviewing = settingsReview.review
  const applyProposal = () => {
    const count = settingsReview.apply()
    if (!reviewing || count === undefined) return
    proposal.markSeen(reviewing.id)
    showToast(t('settings.transfer.applied', { count }), 'success')
  }
  // The server refuses every write of a view-only device; the UI hides them.
  const readOnly = readOnlyProp || mux.caps.role === 'view'
  // A machine offline or refused is tried again at once (the server drops
  // its backoff); the list is read again for the status it reached
  const retryMachineNow = useCallback(
    async (id: string) => {
      try {
        await retryMachine(id)
      } catch (err) {
        if (!(err instanceof RequestError && err.code === 'view_only'))
          showToast(t('shell.machines.retryFailed'), 'danger')
      }
      machinesChanged()
    },
    [showToast, t],
  )
  const machinesSection = (
    <>
      <SidebarMachines
        machines={listedMachines}
        current={currentMachine()}
        onSelect={switchMachine}
        onOpenWindow={otherWindows ? openMachineWindow : undefined}
        onOpenUpdates={(id) =>
          id === currentMachine()
            ? openSettings('about')
            : switchMachine(id, SETTINGS_UPDATES_HASH)
        }
        onRetry={readOnly ? undefined : retryMachineNow}
      />
      <MachineListHeading
        machines={listedMachines}
        current={currentMachine()}
      />
    </>
  )
  // The Places, read once: a root found by a search or a file opened
  // lately opens the Place it is the root of
  usePlaces(!readOnly && !!mux.caps.places)
  // A view-only device on a backend that cannot stream to it (tmux before
  // 3.2, psmux): the terminal is not opened at all.
  const viewStreamOff = mux.caps.role === 'view' && !mux.caps.viewStream
  const copyModeSupported = mux.caps.copyMode
  const push = usePushSubscription({
    // A view-only device gets no Web Push (the server refuses it).
    available: !!mux.caps.push && !readOnly,
    enabled: settings.notifyAgents,
    notifyDone: settings.notifyDone,
  })
  useAgentNotifications({
    sessions,
    groups,
    hiddenGroupIds: hidden.hiddenIds,
    activePaneId: activeSession.paneId,
    enabled: settings.notifyAgents,
    inAppAlerts: settings.inAppAlerts,
    notifyDone: settings.notifyDone,
    pushActive: push.pushActive,
    machines,
  })
  useAppBadge({ sessions, enabled: settings.appBadge })
  // Ends the session on the server, then shows the sign-in page. This
  // device stops getting pushes first (the server forgets it within 3 s).
  // clear: what this device keeps goes too (a shared computer); otherwise
  // the next sign-in on this browser finds it again.
  const disablePush = push.disable
  const endSession = useCallback(
    async (clear: boolean) => {
      if (!(await confirmLeave(clear ? 'clear' : 'keep'))) return
      await disablePush()
      try {
        if (await logout()) {
          signOutPage(clear)
          return
        }
      } catch {
        // Shown below, like a refusal.
      }
      stayedOnPage()
      showToast(t('shell.logoutFailed'), 'danger')
    },
    [showToast, disablePush, t],
  )
  const handleLogout = useCallback(() => endSession(false), [endSession])
  const handleLogoutClear = useCallback(() => endSession(true), [endSession])
  // Each snapshot that still lists the pane on screen (a new sessions array
  // per poll): a stream that exited with it, a tmux session closed and made
  // again, reconnects.
  const paneSeen = useMemo(
    () =>
      sessions.some((s) =>
        s.panes?.length
          ? s.panes.some((p) => p.id === activeSession.paneId)
          : s.id === activeSession.paneId,
      )
        ? sessions
        : undefined,
    [sessions, activeSession.paneId],
  )
  // Closing a tab ends whatever runs in it, so every way to close one (tab
  // bar, sidebar, swipe, Delete key) asks first. The question holds the
  // tab's key: a move that shifts its id (tmux) leaves it on the same tab,
  // and it goes away with the tab.
  const [pendingRemoveKey, setPendingRemoveKey] = useState<string | null>(null)
  const pendingRemove = sessions.find(
    (s) => (s.key ?? s.id) === pendingRemoveKey,
  )
  const requestRemove = useCallback(
    (id: string) => {
      const session = sessions.find((s) => s.id === id)
      setPendingRemoveKey(session?.key ?? id)
    },
    [sessions],
  )
  const cancelRemove = useCallback(() => setPendingRemoveKey(null), [])
  const confirmRemove = useCallback(() => {
    // Only reachable from the open dialog, which needs a pending tab
    removeSession(pendingRemove!.id).catch(() =>
      showToast(t('shell.tabChanged'), 'warning'),
    )
    setPendingRemoveKey(null)
  }, [pendingRemove, removeSession, showToast, t])
  // Closing a pane ends what runs in it too, so it asks the same way.
  const [pendingPaneId, setPendingPaneId] = useState<string | null>(null)
  // The pane layout actions, on the pane shown: offered where the backend
  // has them, never to a view-only device. A refusal shows as a toast.
  // A terminal without herdr's labels (herdr-core) shows alone in its tab.
  const paneLayoutOn =
    !!mux.caps.paneLayout && !readOnly && !activeSession.unlabeled
  // Zoom, swap and resize: herdr-core has them only while Termote keeps its
  // own layout; an older server (on Machines) sends no paneArrange and has
  // them with the rest.
  const paneArrange = mux.caps.paneArrange ?? !!mux.caps.paneLayout
  // Naming the pane shown: its own cap (Herdr on Windows names panes
  // without the layout actions; tmux before 3.0 has them but no names)
  // (herdr-core names a terminal without herdr's labels in any layout).
  const paneRenameOn =
    (!!mux.caps.renamePane || !!activeSession.unlabeled) && !readOnly
  const [renamingPaneId, setRenamingPaneId] = useState<string | null>(null)
  const shownPanes = activeSession.panes ?? []
  const shownPaneIndex = shownPanes.findIndex(
    (p) => p.id === activeSession.paneId,
  )
  // Zellij turns the panes around: any other pane is a next one
  const canSwapNext =
    mux.backend === 'zellij'
      ? shownPanes.length > 1
      : shownPaneIndex >= 0 && shownPaneIndex < shownPanes.length - 1
  // The panes either side of the one the page works on, where it may pick
  // another (tmux: a write, refused to a view-only device)
  const canPickPane = mux.caps.clientSideSelect || !readOnly
  const previousPane =
    canPickPane && shownPaneIndex > 0
      ? shownPanes[shownPaneIndex - 1].id
      : undefined
  const nextPane =
    canPickPane && shownPaneIndex >= 0
      ? shownPanes[shownPaneIndex + 1]?.id
      : undefined
  const runPaneAction = useCallback(
    (act: () => Promise<unknown>) => {
      act().catch((err) => showToast(paneLayoutMessage(err, t), 'warning'))
    },
    [showToast, t],
  )
  const pendingPane = activeSession.panes?.find((p) => p.id === pendingPaneId)
  const cancelPaneClose = useCallback(() => setPendingPaneId(null), [])
  const confirmPaneClose = useCallback(() => {
    // Only reachable from the open dialog, which needs a pending id
    removePane(pendingPaneId!)
    setPendingPaneId(null)
  }, [pendingPaneId, removePane])
  const isZellij = mux.backend === 'zellij'
  // Herdr and herdr-core stream each pane on its own at the size they keep
  const paneStream = backendIsPaneStream(mux.backend)
  // They arrange the panes: a desktop shows the tab's panes side by side
  // (the layout view), from the snapshot's layout (read from sessions: a
  // snapshot that came while a pane was being picked updates them, not
  // activeSession)
  const panesOneByOne =
    paneStream && !!mux.caps.paneStream && !!mux.caps.paneLayout
  const tabLayout = sessions.find((s) => s.id === activeSession.id)?.layout
  const layoutInput = {
    paneStream: panesOneByOne,
    paneLayout: panesOneByOne,
    mobile: isMobile,
    viewOnly: readOnly,
    setting: settings.herdrLayoutView,
    layout: tabLayout,
  }
  const layoutWanted = layoutViewWanted(layoutInput)
  // A tab with more panes than the layout view takes shows them one at a
  // time: say why, once per tab and page load, and again once the tab has
  // been back under the limit (a snapshot without the tab's layout is not)
  const overLimit = layoutPanesOverLimit(layoutInput)
  const overLimitTold = useRef(new Set<string>())
  const tabPaneCount = tabLayout?.panes.length ?? 0
  useEffect(() => {
    const told = overLimitTold.current
    if (!overLimit) {
      if (tabLayout && tabPaneCount <= MAX_LAYOUT_PANES)
        told.delete(activeSession.id)
      return
    }
    if (told.has(activeSession.id)) return
    told.add(activeSession.id)
    // Two sentences: as long as a toast with an action, to read them
    showToast(
      t('shell.layout.overLimit', { max: MAX_LAYOUT_PANES }),
      'info',
      undefined,
      ACTION_TOAST_MS,
    )
  }, [overLimit, tabLayout, tabPaneCount, activeSession.id, showToast, t])
  // Also off where the font the tab fits at would be too small
  const [layoutShown, setLayoutShown] = useState(false)
  // A pane of the layout reports a change: read the snapshot at once, then
  // at most every 250 ms while a drag on the desktop goes on
  const refreshLayout = useMemo(
    () => throttle(() => void refreshSessions(), 250),
    [refreshSessions],
  )
  useEffect(() => refreshLayout.cancel, [refreshLayout])
  // The pane the layout view shows zoomed: Zoom ends that zoom
  const shownZoomed = layoutShown ? zoomedPane(tabLayout) : undefined
  // Groups (tmux and Zellij sessions, Herdr workspaces, herdr-core spaces)
  // made, renamed and closed here. The default session (tmux: its id is its
  // name, the others are "$N"; Zellij: the one named "main") cannot be
  // renamed, and closing it starts a new, empty one at once. A herdr-core
  // space is named after its folder when made, so it takes no name then; it
  // can be renamed once herdr-app has laid the machine out (caps.renameGroup).
  const groupKind: GroupKind = paneStream
    ? 'workspace'
    : isZellij
      ? 'zellij'
      : 'tmux'
  const groupNoun = groupNounOf(groupKind, t)
  const namedGroups = mux.caps.renameGroup !== false
  const newGroupNamed = namedGroups && mux.backend !== 'hc'
  const isDefaultGroup = (id: string) =>
    isZellij
      ? id === ZELLIJ_DEFAULT_GROUP_ID
      : groupKind === 'tmux' && !id.startsWith('$')
  const [newGroupOpen, setNewGroupOpen] = useState(false)
  const [pendingGroupCloseId, setPendingGroupCloseId] = useState<string | null>(
    null,
  )
  const pendingGroupClose = groups.find((g) => g.id === pendingGroupCloseId)
  const pendingGroupSessions = sessions.filter(
    (s) => s.groupId === pendingGroupCloseId,
  )
  const pendingGroupTabs = pendingGroupSessions.length
  // Git worktrees of a group's repository (caps.worktrees): the New/Open dialog
  // and the removal, asked twice when the worktree has changes.
  const [worktreeDialog, setWorktreeDialog] = useState<{
    mode: 'new' | 'open'
    groupId: string
  } | null>(null)
  const [worktreeRemove, setWorktreeRemove] = useState<{
    groupId: string
    // No group shows the worktree: groupId is one of its repository
    closed?: { path: string; branch: string }
    force?: Omit<WorktreeRemoval, 'force'>
  } | null>(null)
  // What a removal told while the Open dialog was over the toasts, and how
  // many ended: the dialog reads its list again after each
  const [worktreeNotice, setWorktreeNotice] = useState<string>()
  const [worktreesRemoved, setWorktreesRemoved] = useState(0)
  const worktreeDialogOpen = useRef(false)
  worktreeDialogOpen.current = worktreeDialog !== null
  // The worktrees whose removal is under way (the group, or the
  // folder of a closed one): the sidebar and the Open dialog show each as
  // being removed until the list drops it or the removal fails
  const [removingWorktrees, setRemovingWorktrees] = useState<
    ReadonlySet<string>
  >(() => new Set())
  // The setup a new worktree runs: told when it ends, unless it went well
  // at once
  const toldRun = (run: SetupRunRef) => {
    const tone = setupRunTone(run)
    return tone === 'ok' ? 'success' : tone === 'danger' ? 'danger' : 'warning'
  }
  const followSetup = useSetupRunFollower((run, name) =>
    showToast(
      t('worktree.run.ended', { name, run: setupRunText(run, 'setup', t) }),
      toldRun(run),
    ),
  )
  const openWorktreeDialog = (mode: 'new' | 'open', groupId: string) => {
    setWorktreeNotice(undefined)
    setWorktreeDialog({ mode, groupId })
  }
  const worktreeActions = mux.caps.worktrees
    ? {
        onNewWorktree: (groupId: string) => openWorktreeDialog('new', groupId),
        onOpenWorktree: (groupId: string) =>
          openWorktreeDialog('open', groupId),
        onRemoveWorktree: (groupId: string) => setWorktreeRemove({ groupId }),
        removingIds: removingWorktrees,
      }
    : {}
  // Moving tabs and groups, where the server offers it; a refusal is told
  // in a toast.
  const reorder: ReorderActions | undefined = readOnly
    ? undefined
    : {
        tabs: !!mux.caps.reorderTabs,
        groups: !!mux.caps.reorderGroups,
        onMoveTab: (id, index) =>
          moveTab(id, index).catch((err) =>
            showToast(moveProblem(err, t), 'danger'),
          ),
        onMoveGroup: (id, index) =>
          moveGroup(id, index).catch((err) =>
            showToast(moveProblem(err, t), 'danger'),
          ),
        moving,
      }
  const groupActions: GroupActions | undefined =
    mux.caps.groups && !readOnly
      ? {
          kind: groupKind,
          onNew: () => setNewGroupOpen(true),
          onRename: async (id, name) => {
            const old = groups.find((g) => g.id === id)?.name
            await renameGroup(id, name)
            // A hidden one stays hidden under its new name
            hidden.rename(old, name)
          },
          onClose: setPendingGroupCloseId,
          canRename: (id) =>
            namedGroups &&
            !isDefaultGroup(id) &&
            !groups.find((g) => g.id === id)?.other,
          ...worktreeActions,
          // On the pane of the tab the group opens on; no resume there, the
          // page stands on no pane of it
          onOpenHistory: mux.caps.files
            ? (groupId: string) => {
                const id = pickGroupTab(
                  sessions
                    .filter((s) => s.groupId === groupId)
                    .map((s) => s.id),
                  lastTabByGroup.current.get(groupId),
                  activeTabByGroup.get(groupId),
                )
                const paneId = sessions.find((s) => s.id === id)?.paneId
                if (paneId) setHistoryTarget({ paneId, here: false })
              }
            : undefined,
        }
      : undefined
  // Hiding changes nothing on the server: offered on every role
  const hideActions: HideActions = {
    kind: groupKind,
    hiddenIds: hidden.hiddenIds,
    revealed: hidden.revealed,
    onHide: hidden.hide,
    onUnhide: hidden.unhide,
    onReveal: hidden.reveal,
    onRehide: hidden.rehide,
  }
  // Tab bars show the current group only; the sidebar shows every group.
  const groupSessions = useMemo(
    () =>
      activeSession.groupId
        ? sessions.filter((s) => s.groupId === activeSession.groupId)
        : sessions,
    [sessions, activeSession.groupId],
  )
  // The workspace on screen stays open when hidden, under a common label
  const groupName =
    activeSession.groupId && shownIds.has(activeSession.groupId)
      ? t('shell.hidden.label')
      : groups.find((g) => g.id === activeSession.groupId)?.name
  // Mobile chip: tabs waiting on the user besides the one on screen.
  const blockedElsewhere = useMemo(
    () =>
      shownSessions.filter(
        (s) => s.id !== activeSession.id && matchesFilter(s, 'needs-you'),
      ).length,
    [shownSessions, activeSession.id],
  )

  // Views offered for this pane; one that stops being offered gives way to
  // the terminal.
  const [viewId, setViewId] = useState(TERMINAL_VIEW_ID)
  // A view's content in the desktop side panel, next to the terminal
  const [sidePanelId, setSidePanelId] = useState<string | null>(null)
  // That panel over the whole main area, kept with it for the pane: it is
  // still maximized when the pane comes back, or when its view is offered
  // again (another machine, a workspace still loading). Closed, it is not.
  const [panelMaximizedOn, setPanelMaximizedOn] = useState(false)
  useEffect(() => {
    if (!sidePanelId) setPanelMaximizedOn(false)
  }, [sidePanelId])
  // The terminal is the way out of every view. tmux shares its current
  // window between clients, so the window is selected again first: another
  // device may have moved it while this one showed the chat.
  const showView = useCallback(
    (id: string) => {
      if (
        id === TERMINAL_VIEW_ID &&
        !mux.caps.clientSideSelect &&
        !readOnly &&
        activeSession.id
      ) {
        selectTab(activeSession.id).catch(() => {})
      }
      // A panel view on desktop opens in the side panel and the main view
      // stays: the Chat a file path was opened from is still on screen
      if (!isMobile && views.find((v) => v.id === id)?.placement) {
        setSidePanelId(id)
        return
      }
      setViewId(id)
    },
    [mux.caps.clientSideSelect, readOnly, activeSession.id, isMobile, views],
  )
  // Shows a tab and a view of it (the terminal unless named) for a view
  // that points elsewhere: a task's tab, the agent its output went to. The
  // ref holds the latest selectSession (defined further down), so a toast's
  // action pressed later still finds a tab read since.
  // Set on every render, once selectSession exists (below)
  const openTabRef = useRef<
    (id: string, paneId?: string, view?: string) => void
  >(undefined as never)
  const openTab = useCallback(
    (id: string, paneId?: string, view?: string) =>
      openTabRef.current(id, paneId, view),
    [],
  )
  const notify = useCallback(
    (m: string, o?: NotifyOptions) =>
      showToast(m, o?.variant, o?.action, o?.duration),
    [showToast],
  )
  // Agents started from the Chat view of an idle pane, followed here so a
  // start goes on when the user moves to another pane.
  const agentPanes = useMemo(
    () =>
      new Set(
        sessions.flatMap((s) =>
          (s.panes ?? []).filter((p) => p.hasAgent).map((p) => p.id),
        ),
      ),
    [sessions],
  )
  const agentStart = useStartAgent({
    activePaneId: activeSession.paneId,
    agentPanes,
    showView,
    notify,
  })
  const viewPaneId = activeSession.paneId ?? activeSession.id
  // The Chat stays a moment after its condition drops (an agent starting or
  // quitting), the snapshot read again meanwhile: neither the switcher's
  // Chat button nor a reader on the Chat goes back to the terminal for it
  const chatNow = chatAvailable({
    mux,
    session: activeSession,
    readOnly,
    agentStart,
  })
  const chatHeld = useChatHold(
    viewPaneId,
    chatNow,
    !!activeSession.hasAgent,
    refreshLayout,
  )
  const viewContext: ViewContext = useMemo(
    () => ({
      mux,
      session: activeSession,
      readOnly,
      agentStart,
      chatHeld,
      shellChat: settings.shellChat === true,
    }),
    [mux, activeSession, readOnly, agentStart, chatHeld, settings.shellChat],
  )
  // Tasks turned off in Settings: its button, command and welcome line go
  const tasksHidden = settings.showTasksView === false
  // Each named in the app's language
  const offeredViews = useMemo(
    () =>
      availableViews(views, viewContext)
        .filter((v) => !(tasksHidden && v.id === TASKS_VIEW_ID))
        .map((v) => ({
          ...v,
          label: viewLabel(v, t),
        })),
    [views, viewContext, t, tasksHidden],
  )
  // Desktop shows the panel views next to the terminal, from a header
  // toggle; mobile has no room for that and keeps them in the switcher.
  const switcherViews = useMemo(
    () => (isMobile ? offeredViews : offeredViews.filter((v) => !v.placement)),
    [isMobile, offeredViews],
  )
  const panelViews = useMemo(
    () => (isMobile ? [] : offeredViews.filter((v) => v.placement)),
    [isMobile, offeredViews],
  )
  // From the switcher's views only: a panel view is never the main view on
  // desktop, so its Main and Panel are never on screen together.
  const currentView =
    switcherViews.find((v) => v.id === viewId) ?? switcherViews[0]
  const isTerminalView = currentView.id === TERMINAL_VIEW_ID
  // The view over the terminal fades in, and out back to the terminal; the
  // terminal under it never animates. Back on the terminal, the view that
  // was shown stays for its fade out, inert.
  const viewShown = !isTerminalView && !!currentView.Main
  const viewCoverRef = useRef<HTMLDivElement>(null)
  const viewCover = useExitTransition(viewShown, viewCoverRef)
  const lastViewRef = useRef(currentView)
  if (viewShown) lastViewRef.current = currentView
  const coverView = lastViewRef.current
  // Each pane comes back on the view (and side panel) it was left on; one
  // never shown opens on the terminal, or on Chat when Settings names it, the
  // pane is in another tab than the one shown before (a pane split or picked
  // in the same tab stays on the terminal) and Chat is offered there now: one
  // kept as Chat while it is not would turn to Chat later, under the user's
  // typing, once the program running there exits. Before paint, so the
  // previous pane's view never flashes on the new one.
  const viewPaneRef = useRef(viewPaneId)
  const viewTabRef = useRef(activeSession.id)
  const activeTabRef = useRef(activeSession.id)
  activeTabRef.current = activeSession.id
  const newTabChatRef = useRef(false)
  newTabChatRef.current =
    settings.newTabView === 'chat' &&
    switcherViews.some((v) => v.id === CHAT_VIEW_ID)
  // The view a link asked for a pane not on screen yet: a focus window
  // keeps no pane view to find it in once the pane shows
  const linkViewRef = useRef<{ paneId: string; view: string } | null>(null)
  // A pane of this tab picked while the terminal shows the tab's panes
  // side by side (or one of them zoomed) stays on the terminal: coming back
  // on the Chat view it was left on would hide the terminal just picked
  const keepTerminalRef = useRef<string | null>(null)
  const pickPane = useCallback(
    (id: string) => {
      keepTerminalRef.current =
        layoutShown &&
        isTerminalView &&
        id !== activeSession.paneId &&
        activeSession.panes?.some((p) => p.id === id)
          ? id
          : null
      selectPane(id)
    },
    [
      layoutShown,
      isTerminalView,
      activeSession.paneId,
      activeSession.panes,
      selectPane,
    ],
  )
  useLayoutEffect(() => {
    if (viewPaneRef.current !== viewPaneId) {
      viewPaneRef.current = viewPaneId
      const newTab = viewTabRef.current !== activeTabRef.current
      viewTabRef.current = activeTabRef.current
      const asked = linkViewRef.current
      linkViewRef.current = null
      const keepTerminal = keepTerminalRef.current === viewPaneId
      keepTerminalRef.current = null
      const loaded =
        asked?.paneId === viewPaneId
          ? { view: asked.view, panel: null, maximized: false }
          : loadPaneView(viewPaneId)
      // Kept for the pane too: the view on screen is saved only when it
      // changes, and the terminal may already be the one shown
      const saved = keepTerminal
        ? {
            view: TERMINAL_VIEW_ID,
            panel: loaded?.panel ?? null,
            maximized: loaded?.maximized === true,
          }
        : loaded
      if (keepTerminal && saved) savePaneView(viewPaneId, saved)
      setViewId(
        saved?.view ??
          (newTab && newTabChatRef.current ? CHAT_VIEW_ID : TERMINAL_VIEW_ID),
      )
      setSidePanelId(saved?.panel ?? null)
      setPanelMaximizedOn(saved?.maximized ?? false)
      return
    }
    savePaneView(viewPaneId, {
      view: viewId,
      panel: sidePanelId,
      maximized: !!sidePanelId && panelMaximizedOn,
    })
  }, [viewPaneId, viewId, sidePanelId, panelMaximizedOn])
  // A panel view follows the layout: to the side panel when the screen
  // grows to desktop (or a link opens one there), back to the main area when
  // it shrinks to mobile.
  useEffect(() => {
    if (!isMobile && views.find((v) => v.id === viewId)?.placement) {
      setSidePanelId(viewId)
      setViewId(TERMINAL_VIEW_ID)
    } else if (isMobile && sidePanelId) {
      setViewId(sidePanelId)
      setSidePanelId(null)
    }
  }, [isMobile, viewId, sidePanelId, views])
  const openSettings = useCallback((group?: SettingsGroupId) => {
    setSettingsGroup(group)
    setSettingsOpen(true)
  }, [])
  // Loaded at #/settings/updates (a machine's update badge): Settings opens
  // on About, and the address drops it so a reload does not open it again
  useEffect(() => {
    if (!asksSettingsUpdates(window.location.hash)) return
    const { pathname, search } = window.location
    window.history.replaceState(window.history.state, '', pathname + search)
    openSettings('about')
  }, [openSettings])
  // "Open in new window" (desktop): a link with solo=1 in a window of its
  // own; a phone has no second window to open
  const openLinkWindow = useCallback(
    (hash: string, popup: boolean) => {
      if (!openInWindow(hash, popup, reportWindow))
        showToast(t('shell.popupBlocked'), 'warning')
    },
    [showToast, t, reportWindow],
  )
  // The link of a tab (and pane) of this server, in a focus window
  const soloLink = useCallback(
    (session: Session, paneId?: string, rest: Partial<DeepLink> = {}) =>
      session.groupId
        ? formatDeepLink({
            group: session.groupId,
            tab: session.id,
            pane: mux.caps.clientSideSelect ? paneId : undefined,
            solo: true,
            ...rest,
          })
        : null,
    [mux.caps.clientSideSelect],
  )
  // A file or diff of the pane in its own window: on a desktop, where a link
  // names the pane (its tab has a group), and not from a focus window, whose
  // Open in main window would then lead back to that window, not the main one
  const openFileWindow = useMemo(() => {
    const group = activeSession.groupId
    if (!otherWindows || focus || !group) return undefined
    return (target: FileWindowTarget, e: OpenWindowEvent) =>
      openLinkWindow(
        formatDeepLink({
          group,
          tab: activeSession.id,
          pane: mux.caps.clientSideSelect ? activeSession.paneId : undefined,
          view: target.view,
          solo: true,
          file: target.file,
          ...(target.staged && { staged: true as const }),
          orig: target.orig,
          place: target.place,
        }),
        e.shiftKey,
      )
  }, [
    otherWindows,
    focus,
    activeSession.groupId,
    activeSession.id,
    activeSession.paneId,
    mux.caps.clientSideSelect,
    openLinkWindow,
  ])
  // A file's @path from Files typed at the agent: the terminal it went to
  // shows (a view over it gives way), focused on a desktop; a phone's
  // keyboard stays down until the user taps the terminal
  const insertText = useCallback(
    (text: string) => {
      if (!getTerminal()?.paste(`${text} `)) return false
      if (!isTerminalView) showView(TERMINAL_VIEW_ID)
      if (!isMobile) requestAnimationFrame(() => focusTerminal(getTerminal()))
      return true
    },
    [getTerminal, isTerminalView, showView, isMobile],
  )
  // The session history of a pane: Resume here only on the pane on screen
  // when it shows its idle shell, or Claude Code or Codex waiting at its
  // prompt
  const openHistory = useCallback(
    (paneId: string, open?: HistorySession) => {
      const here =
        !readOnly &&
        paneId === activeSession.paneId &&
        canResumeHere(mux, activeSession)
      setHistoryTarget({
        paneId,
        here,
        hereAgent: here ? resumeHereAgent(activeSession) : undefined,
        open,
      })
    },
    [readOnly, activeSession, mux],
  )
  // A resumed session: its new tab's Chat view, once the tabs read again
  // hold that tab (selecting it before would find no such tab), or this
  // pane's
  const [resumedTab, setResumedTab] = useState<{
    tabId: string
    paneId: string
  } | null>(null)
  const onSessionResumed = useCallback(
    (result: { tabId: string; paneId: string }, where: ResumeWhere) => {
      if (where === 'here') {
        showView(CHAT_VIEW_ID)
        return
      }
      setResumedTab(result)
      void refreshSessions()
    },
    [showView, refreshSessions],
  )
  useEffect(() => {
    if (!resumedTab || !sessions.some((s) => s.id === resumedTab.tabId)) return
    setResumedTab(null)
    openTab(resumedTab.tabId, resumedTab.paneId, CHAT_VIEW_ID)
  }, [resumedTab, sessions, openTab])
  // The tab Settings' update runs in, shown the same way once read
  const [updateTab, setUpdateTab] = useState<{
    tabId: string
    paneId?: string
  } | null>(null)
  useEffect(() => {
    if (!updateTab || !sessions.some((s) => s.id === updateTab.tabId)) return
    setUpdateTab(null)
    openTab(updateTab.tabId, updateTab.paneId)
  }, [updateTab, sessions, openTab])
  // A path in an old transcript, opened in Files of the pane on screen
  const historyOpenFile = useCallback(
    async (
      paneId: string,
      path: string,
      line: number | undefined,
      session: { agent: string; id: string },
    ) => {
      const result = await followPathInFiles(paneId, path, line)
      // Outside the folder: opened read only when that session named it
      const notice =
        result === 'outside'
          ? await openOutsideInFiles(paneId, path, { readOnly, session })
          : FOLLOW_NOTICES[result]
      if (notice) notify(t(notice))
      else if (result === 'opened' || result === 'outside') {
        setHistoryTarget(null)
        showView(FILES_VIEW_ID)
      }
    },
    [showView, notify, t, readOnly],
  )
  // A file an old session changed: its diff in Changes while git lists it,
  // else the file in Files, of the pane on screen
  const historyOpenTouched = useCallback(
    (paneId: string, target: TouchedTarget, root: string) => {
      setHistoryTarget(null)
      if (target.kind === 'file') {
        openInFiles(paneId, root, target.path)
        showView(FILES_VIEW_ID)
        return
      }
      void openChangeFromLink(paneId, target.side).then((shown) => {
        if (shown === false)
          notify(t('files.changes.noChangesFor'), { variant: 'warning' })
      })
      showView(CHANGES_VIEW_ID)
    },
    [showView, notify, t],
  )
  // Its address is set and its hash change not yet in: the address bar
  // must not follow the pane meanwhile, or the overview never opens
  const overviewComingRef = useRef(false)
  // Opening and closing go through the address, so each is a history entry.
  // The usage chip opens it on its pane's card.
  const [overviewFocus, setOverviewFocus] = useState<{ paneId: string }>()
  // An orchestrator's mark opens it on the Plan, filtered to that pane
  const [overviewPlanOwner, setOverviewPlanOwner] = useState<{
    paneId: string
  }>()
  const showOverview = useCallback(() => {
    if (showOverviewAddress()) overviewComingRef.current = true
  }, [])
  // The pane the overview was left on for another tab, then the one to open
  // it again on: coming back to that pane shows the overview again (on this
  // device, in memory). Opening or closing the overview forgets them.
  const overviewLeftRef = useRef<string | null>(null)
  const overviewReturnRef = useRef<string | null>(null)
  // An orchestrator's mark or chip opens it on the Plan, filtered to that
  // pane (declared before the views, whose Chat header has the chip)
  const openOverviewPlanFor = useCallback(
    (paneId: string) => {
      setOverviewFocus(undefined)
      setOverviewPlanOwner({ paneId })
      showOverview()
    },
    [showOverview],
  )
  const viewProps = {
    ...viewContext,
    isMobile,
    clockOffset,
    hiddenGroupIds: shownIds,
    notify,
    showView,
    openSettings,
    openWindow: openFileWindow,
    sessions,
    openTab,
    refreshSessions,
    insertText: readOnly ? undefined : insertText,
    openHistory: mux.caps.files ? openHistory : undefined,
    onSessionResumed,
    openOrchestratorPlan: openOverviewPlanFor,
  }
  // A view fading out keeps what it showed: another pane picked meanwhile
  // (on the terminal) must not draw, or load, that pane's view under it
  const lastViewPropsRef = useRef(viewProps)
  if (viewShown) lastViewPropsRef.current = viewProps
  const coverProps = lastViewPropsRef.current
  const sidePanelView = panelViews.find((v) => v.id === sidePanelId && v.Panel)
  const hasSidePanel = !!sidePanelView
  const panelMaximized = hasSidePanel && panelMaximizedOn
  // Not kept once the panel goes: it opens again at its saved width.
  const [panelResizing, setPanelResizing] = useState(false)
  // Maximized with the sidebar, the header and the pane strip hidden: the
  // panel takes the whole window but the right bar. It implies maximized.
  const [panelFullWindowOn, setPanelFullWindowOn] = useState(false)
  useEffect(() => {
    if (hasSidePanel) return
    setPanelResizing(false)
    setPanelFullWindowOn(false)
  }, [hasSidePanel])
  const changePanelMaximized = useCallback((maximized: boolean) => {
    setPanelMaximizedOn(maximized)
    if (!maximized) setPanelFullWindowOn(false)
  }, [])
  const changePanelFullWindow = useCallback((fullWindow: boolean) => {
    setPanelFullWindowOn(fullWindow)
    if (fullWindow) setPanelMaximizedOn(true)
  }, [])
  const panelFullWindow = hasSidePanel && panelFullWindowOn
  // The maximized panel covers the input area: the history dropdown over it
  // would float above the panel, out of reach
  useEffect(() => {
    if (panelMaximized) setHistoryOpen(false)
  }, [panelMaximized])
  // The sidebar's edge being dragged: fitted once on release
  const [sidebarResizing, setSidebarResizing] = useState(false)
  const holdTerminalSize =
    sidebarResizing || panelMaximized || (hasSidePanel && panelResizing)
  // A focus window's file covers the terminal: no stream there, which would
  // only take one of the server's
  const streamOff = focus && panelMaximized
  const setSidePanelWidth = useCallback(
    (width: number) => updateSetting('sidePanelWidth', width),
    [updateSetting],
  )
  const setSidebarWidth = useCallback(
    (width: number) => updateSetting('sidebarWidth', width),
    [updateSetting],
  )
  // tabpanel roles only mean something next to the desktop tabs; the mobile
  // header switches views from a menu
  const panelRole =
    !isMobile && switcherViews.length > 1 ? 'tabpanel' : undefined
  const { fontSize, increase, decrease } = useFontSize()
  const { resolvedTheme, setTheme } = useTheme()
  // Before paint and before the terminal's effects read the tokens.
  useLayoutEffect(() => applyUiStyle(settings.uiStyle), [settings.uiStyle])
  useLayoutEffect(
    () => applyMarkdownStyle(settings.markdownStyle),
    [settings.markdownStyle],
  )
  useLayoutEffect(() => applyUiAccent(settings.uiAccent), [settings.uiAccent])
  useApplyThemes()
  const activeTheme = useActiveTheme()
  // biome-ignore lint/correctness/useExhaustiveDependencies: the tokens it reads change with these
  useEffect(
    () => syncThemeColor(),
    [settings.uiStyle, resolvedTheme, activeTheme],
  )
  const {
    isFullscreen,
    isSupported: canFullscreen,
    toggleFullscreen,
  } = useFullscreen()
  const appUpdate = useAppUpdate()
  // The desktop app's update in the background: its bar in the sidebar's
  // footer, or the header where there is no sidebar
  const desktopUpdate = useDesktopUpdateStatus()
  // The newest release on GitHub (asked at most once an hour), named in About
  // while the server runs an older one. The header's menu marks it only for
  // whoever can act on it: not a viewer, nor a checkout (pulled by hand).
  const {
    latest: latestRelease,
    check: checkRelease,
    app: desktopApp,
  } = useUpdateCheck()
  const updateVersion = availableUpdate(
    appUpdate.server?.version ?? APP_INFO.version,
    latestRelease,
  )
  const notifyUpdate = !readOnly && appUpdate.server?.install !== 'checkout'
  const openUpdates = () => {
    setAboutOpen(false)
    setSettingsGroup('about')
    setSettingsOpen(true)
  }

  // The indicator follows the stream; a failing session poll can only mark
  // it down, never up, so it does not show "connected" while the stream is
  // still backing off.
  // Without a stream on purpose (a focus window's file covers the terminal)
  // the server's own state is all there is to show.
  // A failed poll has a grace of its own, over every stream: a stream already
  // shown as down (evicted and exited at once) is not hidden by it.
  const pollState = useConnectionGrace(
    !isServerReachable
      ? 'disconnected'
      : capsLoaded
        ? 'connected'
        : 'connecting',
  )
  const terminalState = streamOff ? 'connected' : streamShown
  const connectionState =
    isServerReachable || isDown(terminalState) ? terminalState : pollState

  // The server's version, read on start, whenever the terminal stream comes
  // back (an update restarts the server) and when the app is shown again:
  // another /api/mux version replaces this page at once, another release
  // offers the reload (the banner). A poll that failed meanwhile, or is still
  // waiting, is read again at once: until the next one, up to 5 minutes away,
  // the indicator would stay down.
  const droppedRef = useRef(false)
  useEffect(() => {
    if (isDown(streamState)) {
      droppedRef.current = true
    } else if (streamState === 'connected' && droppedRef.current) {
      droppedRef.current = false
      checkServerVersion()
      void refreshAfterOutage()
    }
  }, [streamState, refreshAfterOutage])
  useEffect(() => {
    checkServerVersion()
    checkRelease()
    const onVisible = () => {
      if (document.visibilityState !== 'visible') return
      checkOnShow()
      checkRelease()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [checkRelease])

  // Shown once per page load: the poll and the stream report it on every
  // retry while the network keeps dropping large replies.
  const packetHintShownRef = useRef(false)
  useEffect(
    () =>
      onLargePacketLoss(() => {
        if (packetHintShownRef.current) return
        packetHintShownRef.current = true
        showToast(
          t('shell.packetLoss'),
          'warning',
          {
            label: t('shell.packetLoss.fix'),
            onClick: () =>
              window.open(LARGE_PACKET_HELP_URL, '_blank', 'noopener'),
          },
          15_000,
        )
      }),
    [showToast, t],
  )

  // tmux scrolls its own history (copy mode); other backends scroll the
  // xterm.js scrollback.
  // tmux copy mode scrolls by sending keys, so view-only scrolls the
  // xterm.js scrollback instead.
  const handleScroll = useCallback(
    (direction: 'up' | 'down') => {
      if (copyModeSupported && !readOnly) scrollTmux(getTerminal(), direction)
      else scrollTerminal(getTerminal(), direction)
    },
    [copyModeSupported, readOnly, getTerminal],
  )

  // Images reach the agent as a path typed into the pane: uploaded to the
  // host first. View-only sends nothing, so it uploads nothing either.
  const uploadsOn = !!mux.caps.uploads && !readOnly
  // The pane an upload is for is compared with this once it ends.
  const activePaneRef = useRef('')
  activePaneRef.current = activeSession.paneId ?? activeSession.id

  // Types an uploaded path into the current pane, or offers to copy it.
  const insertUploadedPath = useCallback(
    (insert: string, notInserted: MessageKey = 'shell.image.notInserted') => {
      if (getTerminal()?.paste(`${insert} `)) return
      showToast(t(notInserted, { path: insert }), 'warning', {
        label: t('shell.selectText.copy'),
        // No clipboard API over plain HTTP: that throws, and is caught too.
        onClick: () => {
          Promise.resolve()
            .then(() => writeClipboard(insert))
            .catch(() => showToast(t('shell.image.copyFailed'), 'danger'))
        },
      })
    },
    [getTerminal, showToast, t],
  )

  const attachImage = useCallback(
    async (image: Blob) => {
      // Shown for as long as the upload may run; closed only if still shown.
      let uploadingToast = 0
      const timer = setTimeout(() => {
        uploadingToast = showToast(
          t('shell.image.uploading'),
          'info',
          undefined,
          UPLOAD_TIMEOUT_MS,
        )
      }, SLOW_UPLOAD_MS)
      const result = await attachImageToTerminal(
        getTerminal(),
        image,
        activePaneRef.current,
        () => activePaneRef.current,
      )
      clearTimeout(timer)
      switch (result.status) {
        case 'inserted':
          setToast((cur) => (cur?.id === uploadingToast ? null : cur))
          break
        case 'pane-changed':
          showToast(
            t('shell.image.uploaded', { path: result.insert }),
            'info',
            {
              label: t('shell.image.insert'),
              onClick: () => insertUploadedPath(result.insert),
            },
          )
          break
        case 'not-inserted':
          insertUploadedPath(result.insert)
          break
        case 'failed':
          showToast(uploadErrorMessage(result.reason, t), 'danger')
      }
    },
    [getTerminal, showToast, insertUploadedPath, t],
  )

  const handleAttachImage = useCallback(async () => {
    const file = await pickImageFile()
    if (file) await attachImage(file)
  }, [attachImage])

  // Files dropped on the terminal. The desktop app types their paths, as
  // this server's panes see them, quoted as a shell needs them, and the
  // agent reads each file where it is: nothing is uploaded. A browser never learns a dropped file's path:
  // its images go up as a paste would, any other file is refused.
  const typeDroppedPaths = useCallback(
    (paths: string[], from: DropSource) => {
      // Another machine's panes cannot see this computer's files; the Files
      // tree's are already the server's own
      if (from === 'os' && currentMachine()) {
        showToast(t('shell.drop.otherMachine'), 'warning')
        return
      }
      const typed: string[] = []
      for (const p of paths) {
        const s = hasControlChar(p)
          ? null
          : from === 'files'
            ? p
            : serverPath(p, mux.caps)
        if (s === null) {
          showToast(t('shell.drop.unreachable', { path: p }), 'warning')
          return
        }
        typed.push(shellQuotedPath(s))
      }
      insertUploadedPath(typed.join(' '), 'shell.drop.notInserted')
    },
    [mux.caps, showToast, insertUploadedPath, t],
  )
  const uploadDroppedFiles = useCallback(
    async (files: File[]) => {
      const images = files.filter((f) => f.type.startsWith('image/'))
      if (images.length < files.length)
        showToast(t('shell.drop.notImage'), 'warning')
      if (images.length && !uploadsOn) {
        showToast(uploadErrorMessage('uploads_unavailable', t), 'danger')
        return
      }
      for (const image of images) await attachImage(image)
    },
    [uploadsOn, attachImage, showToast, t],
  )
  const terminalDrop = useFileDrop('terminal', {
    enabled: !readOnly,
    onPaths: typeDroppedPaths,
    onFiles: (files) => void uploadDroppedFiles(files),
  })

  // Pastes the clipboard's text; an image without text is uploaded instead
  // when the server takes uploads. Long press gets its own error wording.
  const pasteClipboard = useCallback(
    async (longPress = false) => {
      const result = await pasteToTerminal(getTerminal(), {
        images: uploadsOn,
      })
      if (shouldShowPasteError(result)) {
        showToast(getClipboardErrorMsg(t, result.reason, longPress), 'danger')
      } else if (result.ok && result.image) {
        await attachImage(result.image)
      }
    },
    [getTerminal, uploadsOn, showToast, attachImage, t],
  )

  // The history follows the finger, except with tmux copy mode, which only
  // scrolls by pages (keys), so a swipe there scrolls one page.
  const dragsHistory = !(copyModeSupported && !readOnly)

  // The pane keeps the backend's size: Herdr, and Zellij's view-only stream
  // (screen renders, like Herdr's).
  const fixedSize = paneStream || (isZellij && readOnly)

  // Swipes and long press send input; while view-only only scrolling and
  // zooming remain.
  const gestureHandlers = useMemo(
    () => ({
      // A herdr pane wider than the screen is dragged sideways instead; it
      // also keeps a stray swipe from interrupting an agent with Ctrl+C.
      onSwipeLeft: () => {
        if (fixedSize && overflowsHorizontally(getTerminal())) return
        if (!readOnly) sendKeyToTerminal(getTerminal(), 'c', { ctrl: true })
      },
      onSwipeRight: () => {
        if (fixedSize && overflowsHorizontally(getTerminal())) return
        if (!readOnly) sendKeyToTerminal(getTerminal(), 'Tab')
      },
      // A zoomed herdr pane larger than the screen moves with the finger,
      // then the history does.
      onPan: (dx: number, dy: number) =>
        dragTerminal(getTerminal(), fixedSize ? dx : 0, dy, dragsHistory),
      onSwipeUp: () => {
        if (!dragsHistory) handleScroll('down')
      },
      onSwipeDown: () => {
        if (!dragsHistory) handleScroll('up')
      },
      onLongPress: async () => {
        if (!readOnly) await pasteClipboard(true)
      },
      onPinchIn: decrease,
      onPinchOut: increase,
    }),
    [
      decrease,
      dragsHistory,
      increase,
      fixedSize,
      getTerminal,
      handleScroll,
      readOnly,
      pasteClipboard,
    ],
  )

  const toggleKeyboard = () => {
    if (keyboardVisible) {
      blurTerminal(getTerminal())
    } else {
      focusTerminal(getTerminal())
    }
  }

  // Handle Ctrl+key input from hidden input field
  const handleCtrlInput = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const value = e.target.value
      if (value.length === 1 && /^[a-zA-Z]$/.test(value)) {
        sendKeyToTerminal(getTerminal(), value.toLowerCase(), {
          ctrl: true,
        })
        setCtrlActive(false)
        focusTerminal(getTerminal())
      }
      e.target.value = ''
    },
    [getTerminal],
  )

  // Focus hidden input when Ctrl is active
  useEffect(() => {
    if (ctrlActive && ctrlInputRef.current) {
      blurTerminal(getTerminal())
      ctrlInputRef.current.focus()
    }
  }, [ctrlActive, getTerminal])

  const showWelcome = useCallback(() => {
    setSettingsOpen(false)
    setWelcomeRequest((n) => n + 1)
  }, [])

  useGestures(gestureEl, gestureHandlers)

  const handleKey = useCallback(
    (key: string) => {
      // A dropped stream that is not retrying on its own reconnects on Enter.
      if (key === 'Enter' && isTerminalDisconnected(getTerminal())) {
        terminalRef.current?.reconnect()
        return
      }
      sendKeyToTerminal(getTerminal(), key)
    },
    [getTerminal],
  )

  const lastOutputAt = useCallback(
    () => getTerminal()?.lastOutputAt ?? 0,
    [getTerminal],
  )

  const handleCtrlKey = useCallback(
    (key: string) => {
      sendKeyToTerminal(getTerminal(), key, { ctrl: true })
    },
    [getTerminal],
  )

  const handleShiftKey = useCallback(
    (key: string) => {
      sendKeyToTerminal(getTerminal(), key, { shift: true })
    },
    [getTerminal],
  )

  const onTerminalCopy = useCallback(
    (result: 'ok' | 'failed') => {
      if (result === 'ok')
        showToast(t('shell.copied'), 'success', undefined, 1500)
      else showToast(t('shell.copyFailed'), 'danger')
    },
    [showToast, t],
  )

  // Once per page load: a drag in a pane that takes the mouse copies nothing
  // with Copy on select, and the key that selects anyway is easy to miss.
  const dragHintShownRef = useRef(false)
  const onTerminalDragReported = useCallback(() => {
    if (dragHintShownRef.current) return
    dragHintShownRef.current = true
    showToast(
      t('shell.dragReported', {
        key: isApplePlatform() ? 'Option' : 'Shift',
      }),
      'info',
      undefined,
      6000,
    )
  }, [showToast, t])

  const handleCtrlShiftKey = useCallback(
    async (key: string) => {
      if (key === 'v') {
        await pasteClipboard()
        return
      }
      // ^⇧C with a selection copies it, as the keyboard shortcut does
      if (key === 'c') {
        const result = await copyTerminalSelection(getTerminal())
        if (result !== 'empty') {
          onTerminalCopy(result)
          return
        }
      }
      sendKeyToTerminal(getTerminal(), key, { ctrl: true, shift: true })
    },
    [getTerminal, pasteClipboard, onTerminalCopy],
  )

  const openSelectText = useCallback(() => setSelectTextOpen(true), [])
  const readBufferText = useCallback(
    () => readTerminalBufferText(getTerminal()),
    [getTerminal],
  )

  const handleTmuxCopy = useCallback(() => {
    toggleTmuxCopyMode(getTerminal())
  }, [getTerminal])

  // Desktop can hide the key toolbar (Settings): its actions stay in the
  // command palette, and the IME input still shows while it is open
  const keyToolbarHidden = !isMobile && !settings.showKeyToolbar
  const changeImeMode = useCallback(
    (on: boolean) => {
      setImeMode(on)
      // Closing the input of a hidden toolbar removes the focused element
      if (!on && keyToolbarHidden) focusTerminal(getTerminal())
    },
    [keyToolbarHidden, getTerminal],
  )

  // Unified paste handler based on pasteSource setting
  const handlePaste = useCallback(async () => {
    if (settings.pasteSource === 'tmux' && copyModeSupported) {
      pasteTmuxBuffer(getTerminal())
    } else {
      await pasteClipboard()
    }
  }, [settings.pasteSource, copyModeSupported, getTerminal, pasteClipboard])

  const handleSendText = useCallback(
    (text: string) => {
      sendTextToTerminal(getTerminal(), text)
      addCommand(text) // Save to history
      if (settings.imeSendBehavior === 'send-enter') {
        sendKeyToTerminal(getTerminal(), 'Enter')
      }
    },
    [settings.imeSendBehavior, addCommand, getTerminal],
  )

  // The Actions row of the toolbar's expanded keys (mobile only).
  // Reads the ref directly so the object stays the same across renders.
  const quickActions = useMemo(
    () => ({
      onSendKey: (key: string, opts?: { ctrl?: boolean }) => {
        if (opts?.ctrl) {
          sendKeyToTerminal(terminalRef.current, key, { ctrl: true })
        } else sendKeyToTerminal(terminalRef.current, key)
      },
      onSendText: (text: string) =>
        sendTextToTerminal(terminalRef.current, text),
    }),
    [],
  )

  const handleHistorySelect = useCallback(
    (text: string) => {
      sendTextToTerminal(getTerminal(), text)
      sendKeyToTerminal(getTerminal(), 'Enter')
      setHistoryOpen(false)
    },
    [getTerminal],
  )

  // A view-only device on tmux watches each session's current window: the
  // server refuses to switch it, so another tab is only explained.
  // local (a termote:// link): a pane that would move tmux's focus, which
  // every client shares, is offered rather than selected; its button
  // selects it as a click would.
  const selectSessionRef = useRef<typeof selectSession>(undefined as never)
  const selectSession = useCallback(
    async (id: string, paneId?: string, local?: boolean) => {
      const outcome = local
        ? await switchSession(id, paneId, true)
        : await switchSession(id, paneId)
      if (outcome === 'focus') {
        showToast(t('shell.link.otherWindow'), 'info', {
          label: t('shell.link.openPane'),
          onClick: () => void selectSessionRef.current(id, paneId),
        })
        return false
      }
      if (outcome !== 'view-only') return true
      showToast(t('shell.viewOnly.follows'), 'info')
      return false
    },
    [switchSession, showToast, t],
  )
  selectSessionRef.current = selectSession

  // The view is kept for the pane, as a link's is: the pane comes up on it
  // once shown, and nothing selects the tab being left again (tmux shares
  // its current window).
  openTabRef.current = (id, paneId, view = TERMINAL_VIEW_ID) => {
    const target = paneId ?? id
    savePaneMainView(target, view)
    if (target === viewPaneRef.current) setViewId(view)
    void selectSession(id, paneId)
  }

  // The sheet stays open on a tab a view-only device cannot watch.
  const handleMobileSelect = async (id: string) => {
    leaveOverviewForTab(id !== activeSession.id)
    setOverviewOpen(false)
    if (await selectSession(id)) setSidebarOpen(false)
  }

  // The new session is selected once created; the sheet closes onto it.
  const confirmGroupClose = () => {
    const id = pendingGroupCloseId!
    setPendingGroupCloseId(null)
    closeGroup(id).catch((err) => {
      if (err instanceof RequestError && err.code === 'has_worktrees') {
        showToast(t('shell.group.hasWorktrees'), 'warning')
      } else if (
        !(err instanceof RequestError && err.code === 'unknown_group')
      ) {
        showToast(t('shell.group.closeFailed', { noun: groupNoun }), 'danger')
      }
    })
  }

  // A dirty worktree is asked about a second time; any other refusal is a
  // toast, and the list is read again.
  // A teardown configured runs first: said at once, and its result told
  // when it did not go well (the worktree is removed all the same).
  const confirmWorktreeRemove = (groupId: string, w: WorktreeRemoval) => {
    setWorktreeRemove(null)
    setWorktreeNotice(undefined)
    const name = visibleUnsafe(w.branch)
    // The Open dialog covers the toasts, so it tells what went wrong itself
    const tell = (text: string, variant: ToastVariant) => {
      if (worktreeDialogOpen.current) setWorktreeNotice(text)
      else showToast(text, variant)
    }
    if (w.teardownMs && !worktreeDialogOpen.current)
      showToast(t('worktree.remove.running', { name }), 'info')
    const key = w.closed ? w.path : groupId
    setRemovingWorktrees((ids) => new Set(ids).add(key))
    const settled = () => {
      setRemovingWorktrees((ids) => {
        const next = new Set(ids)
        next.delete(key)
        return next
      })
      setWorktreesRemoved((n) => n + 1)
    }
    removeWorktree(groupId, w, w.teardownMs ?? 0)
      .then(
        (teardown) => {
          if (teardown && setupRunTone(teardown) !== 'ok') {
            tell(
              t('worktree.remove.done', {
                name,
                run: setupRunText(teardown, 'teardown', t),
              }),
              'warning',
            )
          }
        },
        (err) => {
          const code = err instanceof RequestError ? err.code : ''
          if (code === 'dirty' && !w.force) {
            setWorktreeRemove({
              groupId,
              force: {
                path: w.path,
                branch: w.branch,
                teardownMs: w.teardownMs,
                ...(w.closed ? { closed: true } : {}),
              },
            })
            return
          }
          const variant =
            code === 'changed'
              ? 'info'
              : code === 'unknown'
                ? 'warning'
                : 'danger'
          tell(worktreeProblem(code, t), variant)
          if (code !== 'unknown') void refreshSessions()
        },
      )
      .finally(settled)
  }

  // A tab needs a workspace to go in: without one, "new" asks for that
  // first. herdr-core's other terminals take no tab, so they count as none.
  const needsGroup = !!groupActions && !groups.some((g) => !g.other)
  // What a + does then, in place of its form
  const addFirst = needsGroup ? groupActions.onNew : undefined

  // The terminal of what was just made takes the keys from the control left
  // with the focus (from): its xterm may come frames later, and a focus moved
  // elsewhere meanwhile stays there. Given up once its tab (the one shown at
  // the first frame unless given) is no longer the one on screen, and on a
  // phone, where the focus opens the keyboard.
  const isMobileRef = useRef(isMobile)
  isMobileRef.current = isMobile
  const focusNewTerminal = useCallback(
    (from: Element | null, tab?: string) => {
      let frames = NEW_TERMINAL_FOCUS_FRAMES
      const focusNew = () => {
        tab ??= activeTabRef.current
        if (isMobileRef.current || activeTabRef.current !== tab) return
        const now = document.activeElement
        if (now !== from && now !== document.body) return
        const handle = getTerminal()
        if (handle?.term) focusTerminal(handle)
        else if (--frames > 0) requestAnimationFrame(focusNew)
      }
      requestAnimationFrame(focusNew)
    },
    [getTerminal],
  )

  // The workspace a dialog made, until its terminal is given the keys as a
  // new tab's is. That waits for the dialog to close, which gives the focus
  // back to its opener (from), and for the snapshot that lists the workspace:
  // until then the terminal on screen is another one's.
  const madeGroupRef = useRef<{ id: string; from?: Element | null } | null>(
    null,
  )
  const noteMadeGroup = (id: string, isOpen: () => boolean) => {
    if (id && isOpen()) madeGroupRef.current = { id }
  }
  const groupDialogOpen = newGroupOpen || worktreeDialog !== null
  const activeGroupId = activeSession.groupId
  useEffect(() => {
    const made = madeGroupRef.current
    if (!made || groupDialogOpen) return
    if (activeGroupId === made.id) {
      madeGroupRef.current = null
      focusNewTerminal(
        made.from ?? document.activeElement,
        activeTabRef.current,
      )
    } else if (made.from === undefined && !isMobile) {
      made.from = document.activeElement
    } else {
      // Another workspace was shown instead, or the layout is a phone's
      madeGroupRef.current = null
    }
  }, [groupDialogOpen, activeGroupId, isMobile, focusNewTerminal])

  // A tab that was not made is told in a toast, with the reason where the
  // user can act on it (Zellij: no client attached to the session); resolves
  // to whether it was made, or its workspace asked for.
  // On a desktop the new tab's terminal takes the keys, from the + or the
  // form left with the focus.
  const addTab = useCallback(
    async (...args: Parameters<typeof addSession>) => {
      // A form left open while the last workspace closed, too
      if (needsGroup) {
        setNewGroupOpen(true)
        return true
      }
      try {
        if (!(await addSession(...args))) {
          showToast(t('shell.addTabFailed'), 'warning')
          return false
        }
        focusNewTerminal(document.activeElement)
        return true
      } catch (err) {
        showToast(
          t(
            err instanceof RequestError && err.code
              ? errorKey(err.code)
              : 'shell.addTabFailed',
          ),
          'warning',
        )
        return false
      }
    },
    [needsGroup, addSession, focusNewTerminal, showToast, t],
  )

  const startSession = useCallback(() => void addTab(''), [addTab])

  const handleMobileAdd = async (
    name: string,
    icon?: string,
    description?: string,
  ) => {
    if (await addTab(name, icon, description)) setSidebarOpen(false)
  }

  // A link's file or diff, opened in its pane's Files or Changes panel; a
  // focus window shows that panel maximized over the terminal and keeps the
  // file in its address. A path that cannot be one, or one the server does
  // not open, gets one short notice, never the server's reason or the path.
  const [focusFile, setFocusFile] = useState<FocusFile | null>(null)
  const openLinkFile = (link: DeepLink, paneId: string) => {
    if (focus) setFocusFile(null)
    if (link.badFile) {
      showToast(t('shell.link.fileMissing'), 'warning')
      return
    }
    if (!link.file || !link.view) return
    if (focus) {
      setFocusFile({
        view: link.view,
        file: link.file,
        ...(link.staged && { staged: link.staged }),
        ...(link.orig && { orig: link.orig }),
        ...(link.place && { place: link.place }),
      })
      setPanelMaximizedOn(true)
    }
    if (link.view === CHANGES_VIEW_ID) {
      void openChangeFromLink(paneId, {
        path: link.file,
        orig: link.orig,
        staged: !!link.staged,
      }).then((shown) => {
        if (shown === false) showToast(t('shell.link.noChanges'), 'warning')
      })
      return
    }
    // A view-only client never opens a Place
    void followInFiles(
      paneId,
      { path: link.file },
      readOnly ? undefined : link.place,
    ).then((result) => {
      if (result === 'missing' || result === 'failed')
        showToast(t('shell.link.fileMissing'), 'warning')
    })
  }

  // Deep link: opened once the first snapshot is in, and again on each
  // hashchange. It only selects a tab, pane and view.
  const pendingLinkRef = useRef(parseDeepLink(window.location.hash))
  // Opened on a link (a notification's pane): the welcome screen waits for
  // the next visit rather than cover what the link shows
  const [linkedAtStart] = useState(() =>
    openedOnLink(pendingLinkRef.current !== null),
  )
  const [linkRequest, setLinkRequest] = useState(0)
  // The agent overview covers the panes while its address (#/overview) is
  // on: a reload keeps it, Back and Forward go between it and a pane.
  const [overviewOpen, setOverviewOpen] = useState(
    () => parseScreenLink(window.location.hash) === 'overview',
  )
  useEffect(() => {
    // The link navigated to, from the event: the address may already hold
    // another, the pane on screen written back by a render that landed
    // between the navigation and its event. A synthetic event carries none.
    const onHashChange = (e: HashChangeEvent) => {
      const hash = e.newURL ? new URL(e.newURL).hash : window.location.hash
      const overview = parseScreenLink(hash) === 'overview'
      // Kept until a render shows it open: an effect of the render before
      // may still be waiting to run
      if (!overview) overviewComingRef.current = false
      setOverviewOpen(overview)
      if (overview) return
      pendingLinkRef.current = parseDeepLink(hash)
      setLinkRequest((n) => n + 1)
    }
    window.addEventListener('hashchange', onHashChange)
    return () => window.removeEventListener('hashchange', onHashChange)
  }, [])
  const sessionsLoaded = isReady && isServerReachable && sessions.length > 0
  // The address of the pane on screen when a link was opened: what is shown
  // only changes in the next render, so until then the address keeps the
  // link (a reload meanwhile would open the old pane). A pick that showed
  // nothing new (refused, view only, or the tab already on screen) writes
  // the pane on screen back, unless another link took the address since.
  const linkLeftRef = useRef<string | null>(null)
  const settledHashRef = useRef<string | null>(null)
  const [linkSettled, setLinkSettled] = useState(0)
  // biome-ignore lint/correctness/useExhaustiveDependencies: linkRequest re-runs it for a new link
  useEffect(() => {
    const link = pendingLinkRef.current
    if (!link || !sessionsLoaded) return
    pendingLinkRef.current = null
    const target = sessions.find(
      (s) => s.id === link.tab && s.groupId === link.group,
    )
    if (!target) {
      showToast(t('shell.link.noSession'), 'warning')
      return
    }
    // A pane that is gone still opens its tab, with the tab's own pane.
    if (link.pane && !target.panes?.some((p) => p.id === link.pane)) {
      showToast(t('shell.link.noPane'), 'warning')
    }
    const left = currentLinkRef.current
    const hash = window.location.hash
    linkLeftRef.current = left
    void selectSession(target.id, link.pane, link.local).then((shown) => {
      linkLeftRef.current = null
      if (shown && currentLinkRef.current !== left) return
      settledHashRef.current = hash
      setLinkSettled((n) => n + 1)
    })
    const paneId =
      link.pane && target.panes?.some((p) => p.id === link.pane)
        ? link.pane
        : (target.paneId ?? target.id)
    if (link.view) {
      // Kept for the pane too: switching to it restores its saved view.
      savePaneMainView(paneId, link.view)
      // A focus window keeps none: the pane takes it from here once shown
      if (focus) linkViewRef.current = { paneId, view: link.view }
      // Another pane picks it up from there once selected; setting it now
      // would save it for the pane being left.
      if (paneId === viewPaneRef.current) setViewId(link.view)
    }
    openLinkFile(link, paneId)
  }, [linkRequest, sessionsLoaded, sessions, selectSession, showToast])

  // The address bar follows what is on screen, without adding history
  // entries, so copying it gives a link to this very pane.
  // On desktop the Files and Changes views show in the side panel: a focus
  // window's file names the panel's view, while that panel shows.
  const linkView =
    focus && focusFile && sidePanelId === focusFile.view
      ? focusFile.view
      : currentView.id
  const currentLink = activeSession.groupId
    ? formatDeepLink({
        group: activeSession.groupId,
        tab: activeSession.id,
        pane: mux.caps.clientSideSelect ? activeSession.paneId : undefined,
        view: linkView,
        ...(focus && { solo: true as const }),
        ...(focus &&
          focusFile &&
          linkView === focusFile.view && {
            file: focusFile.file,
            staged: focusFile.staged,
            orig: focusFile.orig,
            place: focusFile.place,
          }),
      })
    : null
  const currentLinkRef = useRef(currentLink)
  currentLinkRef.current = currentLink
  // Not while a viewer's history entry is on top: Back would land on an
  // entry of another link and its hashchange would open the old pane. Done
  // once that entry is gone instead.
  const [viewerGone, setViewerGone] = useState(0)
  useEffect(() => {
    // A reload while a viewer was open left its mark on this entry; Forward
    // can land on the entry of a viewer closed since
    dropStaleViewerEntry()
    window.addEventListener('popstate', dropStaleViewerEntry)
    const off = onViewerEntryGone(() => setViewerGone((n) => n + 1))
    return () => {
      window.removeEventListener('popstate', dropStaleViewerEntry)
      off()
    }
  }, [])
  // biome-ignore lint/correctness/useExhaustiveDependencies: viewerGone and linkSettled re-run it once a viewer's entry is gone or a link's pick showed nothing new
  useEffect(() => {
    if (overviewOpen) overviewComingRef.current = false
    if (!sessionsLoaded || !currentLink || pendingLinkRef.current) return
    // The overview's address stays while it shows, or is about to.
    if (overviewOpen || overviewComingRef.current) return
    if (currentLink === linkLeftRef.current) return
    linkLeftRef.current = null
    const settledHash = settledHashRef.current
    settledHashRef.current = null
    if (settledHash !== null && window.location.hash !== settledHash) return
    if (viewerOnTop()) return
    if (window.location.hash !== currentLink) {
      window.history.replaceState(window.history.state, '', currentLink)
    }
  }, [sessionsLoaded, currentLink, viewerGone, linkSettled, overviewOpen])

  // Built from what is on screen, not read from the address bar, which may
  // still hold a link that did not open.
  const shownLink = overviewOpen
    ? formatOverviewLink({ solo: focus })
    : currentLink
  // What is on screen, in a window of its own: offered on a desktop, where
  // a link names it, and not in a focus window (it has Open in main window)
  const shownSoloLink = overviewOpen
    ? formatOverviewLink({ solo: true })
    : soloLink(activeSession, activeSession.paneId, { view: currentView.id })
  const openShownWindow = useMemo(
    () =>
      otherWindows && !focus && shownSoloLink
        ? (e?: OpenWindowEvent) => openLinkWindow(shownSoloLink, !!e?.shiftKey)
        : undefined,
    [otherWindows, focus, shownSoloLink, openLinkWindow],
  )
  // A tab or pane picked in the palette with Mod+Enter
  const openPickWindow = useCallback(
    ({ tabId, paneId }: { tabId: string; paneId?: string }) => {
      const session = sessions.find((s) => s.id === tabId)
      const hash = session && soloLink(session, paneId)
      if (hash) openLinkWindow(hash, false)
    },
    [sessions, soloLink, openLinkWindow],
  )
  // The desktop app's page has a wails:// address, which opens nowhere else:
  // the link there is on the server's web address, while it has one
  const webAddress = useDesktopWebAddress()
  const canCopyLink = !!shownLink && (!isDesktop() || !!webAddress)
  const copyLink = useCallback(async () => {
    const { origin, pathname, search } = window.location
    const page = isDesktop()
      ? `${webAddress}${machineURL(currentMachine())}`
      : `${origin}${pathname}${search}`
    try {
      await writeClipboard(`${page}${shownLink}`)
      showToast(t('shell.link.copied'), 'success')
    } catch {
      showToast(t('shell.link.copyFailed'), 'danger')
    }
  }, [shownLink, webAddress, showToast, t])
  // The page's title: a focus window is named for its file, or its tab, among
  // the others; the main window for its open tab and an agent waiting on you
  // (pageTitle setting), and either for another machine open. A tab whose
  // open pane runs an agent goes by the task the agent named.
  const tabKnown = sessions.some((s) => s.id === activeSession.id)
  const tabTitle =
    agentTitle(
      activeSession.panes?.find((p) => p.id === activeSession.paneId),
    ) ?? tabName(activeSession)
  const titleTarget = focus
    ? overviewOpen
      ? t('shell.focus.overview')
      : focusFile && linkView === focusFile.view
        ? focusFile.file.slice(focusFile.file.lastIndexOf('/') + 1)
        : tabTitle
    : settings.pageTitle
      ? overviewOpen
        ? t('shell.focus.overview')
        : tabKnown
          ? tabTitle
          : undefined
      : undefined
  const title = pageTitle({
    target: titleTarget,
    machine: openMachine?.label,
    waiting: settings.pageTitle && badgeCount(sessions) > 0,
  })
  useEffect(() => {
    document.title = title
    return () => {
      document.title = pageTitle({})
    }
  }, [title])
  // A focus window hands its target (its file too) to the window that opened
  // it, or a new one when that is gone, without solo, then closes.
  // In the desktop app, Go sends its main window there and closes this one.
  const openInMain = useCallback(() => {
    if (isDesktop()) {
      openInMainDesktop(
        machineURL(currentMachine(), mainWindowHash(shownLink)),
      ).then((ok) => {
        if (!ok) showToast(t('shell.windowFailed'), 'danger')
      })
      return
    }
    const url = mainWindowURL(shownLink)
    const main = openerWindow()
    if (main) {
      main.location.href = url
      main.focus()
    } else if (!window.open(url, '_blank')) {
      showToast(t('shell.popupBlocked'), 'warning')
      return
    }
    window.close()
  }, [shownLink, showToast, t])

  // What the desktop app runs for a menu item (Web access), shown until it
  // ended: the CLI it runs takes a second or more before its dialog shows.
  useEffect(() => {
    if (!isDesktop()) return
    let shown = 0
    return onDesktopProgress((phase) => {
      if (phase) {
        shown = showToast(
          t(`shell.desktopProgress.${phase}`),
          'info',
          undefined,
          DESKTOP_PROGRESS_MS,
        )
        return
      }
      const id = shown
      setToast((cur) => (cur?.id === id ? null : cur))
    })
  }, [showToast, t])

  // Closed, it forgets the card: Back to it again opens on the title.
  const [focusWhileOpen, setFocusWhileOpen] = useState(overviewOpen)
  if (focusWhileOpen !== overviewOpen) {
    setFocusWhileOpen(overviewOpen)
    if (!overviewOpen) {
      setOverviewFocus(undefined)
      setOverviewPlanOwner(undefined)
    }
  }
  const openOverview = useCallback(() => {
    setOverviewFocus(undefined)
    setOverviewPlanOwner(undefined)
    showOverview()
  }, [showOverview])
  const openOverviewOn = useCallback(
    (paneId: string) => {
      setOverviewFocus({ paneId })
      showOverview()
    },
    [showOverview],
  )
  const closeOverview = useCallback(() => {
    if (currentLink) {
      window.location.hash = currentLink
      return
    }
    overviewLeftRef.current = null
    // No link names the pane: the address drops the overview's
    setOverviewOpen(false)
    const { pathname, search } = window.location
    window.history.replaceState(window.history.state, '', pathname + search)
  }, [currentLink])
  // Leaves the overview for the pane on screen in place (its entry becomes
  // the pane's), without a hashchange that would restore the view saved in
  // the address.
  const leaveOverview = useCallback(() => {
    overviewLeftRef.current = null
    setOverviewOpen(false)
  }, [])
  // Another tab picked over the overview: it opens again once the pane on
  // screen comes back, as a pane's side panel does
  const leaveOverviewForTab = useCallback(
    (otherTab: boolean) => {
      overviewLeftRef.current = overviewOpen && otherTab ? viewPaneId : null
    },
    [overviewOpen, viewPaneId],
  )
  useEffect(() => {
    if (overviewOpen) overviewReturnRef.current = null
  }, [overviewOpen])
  const overviewPaneRef = useRef(viewPaneId)
  useEffect(() => {
    const left = overviewPaneRef.current
    if (left === viewPaneId) return
    overviewPaneRef.current = viewPaneId
    if (overviewLeftRef.current === left) overviewReturnRef.current = left
    overviewLeftRef.current = null
    if (overviewReturnRef.current !== viewPaneId) return
    overviewReturnRef.current = null
    showOverview()
  }, [viewPaneId, showOverview])
  // A card opens its pane, on the Chat view or the terminal, as a link does.
  const openFromOverview = useCallback(
    (session: Session, pane: SessionPane, view: 'chat' | 'terminal') => {
      // Kept for the pane before it shows: a link leaves the terminal out
      // (the default), and a pane left on its Chat view would come back on
      // it rather than on the terminal asked for
      savePaneMainView(pane.id, view)
      leaveOverviewForTab(pane.id !== viewPaneRef.current)
      if (pane.id === viewPaneRef.current) setViewId(view)
      if (!session.groupId) {
        // No link names it: picked in place
        setOverviewOpen(false)
        setViewId(view)
        void selectSession(session.id, pane.id)
        return
      }
      window.location.hash = formatDeepLink({
        group: session.groupId,
        tab: session.id,
        pane: pane.id,
        view,
        ...(focus && { solo: true as const }),
      })
    },
    [selectSession, focus, leaveOverviewForTab],
  )
  const overviewOpensChat = useCallback(
    (pane: SessionPane) => !!mux.caps.agentChat && chatAgent(pane.agentName),
    [mux.caps.agentChat],
  )
  // The compact sidebar's Agents: a row opens its pane as a card does
  const openAgentFromSidebar = useCallback(
    (session: Session, pane: SessionPane) =>
      openFromOverview(
        session,
        pane,
        overviewOpensChat(pane) ? 'chat' : 'terminal',
      ),
    [openFromOverview, overviewOpensChat],
  )
  const overviewCanAnswer = useCallback(
    (pane: SessionPane) =>
      !!mux.caps.agentChat && chatInputAgent(pane.agentName),
    [mux.caps.agentChat],
  )
  const chatOffered = switcherViews.some((v) => v.id === CHAT_VIEW_ID)
  const startFromOverview = useCallback(() => {
    leaveOverview()
    setViewId(CHAT_VIEW_ID)
  }, [leaveOverview])
  // A view or side panel picked in the header shows at once.
  const changeView = useCallback(
    (id: string) => {
      leaveOverview()
      setViewId(id)
    },
    [leaveOverview],
  )
  const togglePanel = useCallback(
    (id: string | null) => {
      leaveOverview()
      setSidePanelId(id)
    },
    [leaveOverview],
  )
  // Esc leaves the overview, unless a dialog or menu takes it.
  useEffect(() => {
    if (!overviewOpen) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return
      const target = e.target as Element | null
      if (
        target?.closest?.(
          'dialog,[role="dialog"],[role="menu"],[role="listbox"]',
        )
      )
        return
      // Focus is on the page once the control that had it was disabled (a
      // switch while it saves): the open dialog still takes the key
      if (document.querySelector('dialog[open]')) return
      closeOverview()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [overviewOpen, closeOverview])
  // Picking a session anywhere leaves the overview for it; coming back to
  // the pane it was left on opens it again.
  const selectFromList = useCallback(
    (id: string) => {
      leaveOverviewForTab(id !== activeSession.id)
      setOverviewOpen(false)
      return selectSession(id)
    },
    [selectSession, leaveOverviewForTab, activeSession.id],
  )

  // The tab last shown in each group on this device (kept in memory only):
  // a workspace picked in the compact sidebar opens on it again
  const lastTabByGroup = useRef(new Map<string, string>())
  useEffect(() => {
    if (activeSession.groupId)
      lastTabByGroup.current.set(activeSession.groupId, activeSession.id)
  }, [activeSession.groupId, activeSession.id])
  const selectGroup = useCallback(
    (groupId: string) => {
      const id = pickGroupTab(
        sessions.filter((s) => s.groupId === groupId).map((s) => s.id),
        lastTabByGroup.current.get(groupId),
        activeTabByGroup.get(groupId),
      )
      if (id) void selectFromList(id)
    },
    [sessions, activeTabByGroup, selectFromList],
  )

  // The welcome screen's waiting agent, or the desktop app's next one: its
  // pane, in the terminal
  const openWaitingPane = useCallback(
    (agent: PaneTarget) => {
      const session = sessions.find((s) => s.id === agent.sessionId)
      const pane = session?.panes?.find((p) => p.id === agent.paneId)
      if (session && pane) openFromOverview(session, pane, 'terminal')
      else void selectFromList(agent.sessionId)
    },
    [sessions, openFromOverview, selectFromList],
  )
  // The desktop app's global shortcut: the next agent of this Termote that
  // waits, never in a hidden workspace
  useDesktopNextWaiting({
    enabled: isDesktop(),
    machine: !!currentMachine(),
    sessions,
    groups,
    activePaneId: activeSession.paneId,
    hiddenIds: hidden.hiddenIds,
    refresh: refreshSessions,
    open: openWaitingPane,
    onNone: () => showToast(t('desktop.nextWaiting.none')),
  })
  // The desktop app's reply that a done notification could not send: put
  // after the draft of its pane's Chat composer, never sent
  useDesktopHeldReply({
    enabled: isDesktop(),
    paneId: activeSession.paneId,
    chat: currentView.id === CHAT_VIEW_ID,
  })

  const [paletteMode, setPaletteMode] = useState<PaletteMode | null>(null)
  // The tour shows the terminal's parts: nothing covers them, and the
  // terminal is on screen
  const startTour = useCallback(() => {
    setSettingsOpen(false)
    setSidebarOpen(false)
    setHelpOpen(false)
    setAboutOpen(false)
    setPaletteMode(null)
    changeView(TERMINAL_VIEW_ID)
    setTourSteps(
      isMobile ? MOBILE_STEPS : desktopSteps(settings.toolbarPosition),
    )
  }, [changeView, isMobile, settings.toolbarPosition])
  const endTour = useCallback(() => setTourSteps(null), [])
  const groupTabs = sessions.filter((s) => s.groupId === activeSession.groupId)
  const tabIndex = groupTabs.findIndex((s) => s.id === activeSession.id)
  const previousTab = groupTabs[tabIndex - 1]?.id
  const nextTab = tabIndex < 0 ? undefined : groupTabs[tabIndex + 1]?.id
  const filesPanelOpen = sidePanelId === FILES_VIEW_ID
  const searchPaneId = activeSession.paneId
  // The pane's agent has a Chat message box this device can type in
  const composerOffered =
    !readOnly &&
    !!activeSession.hasAgent &&
    chatInputAgent(activeSession.agentName) &&
    switcherViews.some((v) => v.id === CHAT_VIEW_ID)
  const commands = useMemo(
    () =>
      buildAppCommands({
        apple: isApplePlatform(),
        readOnly,
        focus,
        viewIds: switcherViews.map((v) => v.id),
        tasksHidden: tasksHidden && !!mux.caps.tasks,
        panelIds: searchPaneId ? panelViews.map((v) => v.id) : [],
        sidePanelId: sidePanelView ? sidePanelId : null,
        startOffered: startOffered(viewContext),
        historyOffered: !!mux.caps.files && !!searchPaneId,
        openHistory: () => searchPaneId && openHistory(searchPaneId),
        hasAgent: !!activeSession.hasAgent,
        devices: !!mux.caps.devices && !readOnly,
        machines: ['', ...listedMachines.map((m) => m.id)],
        machine: currentMachine(),
        switchMachine,
        canFullscreen,
        previousTab,
        nextTab,
        previousPane,
        nextPane,
        selectPane: (id) => {
          pickPane(id)
          requestAnimationFrame(() => focusTerminal(getTerminal()))
        },
        paneLayout: !!mux.caps.paneLayout && !activeSession.unlabeled,
        paneArrange,
        paneStream: !!mux.caps.paneStream && !layoutShown,
        canSwapNext,
        desktop: !isMobile,
        splitPane: (d) => runPaneAction(() => splitPane(d)),
        zoomPane: () => runPaneAction(() => zoomPane(shownZoomed)),
        swapNextPane: () => runPaneAction(() => swapPane('next')),
        resizePane: (d) => runPaneAction(() => resizePane(d, RESIZE_STEP)),
        openPalette: setPaletteMode,
        changeView,
        showTerminal: () => {
          changeView(TERMINAL_VIEW_ID)
          focusTerminal(getTerminal())
        },
        showChat: () => {
          changeView(CHAT_VIEW_ID)
          if (composerOffered) requestDraftInsert(searchPaneId as string)
        },
        togglePanel,
        openOverview,
        searchContent: () => {
          if (!filesPanelOpen) togglePanel(FILES_VIEW_ID)
          // Offered only with a pane (panelIds is empty without one)
          requestFilesFocus(searchPaneId as string, 'search')
        },
        newTab: startSession,
        selectTab: (id) => void selectFromList(id),
        openSettings,
        openHelp: () => setHelpOpen(true),
        openAbout: () => setAboutOpen(true),
        toggleSidebar: toggleSidebarCollapsed,
        toggleFullscreen,
        openWindow: openShownWindow,
        fontIncrease: increase,
        fontDecrease: decrease,
        setTheme,
        selectText: () => {
          changeView(TERMINAL_VIEW_ID)
          openSelectText()
        },
        openCommandHistory: () => {
          changeView(TERMINAL_VIEW_ID)
          setHistoryOpen(true)
        },
        attachImage: uploadsOn ? handleAttachImage : undefined,
        openIme: () => {
          changeView(TERMINAL_VIEW_ID)
          setImeMode(true)
        },
        tmuxCopy: copyModeSupported
          ? () => {
              changeView(TERMINAL_VIEW_ID)
              handleTmuxCopy()
              focusTerminal(getTerminal())
            }
          : undefined,
      }),
    [
      readOnly,
      focus,
      switcherViews,
      tasksHidden,
      mux.caps.tasks,
      panelViews,
      searchPaneId,
      sidePanelView,
      sidePanelId,
      viewContext,
      activeSession.hasAgent,
      mux.caps.devices,
      canFullscreen,
      listedMachines,
      previousTab,
      nextTab,
      previousPane,
      nextPane,
      pickPane,
      mux.caps.paneLayout,
      activeSession.unlabeled,
      paneArrange,
      mux.caps.paneStream,
      layoutShown,
      shownZoomed,
      canSwapNext,
      isMobile,
      runPaneAction,
      splitPane,
      zoomPane,
      swapPane,
      resizePane,
      changeView,
      getTerminal,
      composerOffered,
      togglePanel,
      openOverview,
      filesPanelOpen,
      startSession,
      selectFromList,
      toggleSidebarCollapsed,
      toggleFullscreen,
      openShownWindow,
      increase,
      decrease,
      setTheme,
      openSettings,
      mux.caps.files,
      openHistory,
      openSelectText,
      uploadsOn,
      handleAttachImage,
      copyModeSupported,
      handleTmuxCopy,
    ],
  )
  useShortcutDispatcher(commands, desktop)
  // ? lists every key, in the guide's Shortcuts tab
  useHelpKey(() => {
    setHelpTab('shortcuts')
    setHelpOpen(true)
  })
  const openShortcutSettings = () => {
    setHelpOpen(false)
    setHelpTab(undefined)
    openSettings('shortcuts')
  }
  const keymap = useKeymap(commands)
  const paletteKey = keymap.byId['palette.commands']?.key
  const quickOpenKey = keymap.byId['palette.quickOpen']?.key
  const fullscreenKey = keymap.byId['app.fullscreen']?.key
  // Fullscreen as the header's menu and the right bar offer it
  const fullscreenKeyShown =
    fullscreenKey && formatChord(fullscreenKey, isApplePlatform())
  const fullscreenToggle = canFullscreen ? toggleFullscreen : undefined
  // The palette's keys, as the welcome screen and the tour show them
  const paletteKeys = {
    commands: paletteKey && formatChord(paletteKey, isApplePlatform()),
    files: quickOpenKey && formatChord(quickOpenKey, isApplePlatform()),
  }
  // Run once the palette is gone: the focus a command moves is not taken
  // back by the closing dialog
  const afterPalette = useRef<(() => void) | null>(null)
  const runFromPalette = useCallback((fn: () => void) => {
    afterPalette.current = fn
    setPaletteMode(null)
  }, [])
  const closePalette = useCallback(() => setPaletteMode(null), [])
  useEffect(() => {
    if (paletteMode) return
    const fn = afterPalette.current
    afterPalette.current = null
    fn?.()
  }, [paletteMode])
  // Its chunk is fetched while the desktop is idle, so the first open has
  // no wait during which keys would still go to the terminal
  useEffect(() => {
    if (!desktop) return
    // A failure is shown when the palette opens, not here
    const preload = () => void Promise.allSettled([loadCommandPalette()])
    if (typeof window.requestIdleCallback === 'function') {
      const id = window.requestIdleCallback(preload)
      return () => window.cancelIdleCallback(id)
    }
    const timer = setTimeout(preload, PALETTE_PRELOAD_MS)
    return () => clearTimeout(timer)
  }, [desktop])
  const showFilesPanel = useCallback(() => {
    if (!filesPanelOpen) togglePanel(FILES_VIEW_ID)
  }, [filesPanelOpen, togglePanel])

  // Desktop, with the toolbar on the right: the views, panels, Pane menu,
  // fullscreen and palette are on a bar down the right edge
  const rail = !isMobile && settings.toolbarPosition === 'right'
  // The Pane menu, in the header or on that bar
  const paneMenu = (paneLayoutOn || paneRenameOn) && !overviewOpen && (
    <PaneLayoutMenu
      side={rail ? 'left' : undefined}
      layout={paneLayoutOn}
      desktop={!isMobile}
      // Zoom, swap and resize change what the page shows only
      // where it shows the tab's layout
      arrange={paneArrange && (!mux.caps.paneStream || layoutShown)}
      canSwapNext={canSwapNext}
      canClose={shownPanes.length > 1}
      onSplit={(d) => runPaneAction(() => splitPane(d))}
      onZoom={() => runPaneAction(() => zoomPane(shownZoomed))}
      onSwapNext={() => runPaneAction(() => swapPane('next'))}
      onResize={(d) => runPaneAction(() => resizePane(d, RESIZE_STEP))}
      // Offered with two panes or more, one of them shown
      onClose={() => setPendingPaneId(activeSession.paneId as string)}
      onRename={
        paneRenameOn && activeSession.paneId
          ? () => setRenamingPaneId(activeSession.paneId as string)
          : undefined
      }
    />
  )

  // Settings' Run in a new tab: this server's own update typed into a new
  // tab of the open pane's group, then that tab shown. Only on this server
  // (a machine's update is its own), for a full client, an install that
  // updates itself and a backend that runs tasks. The desktop app updates it
  // itself, in the background, never in a tab: it asks first (its native
  // dialog), and, when it updates itself too, follows the server to its new
  // version; its bar shows how it goes.
  const updatePaneId = activeSession.paneId
  const install = appUpdate.server?.install
  const canTask = !!(mux.caps.tasks && updatePaneId)
  const updateInApp = isDesktop()
  // The app's dialog answered: Settings closes on the bar
  const askDesktopUpdate = async (): Promise<string | undefined> => {
    const answer = await askAppUpdate()
    if (!answer) return appRefused()
    if (answer.started || answer.ready) {
      setSettingsOpen(false)
      desktopUpdate.kick()
    }
    return undefined
  }
  const appRefused = () =>
    t('settings.updates.runFailed', {
      message: t('settings.updates.appRefused'),
    })
  // An update's tab opened (or one already running): Settings closes on it
  const showUpdateTab = (
    tabId: string | undefined,
    paneId: string | undefined,
    message: string,
  ) => {
    setSettingsOpen(false)
    if (tabId) setUpdateTab({ tabId, paneId: paneId || undefined })
    void refreshSessions()
    notify(message, { variant: 'success' })
  }
  const updatable =
    !readOnly &&
    !currentMachine() &&
    (install === 'release' || install === 'homebrew')
  // The desktop app's updater, else the task in a new tab of the pane
  const runUpdate = !updatable
    ? undefined
    : updateInApp
      ? askDesktopUpdate
      : canTask
        ? async (): Promise<string | undefined> => {
            let tabId: string | undefined
            let paneId: string | undefined
            let message: string
            try {
              ;({ tabId, paneId } = await runTermoteUpdate(updatePaneId))
              message = t('settings.updates.runStarted', {
                name: 'task:termote:update',
              })
            } catch (err) {
              // The update already runs: its tab, as a new one would be
              const running =
                err instanceof RequestError && err.code === 'task_running'
              if (!running || !(err instanceof RequestError))
                // Said in Settings, over which a toast would not show
                return t('settings.updates.runFailed', {
                  message:
                    err instanceof RequestError
                      ? serverErrorText(err, t)
                      : t('tasks.runFailed'),
                })
              tabId = err.tabId
              message = t('settings.updates.runAlready')
            }
            showUpdateTab(tabId, paneId, message)
            return undefined
          }
        : undefined

  // Settings' update of the open machine: that machine's own update task,
  // through this server's proxy, in a new tab of the open pane's group
  // there (the machine builds the line from its install). A full client
  // where the machine's backend runs tasks; never the desktop app's updater.
  const machineLabel = openMachine?.label || currentMachine()
  // Read far below, by the overview's jobs and Settings
  const openMachineInfo: OpenMachine = {
    caps: mux.caps,
    capsLoaded,
    label: machineLabel,
    openUpdates: () => openSettings('about'),
  }
  const runMachineUpdate =
    !readOnly && currentMachine() && canTask
      ? async (): Promise<string | undefined> => {
          let tabId: string | undefined
          let paneId: string | undefined
          let message: string
          try {
            ;({ tabId, paneId } = await runTermoteUpdate(updatePaneId))
            message = t('settings.updates.machineRunStarted', {
              label: machineLabel,
              name: 'task:termote:update',
            })
          } catch (err) {
            if (!(err instanceof RequestError && err.code === 'task_running'))
              return t('settings.updates.runFailed', {
                message:
                  err instanceof RequestError
                    ? serverErrorText(err, t)
                    : t('tasks.runFailed'),
              })
            tabId = err.tabId
            message = t('settings.updates.runAlready')
          }
          showUpdateTab(tabId, paneId, message)
          return undefined
        }
      : undefined

  // Settings' terminal backend, this server's or the open machine's: read by
  // a full client, and its update run like Termote's in a new tab where a tab
  // runs tasks. A shell the task cannot type into leaves the command shown
  // above the button to run by hand (on a machine none is shown): the desktop
  // app has no updater of its own for a backend.
  const backendUpdate =
    !readOnly && mux.caps.muxUpdate
      ? {
          onRun:
            mux.caps.tasks && updatePaneId
              ? async (name: string): Promise<string | undefined> => {
                  let tabId: string | undefined
                  let paneId: string | undefined
                  let message: string
                  try {
                    ;({ tabId, paneId } = await runMuxUpdate(updatePaneId))
                    const started = { name, tab: 'task:termote:mux-update' }
                    message = currentMachine()
                      ? t('settings.backend.machineRunStarted', {
                          ...started,
                          label: machineLabel,
                        })
                      : t('settings.backend.runStarted', started)
                  } catch (err) {
                    if (
                      err instanceof RequestError &&
                      APP_UPDATE_CODES.has(err.code)
                    )
                      return currentMachine()
                        ? t('settings.backend.machineShellCannot', {
                            label: machineLabel,
                          })
                        : t('settings.backend.shellCannot')
                    // An update (the backend's or Termote's) already runs:
                    // its tab
                    if (
                      !(
                        err instanceof RequestError &&
                        err.code === 'task_running'
                      )
                    )
                      return t('settings.updates.runFailed', {
                        message:
                          err instanceof RequestError
                            ? serverErrorText(err, t)
                            : t('tasks.runFailed'),
                      })
                    tabId = err.tabId
                    message = t('settings.updates.runAlready')
                  }
                  setSettingsOpen(false)
                  if (tabId)
                    setUpdateTab({ tabId, paneId: paneId || undefined })
                  void refreshSessions()
                  notify(message, { variant: 'success' })
                  return undefined
                }
              : undefined,
        }
      : undefined

  return (
    <div
      // A size container: the history list caps its height at a share of
      // the app's (cqh), which follows the keyboard, unlike vh
      className="flex flex-col overflow-hidden bg-bg font-ui text-fg [container-type:size]"
      // The app frame the UI debug mode measures
      data-app-frame=""
      // With the keyboard open the app takes the visible height itself:
      // iOS can shrink 100dvh before innerHeight, and subtracting the
      // keyboard from an already shrunk 100dvh left the app near 0px tall.
      // It also follows the visible part down when iOS pans it to a focused
      // field (the history search), or the header went off the top and a
      // blank band sat between the toolbar and the keyboard.
      style={{
        height:
          keyboardHeight > 0 ? `${viewportHeight}px` : 'var(--app-height)',
        transform:
          viewportOffsetTop > 0
            ? `translateY(${viewportOffsetTop}px)`
            : undefined,
      }}
    >
      <div className="flex flex-1 min-h-0">
        {/* Desktop sidebar; a focus window has none */}
        {!isMobile && !focus && (
          <SessionSidebar
            machines={machinesSection}
            sessions={sessions}
            groups={groups}
            activeId={activeSession.id}
            onSelect={selectFromList}
            onAdd={readOnly ? undefined : addTab}
            onAddFirst={addFirst}
            onRemove={readOnly ? undefined : requestRemove}
            onUpdate={readOnly ? undefined : updateSession}
            renameTab={mux.caps.renameTab !== false}
            isCollapsed={sidebarCollapsed}
            onToggleCollapse={toggleSidebarCollapsed}
            hidden={panelFullWindow}
            width={settings.sidebarWidth}
            onWidthChange={setSidebarWidth}
            onResizingChange={setSidebarResizing}
            overviewOpen={overviewOpen}
            onOpenOverview={openOverview}
            filter={settings.sidebarFilter}
            onFilterChange={(f) => updateSetting('sidebarFilter', f)}
            sortBlockedFirst={settings.sortBlockedFirst}
            groupActions={groupActions}
            hideActions={hideActions}
            reorder={reorder}
            layout={compactSidebar ? 'compact' : 'detailed'}
            onSelectGroup={selectGroup}
            onOpenAgent={openAgentFromSidebar}
            onOpenOrchestrator={openOverviewPlanFor}
            activePaneId={activeSession.paneId}
            clockOffset={clockOffset}
            footer={
              <>
                <PlanLimitsChip
                  variant="full"
                  pollInterval={settings.pollInterval * 1000}
                />
                <UpdateProgressBar variant="full" update={desktopUpdate} />
              </>
            }
            railFooter={
              <>
                <PlanLimitsChip
                  variant="rail"
                  pollInterval={settings.pollInterval * 1000}
                />
                <UpdateProgressBar variant="rail" update={desktopUpdate} />
              </>
            }
          />
        )}

        {/* Mobile sessions sheet, opened from the session chip */}
        {isMobile && !focus && (
          <SessionSidebar
            machines={machinesSection}
            sessions={sessions}
            groups={groups}
            activeId={activeSession.id}
            onSelect={handleMobileSelect}
            onAdd={readOnly ? undefined : handleMobileAdd}
            onAddFirst={addFirst}
            onRemove={readOnly ? undefined : requestRemove}
            onUpdate={readOnly ? undefined : updateSession}
            renameTab={mux.caps.renameTab !== false}
            isOpen={sidebarOpen}
            onClose={() => setSidebarOpen(false)}
            isMobile
            filter={settings.sidebarFilter}
            onFilterChange={(f) => updateSetting('sidebarFilter', f)}
            sortBlockedFirst={settings.sortBlockedFirst}
            groupActions={groupActions}
            hideActions={hideActions}
            reorder={reorder}
          />
        )}

        <main className="flex-1 flex flex-col min-w-0">
          {/* The full-window panel and the right bar would reach under the
              window controls when the title bar is folded into the page
              (wco:): this row keeps them clear and drags the window */}
          {panelFullWindow && (
            <div
              data-titlebar
              aria-hidden="true"
              className="hidden shrink-0 bg-surface ui-terminal:bg-bg wco:block wco:h-(--titlebar-height)"
            />
          )}
          <AppHeader
            isMobile={isMobile}
            hidden={panelFullWindow}
            session={activeSession}
            groupSessions={groupSessions}
            groupName={groupName}
            blockedElsewhere={blockedElsewhere}
            showBrand={focus || sidebarCollapsed}
            leftEdge={focus ? 'window' : sidebarCollapsed ? 'rail' : undefined}
            showSessionTabs={
              !focus && (settings.showSessionTabs || compactSidebar)
            }
            canRemoveTab={!readOnly && sessions.length > 1}
            onSelectTab={selectFromList}
            onAddTab={
              readOnly || focus
                ? undefined
                : (name?: string, icon?: string) =>
                    // Without a name: into the tab group of the tab on
                    // screen (the form says the group itself) where tabs
                    // are grouped, named by the backend or numbered
                    // (newTabName)
                    addTab(
                      name ??
                        (settings.tabGroups
                          ? tabGroupNewName(activeSession.name, '')
                          : ''),
                      icon,
                    )
            }
            tabGroups={settings.tabGroups}
            tabGroupsLayout={settings.tabGroupsLayout}
            tabGroupsSort={settings.tabGroupsSort}
            onAddTabFirst={addFirst}
            addTabAsksName={compactSidebar}
            onUpdateTab={readOnly ? undefined : updateSession}
            renameTab={mux.caps.renameTab !== false}
            onRemoveTab={requestRemove}
            onMoveTab={reorder?.tabs ? reorder.onMoveTab : undefined}
            movingTab={moving}
            connectionState={connectionState}
            onRetry={() => terminalRef.current?.reconnect()}
            sessionsOpen={sidebarOpen}
            onOpenSessions={() => setSidebarOpen(true)}
            fontSize={fontSize}
            // The font size only applies to the terminal
            showFontSize={isTerminalView && !layoutShown}
            onDecreaseFont={decrease}
            onIncreaseFont={increase}
            isFullscreen={isFullscreen}
            onToggleFullscreen={fullscreenToggle}
            views={switcherViews}
            viewId={currentView.id}
            onViewChange={changeView}
            onOpenOverview={focus ? undefined : openOverview}
            hiddenGroupIds={shownIds}
            onOpenInMain={focus ? openInMain : undefined}
            paneMenu={rail ? undefined : paneMenu}
            toolbar={rail ? 'right' : 'header'}
            hostChip={
              // A phone has them all behind one button (usageChip)
              isMobile ? undefined : (
                <HeaderHostChip
                  enabled={settings.showHostChip}
                  isMobile={isMobile}
                  crowded={
                    settings.showUsageChip &&
                    !!activeSession.hasAgent &&
                    !!activeSession.paneId
                  }
                />
              )
            }
            usageChip={
              isMobile ? (
                <>
                  {/* A narrow window has no sidebar: the update shows here */}
                  <UpdateProgressBar variant="header" update={desktopUpdate} />
                  <HeaderStatusMenu
                    paneId={activeSession.paneId}
                    hasAgent={activeSession.hasAgent}
                    pollInterval={settings.pollInterval * 1000}
                    onOpenPane={openOverviewOn}
                  />
                </>
              ) : (
                <>
                  {/* Without a sidebar (a focus window) the plan limits and
                    the update sit here */}
                  {focus && (
                    <PlanLimitsChip
                      variant="header"
                      pollInterval={settings.pollInterval * 1000}
                    />
                  )}
                  {focus && (
                    <UpdateProgressBar
                      variant="header"
                      update={desktopUpdate}
                    />
                  )}
                  <HeaderUsageChip
                    paneId={activeSession.paneId}
                    hasAgent={activeSession.hasAgent}
                    enabled={settings.showUsageChip}
                    pollInterval={settings.pollInterval * 1000}
                    isMobile={isMobile}
                    onOpen={openOverviewOn}
                  />
                </>
              )
            }
            viewPanelId={viewPanelId}
            panelViews={panelViews}
            sidePanelId={sidePanelView ? sidePanelId : null}
            onTogglePanel={togglePanel}
            onOpenPalette={
              desktop ? () => setPaletteMode('commands') : undefined
            }
            paletteKey={paletteKeys.commands}
            fullscreenKey={fullscreenKeyShown}
            menu={{
              onOpenAbout: () => setAboutOpen(true),
              onOpenHelp: () => setHelpOpen(true),
              onOpenSettings: () => {
                setSettingsGroup(undefined)
                setSettingsOpen(true)
              },
              onCopyLink: canCopyLink ? copyLink : undefined,
              onOpenWindow: openShownWindow,
              // The desktop app pairs itself again in one press, so its
              // sign-out lives in Settings > Devices & sign-in, not a click away here
              onLogout:
                mux.caps.auth && !isDesktop() ? handleLogout : undefined,
              onLogoutClear:
                mux.caps.auth && !isDesktop() ? handleLogoutClear : undefined,
              updateVersion: notifyUpdate ? updateVersion : null,
              onOpenUpdates: openUpdates,
            }}
          />
          {/* Mounted before the banner, so the news is announced */}
          <div role="status" className="shrink-0">
            {appUpdate.stale && (
              <Banner
                live={false}
                action={
                  <Button
                    variant="primary"
                    size="sm"
                    disabled={appUpdate.reloading}
                    onClick={() => reloadToNewVersion()}
                  >
                    {appUpdate.reloading
                      ? t('shell.update.reloading')
                      : t('shell.update.reload')}
                  </Button>
                }
              >
                {appUpdate.server &&
                appUpdate.server.version !== APP_INFO.version
                  ? t('shell.update.readyVersion', {
                      version: appUpdate.server.version,
                    })
                  : t('shell.update.ready')}
              </Banner>
            )}
          </div>
          {/* A new version brings its own catalog: that banner alone then */}
          <CatalogNotice hidden={appUpdate.stale} />
          {settings.language === 'vi' && !settings.languageNoticeSeen && (
            <LanguageNotice
              onEnglish={() => updateSetting('language', 'en')}
              onDismiss={() => updateSetting('languageNoticeSeen', true)}
            />
          )}
          {proposal.proposal && proposalCount > 0 && (
            <SettingsProposalBar
              count={proposalCount}
              onView={() =>
                proposal.proposal &&
                settingsReview.open(
                  proposal.proposal.values,
                  proposal.proposal.id,
                )
              }
              onDismiss={() =>
                proposal.proposal && proposal.markSeen(proposal.proposal.id)
              }
            />
          )}
          {setupProposal.proposal && (
            <WorktreeSetupProposalBar
              repoName={setupProposal.proposal.repoName}
              machine={machineLabel}
              onView={() => setReviewingSetup(setupProposal.proposal)}
              onDismiss={() =>
                setupProposal.proposal && dismissSetup(setupProposal.proposal)
              }
            />
          )}
          {reviewingSetup && (
            <WorktreeSetupDiffDialog
              proposal={reviewingSetup}
              machine={machineLabel}
              replaced={
                setupProposal.latestId === reviewingSetup.id
                  ? undefined
                  : setupProposal.latestId === undefined
                    ? 'gone'
                    : 'newer'
              }
              onClose={() => setReviewingSetup(null)}
              onApplied={() => {
                setupProposal.markSeen(reviewingSetup.id)
                setReviewingSetup(null)
                showToast(t('worktree.proposal.applied'), 'success')
              }}
              onDismissed={(id) => {
                setupProposal.markSeen(id)
                setReviewingSetup(null)
              }}
            />
          )}
          <SettingsDiffDialog
            isOpen={reviewing !== null}
            title={t('settings.diff.titleProposal')}
            rows={reviewing?.rows ?? []}
            stale={
              !reviewing || proposal.latestId === reviewing.id
                ? undefined
                : proposal.latestId === undefined
                  ? 'gone'
                  : 'newer'
            }
            notice={reviewing?.notice}
            onApply={applyProposal}
            onCancel={settingsReview.close}
          />
          <LanNetworkBanner
            lan={lanNetwork}
            machine={machineLabel}
            onRefresh={refreshLan}
            onNotice={showToast}
          />
          {!settings.hasSeenLocalhostNotice && (
            <LocalhostNotice
              onDismiss={() => updateSetting('hasSeenLocalhostNotice', true)}
            />
          )}
          {readOnly &&
            (viewStreamOff ? (
              <Banner variant="warning">{t('shell.viewOnly.oldTmux')}</Banner>
            ) : (
              <Banner>{t('shell.viewOnly.banner')}</Banner>
            ))}
          {/* Split tab: pick the pane to stream (Herdr, Zellij) or to focus
              (tmux, where picking is a write: a view-only device watches) */}
          {activeSession.panes &&
            !overviewOpen &&
            !focus &&
            !panelFullWindow && (
              <PaneStrip
                panes={activeSession.panes}
                activePaneId={activeSession.paneId}
                onSelect={
                  mux.caps.clientSideSelect || !readOnly ? pickPane : undefined
                }
                onClose={readOnly ? undefined : setPendingPaneId}
                onOpenOrchestrator={openOverviewPlanFor}
                hiddenGroupIds={shownIds}
              />
            )}
          {/* The views and side panel, with the right bar beside them (not
              inside the isolate: a maximized panel leaves the bar in reach,
              and the bar's Pane menu is not cut off) */}
          <div className="flex min-h-0 flex-1">
            {/* isolate: the maximized side panel stays under the header's menus */}
            <div className="relative isolate flex min-h-0 min-w-0 flex-1">
              {/* On the views' left edge, halfway down: over the terminal's
                  text, never over the header, the pane strip or the right bar */}
              {uiDebug.until > 0 && (
                <UiDebugMark
                  until={uiDebug.until}
                  onExtend={uiDebug.turnOn}
                  onTurnOff={uiDebug.turnOff}
                />
              )}
              {/* The view's column: the input area sits under the view only, so
                the sidebar and the side panel run the full height. */}
              <div className="flex min-w-0 flex-1 flex-col">
                {/* The terminal fits the space left above the toolbar, so an open
                  keyboard shrinks it rather than hiding its bottom rows. */}
                <div
                  // Under the maximized side panel or the overview nothing here
                  // takes focus
                  inert={overviewOpen || panelMaximized}
                  className="relative min-h-0 flex-1 bg-term"
                >
                  {/* Another view covers the terminal instead of unmounting or
                    hiding it: it keeps its stream and its size (a display:none
                    terminal would resize the tmux window to nothing). */}
                  <div
                    id={viewPanelId(TERMINAL_VIEW_ID)}
                    role={panelRole}
                    // inert: a covered terminal must not keep keyboard focus
                    inert={!isTerminalView}
                    className={`relative h-full ${isTerminalView ? '' : 'invisible'}`}
                    onContextMenu={(e) => e.preventDefault()}
                  >
                    {/* isolate: xterm.js's own layers keep their z-index in
                      here (the WebGL renderer's link layer is z-index 2 and
                      takes touches), under the gesture overlay below */}
                    <div
                      {...terminalDrop.props}
                      className={`isolate h-full ${terminalDrop.over ? 'file-drop-target-active' : ''}`}
                    >
                      <TerminalStack
                        terminalRef={terminalRef}
                        panes={activeSession.panes ?? []}
                        activePaneId={activeSession.paneId}
                        layout={tabLayout}
                        layoutWanted={layoutWanted}
                        // herdr-core while Termote keeps the layout: each pane
                        // of the layout view sizes its terminal to its box
                        drivePanes={mux.backend === 'hc' && paneArrange}
                        perPane={panesOneByOne}
                        agentPaste={paneStream || isZellij}
                        onSelect={
                          mux.caps.clientSideSelect || !readOnly
                            ? pickPane
                            : undefined
                        }
                        onLayoutShownChange={setLayoutShown}
                        onLayoutSignal={refreshLayout}
                        view={{
                          // No stream at all where the server would refuse it, nor
                          // while a focus window's file covers the terminal
                          paneId:
                            viewStreamOff || streamOff
                              ? undefined
                              : activeSession.paneId,
                          backend: mux.backend,
                          followPane: mux.caps.clientSideSelect,
                          // tmux attaches a whole session: another session needs
                          // another stream.
                          streamKey: mux.caps.clientSideSelect
                            ? undefined
                            : activeSession.groupId,
                          paneSeen: mux.caps.clientSideSelect
                            ? undefined
                            : paneSeen,
                          copyModeSupported: copyModeSupported,
                          // A view-only device never moves the backend's view of
                          // the pane (Herdr scrolls it for every client)
                          serverScroll: !!mux.caps.scroll && !readOnly,
                          altScroll: !!mux.caps.altScroll && !readOnly,
                          bracketedPaste:
                            (paneStream || isZellij) &&
                            !!activeSession.hasAgent,
                          fontSize: fontSize,
                          fontFamily: settings.terminalFont,
                          gpuRenderer: settings.gpuRenderer,
                          theme: resolvedTheme,
                          uiStyle: settings.uiStyle,
                          uiAccent: settings.uiAccent,
                          palette: activeTheme?.terminal,
                          disableContextMenu: settings.disableContextMenu,
                          copyOnSelect: settings.copyOnSelect,
                          onCopy: onTerminalCopy,
                          onDragReported: onTerminalDragReported,
                          readOnly: readOnly,
                          spareToken: spareAllowed(
                            mux.caps.role,
                            capsLoaded,
                            readOnly,
                          ),
                          // Only while the terminal shows: under another view the
                          // pane keeps the desktop's size, so a Claude Code dialog
                          // taller than this device's screen is not cut by
                          // Claude Code and the Chat view can still read it.
                          driveSize:
                            settings.fitPaneToDevice &&
                            !!mux.caps.driveSize &&
                            !readOnly &&
                            isTerminalView,
                          onDriveLost: onDriveLost,
                          // Also while the side panel or the sidebar is dragged
                          // (fitted once on release) or the panel covers it
                          // maximized (no resize at all)
                          covered: !isTerminalView || holdTerminalSize,
                          // Someone looks at the pane: the terminal shows (not
                          // under the maximized side panel or the overview), or
                          // its Chat view
                          watched:
                            !readOnly &&
                            !overviewOpen &&
                            (isTerminalView
                              ? !panelMaximized
                              : currentView.id === CHAT_VIEW_ID),
                          onConnectionStateChange: onStreamState,
                          onPasteImage: uploadsOn ? attachImage : undefined,
                        }}
                      />
                    </div>
                    {/* Gesture overlay - captures touch gestures (mobile only) */}
                    {isMobile && (
                      <div
                        ref={setGestureEl}
                        data-testid="gesture-overlay"
                        className="absolute inset-0 touch-none"
                      />
                    )}
                    {/* No session at all: an empty terminal with only its
                      cursor reads as broken */}
                    {isReady && isServerReachable && sessions.length === 0 && (
                      <EmptyMachine
                        noun={groupNoun}
                        onNewGroup={groupActions?.onNew}
                        onNewSession={
                          readOnly || focus ? undefined : () => void addTab('')
                        }
                      />
                    )}
                  </div>
                  {viewCover.mounted && coverView.Main && (
                    // Keyed by the view: a view after another fades in afresh
                    <div
                      key={coverView.id}
                      ref={viewCoverRef}
                      id={viewPanelId(coverView.id)}
                      role={panelRole}
                      inert={viewCover.closing}
                      aria-hidden={viewCover.closing || undefined}
                      data-closing={viewCover.closing || undefined}
                      className={`absolute inset-0 overflow-auto bg-bg transition-opacity ease-standard starting:opacity-0 ${viewCover.closing ? 'pointer-events-none opacity-0 duration-(--duration-fast)' : 'duration-(--duration-base)'}`}
                    >
                      <ViewSlot
                        View={coverView.Main}
                        machine={openMachineInfo}
                        props={coverProps}
                      />
                    </div>
                  )}
                </div>
                {/* The maximized side panel covers the input area too */}
                <div inert={panelMaximized} className="shrink-0">
                  {/* The bottom input area belongs to the view: the key
                    toolbar for the terminal. View-only has no input at all. */}
                  {overviewOpen ? null : readOnly ? (
                    <ReadOnlyBar
                      label={t('shell.viewOnly')}
                      action={
                        isTerminalView && (
                          <Button size="sm" onClick={openSelectText}>
                            {t('shell.selectText.title')}
                          </Button>
                        )
                      }
                    />
                  ) : isTerminalView ? (
                    <div className="relative">
                      <CommandHistoryDropdown
                        isOpen={historyOpen}
                        history={history}
                        onSelect={handleHistorySelect}
                        onRemove={removeCommand}
                        onClear={clearHistory}
                        onClose={() => setHistoryOpen(false)}
                      />
                      {(!keyToolbarHidden || imeMode) && (
                        <KeyboardToolbar
                          onKey={handleKey}
                          onCtrlKey={handleCtrlKey}
                          onShiftKey={handleShiftKey}
                          onCtrlShiftKey={handleCtrlShiftKey}
                          onScroll={handleScroll}
                          onTmuxCopy={handleTmuxCopy}
                          showTmuxCopy={copyModeSupported}
                          onSelectText={openSelectText}
                          onPaste={handlePaste}
                          onAttachImage={
                            uploadsOn ? handleAttachImage : undefined
                          }
                          onToggleKeyboard={toggleKeyboard}
                          onSendText={handleSendText}
                          ctrlActive={ctrlActive}
                          onCtrlChange={setCtrlActive}
                          imeMode={imeMode}
                          onImeModeChange={changeImeMode}
                          defaultExpanded={settings.toolbarDefaultExpanded}
                          onHistoryToggle={() =>
                            setHistoryOpen((prev) => !prev)
                          }
                          historyOpen={historyOpen}
                          keyboardVisible={keyboardVisible}
                          quickActions={isMobile ? quickActions : undefined}
                          canRepeat={
                            connectionState === 'connected' && !panelMaximized
                          }
                          lastOutputAt={lastOutputAt}
                          target={`${currentMachine()}/${activeSession.paneId}`}
                        />
                      )}
                    </div>
                  ) : (
                    // Keyed by pane: a send still in flight never lands on another
                    // pane's draft.
                    currentView.Input && (
                      <currentView.Input
                        key={activeSession.paneId}
                        {...viewProps}
                      />
                    )
                  )}
                </div>
              </div>
              {sidePanelView?.Panel && (
                <SidePanel
                  inert={overviewOpen}
                  label={sidePanelView.label}
                  width={settings.sidePanelWidth}
                  onWidthChange={setSidePanelWidth}
                  maximized={panelMaximized}
                  onMaximizedChange={changePanelMaximized}
                  fullWindow={panelFullWindowOn}
                  onFullWindowChange={changePanelFullWindow}
                  onResizingChange={setPanelResizing}
                >
                  {/* Its own boundary: a lazy panel that suspends must not
                    blank the whole app while it loads */}
                  <ViewSlot
                    key={sidePanelView.id}
                    View={sidePanelView.Panel}
                    machine={openMachineInfo}
                    props={viewProps}
                  />
                </SidePanel>
              )}
              {/* Covers the panes without unmounting them, as a view covers
                the terminal */}
              {overviewOpen && (
                <div className="absolute inset-0 z-20">
                  <OpenMachineContext value={openMachineInfo}>
                    <OverviewScreen
                      sessions={sessions}
                      groups={groups}
                      hiddenGroupIds={shownIds}
                      groupNoun={groupNoun}
                      ready={sessionsLoaded}
                      pollInterval={settings.pollInterval * 1000}
                      clockOffset={clockOffset}
                      // psmux reports itself as tmux
                      activePaneOnly={mux.backend === 'tmux'}
                      opensChat={overviewOpensChat}
                      canAnswer={overviewCanAnswer}
                      readOnly={readOnly}
                      stuckMinutes={settings.stuckMinutes}
                      onOpen={openFromOverview}
                      onClose={closeOverview}
                      onStartAgent={
                        !readOnly && chatOffered ? startFromOverview : undefined
                      }
                      focusPane={overviewFocus}
                      planOwner={overviewPlanOwner}
                      notify={notify}
                    />
                  </OpenMachineContext>
                </div>
              )}
            </div>
            {rail && (
              <ToolbarRail
                views={switcherViews}
                viewId={currentView.id}
                onViewChange={changeView}
                viewPanelId={viewPanelId}
                panelViews={panelViews}
                sidePanelId={sidePanelView ? sidePanelId : null}
                onTogglePanel={togglePanel}
                paneMenu={paneMenu}
                isFullscreen={isFullscreen}
                onToggleFullscreen={fullscreenToggle}
                fullscreenKey={fullscreenKeyShown}
                onOpenPalette={
                  desktop ? () => setPaletteMode('commands') : undefined
                }
                paletteKey={paletteKeys.commands}
              />
            )}
          </div>
        </main>
      </div>

      {/* Hidden input for Ctrl+key capture - programmatically focused only */}
      {!readOnly && (
        <input
          ref={ctrlInputRef}
          type="text"
          className="sr-only"
          tabIndex={-1}
          autoComplete="off"
          onChange={handleCtrlInput}
          onBlur={() => setCtrlActive(false)}
        />
      )}

      {/* Modals */}
      <LeaveDialog />
      <ConfirmDialog
        isOpen={!!pendingRemove}
        title={t('shell.close.sessionTitle')}
        confirmLabel={t('shell.close.session')}
        destructive
        onConfirm={confirmRemove}
        onCancel={cancelRemove}
      >
        <p className="m-0">
          <Trans
            k="shell.close.sessionBody"
            tags={{ name: boldName(pendingRemove && tabName(pendingRemove)) }}
          />
        </p>
        <RunningLine names={pendingRemove?.commands ?? []} />
      </ConfirmDialog>
      <ConfirmDialog
        isOpen={!!pendingGroupClose}
        title={t('shell.close.groupTitle', { noun: groupNoun })}
        confirmLabel={t('shell.close.group', { noun: groupNoun })}
        destructive
        onConfirm={confirmGroupClose}
        onCancel={() => setPendingGroupCloseId(null)}
      >
        <p className="m-0">
          <Trans
            k="shell.close.groupBody"
            vars={{ noun: groupNoun, count: pendingGroupTabs }}
            tags={{
              name: boldName(pendingGroupClose?.name, LANGUAGES[locale].quotes),
            }}
          />
          {pendingGroupClose && isZellij && (
            <>
              {LANGUAGES[locale].sentenceGap}
              {t('shell.close.zellij')}
            </>
          )}
          {pendingGroupClose && isDefaultGroup(pendingGroupClose.id) && (
            <>
              {LANGUAGES[locale].sentenceGap}
              {t('shell.close.defaultGroup', {
                name: visibleUnsafe(pendingGroupClose.name),
              })}
            </>
          )}
        </p>
        <RunningLine
          names={uniqueNames(
            pendingGroupSessions.flatMap((s) => s.commands ?? []),
          )}
        />
      </ConfirmDialog>
      {renamingPaneId && (
        <PaneRenameDialog
          name={shownPanes.find((p) => p.id === renamingPaneId)?.name ?? ''}
          onClose={() => setRenamingPaneId(null)}
          onSave={(name) => renamePane(renamingPaneId, name)}
        />
      )}
      {newGroupOpen && (
        <GroupDialog
          kind={groupKind}
          named={newGroupNamed}
          // Never on a view-only client: the server says false there, and
          // the dialog does not open
          recent={!!mux.caps.recentGroups}
          takenNames={groups.map((g) => g.name)}
          // The recent list leaves the hidden ones out, as the sidebar does
          hiddenKeys={hidden.revealed ? undefined : hidden.keys}
          machineId={hidden.machineId}
          onClose={() => setNewGroupOpen(false)}
          onCreate={async (name, cwd, isOpen) => {
            const id = await createGroup(name, cwd, isOpen)
            noteMadeGroup(id, isOpen)
            // A workspace made with a hidden one's name is shown
            hidden.forgetName(name)
            // As a new session does: the sheet closes on what was made
            if (isMobile && isOpen()) setSidebarOpen(false)
          }}
        />
      )}
      {worktreeDialog && (
        <WorktreeDialog
          mode={worktreeDialog.mode}
          groupId={worktreeDialog.groupId}
          onClose={() => setWorktreeDialog(null)}
          onCreate={async (w, isOpen) => {
            const { id, setup: run } = await createWorktree(w, isOpen)
            noteMadeGroup(id, isOpen)
            if (isMobile && isOpen()) setSidebarOpen(false)
            if (!run) return
            const name = visibleUnsafe(w.branch)
            if (run.state === 'running') {
              showToast(t('worktree.run.started', { name }), 'info')
              followSetup(run.runId, name)
            } else if (setupRunTone(run) !== 'ok') {
              showToast(
                t('worktree.run.ended', {
                  name,
                  run: setupRunText(run, 'setup', t),
                }),
                toldRun(run),
              )
            }
          }}
          onOpen={async (branch, isOpen) => {
            const id = await openWorktree(
              worktreeDialog.groupId,
              branch,
              isOpen,
            )
            noteMadeGroup(id, isOpen)
            if (isMobile && isOpen()) setSidebarOpen(false)
          }}
          onShow={(id) => {
            showGroup(id)
            if (isMobile) setSidebarOpen(false)
          }}
          onRemove={(w) => {
            setWorktreeNotice(undefined)
            setWorktreeRemove(
              w.groupId
                ? { groupId: w.groupId }
                : {
                    groupId: worktreeDialog.groupId,
                    closed: { path: w.path, branch: w.branch },
                  },
            )
          }}
          removing={removingWorktrees}
          version={worktreesRemoved}
          notice={worktreeNotice}
          setup={!!mux.caps.worktreeSetup}
        />
      )}
      {worktreeRemove && (
        <WorktreeRemoveDialog
          groupId={worktreeRemove.groupId}
          closed={worktreeRemove.closed}
          force={worktreeRemove.force}
          onConfirm={(w) => confirmWorktreeRemove(worktreeRemove.groupId, w)}
          onCancel={() => setWorktreeRemove(null)}
          setup={!!mux.caps.worktreeSetup}
        >
          {!worktreeRemove.closed && (
            <RunningLine
              names={uniqueNames(
                sessions
                  .filter((s) => s.groupId === worktreeRemove.groupId)
                  .flatMap((s) => s.commands ?? []),
              )}
            />
          )}
        </WorktreeRemoveDialog>
      )}
      <ConfirmDialog
        isOpen={!!pendingPane}
        title={t('shell.close.paneTitle')}
        confirmLabel={t('shell.close.pane')}
        destructive
        onConfirm={confirmPaneClose}
        onCancel={cancelPaneClose}
      >
        <p className="m-0">
          <Trans
            k="shell.close.paneBody"
            tags={{ name: boldName(pendingPane?.label) }}
          />
        </p>
        <RunningLine
          names={pendingPane?.command ? [pendingPane.command] : []}
        />
      </ConfirmDialog>
      <AgentHistorySheet
        target={historyTarget}
        readOnly={readOnly}
        canResume={!!mux.caps.tasks}
        resumeModes={agentModesOf(mux.caps)}
        onClose={() => setHistoryTarget(null)}
        notify={notify}
        onResumed={onSessionResumed}
        onOpenLive={(live) => openTab(live.tabId, live.paneId, CHAT_VIEW_ID)}
        openFile={
          historyTarget?.paneId === activeSession.paneId && mux.caps.files
            ? historyOpenFile
            : undefined
        }
        openTouched={
          historyTarget?.paneId === activeSession.paneId && mux.caps.files
            ? historyOpenTouched
            : undefined
        }
      />
      <AboutModal
        isOpen={aboutOpen}
        onClose={() => setAboutOpen(false)}
        onCheckUpdates={openUpdates}
        updateVersion={updateVersion}
        // A machine's caps are its own: this server decides when it is sent
        onVersionTaps={
          (currentMachine() ? !readOnly : mux.caps.clientDebug)
            ? turnUiDebugOnWithNote
            : undefined
        }
      />
      <HelpModal
        isOpen={helpOpen}
        onClose={() => {
          setHelpOpen(false)
          setHelpTab(undefined)
        }}
        copyModeSupported={copyModeSupported}
        gesturesSupported={isMobile}
        commands={desktop ? commands : undefined}
        onOpenShortcutSettings={desktop ? openShortcutSettings : undefined}
        initialTab={helpTab}
      />
      <OpenMachineContext value={openMachineInfo}>
        <SettingsModal
          isOpen={settingsOpen}
          onClose={() => setSettingsOpen(false)}
          initialGroup={settingsGroup}
          settings={settings}
          onUpdateSetting={updateSetting}
          machine={machineLabel}
          machines={machines}
          tmuxBufferSupported={copyModeSupported}
          pasteBufferLabel={
            mux.backend === 'tmux'
              ? t('shell.buffer.tmux')
              : t('shell.buffer.session')
          }
          driveSizeSupported={!!mux.caps.driveSize && !readOnly}
          layoutViewSupported={panesOneByOne && !readOnly && !isMobile}
          hcRestoreScreen={mux.backend === 'hc' && !readOnly}
          hcLayoutSource={mux.backend === 'hc' && !readOnly}
          onHcLayoutSourceChange={() => void refreshSessions()}
          pushAvailable={!!mux.caps.push}
          // This server's own destination: on a machine its caps are the
          // machine's, so the rows read this server's route and hide when
          // it has none.
          alertWebhook={currentMachine() ? true : !!mux.caps.alertWebhook}
          readOnly={readOnly}
          devices={!!mux.caps.devices && !readOnly}
          signins={!!mux.caps.signins && !readOnly}
          templates={!!mux.caps.templates}
          tasks={!!mux.caps.tasks}
          userTasks={!!mux.caps.userTasks}
          agentStartModes={agentModesOf(mux.caps)}
          shortcuts={desktop ? commands : undefined}
          onLogout={handleLogout}
          onLogoutClear={mux.caps.auth ? handleLogoutClear : undefined}
          lanVersion={lanNetwork ? lanLaterKey(lanNetwork) : ''}
          onLanChanged={() => void refreshLan()}
          onEnableNotify={push.enable}
          onDisableNotify={push.disable}
          onShowWelcome={focus ? undefined : showWelcome}
          onStartTour={focus ? undefined : startTour}
          updates={{
            server: appUpdate.server,
            stale: appUpdate.stale,
            reloading: appUpdate.reloading,
            onReload: () => reloadToNewVersion(),
            onRunUpdate: runUpdate,
            runInApp: updateInApp,
            onUpdateApp:
              !readOnly && !currentMachine() && desktopApp?.canUpdate
                ? askDesktopUpdate
                : undefined,
            backend: currentMachine() ? undefined : backendUpdate,
            machine: currentMachine()
              ? {
                  label: machineLabel,
                  onRun: runMachineUpdate,
                  backend: backendUpdate,
                }
              : undefined,
          }}
          onClearHistory={clearHistory}
          historyCount={history.length}
        />
      </OpenMachineContext>
      {desktop && paletteMode && (
        <LazyBoundary
          onRetry={CommandPalette.retry}
          // Nothing out of place: a toast says so, and the next open tries
          // the chunk again
          fallback={() => null}
          onError={() => {
            showToast(t('shell.paletteFailed'), 'danger')
            setPaletteMode(null)
          }}
        >
          <Suspense fallback={null}>
            <CommandPalette
              mode={paletteMode}
              onClose={closePalette}
              onRun={runFromPalette}
              commands={commands}
              session={activeSession}
              sessions={shownSessions}
              groups={shownGroups}
              readOnly={readOnly}
              filesAvailable={
                !!activeSession.paneId &&
                panelViews.some((v) => v.id === FILES_VIEW_ID)
              }
              showFilesPanel={showFilesPanel}
              composer={composerOffered}
              templates={!!mux.caps.templates}
              showChat={() => changeView(CHAT_VIEW_ID)}
              sendToTerminal={(text) => {
                changeView(TERMINAL_VIEW_ID)
                sendTextToTerminal(getTerminal(), text)
                focusTerminal(getTerminal())
              }}
              selectSession={(id) => void selectFromList(id)}
              selectPane={
                mux.caps.clientSideSelect || !readOnly ? pickPane : undefined
              }
              openInWindow={focus || !otherWindows ? undefined : openPickWindow}
              sessionsOff={focus ? t('shell.focus.noSessions') : undefined}
            />
          </Suspense>
        </LazyBoundary>
      )}
      <WelcomeHost
        ready={isReady && isServerReachable}
        suppressed={focus || linkedAtStart}
        openRequest={welcomeRequest}
        mobile={isMobile}
        backend={mux.backend}
        sessions={sessions}
        readOnly={readOnly}
        signIn={!!mux.caps.auth}
        devices={!!mux.caps.devices && !readOnly}
        areas={{
          chat: !!mux.caps.agentChat,
          files: !!mux.caps.files,
          tasks: !!mux.caps.tasks && !tasksHidden,
          panes: !!mux.caps.paneLayout,
        }}
        version={appUpdate.server?.version ?? APP_INFO.version}
        keys={paletteKeys}
        onOpenPane={openWaitingPane}
        onOpenTerminal={() => {
          changeView(TERMINAL_VIEW_ID)
          // Once the closed dialog has given the focus back
          requestAnimationFrame(() => focusTerminal(getTerminal()))
        }}
        onStartSession={startSession}
        onOpenSettings={openSettings}
        onTour={focus ? undefined : startTour}
      />
      {tourSteps && (
        <SpotlightTour steps={tourSteps} onClose={endTour} keys={paletteKeys} />
      )}
      {mux.caps.templates && (
        <TemplateFillDialog
          pane={(paneId) => {
            const s = sessions.find((x) => x.paneId === paneId)
            if (!s) return null
            const g = groups.find((x) => x.id === s.groupId)
            return { agent: s.agentName, branch: g?.worktree?.branch }
          }}
          terminalText={(paneId) =>
            paneId === activeSession.paneId
              ? terminalSelection(getTerminal())
              : ''
          }
          notify={notify}
        />
      )}
      {selectTextOpen && (
        <SelectTextSheet
          // Another pane is another text: read afresh
          key={activeSession.paneId}
          onClose={() => setSelectTextOpen(false)}
          paneId={activeSession.paneId}
          // A view-only device sees the screen only, never the history
          useServer={!!mux.caps.paneText && !readOnly}
          readBuffer={readBufferText}
          onCopied={onTerminalCopy}
        />
      )}
      <AgentBanner onOpen={openBannerNotice} />
      {toast && (
        <Toast
          key={toast.id}
          message={toast.message}
          variant={toast.variant}
          action={toast.action}
          duration={
            toast.duration ?? (toast.action ? ACTION_TOAST_MS : undefined)
          }
          onClose={() => setToast(null)}
        />
      )}
    </div>
  )
}

// The command palette's chunk, and how long after start it is fetched where
// the browser has no idle callback
const loadCommandPalette = () => import('./components/command-palette')
const PALETTE_PRELOAD_MS = 2000
const CommandPalette = lazyRetry<CommandPaletteProps>(
  loadCommandPalette,
  'CommandPalette',
)

// A lazy view: while its chunk loads or after it failed to, the rest of the
// app (the terminal, the header) stays usable. Another view takes the slot
// by its key, which leaves this one to import again on the next visit.
function ViewSlot({
  View,
  machine,
  props,
}: {
  View: NonNullable<AppView['Main']>
  machine: OpenMachine
  props: ViewProps
}) {
  const { t } = useT()
  return (
    <LazyBoundary
      onRetry={View.retry}
      fallback={(retry) => (
        <LoadFailed message={t('shell.viewFailed')} retry={retry} />
      )}
    >
      <Suspense fallback={null}>
        <OpenMachineContext value={machine}>
          <View {...props} />
        </OpenMachineContext>
      </Suspense>
    </LazyBoundary>
  )
}

// A name in a close confirmation, in bold (between quotes: a group's),
// drawn for the <name></name> of its message
const boldName =
  (name = '', [open, close]: readonly [string, string] = ['', '']) =>
  () => (
    <span className="font-medium text-fg">
      {`${open}${visibleUnsafe(name)}${close}`}
    </span>
  )

// What a close confirmation will stop, as the last snapshot named it.
function RunningLine({ names }: { names: string[] }) {
  const { t, locale } = useT()
  const text = formatRunning(names, t, locale)
  return text ? <p className="m-0 mt-2">{text}</p> : null
}
