import { useCallback, useSyncExternalStore } from 'react'
import {
  type ChatWidth,
  DEFAULT_CHAT_WIDTH,
  resolveChatWidth,
} from '../chat-width'
import { type LanguageSetting, resolveLanguage } from '../i18n'
import type { MessageKey } from '../i18n/messages/en'
import {
  DEFAULT_MARKDOWN_STYLE,
  type MarkdownStyle,
  resolveMarkdownStyle,
} from '../markdown-style'
import {
  AUTO_THEME,
  resolveThemeChoice,
  type ThemeChoice,
} from '../themes/theme-choice'
import {
  DEFAULT_UI_ACCENT,
  DEFAULT_UI_STYLE,
  resolveUiAccent,
  resolveUiStyle,
  type UiAccent,
  type UiStyle,
} from '../ui-style'
import {
  agentModeOf,
  type ClaudeStartMode,
  type CodexStartMode,
  type OpencodeStartMode,
} from '../utils/agent-modes'
import type { NotifyDoneMode } from '../utils/agent-notify'
import {
  DEFAULT_STUCK_MINUTES,
  resolveStuckMinutes,
} from '../utils/agent-stuck'
import {
  type ChatLayout,
  DEFAULT_CHAT_LAYOUT,
  resolveChatLayout,
} from '../utils/chat-layout'
import {
  FILES_TREE_DEFAULT,
  resolveFilesTreeWidth,
} from '../utils/files-tree-width'
import {
  DEFAULT_NEW_TAB_VIEW,
  type NewTabView,
  resolveNewTabView,
} from '../utils/new-tab-view'
import {
  DEFAULT_PLAN_LIMITS_MODE,
  DEFAULT_PLAN_LIMITS_WINDOW,
  type PlanLimitsMode,
  type PlanLimitsWindow,
  resolvePlanLimitsMode,
  resolvePlanLimitsWindow,
} from '../utils/plan-limits'
import { hiddenChars } from '../utils/prompt-templates'
import {
  DEFAULT_SIDEBAR_FILTER,
  resolveSidebarFilter,
  type SidebarFilter,
} from '../utils/session-filter'
import {
  SIDE_PANEL_DEFAULT,
  SIDE_PANEL_MIN,
  SIDE_PANEL_SAVED_MAX,
} from '../utils/side-panel-width'
import {
  DEFAULT_SIDEBAR_LAYOUT,
  resolveSidebarLayout,
  type SidebarLayout,
} from '../utils/sidebar-layout'
import { clampSidebarWidth, SIDEBAR_DEFAULT } from '../utils/sidebar-width'
import {
  DEFAULT_TAB_GROUPS_LAYOUT,
  resolveTabGroupsLayout,
  type TabGroupsLayout,
} from '../utils/tab-groups-layout'
import {
  DEFAULT_TOOLBAR_POSITION,
  resolveToolbarPosition,
  type ToolbarPosition,
} from '../utils/toolbar-position'

const STORAGE_KEY = 'termote-settings'

// Directory names a file search never enters for ignored files, nor
// outside a repository: dependencies and build output
export const FIND_EXCLUDES_DEFAULT = [
  'node_modules',
  '.venv',
  'venv',
  '__pycache__',
  'dist',
  'build',
  'target',
  '.next',
  '.nuxt',
  '.turbo',
  '.cache',
  'coverage',
  'vendor',
]

// The server takes at most this many excluded names, each one directory
// name of at most 255 bytes (server/files_find.go)
export const FIND_EXCLUDES_MAX = 50
const FIND_EXCLUDE_NAME_MAX = 255

