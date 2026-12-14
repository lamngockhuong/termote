import {
  AppWindow,
  ArrowDownUp,
  Bell,
  ChevronLeft,
  ChevronRight,
  Command,
  Folder,
  Gauge,
  Info,
  Keyboard,
  Laptop,
  ListChecks,
  type LucideIcon,
  MessageCircleQuestion,
  MessageSquare,
  MessageSquareText,
  Palette,
  PanelLeft,
  Server,
  Smartphone,
  Sparkles,
  SquareTerminal,
  Trash2,
  X,
} from 'lucide-react'
import {
  type CSSProperties,
  Fragment,
  type ReactNode,
  type RefObject,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { CHAT_WIDTHS, type ChatWidth } from '../chat-width'
import { THEMES, useTheme } from '../contexts/theme-context'
import {
  onViewerEntryGone,
  useHistoryClose,
  viewerClosing,
} from '../hooks/use-history-close'
import { useIsMobile, useMediaQuery } from '../hooks/use-media-query'
import {
  fetchHcLayoutSource,
  fetchHcRestoreScreen,
  type HcLayoutSource,
  type HcLayoutSourceName,
  type HcRestoreScreen,
  RequestError,
  type StartAgentKind,
  setHcLayoutSource,
  setHcRestoreScreen,
} from '../hooks/use-mux-api'
import {
  type ChatSendKey,
  EDITOR_FONT_SIZES,
  EDITOR_TAB_SIZES,
  type EditorTabSize,
  FIND_EXCLUDES_DEFAULT,
  FIND_EXCLUDES_MAX,
  findExcludeProblem,
  type ImeSendBehavior,
  type PasteSource,
  POLL_INTERVAL_OPTIONS,
  type Settings,
  TASK_HISTORY_LINE_CHOICES,
} from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { MARKDOWN_STYLES, type MarkdownStyle } from '../markdown-style'
import { UI_ACCENTS, UI_STYLES, type UiAccent, type UiStyle } from '../ui-style'
import {
  AGENT_MODE_SETTING,
  type AgentModes,
  offeredModes,
  startModeOf,
} from '../utils/agent-modes'
import { STUCK_MINUTES_OPTIONS } from '../utils/agent-stuck'
import { badgeSupported } from '../utils/app-badge'
import type { AppCommand } from '../utils/app-commands'
import type { ServerInfo } from '../utils/app-update'
import { CHAT_LAYOUTS, type ChatLayout } from '../utils/chat-layout'
import { CHAT_TEXT_SIZES, resolveChatTextSize } from '../utils/chat-text-size'
import { isDesktop } from '../utils/desktop'
import {
  BUNDLED_MONO_FONTS,
  fontLabel,
  installedFonts,
  MONO_FONTS,
  UI_FONTS,
} from '../utils/font-detect'
import { NEW_TAB_VIEWS } from '../utils/new-tab-view'
import {
  needsHomeScreenApp,
  notificationSupport,
  notifyWorkerReady,
  requestNotify,
} from '../utils/notify-permission'
import {
  PLAN_LIMITS_MODES,
  PLAN_LIMITS_WINDOWS,
  type PlanLimitsMode,
  type PlanLimitsWindow,
} from '../utils/plan-limits'
import { isApplePlatform } from '../utils/platform'
import { serverErrorText } from '../utils/server-error'
import { SIDEBAR_LAYOUTS, type SidebarLayout } from '../utils/sidebar-layout'
import { resolveSidebarScale, SIDEBAR_SCALES } from '../utils/sidebar-scale'
import {
  TAB_GROUPS_LAYOUTS,
  type TabGroupsLayout,
} from '../utils/tab-groups-layout'
import { searchTerms } from '../utils/text-fold'
import {
  TOOLBAR_POSITIONS,
  type ToolbarPosition,
} from '../utils/toolbar-position'
import { resolveUiScale, UI_SCALES } from '../utils/ui-scale'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { AgentStartFlagsSection } from './agent-start-flags-section'
import { ClaudeHookSection } from './claude-hook-section'
import { DesktopAppSection } from './desktop-app-section'
import { DevicesSection } from './devices-section'
import { LogsSection } from './logs-section'
import { MachinesSection } from './machines-section'
import { PlanLimitsSection } from './plan-limits-section'
import { PromptTemplatesSection } from './prompt-templates-section'
import { ServerSection } from './server-section'
import { SettingsCard } from './settings-card'
import { ITEM_LIST } from './settings-item-list'
import {
  matchesSettings,
  NO_WORDS,
  SearchGate,
  SettingsGroupTexts,
  SettingsQuery,
  SettingsSearchBox,
  useMessageTexts,
  useSettingsWords,
} from './settings-search'
import { SettingsTransferSection } from './settings-transfer-section'
import { ShortcutsSection } from './shortcuts-section'
import { SigninsSection } from './signins-section'
import { SkillsSection } from './skills-section'
import { StartOptionsSection } from './start-options-section'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { SegmentedControl } from './ui/segmented-control'
import { Sheet } from './ui/sheet'
import { Switch } from './ui/switch'
import { UpdatesSection } from './updates-section'
import { UserTasksSection } from './user-tasks-section'

// A sheet of a group open over Settings (a template being edited, a
// confirmation): content is anything inside Settings
function childDialogOpen(content: HTMLElement | null): boolean {
  const settings = content?.closest('dialog')
  return [...document.querySelectorAll('dialog[open]')].some(
    (d) => d !== settings,
  )
}

// Mod+F, or / typed outside a field: to Settings' search box
function isSearchKey(e: KeyboardEvent): boolean {
  if (e.altKey) return false
  if (e.key === 'f' || e.key === 'F') {
    if (e.shiftKey) return false
    return isApplePlatform() ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
  }
  if (e.key !== '/' || e.ctrlKey || e.metaKey) return false
  const target = e.target instanceof Element ? e.target : null
  return !target?.closest(
    'input, textarea, select, [contenteditable]:not([contenteditable="false"])',
  )
}

// Which finished turns notify, in the order the choice lists them
const NOTIFY_DONE_MODES = ['off', 'long', 'always'] as const

interface Props {
  isOpen: boolean
  onClose: () => void
  settings: Settings
  onUpdateSetting: <K extends keyof Settings>(
    key: K,
    value: Settings[K],
  ) => void
  // The label of the machine open, '' or absent for this server: plan
  // limits are that machine's
  machine?: string
  // Shows the welcome screen again (closing Settings)
  onShowWelcome?: () => void
  // Starts the tour (closing Settings)
  onStartTour?: () => void
  // The updates in About: what the server runs, and the reload to its page
  updates?: {
    server: ServerInfo | null
    stale: boolean
    reloading: boolean
    onReload: () => void
    onRunUpdate?: () => Promise<string | undefined>
    runInApp?: boolean
    onUpdateApp?: () => Promise<string | undefined>
    backend?: { onRun?: (name: string) => Promise<string | undefined> }
    machine?: { label: string; onRun?: () => Promise<string | undefined> }
  }
  onClearHistory?: () => void
  historyCount?: number
  // Backend has a paste buffer (caps.copyMode); false hides the paste source choice
  tmuxBufferSupported?: boolean
  // Name of the backend's paste buffer in the option label (e.g. "tmux buffer");
  // the backend name is not known here, so the default stays generic.
  pasteBufferLabel?: string
  // Backend lets this device take over the pane size (caps.driveSize)
  driveSizeSupported?: boolean
  // Herdr tabs can show their panes side by side on this device
  layoutViewSupported?: boolean
  // herdr-core answers (mux.backend hc) and this device may change it: the
  // restore_screen row asks the server whether the core reads it
  hcRestoreScreen?: boolean
  // herdr-core answers and this device may change it: the layout source row
  // asks the server; a change it made calls onHcLayoutSourceChange, so the
  // snapshot (and what the layout offers) follows at once.
  hcLayoutSource?: boolean
  onHcLayoutSourceChange?: () => void
  // The server sends Web Push (caps.push); turning notifications on then
  // subscribes this device, turning them off unsubscribes it.
  pushAvailable?: boolean
  onEnableNotify?: () => Promise<unknown>
  onDisableNotify?: () => void
  // View-only role: nothing here may change the server (no notifications,
  // which would subscribe this device to Web Push)
  readOnly?: boolean
  // The Devices group: pair, list and revoke devices (caps.devices, full)
  devices?: boolean
  // The Signed-in browsers group: list and sign out the browsers signed in
  // with the password (caps.signins, full)
  signins?: boolean
  // The Prompt templates group (caps.templates); view-only lists and exports
  templates?: boolean
  // The Tasks group: the lines read for Send to agent (caps.tasks) and the
  // user's tasks (caps.userTasks); a full client only
  tasks?: boolean
  userTasks?: boolean
  // Agents start in a permission mode (agentModesOf): the modes this client
  // may pick, in Chat
  agentStartModes?: AgentModes
  // Log out, for Signed-in browsers to sign this browser out with, and in
  // the desktop app the first Sign out button of Devices & sign-in
  onLogout?: () => Promise<void> | void
  // Log out and clear what this device keeps; given when the server has
  // sign-in (caps.auth), which the desktop app's Sign out card needs
  onLogoutClear?: () => Promise<void> | void
  // Group to show when the sheet opens (About's "Check for updates")
  initialGroup?: SettingsGroupId
  // Desktop: the commands whose keys the Shortcuts group changes
  shortcuts?: AppCommand[]
}

// The mode each agent starts in, one row per agent
const AGENT_MODE_ROWS: { kind: StartAgentKind; title: MessageKey }[] = [
  { kind: 'claude', title: 'settings.agentModeClaude' },
  { kind: 'codex', title: 'settings.agentModeCodex' },
  { kind: 'opencode', title: 'settings.agentModeOpencode' },
]

const CONTROL =
  'h-9 rounded-control border border-border bg-bg text-[13px] text-fg pointer-coarse:h-touch'

// One line of a settings group: the title (and hint) on the left, the control
// on the right; `stack` puts the control under the title instead, for a choice
// of three or more. `htmlFor` makes the title the label of a text field.
// During a search it matches on its title (in English too), its hint as shown
// and its keywords; one that does not is hidden, not unmounted, so what was
// typed in it stays.
function SettingsRow({
  title,
  desc,
  keywords,
  htmlFor,
  layout = 'inline',
  children,
}: {
  title: MessageKey
  desc?: string
  // Other words people look for it by
  keywords?: MessageKey
  htmlFor?: string
  layout?: 'inline' | 'stack'
  children: ReactNode
}) {
  const { t } = useT()
  const words = useSettingsWords()
  const texts = useMessageTexts()
  const groupTexts = useContext(SettingsGroupTexts)
  const found =
    words.length === 0 ||
    matchesSettings(words, [...texts(title, keywords), desc, ...groupTexts])
  const titleClass =
    'block text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]'
  return (
    <div
      // The key: where a search result lands
      data-setting={title}
      hidden={!found}
      className={`flex px-4 py-2.5 ui-native:bg-surface-raised data-landed:ring-2 data-landed:ring-inset data-landed:ring-accent motion-safe:transition-shadow ${
        layout === 'stack'
          ? 'flex-col gap-2'
          : 'min-h-14 flex-wrap items-center gap-x-3 gap-y-2'
      }`}
    >
      <div className={layout === 'stack' ? '' : 'min-w-0 flex-1 basis-40'}>
        {htmlFor ? (
          <label htmlFor={htmlFor} className={titleClass}>
            {t(title)}
          </label>
        ) : (
          <p className={`m-0 ${titleClass}`}>{t(title)}</p>
        )}
        {desc && <p className="m-0 text-[12px] text-fg-muted">{desc}</p>}
      </div>
      {children}
    </div>
  )
}

// herdr-core's restore_screen, a line of the core's own config.toml that
// every hc client of the user reads: shown only where the core answering
// reads it. A refusal shows its sentence; the switch keeps what the server
// last said.
function HcRestoreScreenRow() {
  const { t } = useT()
  const [state, setState] = useState<HcRestoreScreen | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    let live = true
    fetchHcRestoreScreen()
      .then((s) => live && setState(s))
      .catch(() => live && setState(null))
    return () => {
      live = false
    }
  }, [])
  if (!state?.supported) return null
  const change = async (on: boolean) => {
    setBusy(true)
    setError(null)
    try {
      setState(await setHcRestoreScreen(on))
    } catch (err) {
      setError(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('errors.unknown'),
      )
    } finally {
      setBusy(false)
    }
  }
  return (
    <SettingsRow
      title="settings.hcRestoreScreen"
      desc={t('settings.hcRestoreScreenDesc', {
        path: visibleUnsafe(state.path ?? ''),
      })}
    >
      <Switch
        label={t('settings.hcRestoreScreen')}
        checked={state.on}
        disabled={busy || !state.readable}
        onChange={(v) => void change(v)}
      />
      {(error || !state.readable) && (
        <p role="alert" className="m-0 w-full text-[12px] text-danger">
          {error ?? t('errors.hc_config_unreadable')}
        </p>
      )}
    </SettingsRow>
  )
}