// The message saying why name cannot be an excluded folder, or undefined
// when it can: one directory name, never a path or a pattern
export function findExcludeProblem(name: string): MessageKey | undefined {
  if (!name) return 'settings.excluded.empty'
  if (name === '.' || name === '..' || name.includes('\0'))
    return 'settings.excluded.notName'
  if (/[/\\]/.test(name)) return 'settings.excluded.path'
  if (/[*?[]/.test(name)) return 'settings.excluded.pattern'
  if (new TextEncoder().encode(name).length > FIND_EXCLUDE_NAME_MAX)
    return 'settings.excluded.tooLong'
}

// A saved list, kept only when it is one: valid names, each once, at most
// FIND_EXCLUDES_MAX; anything else is the defaults
export function resolveFindExcludes(value: unknown): string[] {
  if (!Array.isArray(value)) return FIND_EXCLUDES_DEFAULT
  const names = value.filter(
    (v): v is string => typeof v === 'string' && !findExcludeProblem(v),
  )
  return [...new Set(names)].slice(0, FIND_EXCLUDES_MAX)
}

// The sizes the desktop editor's text can be, in px
export const EDITOR_FONT_SIZES = [11, 12, 13, 14, 15, 16, 17, 18, 19, 20]
export const EDITOR_TAB_SIZES = [2, 4, 8] as const
export type EditorTabSize = (typeof EDITOR_TAB_SIZES)[number]

// A saved editor font size, kept only when it is one of EDITOR_FONT_SIZES
export function resolveEditorFontSize(value: unknown): number {
  return EDITOR_FONT_SIZES.includes(value as number) ? (value as number) : 13
}

export function resolveEditorTabSize(value: unknown): EditorTabSize {
  return EDITOR_TAB_SIZES.includes(value as EditorTabSize)
    ? (value as EditorTabSize)
    : 4
}

// Lines of a task's tab read to find its run's output for Send to agent
// (only the part between the run's markers is sent); the pane text route
// takes up to PANE_TEXT_MAX_LINES
export const TASK_HISTORY_LINES_DEFAULT = 400
export const TASK_HISTORY_LINES_MIN = 100
export const TASK_HISTORY_LINES_MAX = 5000
// What Settings offers
export const TASK_HISTORY_LINE_CHOICES = [100, 200, 400, 1000, 2000, 5000]

// A saved line count, kept when it is a whole number in range
export function resolveTaskHistoryLines(value: unknown): number {
  return Number.isInteger(value) &&
    (value as number) >= TASK_HISTORY_LINES_MIN &&
    (value as number) <= TASK_HISTORY_LINES_MAX
    ? (value as number)
    : TASK_HISTORY_LINES_DEFAULT
}

// How a Markdown file being edited shows: its source, the source with its
// preview beside it, or the preview alone (the editor kept, hidden)
export const MARKDOWN_EDIT_LAYOUTS = ['source', 'split', 'preview'] as const
export type MarkdownEditLayout = (typeof MARKDOWN_EDIT_LAYOUTS)[number]

export function resolveMarkdownEditLayout(value: unknown): MarkdownEditLayout {
  return MARKDOWN_EDIT_LAYOUTS.includes(value as MarkdownEditLayout)
    ? (value as MarkdownEditLayout)
    : 'split'
}

// A saved welcome version, kept when it is a whole number from 0
export function resolveSeenVersion(value: unknown): number {
  return Number.isInteger(value) && (value as number) >= 0
    ? (value as number)
    : 0
}

// The refresh intervals Settings offers, in seconds
export const POLL_INTERVAL_OPTIONS = [3, 5, 10, 15, 30, 60, 120, 300]

export function resolvePollInterval(value: unknown): number {
  return POLL_INTERVAL_OPTIONS.includes(value as number) ? (value as number) : 5
}

// A font name of at most this many bytes, without control or hidden
// characters (server/pwa_settings_schema.json)
export const TERMINAL_FONT_MAX = 200

// A saved font is kept as written; a proposed or imported one must also
// pass terminalFontProblem
export function resolveTerminalFont(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

// Whether a proposed or imported font cannot be taken: spaces around it,
// longer than TERMINAL_FONT_MAX bytes, or a hidden character
export function terminalFontProblem(font: string): boolean {
  return (
    font.trim() !== font ||
    new TextEncoder().encode(font).length > TERMINAL_FONT_MAX ||
    hiddenChars(font, false).length > 0
  )
}

// A saved width, a whole number within the limits; anything else the
// default (the view narrows it further to fit its row)
export function resolveSidePanelWidth(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value))
    return SIDE_PANEL_DEFAULT
  return Math.min(
    Math.max(Math.round(value), SIDE_PANEL_MIN),
    SIDE_PANEL_SAVED_MAX,
  )
}

export function resolveSidebarWidth(value: unknown): number {
  return clampSidebarWidth(value, null)
}

export type ImeSendBehavior = 'send-only' | 'send-enter'

export function resolveImeSendBehavior(value: unknown): ImeSendBehavior {
  return value === 'send-enter' ? 'send-enter' : 'send-only'
}
// The key that sends a chat message with a keyboard (a phone keeps its send
// button, Enter a new line): Ctrl/Cmd+Enter, or Enter alone with Shift+Enter
// for a new line
export type ChatSendKey = 'ctrl-enter' | 'enter'
export type PasteSource = 'clipboard' | 'tmux'

export function resolveChatSendKey(value: unknown): ChatSendKey {
  return value === 'enter' ? 'enter' : 'ctrl-enter'
}

export function resolvePasteSource(value: unknown): PasteSource {
  return value === 'tmux' ? 'tmux' : 'clipboard'
}

// When a finished turn notifies: never, only a long one (LONG_TURN_MS in
// utils/agent-notify.ts) or always.
export type NotifyDone = NotifyDoneMode

export function resolveNotifyDone(value: unknown): NotifyDone {
  return value === 'off' || value === 'long' ? value : 'always'
}

export interface Settings {
  imeSendBehavior: ImeSendBehavior
  chatSendKey: ChatSendKey // chat composer on desktop (above)
  chatLayout: ChatLayout // the Chat view: cards in a reading column, or the timeline
  toolbarDefaultExpanded: boolean
  disableContextMenu: boolean
  copyOnSelect: boolean // copy the terminal selection when a mouse drag ends
  chatWritingPreview: boolean // Chat: the reply Claude Code is writing, off the screen (off by default)
  // The mode a start from the Chat uses for each agent (utils/agent-modes.ts)
  agentStartModeClaude: ClaudeStartMode
  agentStartModeCodex: CodexStartMode
  agentStartModeOpencode: OpencodeStartMode
  gpuRenderer: boolean // terminal drawn by WebGL2 where it runs (this device's GPU)
  pollInterval: number // seconds between session list refreshes
  // The welcome screen's version this device has seen (WELCOME_VERSION)
  welcomeSeenVersion: number
  // The app's language; one this version does not offer reads as auto, and
  // is kept in the storage (unknownLanguage)
  language: LanguageSetting
  // Dismissed the banner saying the whole app speaks Vietnamese now, or
  // picked a language since (components/language-notice.tsx)
  languageNoticeSeen: boolean
  hasSeenLocalhostNotice: boolean // dismissed the notice of a page opened through localhost
  pasteSource: PasteSource // paste button source: system clipboard or tmux buffer
  showSessionTabs: boolean // show session tabs bar on desktop
  // Desktop: tabs named "review/PR 1" gathered in tab groups (utils/tab-group.ts)
  tabGroups: boolean
  // Desktop: the groups' names in the tab bar, or in a row above it
  tabGroupsLayout: TabGroupsLayout
  // Desktop: a group's tabs show by name, whatever their order on the server
  tabGroupsSort: boolean
  toolbarPosition: ToolbarPosition // desktop: the controls in the header or on a right bar
  showKeyToolbar: boolean // desktop: the key toolbar under the terminal
  terminalFont: string // font installed on this device, tried before the defaults
  uiStyle: UiStyle // visual style of the app chrome (tokens in index.css)
  uiAccent: UiAccent // accent color on every style; 'auto' keeps the style's own
  // The color theme of each mode (themes/theme-choice.ts); 'auto' keeps the
  // UI style's colors. One not known here is kept, and shows as 'auto'.
  lightTheme: ThemeChoice
  darkTheme: ThemeChoice
  // Chat replies and Files previews: how rendered Markdown reads (markdown-style.ts)
  markdownStyle: MarkdownStyle
  // Chat: the column's max-width on a wide screen (chat-width.ts)
  chatWidth: ChatWidth
  newTabView: NewTabView // the view a pane first shown on this device opens on
  // Chat: what runs beside the conversation (background commands, subagents)
  // as one chip in the composer, which opens a card listing them
  // (chat-running.tsx); off, the conversation's last row says how many
  // commands still run and a strip lists the subagents
  chatRunningChip: boolean
  shellChat: boolean // Chat: run shell commands in a pane with no agent (off by default)
  // herdr: size the pane to this device while it shows it (Caps.driveSize);
  // by default on with a mouse or trackpad only (fitPaneDefault)
  fitPaneToDevice: boolean
  // herdr, desktop: a split tab's panes side by side, as the desktop has them
  herdrLayoutView: boolean
  sidebarFilter: SidebarFilter // which sessions the sidebar lists
  sidebarLayout: SidebarLayout // desktop sidebar: tabs under each workspace, or one line each
  sortBlockedFirst: boolean // sessions waiting on the user first in each group
  markdownPreview: boolean // Files: Markdown rendered (else its source)
  markdownOutline: boolean // Files/Changes: rendered Markdown's headings beside it, where there is room
  markdownEditLayout: MarkdownEditLayout // Files: Markdown being edited (above)
  tablePreview: boolean // Files: CSV/TSV shown as a table (else its source)
  svgPreview: boolean // Files/Changes: an SVG shown as an image (else as text)
  drawingPreview: boolean // Files: an Excalidraw file shown as its drawing (else its source)
  sidePanelWidth: number // desktop Files/Changes panel, in px
  filesTree: boolean // Files: the files list beside an open file, where there is room
  filesTreeWidth: number // Files: that list, in px
  sidebarWidth: number // desktop sidebar, expanded, in px
  findIncludeIgnored: boolean // Files search: a repo's ignored files too
  findExcludes: string[] // Files search: folder names never searched (above)
  searchCase: boolean // Files content search: Match case
  searchWord: boolean // Files content search: Whole word
  searchRegex: boolean // Files content search: a regular expression
  notifyAgents: boolean // notify when an agent is blocked or ends a turn
  notifyDone: NotifyDone // which finished turns notify (page and Web Push)
  inAppAlerts: boolean // a banner for another pane's agent while the page is on screen
  appBadge: boolean // the installed app's icon counts the agents waiting on you
  pageTitle: boolean // the page's title names the open tab and marks an agent waiting
  stuckMinutes: number // overview: a working agent quiet this long may be stuck
  showUsageChip: boolean // header: the open pane's agent's context and limits
  showCost: boolean // overview, history: the estimated cost beside tokens
  planLimitsMode: PlanLimitsMode // every limit shown: used, left, or none
  planLimitsWindow: PlanLimitsWindow // the sidebar's chip: weekly or session
  showHostChip: boolean // header: CPU, memory and battery of Termote's machine
  editorFontSize: number // desktop editor (CodeMirror): px, EDITOR_FONT_SIZES
  editorTabSize: EditorTabSize // desktop editor: columns of a tab, one indent
  editorWrap: boolean // Files/Changes on desktop: lines wrapped by default
  editorVim: boolean // desktop editor: Vim key bindings
  taskHistoryLines: number // Tasks: lines read for Send to agent (above)
  showTasksView: boolean // the Tasks view in the switcher, palette and welcome
}