const HC_LAYOUT_SOURCES: HcLayoutSourceName[] = ['termote', 'herdr-app']

// herdr-core's layout source: Termote's own layout or herdr-app's, kept in
// the core for every client. Off (with why) where this browser may not
// change it, or the core's layout is not one Termote reads.
function HcLayoutSourceRow({ onChange }: { onChange?: () => void }) {
  const { t } = useT()
  const [state, setState] = useState<HcLayoutSource | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    let live = true
    fetchHcLayoutSource()
      .then((s) => live && setState(s))
      .catch(() => live && setState(null))
    return () => {
      live = false
    }
  }, [])
  if (!state?.supported) return null
  const off = busy || !state.readable || !state.changeable
  const change = async (source: HcLayoutSourceName) => {
    if (off || source === state.source) return
    setBusy(true)
    setError(null)
    try {
      setState(await setHcLayoutSource(source))
      onChange?.()
    } catch (err) {
      setError(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('errors.unknown'),
      )
    } finally {
      setBusy(false)
    }
  }
  const why = !state.readable
    ? t('errors.own_layout_unknown')
    : !state.changeable
      ? t('settings.hcLayoutSourceNotChangeable')
      : null
  return (
    <SettingsRow
      title="settings.hcLayoutSource"
      desc={t('settings.hcLayoutSourceDesc')}
    >
      <fieldset disabled={off} className="m-0 min-w-0 border-0 p-0">
        <SegmentedControl
          label={t('settings.hcLayoutSource')}
          options={HC_LAYOUT_SOURCES.map((s) => ({
            value: s,
            content: t(
              s === 'termote'
                ? 'settings.hcLayoutSourceTermote'
                : 'settings.hcLayoutSourceHerdrApp',
            ),
          }))}
          value={state.source ?? ('' as HcLayoutSourceName)}
          onChange={(v) => void change(v)}
        />
      </fieldset>
      {(error || why) && (
        <p role="alert" className="m-0 w-full text-[12px] text-danger">
          {error ?? why}
        </p>
      )}
    </SettingsRow>
  )
}

// A titled block of rows. Only the group picked shows: in the left rail on
// desktop, from the list of groups on a phone. During a search every group
// shows under a button that opens it, and the CSS hides one with nothing
// found; a group whose title matched shows whole.
function SettingsGroup({
  id,
  titleKey,
  keywords,
  icon: Icon,
  active,
  searching = false,
  onOpen,
  cards = false,
  children,
}: {
  id: string
  titleKey: MessageKey
  // Words for what the group holds beyond its rows (buttons, a section)
  keywords?: MessageKey
  icon: LucideIcon
  active: boolean
  searching?: boolean
  // From the results: opens the group at the row found first, if any
  onOpen?: (row: string | null, byKeyboard: boolean) => void
  // cards: the rows draw their own lists (several cards, each titled)
  cards?: boolean
  children: ReactNode
}) {
  const { t } = useT()
  const headingId = useId()
  const words = useSettingsWords()
  const texts = useMessageTexts()
  const groupTexts = texts(titleKey, keywords)
  const titleFound =
    searching && words.length > 0 && matchesSettings(words, groupTexts)
  const title = t(titleKey)
  // While searching, the hairline goes between the rows that show: a hidden
  // last row would leave the one above it with a line of its own
  const list =
    searching && !titleFound
      ? 'border-y border-border *:border-border [&>:not([hidden])~:not([hidden])]:border-t ui-native:mx-4 ui-native:overflow-hidden ui-native:rounded-panel ui-native:border-0 ui-neutral:mx-4 ui-neutral:rounded-panel ui-neutral:border'
      : ITEM_LIST
  return (
    <section
      data-group={id}
      data-found={titleFound ? '' : undefined}
      aria-labelledby={headingId}
      className={`pb-3 pt-3 ${active ? '' : 'hidden'} ${
        searching
          ? '[&:not([data-found]):not(:has([data-setting]:not([hidden])))]:hidden'
          : ''
      }`}
    >
      {/* The rail (desktop) or the sheet's title (phone) already names the
          group, so only a screen reader hears the heading; pt-3 keeps the
          gap it left, so the rows' top line does not run into the header's */}
      <h3
        id={headingId}
        className="m-0 px-4 pb-1.5 pt-3 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle sr-only"
      >
        {title}
      </h3>
      {searching && (
        <button
          type="button"
          data-search-group={id}
          aria-label={t('settings.searchOpenGroup', { group: title })}
          onClick={(e) => {
            const row = titleFound
              ? null
              : e.currentTarget
                  .closest('section')
                  ?.querySelector('[data-setting]:not([hidden])')
                  ?.getAttribute('data-setting')
            onOpen?.(row ?? null, e.detail === 0)
          }}
          className={`mb-1.5 flex w-full items-center gap-2 px-4 py-1.5 text-left text-[13px] font-semibold text-fg-muted hover:text-fg ui-terminal:font-label ${FOCUS_RING} focus-visible:-outline-offset-2`}
        >
          <Icon size={14} aria-hidden="true" className="shrink-0" />
          <span className="min-w-0 flex-1">{title}</span>
          <ChevronRight
            size={14}
            aria-hidden="true"
            className="shrink-0 text-fg-subtle"
          />
        </button>
      )}
      <SettingsQuery.Provider value={titleFound ? NO_WORDS : words}>
        <SettingsGroupTexts.Provider value={searching ? groupTexts : NO_WORDS}>
          {cards ? children : <div className={list}>{children}</div>}
        </SettingsGroupTexts.Provider>
      </SettingsQuery.Provider>
    </section>
  )
}

// A phone's way back from a group to the list: the ‹ before the title, and
// Back (a gesture, a button, Android's) through an entry of its own in the
// history, taken off again however the group is left. useHistoryClose keeps
// one such entry for the whole page; Settings is modal, so no image viewer
// can open over it and hold the other.
function PhoneBackButton({
  onBack,
  backRef,
  byKeyboard,
}: {
  onBack: () => void
  // Lets Android's Back, which reaches the dialog as a close request, take
  // the same way
  backRef: RefObject<(() => void) | null>
  // Set when Enter or Space pressed it (a click with no detail)
  byKeyboard: RefObject<boolean>
}) {
  const { t } = useT()
  const back = useHistoryClose(onBack)
  useEffect(() => {
    backRef.current = back
    return () => {
      backRef.current = null
    }
  }, [back, backRef])
  return (
    <IconButton
      aria-label={t('settings.back')}
      data-phone-back=""
      onClick={(e) => {
        byKeyboard.current = e.detail === 0
        back()
      }}
    >
      <ChevronLeft size={20} aria-hidden="true" />
    </IconButton>
  )
}

// A font: picked from the fonts shipped with Termote (the terminal's only) or
// the listed fonts installed on this device (font-detect.ts), each shown in
// itself, or typed under Other…. A typed name
// is saved on blur or Enter, so the terminal is not re-measured (and the pane
// resized) on every keystroke.
const OTHER_FONT = '\u0000other'

function TerminalFontRow({
  value,
  onSave,
  id = 'terminal-font',
  title = 'settings.font',
  keywords = 'settings.keywords.font',
  descKey = 'settings.fontDesc',
  // i18n-ignore: a font's name
  placeholder = 'JetBrainsMono Nerd Font',
  fonts = MONO_FONTS,
  bundled = BUNDLED_MONO_FONTS,
  generic = 'monospace',
}: {
  value: string
  onSave: (value: string) => void
  id?: string
  title?: MessageKey
  keywords?: MessageKey
  descKey?: MessageKey
  placeholder?: string
  fonts?: readonly string[]
  bundled?: readonly string[]
  generic?: string
}) {
  const { t } = useT()
  const installed = useMemo(
    () => installedFonts(fonts).filter((f) => !bundled.includes(f)),
    [fonts, bundled],
  )
  const listed =
    value === '' || bundled.includes(value) || installed.includes(value)
  const option = (f: string) => (
    <option key={f} value={f} style={{ fontFamily: `"${f}", ${generic}` }}>
      {fontLabel(f)}
    </option>
  )
  // Other… follows the saved font when it changes (an import, another
  // device), and stays as picked while it does not
  const [other, setOther] = useState(!listed)
  const [shown, setShown] = useState(value)
  if (shown !== value) {
    setShown(value)
    setOther(!listed)
  }
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  const nameRef = useRef<HTMLInputElement>(null)
  const save = () => {
    const next = draft.trim()
    if (next !== value) onSave(next)
  }
  const pick = (v: string) => {
    if (v === OTHER_FONT) {
      setOther(true)
      requestAnimationFrame(() => nameRef.current?.focus())
      return
    }
    setOther(false)
    if (v !== value) onSave(v)
  }
  return (
    <SettingsRow
      title={title}
      keywords={keywords}
      desc={t(descKey)}
      htmlFor={id}
    >
      <div className="flex flex-wrap items-center justify-end gap-2">
        <select
          id={id}
          value={other ? OTHER_FONT : value}
          onChange={(e) => pick(e.target.value)}
          className={`w-44 px-2 ${CONTROL} ${FOCUS_RING}`}
        >
          <option value="">{t('settings.fontDefault')}</option>
          <optgroup label={t('settings.fontBundled')}>
            {bundled.map(option)}
          </optgroup>
          {installed.length > 0 && (
            <optgroup label={t('settings.fontInstalled')}>
              {installed.map(option)}
            </optgroup>
          )}
          <option value={OTHER_FONT}>{t('settings.fontOther')}</option>
        </select>
        {other && (
          <input
            ref={nameRef}
            type="text"
            aria-label={t('settings.fontName')}
            value={draft}
            placeholder={placeholder}
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            onChange={(e) => setDraft(e.target.value)}
            onBlur={save}
            onKeyDown={(e) => e.key === 'Enter' && save()}
            className={`w-44 px-2 ui-terminal:font-label ${CONTROL} ${FOCUS_RING}`}
          />
        )}
      </div>
    </SettingsRow>
  )
}