export const DEFAULTS: Settings = {
  imeSendBehavior: 'send-only',
  chatSendKey: 'ctrl-enter',
  chatLayout: DEFAULT_CHAT_LAYOUT,
  toolbarDefaultExpanded: false,
  disableContextMenu: true,
  copyOnSelect: false,
  chatWritingPreview: false,
  agentStartModeClaude: 'default',
  agentStartModeCodex: 'default',
  agentStartModeOpencode: 'default',
  gpuRenderer: true,
  pollInterval: 5,
  welcomeSeenVersion: 0,
  language: 'auto',
  languageNoticeSeen: false,
  hasSeenLocalhostNotice: false,
  pasteSource: 'clipboard',
  showSessionTabs: true,
  tabGroups: true,
  tabGroupsLayout: DEFAULT_TAB_GROUPS_LAYOUT,
  tabGroupsSort: false,
  toolbarPosition: DEFAULT_TOOLBAR_POSITION,
  showKeyToolbar: true,
  terminalFont: '',
  uiStyle: DEFAULT_UI_STYLE,
  uiAccent: DEFAULT_UI_ACCENT,
  lightTheme: AUTO_THEME,
  darkTheme: AUTO_THEME,
  markdownStyle: DEFAULT_MARKDOWN_STYLE,
  chatWidth: DEFAULT_CHAT_WIDTH,
  newTabView: DEFAULT_NEW_TAB_VIEW,
  chatRunningChip: true,
  shellChat: false,
  fitPaneToDevice: false,
  herdrLayoutView: true,
  sidebarFilter: DEFAULT_SIDEBAR_FILTER,
  sidebarLayout: DEFAULT_SIDEBAR_LAYOUT,
  sortBlockedFirst: false,
  markdownPreview: true,
  markdownOutline: true,
  markdownEditLayout: 'split',
  tablePreview: true,
  svgPreview: false,
  drawingPreview: true,
  sidePanelWidth: SIDE_PANEL_DEFAULT,
  filesTree: true,
  filesTreeWidth: FILES_TREE_DEFAULT,
  sidebarWidth: SIDEBAR_DEFAULT,
  findIncludeIgnored: false,
  findExcludes: FIND_EXCLUDES_DEFAULT,
  searchCase: false,
  searchWord: false,
  searchRegex: false,
  notifyAgents: false,
  notifyDone: 'always',
  inAppAlerts: true,
  appBadge: true,
  pageTitle: true,
  stuckMinutes: DEFAULT_STUCK_MINUTES,
  showUsageChip: true,
  showCost: true,
  planLimitsMode: DEFAULT_PLAN_LIMITS_MODE,
  planLimitsWindow: DEFAULT_PLAN_LIMITS_WINDOW,
  showHostChip: true,
  editorFontSize: 13,
  editorTabSize: 4,
  editorWrap: false,
  editorVim: false,
  taskHistoryLines: TASK_HISTORY_LINES_DEFAULT,
  showTasksView: true,
}

// Settings of this device alone: never proposed by an agent nor carried by
// Export/Import. Turning notifications or the badge on asks for a permission
// and subscribes to Web Push in the same click (use-push-subscription.ts),
// which a value written to storage would skip; notifyDone is saved with this
// device's subscription on the server, and inAppAlerts, like them, decides
// what this device alone is told. The modes agents start in are this
// device's choice too: an agent never proposes one (a mode that loosens is
// only the user's), nor does an import. Equal to deviceOnly in
// server/pwa_settings_schema.json (a test checks).
export const DEVICE_ONLY_KEYS = [
  'welcomeSeenVersion',
  'languageNoticeSeen',
  'hasSeenLocalhostNotice',
  'notifyAgents',
  'notifyDone',
  'inAppAlerts',
  'appBadge',
  'gpuRenderer',
  'fitPaneToDevice',
  'agentStartModeClaude',
  'agentStartModeCodex',
  'agentStartModeOpencode',
] as const satisfies readonly (keyof Settings)[]

type BooleanKey = {
  [K in keyof Settings]: Settings[K] extends boolean ? K : never
}[keyof Settings]

// Fit the pane on a desktop (a mouse or trackpad) only: on a phone the pane on
// the computer would shrink to a few dozen columns each time the phone looks
export function fitPaneDefault(): boolean {
  return window.matchMedia('(pointer: fine)').matches
}

// A saved switch, kept when it is a boolean; otherwise its default
export function resolveBoolean(key: BooleanKey, value: unknown): boolean {
  return typeof value === 'boolean' ? value : DEFAULTS[key]
}