// The folder names a file search never enters: each removable, one added at
// a time (refused with the reason), and the defaults back in one press.
function ExcludedFoldersRow({
  value,
  onSave,
}: {
  value: string[]
  onSave: (value: string[]) => void
}) {
  const { t } = useT()
  const [name, setName] = useState('')
  const [problem, setProblem] = useState<string>()
  const inputId = useId()
  const errorId = useId()
  const excludeProblem = (n: string) => {
    const key = findExcludeProblem(n)
    return key && t(key)
  }
  const add = () => {
    const next = name.trim()
    const why =
      excludeProblem(next) ??
      (value.includes(next) ? t('settings.excluded.listed') : undefined) ??
      (value.length >= FIND_EXCLUDES_MAX
        ? t('settings.excluded.max', { max: FIND_EXCLUDES_MAX })
        : undefined)
    if (why) {
      setProblem(why)
      return
    }
    onSave([...value, next])
    setName('')
  }
  const isDefault =
    value.length === FIND_EXCLUDES_DEFAULT.length &&
    value.every((v, i) => v === FIND_EXCLUDES_DEFAULT[i])
  return (
    <SettingsRow
      title="settings.excluded"
      keywords="settings.keywords.excluded"
      desc={t('settings.excludedDesc')}
      htmlFor={inputId}
      layout="stack"
    >
      <ul
        aria-label={t('settings.excluded.list')}
        className="flex flex-wrap gap-1.5"
      >
        {value.map((v) => (
          <li
            key={v}
            className="flex items-center gap-0.5 rounded-control border border-border bg-bg pl-2 font-term text-[12px] text-fg"
          >
            {v}
            <IconButton
              size="sm"
              variant="ghost"
              aria-label={t('settings.excluded.remove', { name: v })}
              onClick={() => onSave(value.filter((x) => x !== v))}
            >
              <X size={12} aria-hidden="true" />
            </IconButton>
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap items-center gap-2">
        <input
          id={inputId}
          type="text"
          value={name}
          placeholder={t('settings.excluded.placeholder')}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          aria-invalid={problem ? true : undefined}
          aria-describedby={problem ? errorId : undefined}
          onChange={(e) => {
            setName(e.target.value)
            setProblem(undefined)
          }}
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return
            e.preventDefault()
            add()
          }}
          className={`w-40 px-2 font-term ${CONTROL} ${FOCUS_RING}`}
        />
        <Button size="sm" onClick={add}>
          {t('settings.excluded.add')}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          disabled={isDefault}
          onClick={() => {
            onSave(FIND_EXCLUDES_DEFAULT)
            setProblem(undefined)
          }}
        >
          {t('settings.excluded.reset')}
        </Button>
      </div>
      {problem && (
        <p id={errorId} role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
    </SettingsRow>
  )
}

const formatSeconds = (s: number, t: Translate<MessageKey>) =>
  s >= 60
    ? t('settings.pollMinutes', { n: s / 60 })
    : t('settings.pollSeconds', { n: s })

const IME_SEND_OPTIONS: {
  value: ImeSendBehavior
  label: MessageKey
  desc: MessageKey
}[] = [
  {
    value: 'send-only',
    label: 'settings.ime.sendOnly',
    desc: 'settings.ime.sendOnlyDesc',
  },
  {
    value: 'send-enter',
    label: 'settings.ime.sendEnter',
    desc: 'settings.ime.sendEnterDesc',
  },
]

const CHAT_SEND_OPTIONS: {
  value: ChatSendKey
  label: MessageKey
  desc: MessageKey
}[] = [
  {
    value: 'ctrl-enter',
    label: 'settings.chatSend.ctrlEnter',
    desc: 'settings.chatSend.ctrlEnterDesc',
  },
  {
    value: 'enter',
    label: 'settings.chatSend.enter',
    desc: 'settings.chatSend.enterDesc',
  },
]

function pasteSourceOptions(
  bufferLabel: string,
  t: Translate<MessageKey>,
): {
  value: PasteSource
  label: string
  desc: string
}[] {
  return [
    {
      value: 'clipboard',
      label: t('settings.paste.clipboard'),
      desc: t('settings.paste.clipboardDesc'),
    },
    {
      // The stored value stays 'tmux' (the localStorage schema is unchanged)
      value: 'tmux',
      label: bufferLabel,
      desc: t('settings.paste.bufferDesc'),
    },
  ]
}

// Notify when an agent needs me. Turning it on asks for the permission first
// thing in the click (Safari asks only from a gesture), then subscribes this
// device to Web Push in the same click when the server sends it; it stays
// off while the browser blocks notifications or the active service worker
// predates the click handler.
function NotifyAgentsRow({
  enabled,
  onChange,
  pushAvailable,
  onEnable,
  onDisable,
}: {
  enabled: boolean
  onChange: (on: boolean) => void
  pushAvailable: boolean
  onEnable?: () => Promise<unknown>
  onDisable?: () => void
}) {
  const { t } = useT()
  const [permission, setPermission] = useState(notificationSupport)
  // undefined while the worker is asked
  const [workerReady, setWorkerReady] = useState<boolean>()
  const [homeScreenOnly] = useState(needsHomeScreenApp)
  useEffect(() => {
    let live = true
    notifyWorkerReady().then((ready) => {
      if (live) setWorkerReady(ready)
    })
    return () => {
      live = false
    }
  }, [])
  if (permission === 'unsupported' && !homeScreenOnly) return null
  const checked = enabled && permission === 'granted'
  const desc = t(
    homeScreenOnly
      ? 'settings.notify.homeScreen'
      : permission === 'denied'
        ? 'settings.notify.denied'
        : workerReady === false
          ? 'settings.notify.reload'
          : 'settings.notify.desc',
  )
  const toggle = async (on: boolean) => {
    if (!on) {
      onChange(false)
      onDisable?.()
      return
    }
    const result = await requestNotify()
    setPermission(result)
    if (result !== 'granted') return
    // Nothing awaited between the permission and the subscribe.
    const subscribed = pushAvailable ? onEnable?.() : undefined
    onChange(true)
    await subscribed
  }
  return (
    <SettingsRow
      title="settings.notify"
      keywords="settings.keywords.notify"
      desc={desc}
    >
      <Switch
        label={t('settings.notify')}
        checked={checked}
        disabled={
          !checked &&
          (homeScreenOnly || permission === 'denied' || !workerReady)
        }
        onChange={toggle}
      />
    </SettingsRow>
  )
}

// Light, dark or the system's: the same choice as the palette's commands,
// saved by the theme context rather than with the other settings
function ThemeRow() {
  const { t } = useT()
  const { theme, setTheme } = useTheme()
  return (
    <SettingsRow
      title="shell.menu.theme"
      keywords="settings.keywords.theme"
      layout="stack"
    >
      <SegmentedControl
        label={t('shell.menu.theme')}
        options={THEMES.map(({ value, label, Icon }) => ({
          value,
          label: t(label),
          content: (
            <>
              <Icon size={14} aria-hidden="true" className="mr-1.5" />
              {t(label)}
            </>
          ),
        }))}
        value={theme}
        onChange={setTheme}
        className="self-start"
      />
    </SettingsRow>
  )
}

// A tiny drawing of each style's shape: corner radius, hairline or raised.
const STYLE_PREVIEW: Record<UiStyle, string> = {
  terminal: 'rounded-[2px] border border-border-strong bg-bg',
  native: 'rounded-[6px] bg-surface-raised shadow-sm ring-1 ring-border',
  neutral: 'rounded-[4px] border border-border-strong bg-surface',
}

// Its own accent, not bg-accent: a chosen accent color would paint all three
function StylePreview({ style }: { style: UiStyle }) {
  const { accent } = UI_STYLES.find((s) => s.id === style)!
  return (
    <span
      aria-hidden="true"
      data-preview={style}
      className={`mr-1.5 flex h-4 w-6 flex-col justify-center gap-0.5 px-1 ${STYLE_PREVIEW[style]}`}
    >
      <span
        data-preview-accent
        className="h-0.5 w-full rounded-full bg-(--preview-light) dark:bg-(--preview-dark)"
        style={
          {
            '--preview-light': accent.light,
            '--preview-dark': accent.dark,
          } as CSSProperties
        }
      />
      <span className="h-0.5 w-2/3 rounded-full bg-fg-subtle" />
    </span>
  )
}

const CHAT_WIDTH_LABEL: Record<ChatWidth, MessageKey> = {
  narrow: 'settings.chatWidth.narrow',
  default: 'settings.chatWidth.default',
  wide: 'settings.chatWidth.wide',
  full: 'settings.chatWidth.full',
}

const MARKDOWN_STYLE_LABEL: Record<MarkdownStyle, MessageKey> = {
  plain: 'settings.markdownStyle.plain',
  editorial: 'settings.markdownStyle.editorial',
  tinted: 'settings.markdownStyle.tinted',
  colorful: 'settings.markdownStyle.colorful',
}

// Each Markdown style drawn small: a heading, a line with inline code and a
// quoted list item, in the colors the rules of index.css give them
const TINT = (token: string, part: number, base: string) =>
  `color-mix(in srgb, var(--color-md-${token}) ${part}%, var(--color-${base}))`
const MARKDOWN_PREVIEW: Record<
  MarkdownStyle,
  {
    heading: string
    rule?: boolean
    code: string
    quote: string
    marker: string
  }
> = {
  plain: {
    heading: 'var(--color-fg)',
    code: 'color-mix(in srgb, var(--color-fg) 25%, transparent)',
    quote: 'var(--color-border-strong)',
    marker: 'var(--color-fg-subtle)',
  },
  editorial: {
    heading: 'var(--color-fg)',
    rule: true,
    code: 'color-mix(in srgb, var(--color-accent) 45%, transparent)',
    quote: 'var(--color-accent)',
    marker: 'var(--color-accent)',
  },
  tinted: {
    heading: TINT('heading', 45, 'fg'),
    code: TINT('code', 45, 'fg'),
    quote: TINT('subheading', 55, 'border'),
    marker: TINT('heading', 45, 'fg'),
  },
  colorful: {
    heading: 'var(--color-md-heading)',
    code: 'var(--color-md-code)',
    quote: 'var(--color-md-subheading)',
    marker: 'var(--color-md-heading)',
  },
}

function MarkdownStylePreview({ style }: { style: MarkdownStyle }) {
  const p = MARKDOWN_PREVIEW[style]
  const text = 'h-1 rounded-full bg-fg-subtle/50'
  return (
    <span
      aria-hidden="true"
      data-markdown-preview={style}
      className="flex h-14 flex-col justify-center gap-1.5 rounded-[calc(var(--radius-control)-2px)] bg-bg px-2.5 ring-1 ring-border"
    >
      <span
        className="h-1.5 w-1/2 rounded-full"
        style={{ background: p.heading }}
      />
      {p.rule && <span className="-mt-0.5 h-px w-full bg-border" />}
      <span className="flex items-center gap-1">
        <span className={`${text} w-1/4`} />
        <span
          className="h-1.5 w-1/4 rounded-full"
          style={{ background: p.code }}
        />
        <span className={`${text} w-1/5`} />
      </span>
      <span
        className={`flex h-3 items-center gap-1 border-l-2 pl-1 ${style === 'editorial' ? 'bg-accent-soft' : ''}`}
        style={{ borderColor: p.quote }}
      >
        <span
          className="size-1 shrink-0 rounded-full"
          style={{ background: p.marker }}
        />
        <span className={`${text} w-1/2`} />
      </span>
    </span>
  )
}

const PLAN_LIMITS_MODE_LABEL: Record<PlanLimitsMode, MessageKey> = {
  off: 'settings.planLimits.off',
  used: 'settings.planLimits.used',
  remaining: 'settings.planLimits.remaining',
}

const PLAN_LIMITS_WINDOW_LABEL: Record<PlanLimitsWindow, MessageKey> = {
  weekly: 'settings.planLimitsWindow.weekly',
  session: 'settings.planLimitsWindow.session',
}

const CHAT_LAYOUT_LABEL: Record<ChatLayout, MessageKey> = {
  bubbles: 'settings.chatLayout.bubbles',
  cards: 'settings.chatLayout.cards',
  classic: 'settings.chatLayout.classic',
}

const SIDEBAR_LAYOUT_LABEL: Record<SidebarLayout, MessageKey> = {
  detailed: 'settings.sidebarLayout.detailed',
  compact: 'settings.sidebarLayout.compact',
}

const TAB_GROUPS_LAYOUT_LABEL: Record<TabGroupsLayout, MessageKey> = {
  inline: 'settings.tabGroupsLayout.inline',
  row: 'settings.tabGroupsLayout.row',
}

const TOOLBAR_POSITION_LABEL: Record<ToolbarPosition, MessageKey> = {
  header: 'settings.toolbarPosition.header',
  right: 'settings.toolbarPosition.right',
}

const STYLE_LABEL: Record<UiStyle, MessageKey> = {
  neutral: 'settings.style.neutral',
  terminal: 'settings.style.terminal',
  native: 'settings.style.native',
}

const ACCENT_LABEL: Record<UiAccent, MessageKey> = {
  auto: 'settings.accent.auto',
  indigo: 'settings.accent.indigo',
  blue: 'settings.accent.blue',
  teal: 'settings.accent.teal',
  green: 'settings.accent.green',
  orange: 'settings.accent.orange',
  pink: 'settings.accent.pink',
  violet: 'settings.accent.violet',
}

// A dot half in the light color, half in the dark one. Follow style shows
// the current style's own accent, which bg-accent no longer is once a color
// is chosen.
function AccentDot({ accent, style }: { accent: UiAccent; style: UiStyle }) {
  const own = UI_STYLES.find((s) => s.id === style)!.accent
  const color = UI_ACCENTS.find((a) => a.id === accent)!
  const [light, dark] =
    'light' in color ? [color.light[0], color.dark[0]] : [own.light, own.dark]
  return (
    <span
      aria-hidden="true"
      data-accent-dot={accent}
      className="block size-7 rounded-full ring-1 ring-border"
      style={{
        background: `linear-gradient(90deg, ${light} 50%, ${dark} 50%)`,
      }}
    />
  )
}

// The pages of Settings, in the order of the rail. Not stored anywhere: a
// page opened from elsewhere (a command, the welcome screen) names its id.
export type SettingsGroupId =
  | 'appearance'
  | 'layout'
  | 'chat'
  | 'terminal'
  | 'keyboard'
  | 'shortcuts'
  | 'notifications'
  | 'files'
  | 'usage'
  | 'claudeQuestions'
  | 'templates'
  | 'tasks'
  | 'skills'
  | 'server'
  | 'machines'
  | 'devices'
  | 'desktopApp'
  | 'data'
  | 'about'

// The runs of pages the rail sets apart: the first and the last have no
// heading, the two between them do
type SettingsCluster = 'general' | 'agents' | 'connections' | 'more'

const CLUSTERS: SettingsCluster[] = ['general', 'agents', 'connections', 'more']

const CLUSTER_TITLE: Partial<Record<SettingsCluster, MessageKey>> = {
  agents: 'settings.cluster.agents',
  connections: 'settings.cluster.connections',
}

interface GroupDef {
  id: SettingsGroupId
  cluster: SettingsCluster
  titleKey: MessageKey
  // Searched with the title: what the group holds that is not a row
  keywords?: MessageKey
  // Before the title in the list of groups, so a long list scans by shape
  icon: LucideIcon
  rows: ReactNode
  // The rows draw their own cards rather than sit in one list
  cards?: boolean
  // Under the title in a phone's list: what the group is set to now
  summary?: string
}

const LANGUAGE_LABEL: Record<Settings['language'], MessageKey> = {
  auto: 'settings.languageAuto',
  en: 'common.english',
  vi: 'common.vietnamese',
}

export function SettingsModal({
  isOpen,
  onClose,
  settings,
  onUpdateSetting,
  machine,
  onShowWelcome,
  onStartTour,
  updates,
  onClearHistory,
  historyCount = 0,
  tmuxBufferSupported = true,
  pasteBufferLabel,
  driveSizeSupported = false,
  layoutViewSupported = false,
  hcRestoreScreen = false,
  hcLayoutSource = false,
  onHcLayoutSourceChange,
  pushAvailable = false,
  onEnableNotify,
  onDisableNotify,
  readOnly = false,
  devices = false,
  signins = false,
  templates = false,
  tasks = false,
  userTasks = false,
  agentStartModes,
  onLogout,
  onLogoutClear,
  initialGroup,
  shortcuts,
}: Props) {
  const { t } = useT()
  const { theme } = useTheme()
  const isMobile = useIsMobile()
  const coarse = useMediaQuery('(pointer: coarse)')
  const [activeGroup, setActiveGroup] = useState<SettingsGroupId>('appearance')
  // A phone shows the list of groups, or one group with a way back to it
  const [phoneList, setPhoneList] = useState(true)
  // Bumped when a browser is signed out, whose paired devices go with it
  const [devicesReload, setDevicesReload] = useState(0)
  const navId = useId()
  const contentRef = useRef<HTMLDivElement>(null)
  const groupsRef = useRef<HTMLDivElement>(null)
  // The group a phone just left, to focus in the list again
  const leftGroup = useRef<SettingsGroupId | null>(null)
  // The search box's text; a search shows on desktop, and on a phone in place
  // of the list of groups (a group opened from it keeps the text, so Back
  // shows the same results)
  const [query, setQuery] = useState('')
  const boxRef = useRef<HTMLInputElement>(null)
  // A group opened from the results, and the row to land on in it
  // keyboard: Enter or Space opened it (a phone's own focus moves reset the
  // flag they share before the landing reads it)
  const landing = useRef<{
    group: SettingsGroupId
    row: string | null
    keyboard: boolean
  } | null>(null)
  const resultsId = useId()

  // Each opening starts over: at the group it is given (About's "Check for
  // updates"), picked in the rail and opened on a phone, or at the list. Set
  // while rendering, so a phone never draws the list first.
  const openKey = isOpen ? (initialGroup ?? '') : null
  const [seenKey, setSeenKey] = useState<string | null>(null)
  if (openKey !== seenKey) {
    setSeenKey(openKey)
    setPhoneList(!initialGroup || !isOpen)
    setQuery('')
    landing.current = null
    if (isOpen && initialGroup) setActiveGroup(initialGroup)
  }
  // Down to a phone's width while open: back at the list
  const [wasMobile, setWasMobile] = useState(isMobile)
  if (isMobile !== wasMobile) {
    setWasMobile(isMobile)
    if (isMobile) setPhoneList(true)
  }
  const phoneGroup = isOpen && isMobile && !phoneList
  const words = useMemo(() => searchTerms(query), [query])
  const searching = words.length > 0 && (!isMobile || phoneList)
  const searchingRef = useRef(searching)
  searchingRef.current = searching
  // The box shows text, even blanks only: Escape empties it first
  const clearableRef = useRef(false)
  clearableRef.current = query !== '' && (!isMobile || phoneList)

  // A group just opened from the list, to focus its way back
  const enteredGroup = useRef(false)
  // Whether the last move between the list and a group came from a key.
  // Focus still moves on a tap, but without a ring: Safari draws one for any
  // focus() that follows a touch.
  const byKeyboard = useRef(false)
  // Set while a tap waits for the Back of the group just left
  const stopWaiting = useRef<(() => void) | null>(null)
  useEffect(() => () => stopWaiting.current?.(), [])

  const openGroup = (id: SettingsGroupId) => {
    setActiveGroup(id)
    if (!isMobile) return
    // The entry of the group just left is still being popped: one pushed
    // now would sit on top of it, and its popstate would close the new group.
    // Open once it is gone; another tap meanwhile only changes the group.
    if (viewerClosing()) {
      stopWaiting.current ??= onViewerEntryGone(() => {
        stopWaiting.current?.()
        stopWaiting.current = null
        enteredGroup.current = true
        setPhoneList(false)
      })
      return
    }
    enteredGroup.current = true
    setPhoneList(false)
  }

  // Bumped to push the group's history entry again (a new PhoneBackButton)
  const [historyKey, setHistoryKey] = useState(0)
  const phoneBack = useRef<(() => void) | null>(null)

  const backToList = () => {
    // Back while a sheet of the group is open over it (a template being
    // edited, a confirmation): that sheet is the top layer, so the group
    // stays, with a new entry for the next Back; the sheet closes by its
    // own buttons. Leaving the group would drop what was typed in it.
    if (childDialogOpen(contentRef.current)) {
      setHistoryKey((k) => k + 1)
      return
    }
    leftGroup.current = activeGroup
    setPhoneList(true)
  }

  // Escape closes Settings at either level. Android's Back reaches the dialog
  // as the same close request (cancel) without the key, and leaves a group
  // for the list as Back of the history does.
  // Escape with results showing empties the box first; Mod+F, and / outside
  // a field, go to the box (a phone in a group back at the list first).
  const escapePressed = useRef(false)
  // Set while a phone goes back to the list to search
  const toBox = useRef(false)
  useEffect(() => {
    if (!isOpen) return
    const onKey = (e: KeyboardEvent) => {
      // A sheet over Settings takes its own keys
      const child = childDialogOpen(contentRef.current)
      if (!child && isSearchKey(e)) {
        e.preventDefault()
        if (phoneBack.current) {
          toBox.current = true
          phoneBack.current()
        } else boxRef.current?.focus()
        return
      }
      if (e.key !== 'Escape') return
      // Not the Escape that ends an IME composition
      if (
        !child &&
        clearableRef.current &&
        !e.isComposing &&
        e.keyCode !== 229
      ) {
        // The dialog gets no close request
        e.preventDefault()
        e.stopPropagation()
        setQuery('')
        boxRef.current?.focus()
        return
      }
      escapePressed.current = true
      // The cancel follows within the same task
      setTimeout(() => {
        escapePressed.current = false
      })
    }
    document.addEventListener('keydown', onKey, true)
    return () => document.removeEventListener('keydown', onKey, true)
  }, [isOpen])
  const cancel = () => {
    if (escapePressed.current) onClose()
    else if (phoneBack.current) phoneBack.current()
    // Android's Back over a phone's results: the list of groups again
    else if (isMobile && searchingRef.current) setQuery('')
    else onClose()
  }

  // A group opens at its top, and the list again with focus on the group
  // just left (a keyboard or screen reader keeps its place); the results
  // start at their top at each word typed
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the view changes
  useLayoutEffect(() => {
    // The sheet's scrolling body holds this content
    const body = contentRef.current?.parentElement
    if (body && isMobile) body.scrollTop = 0
    // Desktop scrolls the groups' column instead
    if (groupsRef.current && !isMobile) groupsRef.current.scrollTop = 0
    // Into a group from the list: its way back has focus, so a keyboard or
    // screen reader does not start over from the top of the page
    if (isMobile && !phoneList && enteredGroup.current) {
      enteredGroup.current = false
      document
        .querySelector<HTMLElement>('[data-phone-back]')
        ?.focus({ focusVisible: byKeyboard.current })
      byKeyboard.current = false
    }
    if (!isMobile || !phoneList) return
    if (toBox.current) {
      toBox.current = false
      leftGroup.current = null
      boxRef.current?.focus()
      return
    }
    if (!leftGroup.current) return
    // Back at the results: the header of the group left
    const button = searchingRef.current
      ? `[data-search-group="${leftGroup.current}"]`
      : `[data-group-button="${leftGroup.current}"]`
    document
      .querySelector<HTMLElement>(button)
      ?.focus({ focusVisible: byKeyboard.current })
    leftGroup.current = null
    byKeyboard.current = false
  }, [isMobile, phoneList, activeGroup, query])

  // A group opened from the results lands on the row found first: scrolled
  // to, its control focused and the row ringed for a moment
  useEffect(() => {
    const to = landing.current
    if (!to || searching || to.group !== activeGroup) return
    landing.current = null
    if (!to.row) {
      // Found by its title: at the group's top, its rail button focused (a
      // phone already focuses its way back)
      if (!isMobile)
        document
          .querySelector<HTMLElement>(`[data-group-button="${to.group}"]`)
          ?.focus({ focusVisible: to.keyboard })
      return
    }
    // The row, just drawn in the group (none if it went meanwhile)
    const rows = [
      ...document.querySelectorAll<HTMLElement>(
        `[data-group="${to.group}"] [data-setting="${to.row}"]`,
      ),
    ]
    for (const row of rows) row.scrollIntoView?.({ block: 'center' })
    const control = rows
      .flatMap((row) => [
        ...row.querySelectorAll<HTMLElement>(
          'input, select, textarea, button, [tabindex]',
        ),
      ])
      .find(
        (el) =>
          !(el as HTMLInputElement).disabled &&
          el.getAttribute('tabindex') !== '-1' &&
          // A choice not made (a radio of a row of choices) is no tab stop
          !el.matches('[role="radio"][aria-checked="false"]'),
      )
    // A tap on a phone leaves focus on the way back: a field focused would
    // keep the keyboard up over the group
    if (!isMobile || to.keyboard) control?.focus({ focusVisible: to.keyboard })
    const ring = (on: boolean) => {
      for (const row of rows) row.toggleAttribute('data-landed', on)
    }
    ring(true)
    const off = setTimeout(() => ring(false), 1500)
    return () => {
      clearTimeout(off)
      ring(false)
    }
  }, [searching, activeGroup, isMobile])

  // Whether a search found nothing, read from the rows once drawn: each row
  // decides itself whether it matches
  const [noMatch, setNoMatch] = useState(false)
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the results change
  useLayoutEffect(() => {
    setNoMatch(
      searching &&
        !groupsRef.current?.querySelector(
          '[data-found], [data-setting]:not([hidden])',
        ),
    )
  }, [searching, words])

  const openFromResults = (
    id: SettingsGroupId,
    row: string | null,
    keyboard: boolean,
  ) => {
    landing.current = { group: id, row, keyboard }
    // Desktop shows the group in the results' place; a phone keeps the text
    // for Back, and focuses its way back with a ring after a key
    if (isMobile) byKeyboard.current = keyboard
    else setQuery('')
    openGroup(id)
  }

  const imeOption = IME_SEND_OPTIONS.find(
    (o) => o.value === settings.imeSendBehavior,
  )
  const chatSendOption = CHAT_SEND_OPTIONS.find(
    (o) => o.value === settings.chatSendKey,
  )
  const pasteOptions = pasteSourceOptions(
    pasteBufferLabel ?? t('shell.buffer.session'),
    t,
  )
  const pasteOption = pasteOptions.find((o) => o.value === settings.pasteSource)

  const themeLabel = THEMES.find((m) => m.value === theme)?.label
  // The compact sidebar has no tabs of its own: the header's bar is where
  // they are, so it shows whatever the switch says (a phone keeps detailed)
  const compactSidebar = !isMobile && settings.sidebarLayout === 'compact'
  const groups: GroupDef[] = []
  groups.push({
    id: 'appearance',
    cluster: 'general',
    titleKey: 'settings.group.appearance',
    icon: Palette,
    summary: [
      t(STYLE_LABEL[settings.uiStyle]),
      settings.uiAccent !== 'auto' && t(ACCENT_LABEL[settings.uiAccent]),
      themeLabel && t(themeLabel),
      t(LANGUAGE_LABEL[settings.language]),
    ]
      .filter(Boolean)
      .join(' · '),
    rows: (
      <>
        <SettingsRow
          title="settings.style"
          keywords="settings.keywords.style"
          desc={t('settings.styleDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.style')}
            options={UI_STYLES.map((s) => ({
              value: s.id,
              label: t(STYLE_LABEL[s.id]),
              content: (
                <>
                  <StylePreview style={s.id} />
                  {t(STYLE_LABEL[s.id])}
                </>
              ),
            }))}
            value={settings.uiStyle}
            onChange={(v) => onUpdateSetting('uiStyle', v)}
            className="self-start"
          />
        </SettingsRow>
        <SettingsRow
          title="settings.accent"
          keywords="settings.keywords.accent"
          desc={t('settings.accentDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.accent')}
            variant="swatches"
            options={UI_ACCENTS.map((a) => ({
              value: a.id,
              label: t(ACCENT_LABEL[a.id]),
              content: <AccentDot accent={a.id} style={settings.uiStyle} />,
            }))}
            value={settings.uiAccent}
            onChange={(v) => onUpdateSetting('uiAccent', v)}
          />
          {/* The name, for whoever cannot tell the dots apart */}
          <p className="m-0 text-[13px] text-fg-muted" data-accent-name>
            {t(ACCENT_LABEL[settings.uiAccent])}
          </p>
        </SettingsRow>
        <ThemeRow />
        <SettingsRow
          title="settings.language"
          keywords="settings.keywords.language"
          desc={t('settings.languageDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.language')}
            options={[
              { value: 'auto', content: t('settings.languageAuto') },
              { value: 'en', content: t('common.english') },
              { value: 'vi', content: t('common.vietnamese') },
            ]}
            value={settings.language}
            onChange={(v) => onUpdateSetting('language', v)}
            className="self-start"
          />
        </SettingsRow>
        {isDesktop() && (
          <SettingsRow
            title="settings.uiScale"
            keywords="settings.keywords.uiScale"
            desc={t('settings.uiScaleDesc')}
            layout="stack"
          >
            <SegmentedControl
              label={t('settings.uiScale')}
              options={UI_SCALES.map((s) => ({
                value: String(s),
                content: `${s}%`,
              }))}
              value={String(settings.uiScale)}
              onChange={(v) =>
                onUpdateSetting('uiScale', resolveUiScale(Number(v)))
              }
              className="self-start"
            />
          </SettingsRow>
        )}
        <TerminalFontRow
          id="ui-font"
          title="settings.uiFont"
          keywords="settings.keywords.uiFont"
          descKey="settings.uiFontDesc"
          // i18n-ignore: a font's name
          placeholder="Segoe UI"
          fonts={UI_FONTS}
          // The monospace fonts shipped with Termote suit the interface too
          bundled={BUNDLED_MONO_FONTS}
          generic="sans-serif"
          value={settings.uiFont}
          onSave={(v) => onUpdateSetting('uiFont', v)}
        />
      </>
    ),
  })

  groups.push({
    id: 'layout',
    cluster: 'general',
    titleKey: 'settings.group.layout',
    icon: PanelLeft,
    keywords: 'settings.keywords.layout',
    rows: (
      <>
        <SettingsRow
          title="settings.sidebarLayout"
          desc={t('settings.sidebarLayoutDesc')}
        >
          <SegmentedControl
            label={t('settings.sidebarLayout')}
            options={SIDEBAR_LAYOUTS.map((l) => ({
              value: l,
              label: t(SIDEBAR_LAYOUT_LABEL[l]),
              content: t(SIDEBAR_LAYOUT_LABEL[l]),
            }))}
            value={settings.sidebarLayout}
            onChange={(v) => onUpdateSetting('sidebarLayout', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.sidebarScale"
          keywords="settings.keywords.sidebarScale"
          desc={t('settings.sidebarScaleDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.sidebarScale')}
            options={SIDEBAR_SCALES.map((s) => ({
              value: String(s),
              content: `${s}%`,
            }))}
            value={String(settings.sidebarScale)}
            onChange={(v) =>
              onUpdateSetting('sidebarScale', resolveSidebarScale(Number(v)))
            }
            className="self-start"
          />
        </SettingsRow>
        <SettingsRow
          title="settings.tabs"
          desc={t(
            compactSidebar
              ? 'settings.tabsForcedByCompact'
              : 'settings.tabsDesc',
          )}
        >
          <Switch
            label={t('settings.tabs')}
            checked={settings.showSessionTabs || compactSidebar}
            disabled={compactSidebar}
            onChange={(v) => onUpdateSetting('showSessionTabs', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.tabGroups"
          desc={t('settings.tabGroupsDesc')}
        >
          <Switch
            label={t('settings.tabGroups')}
            checked={settings.tabGroups}
            onChange={(v) => onUpdateSetting('tabGroups', v)}
          />
        </SettingsRow>
        {settings.tabGroups && (
          <SettingsRow
            title="settings.tabGroupsLayout"
            desc={t('settings.tabGroupsLayoutDesc')}
          >
            <SegmentedControl
              label={t('settings.tabGroupsLayout')}
              options={TAB_GROUPS_LAYOUTS.map((l) => ({
                value: l,
                content: t(TAB_GROUPS_LAYOUT_LABEL[l]),
              }))}
              value={settings.tabGroupsLayout}
              onChange={(v) => onUpdateSetting('tabGroupsLayout', v)}
            />
          </SettingsRow>
        )}
        {settings.tabGroups && (
          <SettingsRow
            title="settings.tabGroupsSort"
            desc={t('settings.tabGroupsSortDesc')}
          >
            <Switch
              label={t('settings.tabGroupsSort')}
              checked={settings.tabGroupsSort}
              onChange={(v) => onUpdateSetting('tabGroupsSort', v)}
            />
          </SettingsRow>
        )}
        {/* The phone header keeps its own controls */}
        {!isMobile && (
          <SettingsRow
            title="settings.toolbarPosition"
            desc={t('settings.toolbarPositionDesc')}
          >
            <SegmentedControl
              label={t('settings.toolbarPosition')}
              options={TOOLBAR_POSITIONS.map((p) => ({
                value: p,
                label: t(TOOLBAR_POSITION_LABEL[p]),
                content: t(TOOLBAR_POSITION_LABEL[p]),
              }))}
              value={settings.toolbarPosition}
              onChange={(v) => onUpdateSetting('toolbarPosition', v)}
            />
          </SettingsRow>
        )}
        <SettingsRow
          title="settings.blockedFirst"
          desc={t(
            compactSidebar
              ? 'settings.blockedFirstOffByCompact'
              : 'settings.blockedFirstDesc',
          )}
        >
          <Switch
            label={t('settings.blockedFirst')}
            checked={settings.sortBlockedFirst}
            disabled={compactSidebar}
            onChange={(v) => onUpdateSetting('sortBlockedFirst', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.newTabView"
          keywords="settings.keywords.newTabView"
          desc={t('settings.newTabViewDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.newTabView')}
            options={NEW_TAB_VIEWS.map((v) => ({
              value: v,
              content: t(v === 'chat' ? 'common.chat' : 'common.terminal'),
            }))}
            value={settings.newTabView}
            onChange={(v) => onUpdateSetting('newTabView', v)}
            className="self-start"
          />
        </SettingsRow>
        <SettingsRow
          title="settings.hostChip"
          desc={t('settings.hostChipDesc')}
        >
          <Switch
            label={t('settings.hostChip')}
            checked={settings.showHostChip}
            onChange={(v) => onUpdateSetting('showHostChip', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.poll"
          keywords="settings.keywords.poll"
          desc={t('settings.pollDesc', {
            interval: formatSeconds(settings.pollInterval, t),
          })}
        >
          <select
            aria-label={t('settings.poll')}
            value={settings.pollInterval}
            onChange={(e) =>
              onUpdateSetting('pollInterval', Number(e.target.value))
            }
            className={`px-2 ${CONTROL} ${FOCUS_RING}`}
          >
            {POLL_INTERVAL_OPTIONS.map((v) => (
              <option key={v} value={v}>
                {formatSeconds(v, t)}
              </option>
            ))}
          </select>
        </SettingsRow>
      </>
    ),
  })

  groups.push({
    id: 'chat',
    cluster: 'general',
    titleKey: 'settings.group.chat',
    icon: MessageSquare,
    rows: (
      <>
        <SettingsRow
          title="settings.chatWidth"
          keywords="settings.keywords.chatWidth"
          desc={t('settings.chatWidthDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.chatWidth')}
            options={CHAT_WIDTHS.map((w) => ({
              value: w,
              label: t(CHAT_WIDTH_LABEL[w]),
              content: t(CHAT_WIDTH_LABEL[w]),
            }))}
            value={settings.chatWidth}
            onChange={(v) => onUpdateSetting('chatWidth', v)}
            className="self-start"
          />
        </SettingsRow>
        <SettingsRow
          title="settings.chatLayout"
          keywords="settings.keywords.chatLayout"
          desc={t('settings.chatLayoutDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.chatLayout')}
            options={CHAT_LAYOUTS.map((l) => ({
              value: l,
              content: t(CHAT_LAYOUT_LABEL[l]),
            }))}
            value={settings.chatLayout}
            onChange={(v) => onUpdateSetting('chatLayout', v)}
            className="self-start"
          />
        </SettingsRow>
        <SettingsRow
          title="settings.markdownStyle"
          keywords="settings.keywords.markdownStyle"
          desc={t('settings.markdownStyleDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.markdownStyle')}
            variant="cards"
            options={MARKDOWN_STYLES.map((m) => ({
              value: m,
              label: t(MARKDOWN_STYLE_LABEL[m]),
              content: (
                <>
                  <MarkdownStylePreview style={m} />
                  <span className="truncate">{t(MARKDOWN_STYLE_LABEL[m])}</span>
                </>
              ),
            }))}
            value={settings.markdownStyle}
            onChange={(v) => onUpdateSetting('markdownStyle', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.chatRunningChip"
          keywords="settings.keywords.chatRunningChip"
          desc={t('settings.chatRunningChipDesc')}
        >
          <Switch
            label={t('settings.chatRunningChip')}
            checked={settings.chatRunningChip}
            onChange={(v) => onUpdateSetting('chatRunningChip', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.chatWritingPreview"
          keywords="settings.keywords.chatWritingPreview"
          desc={t('settings.chatWritingPreviewDesc')}
        >
          <Switch
            label={t('settings.chatWritingPreview')}
            checked={settings.chatWritingPreview}
            onChange={(v) => onUpdateSetting('chatWritingPreview', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.shellChat"
          desc={t('settings.shellChatDesc')}
        >
          <Switch
            label={t('settings.shellChat')}
            checked={settings.shellChat}
            onChange={(v) => onUpdateSetting('shellChat', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.chatTextSize"
          keywords="settings.keywords.chatTextSize"
          desc={t('settings.chatTextSizeDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.chatTextSize')}
            options={CHAT_TEXT_SIZES.map((s) => ({
              value: String(s),
              content: String(s),
            }))}
            value={String(settings.chatTextSize)}
            onChange={(v) =>
              onUpdateSetting('chatTextSize', resolveChatTextSize(Number(v)))
            }
            className="self-start"
          />
        </SettingsRow>
        {/* A phone sends with its button; Enter there is a new line */}
        {!isMobile && (
          <SettingsRow
            title="settings.chatSend"
            desc={chatSendOption && t(chatSendOption.desc)}
          >
            <SegmentedControl
              label={t('settings.chatSend')}
              options={CHAT_SEND_OPTIONS.map((o) => ({
                value: o.value,
                label: t(o.label),
                content: t(o.label),
              }))}
              value={settings.chatSendKey}
              onChange={(v) => onUpdateSetting('chatSendKey', v)}
            />
          </SettingsRow>
        )}
        {agentStartModes &&
          AGENT_MODE_ROWS.map(({ kind, title }) => {
            const key = AGENT_MODE_SETTING[kind]
            return (
              <SettingsRow
                key={kind}
                title={title}
                desc={t('settings.agentModeDesc')}
              >
                <select
                  aria-label={t(title)}
                  value={startModeOf(kind, settings[key], agentStartModes)}
                  onChange={(e) =>
                    onUpdateSetting(key, e.target.value as never)
                  }
                  className={`px-2 ${CONTROL} ${FOCUS_RING}`}
                >
                  {offeredModes(kind, agentStartModes).map((m) => (
                    <option key={m.mode} value={m.mode}>
                      {m.loosens ? `⚠ ${t(m.label)}` : t(m.label)}
                    </option>
                  ))}
                </select>
              </SettingsRow>
            )
          })}
      </>
    ),
  })

  groups.push({
    id: 'terminal',
    cluster: 'general',
    titleKey: 'common.terminal',
    icon: SquareTerminal,
    rows: (
      <>
        <TerminalFontRow
          value={settings.terminalFont}
          onSave={(v) => onUpdateSetting('terminalFont', v)}
        />
        <SettingsRow
          title="settings.contextMenu"
          desc={t('settings.contextMenuDesc')}
        >
          <Switch
            label={t('settings.contextMenu')}
            checked={settings.disableContextMenu}
            onChange={(v) => onUpdateSetting('disableContextMenu', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.copyOnSelect"
          keywords="settings.keywords.copyOnSelect"
          desc={t('settings.copyOnSelectDesc')}
        >
          <Switch
            label={t('settings.copyOnSelect')}
            checked={settings.copyOnSelect}
            onChange={(v) => onUpdateSetting('copyOnSelect', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.gpuRenderer"
          keywords="settings.keywords.gpuRenderer"
          desc={t('settings.gpuRendererDesc')}
        >
          <Switch
            label={t('settings.gpuRenderer')}
            checked={settings.gpuRenderer}
            onChange={(v) => onUpdateSetting('gpuRenderer', v)}
          />
        </SettingsRow>
        {layoutViewSupported && (
          <SettingsRow
            title="settings.layoutView"
            desc={t('settings.layoutViewDesc')}
          >
            <Switch
              label={t('settings.layoutView')}
              checked={settings.herdrLayoutView}
              onChange={(v) => onUpdateSetting('herdrLayoutView', v)}
            />
          </SettingsRow>
        )}
        {driveSizeSupported && (
          <SettingsRow
            title="settings.fitPane"
            desc={t('settings.fitPaneDesc')}
          >
            <Switch
              label={t('settings.fitPane')}
              checked={settings.fitPaneToDevice}
              onChange={(v) => onUpdateSetting('fitPaneToDevice', v)}
            />
          </SettingsRow>
        )}
        {(hcLayoutSource || hcRestoreScreen) && (
          <SearchGate rows>
            {hcLayoutSource && (
              <HcLayoutSourceRow onChange={onHcLayoutSourceChange} />
            )}
            {hcRestoreScreen && <HcRestoreScreenRow />}
          </SearchGate>
        )}
      </>
    ),
  })

  groups.push({
    id: 'keyboard',
    cluster: 'general',
    titleKey: 'settings.group.keyboard',
    icon: Keyboard,
    summary: imeOption && t(imeOption.label),
    rows: (
      <>
        <SettingsRow title="settings.ime" desc={imeOption && t(imeOption.desc)}>
          <SegmentedControl
            label={t('settings.ime')}
            options={IME_SEND_OPTIONS.map((o) => ({
              value: o.value,
              label: t(o.label),
              content: t(o.label),
            }))}
            value={settings.imeSendBehavior}
            onChange={(v) => onUpdateSetting('imeSendBehavior', v)}
          />
        </SettingsRow>
        {tmuxBufferSupported && (
          <SettingsRow title="settings.paste" desc={pasteOption?.desc}>
            <SegmentedControl
              label={t('settings.paste')}
              options={pasteOptions.map((o) => ({
                value: o.value,
                label: o.label,
                content: o.label,
              }))}
              value={settings.pasteSource}
              onChange={(v) => onUpdateSetting('pasteSource', v)}
            />
          </SettingsRow>
        )}
        <SettingsRow
          title="settings.toolbarExpanded"
          desc={t('settings.toolbarExpandedDesc')}
        >
          <Switch
            label={t('settings.toolbarExpanded')}
            checked={settings.toolbarDefaultExpanded}
            onChange={(v) => onUpdateSetting('toolbarDefaultExpanded', v)}
          />
        </SettingsRow>
        {/* A phone has no keyboard of its own: the toolbar always shows */}
        {!isMobile && (
          <SettingsRow
            title="settings.keyToolbar"
            desc={t('settings.keyToolbarDesc')}
          >
            <Switch
              label={t('settings.keyToolbar')}
              checked={settings.showKeyToolbar}
              onChange={(v) => onUpdateSetting('showKeyToolbar', v)}
            />
          </SettingsRow>
        )}
      </>
    ),
  })

  if (shortcuts) {
    groups.push({
      id: 'shortcuts',
      cluster: 'general',
      titleKey: 'settings.group.shortcuts',
      icon: Command,
      rows: (
        <SearchGate>
          <ShortcutsSection commands={shortcuts} />
        </SearchGate>
      ),
    })
  }

  groups.push({
    id: 'notifications',
    cluster: 'general',
    titleKey: 'settings.group.notifications',
    icon: Bell,
    keywords: 'settings.keywords.notifications',
    rows: (
      <>
        {!readOnly && (
          <NotifyAgentsRow
            enabled={settings.notifyAgents}
            onChange={(v) => onUpdateSetting('notifyAgents', v)}
            pushAvailable={pushAvailable}
            onEnable={onEnableNotify}
            onDisable={onDisableNotify}
          />
        )}
        <SettingsRow
          title="settings.inAppAlerts"
          desc={t('settings.inAppAlerts.desc')}
        >
          <Switch
            label={t('settings.inAppAlerts')}
            checked={settings.inAppAlerts}
            onChange={(v) => onUpdateSetting('inAppAlerts', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.notifyDone"
          desc={t('settings.notifyDone.desc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.notifyDone')}
            options={NOTIFY_DONE_MODES.map((value) => ({
              value,
              content: t(`settings.notifyDone.${value}`),
            }))}
            value={settings.notifyDone}
            onChange={(v) => onUpdateSetting('notifyDone', v)}
            className="self-start"
          />
        </SettingsRow>
        {badgeSupported() && (
          <SettingsRow
            title="settings.appBadge"
            desc={t('settings.appBadgeDesc')}
          >
            <Switch
              label={t('settings.appBadge')}
              checked={settings.appBadge}
              onChange={(v) => onUpdateSetting('appBadge', v)}
            />
          </SettingsRow>
        )}
        <SettingsRow
          title="settings.pageTitle"
          desc={t('settings.pageTitleDesc')}
        >
          <Switch
            label={t('settings.pageTitle')}
            checked={settings.pageTitle}
            onChange={(v) => onUpdateSetting('pageTitle', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.stuck"
          desc={t('settings.stuckDesc', { minutes: settings.stuckMinutes })}
        >
          <select
            aria-label={t('settings.stuckAfter')}
            value={settings.stuckMinutes}
            onChange={(e) =>
              onUpdateSetting('stuckMinutes', Number(e.target.value))
            }
            className={`px-2 ${CONTROL} ${FOCUS_RING}`}
          >
            {STUCK_MINUTES_OPTIONS.map((v) => (
              <option key={v} value={v}>
                {t('settings.minutes', { n: v })}
              </option>
            ))}
          </select>
        </SettingsRow>
      </>
    ),
  })

  groups.push({
    id: 'files',
    cluster: 'general',
    titleKey: 'common.files',
    icon: Folder,
    rows: (
      <>
        <ExcludedFoldersRow
          value={settings.findExcludes}
          onSave={(v) => onUpdateSetting('findExcludes', v)}
        />
        <SettingsRow title="settings.wrap" desc={t('settings.wrapDesc')}>
          <Switch
            label={t('settings.wrap')}
            checked={settings.editorWrap}
            onChange={(v) => onUpdateSetting('editorWrap', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.fontSize"
          keywords="settings.keywords.fontSize"
          desc={t('settings.fontSizeDesc')}
        >
          <select
            aria-label={t('settings.fontSize')}
            value={settings.editorFontSize}
            onChange={(e) =>
              onUpdateSetting('editorFontSize', Number(e.target.value))
            }
            className={`px-2 ${CONTROL} ${FOCUS_RING}`}
          >
            {EDITOR_FONT_SIZES.map((v) => (
              <option key={v} value={v}>
                {t('settings.px', { n: v })}
              </option>
            ))}
          </select>
        </SettingsRow>
        <SettingsRow title="settings.tabSize" desc={t('settings.tabSizeDesc')}>
          <select
            aria-label={t('settings.tabSize')}
            value={settings.editorTabSize}
            onChange={(e) =>
              onUpdateSetting(
                'editorTabSize',
                Number(e.target.value) as EditorTabSize,
              )
            }
            className={`px-2 ${CONTROL} ${FOCUS_RING}`}
          >
            {EDITOR_TAB_SIZES.map((v) => (
              <option key={v} value={v}>
                {v}
              </option>
            ))}
          </select>
        </SettingsRow>
        <SettingsRow title="settings.vim" desc={t('settings.vimDesc')}>
          <Switch
            label={t('settings.vim')}
            checked={settings.editorVim}
            onChange={(v) => onUpdateSetting('editorVim', v)}
          />
        </SettingsRow>
      </>
    ),
  })

  groups.push({
    id: 'usage',
    cluster: 'agents',
    titleKey: 'settings.group.usage',
    icon: Gauge,
    keywords: 'settings.keywords.usage',
    rows: (
      <>
        <SettingsRow title="settings.usage" desc={t('settings.usageDesc')}>
          <Switch
            label={t('settings.usage')}
            checked={settings.showUsageChip}
            onChange={(v) => onUpdateSetting('showUsageChip', v)}
          />
        </SettingsRow>
        <SettingsRow title="settings.cost" desc={t('settings.costDesc')}>
          <Switch
            label={t('settings.cost')}
            checked={settings.showCost}
            onChange={(v) => onUpdateSetting('showCost', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.planLimits"
          desc={t('settings.planLimitsDesc')}
          layout="stack"
        >
          <SegmentedControl
            label={t('settings.planLimits')}
            options={PLAN_LIMITS_MODES.map((m) => ({
              value: m,
              label: t(PLAN_LIMITS_MODE_LABEL[m]),
              content: t(PLAN_LIMITS_MODE_LABEL[m]),
            }))}
            value={settings.planLimitsMode}
            onChange={(v) => onUpdateSetting('planLimitsMode', v)}
          />
        </SettingsRow>
        <SettingsRow
          title="settings.planLimitsWindow"
          desc={t('settings.planLimitsWindowDesc')}
        >
          <SegmentedControl
            label={t('settings.planLimitsWindow')}
            options={PLAN_LIMITS_WINDOWS.map((w) => ({
              value: w,
              label: t(PLAN_LIMITS_WINDOW_LABEL[w]),
              content: t(PLAN_LIMITS_WINDOW_LABEL[w]),
            }))}
            value={settings.planLimitsWindow}
            onChange={(v) => onUpdateSetting('planLimitsWindow', v)}
          />
        </SettingsRow>
        <SearchGate>
          <PlanLimitsSection machine={machine} />
        </SearchGate>
      </>
    ),
  })

  if (!readOnly) {
    groups.push({
      id: 'claudeQuestions',
      cluster: 'agents',
      titleKey: 'settings.group.claudeQuestions',
      keywords: 'settings.keywords.claudeQuestions',
      icon: MessageCircleQuestion,
      rows: (
        <SearchGate>
          <ClaudeHookSection machine={machine} />
        </SearchGate>
      ),
    })
  }

  if (templates) {
    groups.push({
      id: 'templates',
      cluster: 'agents',
      titleKey: 'settings.group.templates',
      icon: MessageSquareText,
      rows: (
        <SearchGate>
          <PromptTemplatesSection readOnly={readOnly} />
        </SearchGate>
      ),
    })
  }

  if (!readOnly && (tasks || userTasks)) {
    groups.push({
      id: 'tasks',
      cluster: 'agents',
      titleKey: 'common.tasks',
      icon: ListChecks,
      rows: (
        <>
          {tasks && (
            <SettingsRow
              title="settings.tasksView"
              desc={t('settings.tasksViewDesc')}
            >
              <Switch
                label={t('settings.tasksView')}
                checked={settings.showTasksView}
                onChange={(v) => onUpdateSetting('showTasksView', v)}
              />
            </SettingsRow>
          )}
          {tasks && (
            <SettingsRow
              title="settings.taskHistory"
              desc={t('settings.taskHistoryDesc')}
            >
              <select
                aria-label={t('settings.taskHistory')}
                value={settings.taskHistoryLines}
                onChange={(e) =>
                  onUpdateSetting('taskHistoryLines', Number(e.target.value))
                }
                className={`px-2 ${CONTROL} ${FOCUS_RING}`}
              >
                {TASK_HISTORY_LINE_CHOICES.map((v) => (
                  <option key={v} value={v}>
                    {t('settings.taskLines', { n: v })}
                  </option>
                ))}
              </select>
            </SettingsRow>
          )}
          {userTasks && (
            <SearchGate>
              <UserTasksSection />
            </SearchGate>
          )}
        </>
      ),
    })
  }

  if (isDesktop()) {
    groups.push({
      id: 'skills',
      cluster: 'agents',
      titleKey: 'settings.group.skills',
      icon: Sparkles,
      rows: (
        <SearchGate>
          <SkillsSection />
        </SearchGate>
      ),
    })
  }

  if (isDesktop()) {
    groups.push({
      id: 'server',
      cluster: 'connections',
      titleKey: 'settings.group.server',
      keywords: 'settings.keywords.server',
      icon: Laptop,
      cards: true,
      rows: (
        <SearchGate>
          <div className={ITEM_LIST}>
            <ServerSection />
          </div>
          <StartOptionsSection
            onOpenUpdates={updates ? () => openGroup('about') : undefined}
          />
          <div className="pt-4">
            <SettingsCard title={t('settings.logs.title')}>
              <LogsSection />
            </SettingsCard>
          </div>
        </SearchGate>
      ),
    })
    groups.push({
      id: 'machines',
      cluster: 'connections',
      titleKey: 'settings.group.machines',
      icon: Server,
      rows: (
        <SearchGate>
          <MachinesSection />
        </SearchGate>
      ),
    })
  }

  // Not in the header's menu in the desktop app: it pairs itself again with
  // one press on its sign-in page, so signing out is for signing in as
  // another user or pairing anew, not for locking anyone out
  const signOut = isDesktop() && onLogout && onLogoutClear
  if (devices || signins || signOut) {
    groups.push({
      id: 'devices',
      cluster: 'connections',
      titleKey: 'settings.group.devices',
      keywords: 'settings.keywords.devices',
      icon: Smartphone,
      cards: true,
      rows: (
        <SearchGate>
          <div className="flex flex-col gap-4 pt-1">
            {devices && (
              <SettingsCard title={t('settings.devices.title')}>
                <DevicesSection
                  onOpenOptions={
                    isDesktop() ? () => openGroup('server') : undefined
                  }
                  reload={devicesReload}
                />
              </SettingsCard>
            )}
            {signins && (
              <SettingsCard title={t('settings.signins.title')}>
                <SigninsSection
                  logOut={onLogout}
                  onRevoked={() => setDevicesReload((n) => n + 1)}
                />
              </SettingsCard>
            )}
            {signOut && (
              <SettingsCard title={t('settings.signOut.title')}>
                <SettingsRow
                  title="settings.signOut.logout"
                  desc={t('settings.signOut.logoutDesc')}
                >
                  <Button variant="secondary" onClick={() => void onLogout?.()}>
                    {t('shell.menu.logout')}
                  </Button>
                </SettingsRow>
                <SettingsRow
                  title="settings.signOut.logoutClear"
                  desc={t('settings.signOut.logoutClearDesc')}
                >
                  <Button
                    variant="danger"
                    onClick={() => void onLogoutClear?.()}
                  >
                    {t('settings.signOut.logoutClearButton')}
                  </Button>
                </SettingsRow>
              </SettingsCard>
            )}
          </div>
        </SearchGate>
      ),
    })
  }

  if (isDesktop()) {
    groups.push({
      id: 'desktopApp',
      cluster: 'connections',
      titleKey: 'settings.group.desktopApp',
      keywords: 'settings.keywords.desktopApp',
      icon: AppWindow,
      rows: (
        <SearchGate>
          <DesktopAppSection />
          <AgentStartFlagsSection />
        </SearchGate>
      ),
    })
  }

  groups.push({
    id: 'data',
    cluster: 'more',
    titleKey: 'settings.group.data',
    keywords: 'settings.keywords.data',
    icon: ArrowDownUp,
    rows: (
      <SearchGate>
        <SettingsTransferSection />
        {onClearHistory && (
          <div className="flex flex-col border-t border-border px-4 py-2.5 ui-native:bg-surface-raised">
            <Button
              variant="danger"
              disabled={historyCount === 0}
              onClick={onClearHistory}
            >
              <Trash2 size={16} aria-hidden="true" />
              {t('settings.clearHistory', { count: historyCount })}
            </Button>
          </div>
        )}
      </SearchGate>
    ),
  })

  if (updates || onShowWelcome || onStartTour) {
    groups.push({
      id: 'about',
      cluster: 'more',
      titleKey: 'settings.group.about',
      keywords: 'settings.keywords.about',
      icon: Info,
      rows: (
        <SearchGate>
          {updates && <UpdatesSection {...updates} />}
          {(onShowWelcome || onStartTour) && (
            <div
              className={`flex flex-col gap-1 px-4 py-2.5 ui-native:bg-surface-raised ${
                updates ? 'border-t border-border' : ''
              }`}
            >
              {onShowWelcome && (
                <Button variant="ghost" onClick={onShowWelcome}>
                  {t('settings.showWelcome')}
                </Button>
              )}
              {onStartTour && (
                <Button variant="ghost" onClick={onStartTour}>
                  {t('settings.takeTour')}
                </Button>
              )}
            </div>
          )}
        </SearchGate>
      ),
    })
  }

  // A group can vanish (About without updates or handlers) while it is selected
  const shownGroup = groups.some((g) => g.id === activeGroup)
    ? activeGroup
    : groups[0].id

  const shown = groups.find((g) => g.id === shownGroup)
  // A phone shows the list or one group, never both
  const showList = !isMobile || phoneList

  // The rail's and a phone list's runs of pages, without a run left empty
  const clusters = CLUSTERS.map((cluster) => ({
    cluster,
    pages: groups.filter((g) => g.cluster === cluster),
  })).filter((c) => c.pages.length > 0)

  const phoneButton = (g: GroupDef) => (
    <button
      key={g.id}
      type="button"
      data-group-button={g.id}
      // Named by the group alone; the summary describes it
      aria-labelledby={`${navId}-${g.id}-name`}
      aria-describedby={g.summary ? `${navId}-${g.id}` : undefined}
      onClick={(e) => {
        byKeyboard.current = e.detail === 0
        openGroup(g.id)
      }}
      className={`flex min-h-touch w-full items-center gap-3 px-4 py-2 text-left ui-native:bg-surface-raised ${FOCUS_RING} focus-visible:-outline-offset-2`}
    >
      <g.icon size={16} aria-hidden="true" className="shrink-0 text-fg-muted" />
      <span className="min-w-0 flex-1">
        <span
          id={`${navId}-${g.id}-name`}
          className="block text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]"
        >
          {t(g.titleKey)}
        </span>
        {g.summary && (
          <span
            id={`${navId}-${g.id}`}
            className="block truncate text-[12px] text-fg-muted"
          >
            {g.summary}
          </span>
        )}
      </span>
      <ChevronRight
        size={16}
        aria-hidden="true"
        className="shrink-0 text-fg-subtle"
      />
    </button>
  )

  const railButton = (g: GroupDef) => (
    <button
      key={g.id}
      type="button"
      data-group-button={g.id}
      aria-current={!searching && g.id === shownGroup ? 'true' : undefined}
      onClick={(e) =>
        searching
          ? openFromResults(g.id, null, e.detail === 0)
          : openGroup(g.id)
      }
      // Grows with its label: a long one wraps to a second line
      // rather than spilling onto the next button
      className={`flex min-h-9 shrink-0 items-center gap-2.5 rounded-control px-3 py-1.5 text-left leading-snug pointer-coarse:min-h-touch text-[14px] ui-terminal:font-label ui-terminal:text-[13px] ${FOCUS_RING} ${
        !searching && g.id === shownGroup
          ? 'bg-accent-soft font-semibold text-fg ui-terminal:shadow-[inset_2px_0_0_var(--color-accent)]'
          : 'text-fg-muted hover:bg-surface hover:text-fg'
      }`}
    >
      {/* A wrapped label goes on under its title, not under the icon */}
      <g.icon
        size={16}
        aria-hidden="true"
        className={`shrink-0 ${
          !searching && g.id === shownGroup ? 'text-accent-text' : ''
        }`}
      />
      <span className="min-w-0">{t(g.titleKey)}</span>
    </button>
  )

  return (
    <Sheet
      isOpen={isOpen}
      onClose={onClose}
      title={phoneGroup && shown ? t(shown.titleKey) : t('common.settings')}
      onCancel={cancel}
      // Desktop starts at the search box, unless opened at a group; a phone
      // or a tablet never does, its keyboard would cover the list
      focusOnOpen={
        isMobile || coarse || initialGroup
          ? undefined
          : () => boxRef.current?.focus()
      }
      leading={
        phoneGroup && (
          <PhoneBackButton
            key={historyKey}
            onBack={backToList}
            backRef={phoneBack}
            byKeyboard={byKeyboard}
          />
        )
      }
      // Full screen on a phone, a two-column dialog on desktop. Full screen
      // reaches under the status bar of a notched phone, so the header is
      // pushed below it.
      className="max-md:h-(--app-height) max-md:max-h-(--app-height) max-md:pt-[env(safe-area-inset-top)] md:h-[34rem] md:max-w-3xl"
    >
      {/* Desktop: the list and the open group scroll on their own, so a long
          list never moves with the group beside it */}
      <div ref={contentRef} className="md:flex md:h-full">
        {showList && (
          <div
            className={
              isMobile
                ? ''
                : 'flex w-48 shrink-0 flex-col border-r border-border'
            }
          >
            {/* Desktop: the same gutter as the rail under it (a classic
                scrollbar's, Windows), so both right edges meet; pb-1 leaves
                the focus ring room in a box that clips */}
            <div
              className={
                isMobile
                  ? 'px-4 pt-3 ui-terminal:px-0'
                  : 'overflow-y-hidden px-2 pb-1 pt-2 scrollbar-hover'
              }
            >
              <SettingsSearchBox
                layout={isMobile ? 'list' : 'rail'}
                value={query}
                onChange={setQuery}
                inputRef={boxRef}
                controls={searching ? resultsId : undefined}
              />
            </div>
            {/* A phone shows the results in the list's place */}
            {!(isMobile && searching) && (
              <nav
                aria-label={t('settings.groups')}
                className={
                  isMobile
                    ? 'mt-3 flex flex-col gap-5'
                    : 'flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto overscroll-contain p-2 pt-1 scrollbar-hover'
                }
              >
                {clusters.map(({ cluster, pages }, i) => {
                  // A results list has headings of its own
                  const title = !searching && CLUSTER_TITLE[cluster]
                  // A phone: a card for each run of pages, its heading
                  // above it, as a phone's own settings app draws them
                  if (isMobile)
                    return (
                      <div key={cluster} className="flex flex-col">
                        {title && (
                          <p
                            aria-hidden="true"
                            data-cluster-heading={cluster}
                            className="m-0 px-4 pb-1.5 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle"
                          >
                            {t(title)}
                          </p>
                        )}
                        <div className={`flex flex-col ${ITEM_LIST}`}>
                          {pages.map(phoneButton)}
                        </div>
                      </div>
                    )
                  return (
                    <Fragment key={cluster}>
                      {i > 0 &&
                        !searching &&
                        (title ? (
                          <p
                            aria-hidden="true"
                            data-cluster-heading={cluster}
                            className="m-0 shrink-0 px-3 pb-1 pt-3 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle"
                          >
                            {t(title)}
                          </p>
                        ) : (
                          <div aria-hidden="true" className="h-3 shrink-0" />
                        ))}
                      {pages.map(railButton)}
                    </Fragment>
                  )
                })}
              </nav>
            )}
          </div>
        )}
        {/* Always there: it holds the live region of the search */}
        <div
          ref={groupsRef}
          id={searching ? resultsId : undefined}
          // Its scrollbar shows only under the pointer, as the rail's
          className={`min-w-0 flex-1 md:overflow-y-auto md:overscroll-contain ${
            isMobile ? '' : 'scrollbar-hover'
          }`}
        >
          <SettingsQuery.Provider value={searching ? words : NO_WORDS}>
            {/* Desktop keeps every group mounted (a draft in one survives
                  switching); a phone draws only the one open, or every one
                  while searching */}
            {(searching || !isMobile
              ? groups
              : phoneList || !shown
                ? []
                : [shown]
            ).map((g) => (
              <SettingsGroup
                key={g.id}
                id={g.id}
                titleKey={g.titleKey}
                keywords={g.keywords}
                icon={g.icon}
                active={searching || g.id === shownGroup}
                searching={searching}
                onOpen={(row, keyboard) => openFromResults(g.id, row, keyboard)}
                cards={g.cards}
              >
                {g.rows}
              </SettingsGroup>
            ))}
          </SettingsQuery.Provider>
          {/* Mounted before a search finds nothing, so a screen reader
                announces the words once they are put in */}
          <p
            role="status"
            aria-live="polite"
            className={
              noMatch
                ? 'm-0 px-4 py-6 text-center text-[13px] text-fg-muted'
                : 'sr-only'
            }
          >
            {noMatch ? t('settings.searchEmpty') : ''}
          </p>
        </div>
      </div>
    </Sheet>
  )
}