// Each setting's resolver: what a stored (or proposed) value is kept as.
// A value it keeps unchanged is a valid one.
export const SETTING_RESOLVERS: {
  [K in keyof Settings]: (value: unknown) => Settings[K]
} = {
  imeSendBehavior: resolveImeSendBehavior,
  chatSendKey: resolveChatSendKey,
  chatLayout: resolveChatLayout,
  toolbarDefaultExpanded: (v) => resolveBoolean('toolbarDefaultExpanded', v),
  disableContextMenu: (v) => resolveBoolean('disableContextMenu', v),
  copyOnSelect: (v) => resolveBoolean('copyOnSelect', v),
  chatWritingPreview: (v) => resolveBoolean('chatWritingPreview', v),
  agentStartModeClaude: (v) => agentModeOf('claude', v) as ClaudeStartMode,
  agentStartModeCodex: (v) => agentModeOf('codex', v) as CodexStartMode,
  agentStartModeOpencode: (v) =>
    agentModeOf('opencode', v) as OpencodeStartMode,
  gpuRenderer: (v) => resolveBoolean('gpuRenderer', v),
  pollInterval: resolvePollInterval,
  welcomeSeenVersion: resolveSeenVersion,
  language: resolveLanguage,
  languageNoticeSeen: (v) => resolveBoolean('languageNoticeSeen', v),
  hasSeenLocalhostNotice: (v) => resolveBoolean('hasSeenLocalhostNotice', v),
  pasteSource: resolvePasteSource,
  showSessionTabs: (v) => resolveBoolean('showSessionTabs', v),
  tabGroups: (v) => resolveBoolean('tabGroups', v),
  tabGroupsLayout: resolveTabGroupsLayout,
  tabGroupsSort: (v) => resolveBoolean('tabGroupsSort', v),
  toolbarPosition: resolveToolbarPosition,
  showKeyToolbar: (v) => resolveBoolean('showKeyToolbar', v),
  terminalFont: resolveTerminalFont,
  uiStyle: resolveUiStyle,
  uiAccent: resolveUiAccent,
  lightTheme: resolveThemeChoice,
  darkTheme: resolveThemeChoice,
  markdownStyle: resolveMarkdownStyle,
  chatWidth: resolveChatWidth,
  newTabView: resolveNewTabView,
  chatRunningChip: (v) => resolveBoolean('chatRunningChip', v),
  shellChat: (v) => resolveBoolean('shellChat', v),
  fitPaneToDevice: (v) => (typeof v === 'boolean' ? v : fitPaneDefault()),
  herdrLayoutView: (v) => resolveBoolean('herdrLayoutView', v),
  sidebarFilter: resolveSidebarFilter,
  sidebarLayout: resolveSidebarLayout,
  sortBlockedFirst: (v) => resolveBoolean('sortBlockedFirst', v),
  markdownPreview: (v) => resolveBoolean('markdownPreview', v),
  markdownOutline: (v) => resolveBoolean('markdownOutline', v),
  markdownEditLayout: resolveMarkdownEditLayout,
  tablePreview: (v) => resolveBoolean('tablePreview', v),
  svgPreview: (v) => resolveBoolean('svgPreview', v),
  drawingPreview: (v) => resolveBoolean('drawingPreview', v),
  sidePanelWidth: resolveSidePanelWidth,
  filesTree: (v) => resolveBoolean('filesTree', v),
  filesTreeWidth: resolveFilesTreeWidth,
  sidebarWidth: resolveSidebarWidth,
  findIncludeIgnored: (v) => resolveBoolean('findIncludeIgnored', v),
  findExcludes: resolveFindExcludes,
  searchCase: (v) => resolveBoolean('searchCase', v),
  searchWord: (v) => resolveBoolean('searchWord', v),
  searchRegex: (v) => resolveBoolean('searchRegex', v),
  notifyAgents: (v) => resolveBoolean('notifyAgents', v),
  notifyDone: resolveNotifyDone,
  inAppAlerts: (v) => resolveBoolean('inAppAlerts', v),
  appBadge: (v) => resolveBoolean('appBadge', v),
  pageTitle: (v) => resolveBoolean('pageTitle', v),
  stuckMinutes: resolveStuckMinutes,
  showUsageChip: (v) => resolveBoolean('showUsageChip', v),
  showCost: (v) => resolveBoolean('showCost', v),
  planLimitsMode: resolvePlanLimitsMode,
  planLimitsWindow: resolvePlanLimitsWindow,
  showHostChip: (v) => resolveBoolean('showHostChip', v),
  editorFontSize: resolveEditorFontSize,
  editorTabSize: resolveEditorTabSize,
  editorWrap: (v) => resolveBoolean('editorWrap', v),
  editorVim: (v) => resolveBoolean('editorVim', v),
  taskHistoryLines: resolveTaskHistoryLines,
  showTasksView: (v) => resolveBoolean('showTasksView', v),
}

// Listeners for useSyncExternalStore
const listeners = new Set<() => void>()

function notifyListeners() {
  for (const fn of listeners) fn()
}

// Another tab of this browser changed the settings: getSnapshot reads them
// again
function onStorage(e: StorageEvent) {
  if (e.key === STORAGE_KEY || e.key === null) notifyListeners()
}

function subscribe(listener: () => void) {
  if (!listeners.size) window.addEventListener('storage', onStorage)
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
    if (!listeners.size) window.removeEventListener('storage', onStorage)
  }
}

// Every setting through its resolver: an edited or future config may hold
// anything
function resolveSettings(raw: Record<string, unknown>): Settings {
  // Saved under its old key, an off was written with every other setting
  // whether chosen or not: only an on is kept, an off takes the device default
  if (!Object.hasOwn(raw, 'fitPaneToDevice') && raw.driveTerminalSize === true)
    raw = { ...raw, fitPaneToDevice: true }
  // A key this version does not know (a newer one wrote it) stays
  const out: Record<string, unknown> = { ...DEFAULTS, ...raw }
  delete out.driveTerminalSize
  for (const [key, resolve] of Object.entries(SETTING_RESOLVERS))
    out[key] = (resolve as (v: unknown) => unknown)(
      Object.hasOwn(raw, key) ? raw[key] : undefined,
    )
  return out as unknown as Settings
}

// Snapshot for useSyncExternalStore (stable reference when unchanged)
// null: not read yet, so even an empty storage goes through the resolvers
// (a default that depends on the device)
let cachedJson: string | null = null
let cachedSettings = DEFAULTS
// A saved language this version does not offer, one of a newer version whose
// page shares this storage: the app follows the browser meanwhile, and every
// write puts it back until a language is picked here
let unknownLanguage: string | undefined

function getSnapshot(): Settings {
  // Blocked storage (a private window, site data off) reads as no settings
  let json = ''
  try {
    json = localStorage.getItem(STORAGE_KEY) ?? ''
  } catch {}
  if (json !== cachedJson) {
    cachedJson = json
    let raw: Record<string, unknown> = {}
    try {
      const parsed: unknown = json ? JSON.parse(json) : {}
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed))
        raw = parsed as Record<string, unknown>
    } catch {}
    cachedSettings = resolveSettings(raw)
    unknownLanguage =
      typeof raw.language === 'string' &&
      raw.language !== cachedSettings.language
        ? raw.language
        : undefined
  }
  return cachedSettings
}

// The settings now, for code outside React (settings-registry.ts)
export function readSettings(): Settings {
  return getSnapshot()
}

// Change several settings at once, each through its resolver
export function writeSettingsPatch(patch: Partial<Settings>) {
  writeSettings(
    resolveSettings({ ...getSnapshot(), ...patch }),
    Object.hasOwn(patch, 'language'),
  )
}

// picked: settings.language is the user's choice now, not what an unknown one
// reads as
function writeSettings(settings: Settings, picked: boolean) {
  const language = picked ? undefined : unknownLanguage
  const json = JSON.stringify(language ? { ...settings, language } : settings)
  localStorage.setItem(STORAGE_KEY, json)
  unknownLanguage = language
  cachedJson = json
  cachedSettings = settings
  notifyListeners()
}

export function useSettings() {
  /* v8 ignore next */
  const settings = useSyncExternalStore(subscribe, getSnapshot, () => DEFAULTS)

  const updateSetting = useCallback(
    <K extends keyof Settings>(key: K, value: Settings[K]) => {
      writeSettings(
        {
          ...cachedSettings,
          // A language picked now, in Settings or on the welcome screen, is
          // not one to tell about: only a 'vi' saved before the whole app
          // spoke it shows the banner
          ...(key === 'language' && { languageNoticeSeen: true }),
          [key]: value,
        },
        key === 'language',
      )
    },
    [],
  )

  return { settings, updateSetting }
}
