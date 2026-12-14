import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  FolderGit2,
  FolderOpen,
  FolderPlus,
  GitBranch,
  History,
  LoaderCircle,
  MoreHorizontal,
  PanelLeftClose,
  PanelLeftOpen,
  Pencil,
  Plus,
  Trash2,
  X,
} from 'lucide-react'
import {
  type DragEvent,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { useGroupCollapsed } from '../hooks/use-group-collapsed'
import { useMediaQuery } from '../hooks/use-media-query'
import { RequestError } from '../hooks/use-mux-api'
import { ENTER_FROM, useNewKeys } from '../hooks/use-new-keys'
import { LEAVE_TO, usePresenceList } from '../hooks/use-presence-list'
import { useSettings } from '../hooks/use-settings'
import { useSidebarWidth } from '../hooks/use-sidebar-width'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import {
  DEFAULT_TAB_ICON,
  type Session,
  type SessionGroup,
  type SessionPane,
  worstAgentStatus,
} from '../types/session'
import { dropIndex, movableGroups, targetIndex } from '../utils/reorder'
import {
  blockedFirst,
  effectiveFilter,
  matchesFilter,
  type SidebarFilter,
  summarizeSessions,
} from '../utils/session-filter'
import { matchesQuery } from '../utils/session-search'
import type { SidebarLayout } from '../utils/sidebar-layout'
import { DEFAULT_SIDEBAR_SCALE } from '../utils/sidebar-scale'
import { SIDEBAR_MIN } from '../utils/sidebar-width'
import { tabName } from '../utils/tab-auto-name'
import { searchTerms } from '../utils/text-fold'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { AgentFilterBar } from './agent-filter-bar'
import { AgentStatusBadge } from './agent-status-badge'
import { BrandMark } from './brand-mark'
import { CompactGroupRow } from './compact-group-row'
import {
  type GroupKind,
  groupNoun,
  invalidNameMessage,
  MAX_GROUP_NAME_BYTES,
  nameTooLong,
} from './group-dialog'
import { IconPicker } from './icon-picker'
import { MetaChips, OnlyPaneLine, onlyPaneOf } from './meta-chips'
import { OverviewButton } from './overview-button'
import { SearchToggle, SessionSearchField } from './session-search-field'
import { SidebarAgents } from './sidebar-agents'
import { SidebarFooter } from './sidebar-footer'
import {
  ACTIVE_ROW_CLASSES,
  ROW_CLASSES,
  ROW_PRESS,
} from './sidebar-row-classes'
import { SwipeableSessionItem } from './swipeable-session-item'
import { TabIcon } from './tab-icon'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { Menu, MenuItem } from './ui/menu'
import { Sheet } from './ui/sheet'

// The content inside keeps its final width while the width animates, so it is
// revealed or clipped instead of laid out again at every frame.
// The top padding keeps the sidebar below the status bar of an installed iPad
// app, where the page reaches under it (viewport-fit=cover), and, in a window,
// below the window controls drawn over its top-left corner
const SIDEBAR_BASE_CLASSES =
  'h-full min-h-0 pt-[env(safe-area-inset-top)] ipad-window:pt-9 shrink-0 overflow-hidden border-r border-border bg-surface ui-terminal:bg-bg transition-[width] duration-(--duration-base) ease-standard'
const SIDEBAR_CONTENT_CLASSES = 'flex h-full min-h-0 shrink-0 flex-col'
const INPUT_CLASSES =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent pointer-coarse:h-touch'

interface Props {
  sessions: Session[]
  // Groups the sessions belong to; headers show only when there are several.
  groups?: SessionGroup[]
  activeId: string
  onSelect: (id: string) => void
  // Unset (view-only role): no way to add or close a tab is shown.
  onAdd?: (name: string, icon?: string, description?: string) => void
  onRemove?: (id: string) => void
  onUpdate?: (id: string, updates: Partial<Omit<Session, 'id'>>) => void
  // The edit form may change a tab's name (caps.renameTab); false keeps the
  // name as the backend has it and edits the icon only.
  renameTab?: boolean
  // Mobile: whether the sessions sheet is open
  isOpen?: boolean
  onClose?: () => void
  isMobile?: boolean
  isCollapsed?: boolean
  onToggleCollapse?: () => void
  // Desktop: hidden while a side panel takes the whole window, still
  // mounted so it comes back as it was
  hidden?: boolean
  // Desktop, expanded: the saved width (shown within the row's limits), set
  // by dragging the right edge; without onWidthChange there is no handle.
  // onResizingChange is true while the edge is dragged.
  width?: unknown
  onWidthChange?: (width: number) => void
  onResizingChange?: (resizing: boolean) => void
  // Desktop: what stays at the bottom of the sidebar (the plan limits),
  // expanded and as the collapsed rail shows it
  footer?: ReactNode
  railFooter?: ReactNode
  // Desktop: the button that opens the overview of every agent, and whether
  // it is open
  onOpenOverview?: () => void
  overviewOpen?: boolean
  // Which sessions to list; the filter bar shows only with onFilterChange.
  filter?: SidebarFilter
  onFilterChange?: (filter: SidebarFilter) => void
  // Sessions waiting on the user first in each group
  sortBlockedFirst?: boolean
  // Groups can be created, renamed and closed (caps.groups): what one is
  // (a workspace, a tmux session), and the actions. Without it the list is
  // as before: no group actions, no header for a single group.
  groupActions?: GroupActions
  // Moving tabs and groups (caps.reorderTabs, caps.reorderGroups)
  reorder?: ReorderActions
  // Desktop: each workspace with its tabs (detailed) or on one line (compact)
  layout?: SidebarLayout
  // Compact: a workspace picked as a whole; it opens on a tab of its own
  // choosing (App's pickGroupTab). Without it, its first tab opens.
  onSelectGroup?: (groupId: string) => void
  // Compact: the Agents section under the list, a row opening its pane
  onOpenAgent?: (session: Session, pane: SessionPane) => void
  // Opens the overview's Plan on one orchestrator's jobs (the mark beside an
  // agent that orchestrates others)
  onOpenOrchestrator?: (paneId: string) => void
  // The pane on screen, marked among the agents
  activePaneId?: string
  // Server time minus this device's (ms), for how long each agent has been so
  clockOffset?: number
  // The Machines section (SidebarMachines), above the list; none without
  // machines
  machines?: ReactNode
  // Hiding workspaces on this browser: on every role, since nothing changes
  // on the server
  hideActions?: HideActions
}

export interface HideActions {
  // What a group is, for the menu's name where there are no group actions
  kind: GroupKind
  // The hidden groups (with the worktrees of a hidden checkout), shown or not
  hiddenIds: ReadonlySet<string>
  // Shown for a while
  revealed: boolean
  onHide: (group: SessionGroup) => void
  onUnhide: (group: SessionGroup) => void
  onReveal: () => void
  onRehide: () => void
}

const NONE: ReadonlySet<string> = new Set()

export interface ReorderActions {
  tabs: boolean
  groups: boolean
  // A move is running; its snapshot is not in yet
  moving: boolean
  // index: the final position, in the server's order
  onMoveTab: (id: string, index: number) => void
  onMoveGroup: (id: string, index: number) => void
}

// Why a move was refused, by the server's code
export function moveProblem(err: unknown, t: Translate<MessageKey>): string {
  const code = err instanceof RequestError ? err.code : ''
  switch (code) {
    case 'busy':
      return t('shell.move.busy')
    case 'invalid_index':
      return t('shell.move.changed')
    case 'linked_worktree':
      return t('shell.move.linkedWorktree')
    case 'unsupported':
      return t('shell.move.unsupported')
  }
  return t('shell.move.failed')
}

// What to undo so tabs and groups can be moved again
export function reorderPausedHint(
  t: Translate<MessageKey>,
  filtering: boolean,
  sortBlockedFirst: boolean,
  searching = false,
): string {
  const steps: string[] = []
  if (searching) steps.push(t('shell.reorder.clearSearch'))
  if (filtering) steps.push(t('shell.reorder.showAll'))
  if (sortBlockedFirst) {
    // Alone, it says where the setting is
    steps.push(
      steps.length
        ? t('shell.reorder.blockedFirst')
        : t('shell.reorder.blockedFirstSettings'),
    )
  }
  const text = t('shell.reorder.hint', {
    steps:
      steps.length > 1
        ? t('shell.reorder.and', {
            first: steps.slice(0, -1).join(', '),
            last: steps[steps.length - 1],
          })
        : steps.join(''),
  })
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}`
}

// The key a tab keeps when its id changes
const keyOf = (s: Session) => s.key ?? s.id

// A row being dragged, kept here: while dragging over a row the browser
// shows only the data's types, never the data.
interface Dragged {
  kind: 'tab' | 'group'
  id: string
  // The group of a tab: it can be dropped only within it
  groupId?: string
}

// Where a dragged row would land: before or after the row under the pointer
interface DropTarget {
  id: string
  after: boolean
}

// A 2 px accent line where a dragged row would land
const dropLine = (after: boolean) => (
  <span
    aria-hidden="true"
    className={`pointer-events-none absolute inset-x-1 z-10 h-0.5 rounded-full bg-accent ${
      after ? '-bottom-px' : '-top-px'
    }`}
  />
)

export interface GroupActions {
  kind: GroupKind
  onNew: () => void
  // Rejects with RequestError on a refusal
  onRename: (id: string, name: string) => Promise<void>
  onClose: (id: string) => void
  // Whether a group can be renamed (tmux's default session cannot)
  canRename: (id: string) => boolean
  // Git worktrees (caps.worktrees): a new worktree of the group's
  // repository and an existing one opened (not from a linked worktree,
  // which the server refuses as the source), and the group removed with its
  // checkout (a linked worktree only)
  onNewWorktree?: (id: string) => void
  onOpenWorktree?: (id: string) => void
  onRemoveWorktree?: (id: string) => void
  // The worktree groups being removed: each says so, offers no menu and
  // keeps its tabs out of reach until the list drops it
  removingIds?: ReadonlySet<string>
  // The session history of the group's folder (caps.files)
  onOpenHistory?: (id: string) => void
}

// Why a rename was refused, by the server's code
function renameProblem(
  err: unknown,
  kind: GroupKind,
  t: Translate<MessageKey>,
): string {
  const noun = groupNoun(kind, t)
  if (!(err instanceof RequestError))
    return t('shell.group.renameFailed', { noun })
  if (err.code === 'exists') return t('shell.group.exists', { noun })
  if (err.code === 'invalid_name') return invalidNameMessage(kind, t)
  return t('shell.group.renameFailed', { noun })
}

// The session list: a bottom sheet on phones, a collapsible sidebar on desktop.
export function SessionSidebar({
  machines,
  sessions,
  groups = [],
  activeId,
  onSelect,
  onAdd,
  onRemove,
  onUpdate,
  renameTab = true,
  isOpen = true,
  onClose = () => {},
  isMobile = false,
  isCollapsed = false,
  onToggleCollapse,
  hidden,
  width,
  onWidthChange,
  onResizingChange,
  onOpenOverview,
  overviewOpen,
  footer,
  railFooter,
  filter = 'all',
  onFilterChange,
  sortBlockedFirst = false,
  groupActions,
  reorder,
  layout = 'detailed',
  onSelectGroup,
  onOpenAgent,
  onOpenOrchestrator,
  activePaneId,
  clockOffset = 0,
  hideActions,
}: Props) {
  const { t } = useT()
  const coarsePointer = useMediaQuery('(pointer: coarse)')
  const resize = useSidebarWidth({
    active: !isMobile && !isCollapsed,
    width,
    onWidthChange,
    onResizingChange,
  })
  const [showAddForm, setShowAddForm] = useState(false)
  const canAdd = !!onAdd
  const canRemove = !!onRemove && sessions.length > 1
  const [newName, setNewName] = useState('')
  // Only an icon the user picked; a tab without one shows its agent's logo
  const [newIcon, setNewIcon] = useState<string>()
  // The tab being edited, by key: a move that shifts its id (tmux) leaves
  // the form on it, and it closes when the tab is gone.
  const [editingKey, setEditingKey] = useState<string | null>(null)
  const [editName, setEditName] = useState('')
  const [editIcon, setEditIcon] = useState('')
  // The icon choice made in the edit form: unset while untouched, null for
  // Automatic
  const [editIconChoice, setEditIconChoice] = useState<string | null>()
  // Mobile: the edit was started from the current session row, which then
  // holds the form instead of the list.
  const [editingInCurrent, setEditingInCurrent] = useState(false)
  const sheetListRef = useRef<HTMLDivElement>(null)
  // The sheet's scroller: not the list's parent, which is the zoom wrapper at
  // a sidebar text size other than 100%
  const sheetScrollerRef = useRef<HTMLDivElement>(null)
  // The group whose name is being edited in its header
  const [renamingGroup, setRenamingGroup] = useState<string | null>(null)
  const [groupName, setGroupName] = useState('')
  const [groupNameProblem, setGroupNameProblem] = useState<string>()
  const [savingGroup, setSavingGroup] = useState(false)
  // The group whose menu was opened on its row (a right click, Shift+F10 or
  // the menu key), and the point it was right clicked at
  const [groupMenu, setGroupMenu] = useState<{
    id: string
    point: { x: number; y: number } | null
  } | null>(null)
  const groupMenuAnchor = useRef<HTMLElement | null>(null)
  const groupErrorId = useId()
  const { isCollapsed: isGroupCollapsed, toggle: toggleGroup } =
    useGroupCollapsed()
  const dragged = useRef<Dragged | null>(null)
  const [dropTarget, setDropTarget] = useState<DropTarget | null>(null)
  // Each desktop row's button by key, and the row whose button had focus
  // when Alt+Arrow moved it: focus goes back to it once the move is in.
  const rowButtons = useRef(new Map<string, HTMLButtonElement>())
  const refocusKey = useRef<string | null>(null)
  const editingSession = sessions.find((s) => keyOf(s) === editingKey)
  const editingId = editingSession?.id ?? null
  const editAuto =
    editIconChoice === null ||
    (editIconChoice === undefined && !editingSession?.customIcon)

  // Hidden workspaces are left out of what is drawn, but every move and
  // count the server reads works on the whole list, in its order.
  const hiddenSet =
    hideActions && !hideActions.revealed ? hideActions.hiddenIds : NONE
  const listedGroups =
    hiddenSet.size === 0 ? groups : groups.filter((g) => !hiddenSet.has(g.id))
  const listedSessions =
    hiddenSet.size === 0
      ? sessions
      : sessions.filter((s) => !s.groupId || !hiddenSet.has(s.groupId))
  // A phone's sheet always lists each workspace with its tabs
  const compact = layout === 'compact' && !isMobile
  const { sidebarScale } = useSettings().settings
  // The default size leaves the sidebar's own elements as they are; another
  // wraps them in one zoomed element
  const zoomSidebarBody = (body: ReactNode) =>
    sidebarScale === DEFAULT_SIDEBAR_SCALE ? (
      body
    ) : (
      <div
        data-sidebar-body=""
        className="flex min-h-0 flex-1 flex-col"
        style={{ zoom: sidebarScale / 100 }}
      >
        {body}
      </div>
    )
  // A filter applies only with the bar that can clear it; the compact
  // layout has none, the saved filter kept for the detailed one.
  const activeFilter =
    onFilterChange && !compact ? effectiveFilter(listedSessions, filter) : 'all'
  const filtering = activeFilter !== 'all'
  // The search box: opened from its magnifier, never saved; a phone's sheet
  // closing clears it.
  const [searchOpen, setSearchOpen] = useState(false)
  const [query, setQuery] = useState('')
  // Set by the toggle until the box has taken focus: the box mounted again
  // by expanding the sidebar leaves focus where it is.
  const [focusSearch, setFocusSearch] = useState(false)
  useEffect(() => {
    if (focusSearch) setFocusSearch(false)
  }, [focusSearch])
  const searchId = useId()
  const terms = searchTerms(query)
  const searching = terms.length > 0
  // The list on screen is a part of the sessions
  const narrowed = filtering || searching
  // Nothing to look for in a single session
  const canSearch = sessions.length > 1
  const closeSearch = () => {
    setQuery('')
    setSearchOpen(false)
  }
  const groupById = new Map(groups.map((g) => [g.id, g]))
  // A session added later fades in, one closed fades out; one a filter or a
  // search hides just goes
  const allKeys = sessions.map(keyOf)
  const isNew = useNewKeys(allKeys)
  const known = new Set(allKeys)
  const gone = (key: string) => !known.has(key)
  const summary = summarizeSessions(listedSessions)
  // Hidden with no agent anywhere: there is nothing to filter by.
  const showFilterBar = !!onFilterChange && !compact && summary.agents > 0
  // The compact list shows workspaces, not tabs: nothing to sort, and
  // workspaces stay movable
  const sortsBlocked = sortBlockedFirst && !compact
  // The row being edited stays even when it stops matching, so a poll does
  // not take the form away mid-edit.
  const arrange = (list: Session[]) => {
    const matching = list.filter(
      (s) =>
        !hiddenSet.has(s.groupId ?? '') &&
        (s.id === editingId ||
          (matchesFilter(s, activeFilter) &&
            matchesQuery(s, terms, groupById.get(s.groupId ?? '')))),
    )
    return sortsBlocked ? blockedFirst(matching) : matching
  }
  const visibleSessions = arrange(sessions)
  const activeSession = sessions.find((s) => s.id === activeId)

  // Reordering works on the list in the server's order: hidden while the
  // list on screen is filtered or sorted, with a hint saying what to undo.
  const canReorder = !!reorder && !narrowed && !sortsBlocked
  const reorderPaused = !!reorder && !canReorder
  const groupTabIds = (groupId?: string) =>
    sessions.filter((s) => s.groupId === groupId).map((s) => s.id)
  // Whether the server could move these, the list on screen aside
  const tabsMovable = (groupId?: string) =>
    !!reorder?.tabs && groupTabIds(groupId).length > 1
  const canMoveTabs = (groupId?: string) => canReorder && tabsMovable(groupId)
  const movableIds = movableGroups(groups).map((g) => g.id)
  const groupMovable = (group: SessionGroup) =>
    !!reorder?.groups && movableIds.length > 1 && movableIds.includes(group.id)
  const removing = (group: SessionGroup) =>
    !!groupActions?.removingIds?.has(group.id)
  const canMoveGroup = (group: SessionGroup) =>
    canReorder && groupMovable(group) && !removing(group)
  const pausedHint = reorderPausedHint(t, filtering, sortsBlocked, searching)

  // Move a tab one place up or down in its group; nothing at an end.
  const stepTab = (session: Session, delta: -1 | 1) => {
    const index = targetIndex(groupTabIds(session.groupId), session.id, delta)
    if (index === null) return false
    reorder?.onMoveTab(session.id, index)
    return true
  }
  // A group's menu offers only the moves that exist (disabled at the ends).
  // A hidden group between keeps its place: the move steps over it.
  const groupStep = (group: SessionGroup, delta: -1 | 1) =>
    targetIndex(movableIds, group.id, delta, hiddenSet)
  const stepGroup = (group: SessionGroup, delta: -1 | 1) =>
    reorder?.onMoveGroup(group.id, groupStep(group, delta) as number)

  // A phone's sheet opens again on the whole list.
  useEffect(() => {
    if (isOpen) return
    setQuery('')
    setSearchOpen(false)
  }, [isOpen])

  // Focus follows a row moved from the keyboard to its new place.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new list may hold the moved row
  useEffect(() => {
    const key = refocusKey.current
    if (!key || reorder?.moving) return
    refocusKey.current = null
    rowButtons.current.get(key)?.focus()
  }, [sessions, reorder?.moving])

  // Drag and drop (desktop): a tab within its group, a group among those
  // that can move. The half of the row under the pointer says before or
  // after it.
  const dragProps = (
    item: Dragged,
    enabled: boolean,
    ids: string[],
    onMove?: (id: string, index: number) => void,
  ) => {
    if (!enabled) return {}
    const accepts = () => {
      const d = dragged.current
      return d?.kind === item.kind && d.groupId === item.groupId ? d : null
    }
    const isAfter = (e: DragEvent<HTMLElement>) => {
      const box = e.currentTarget.getBoundingClientRect()
      return e.clientY > box.top + box.height / 2
    }
    const end = () => {
      dragged.current = null
      setDropTarget(null)
    }
    return {
      draggable: true,
      onDragStart: (e: DragEvent) => {
        dragged.current = item
        e.dataTransfer.effectAllowed = 'move'
        e.dataTransfer.setData(`text/x-termote-${item.kind}`, item.id)
      },
      onDragOver: (e: DragEvent<HTMLElement>) => {
        if (!accepts()) return
        e.preventDefault()
        e.dataTransfer.dropEffect = 'move'
        const after = isAfter(e)
        if (dropTarget?.id !== item.id || dropTarget.after !== after) {
          setDropTarget({ id: item.id, after })
        }
      },
      onDrop: (e: DragEvent<HTMLElement>) => {
        const d = accepts()
        if (!d) return
        e.preventDefault()
        const index = dropIndex(ids, d.id, item.id, isAfter(e))
        if (index !== null) onMove?.(d.id, index)
        end()
      },
      onDragEnd: end,
    }
  }
  const dropLineFor = (id: string) =>
    dropTarget?.id === id && dropLine(dropTarget.after)

  // A repository checkout's linked worktrees, drawn under it. Asked only
  // while not filtering (collapsed, or dragging), when they are indented.
  const worktreesOf = (id: string) =>
    listedGroups.filter((g) => g.worktree?.parent === id)
  // A group's badge: collapsed, it speaks for its hidden worktrees too
  const groupStatus = (group: SessionGroup, collapsed: boolean) =>
    collapsed
      ? worstAgentStatus([
          group.agentStatus,
          ...worktreesOf(group.id).map((w) => w.agentStatus),
        ])
      : group.agentStatus
  // The last group drawn for a group and its worktrees: a group moves with
  // them, so a drop after it lands after them
  const blockEnd = (id: string) =>
    (!isGroupCollapsed(id) && worktreesOf(id).at(-1)?.id) || id

  // Mobile: the sheet opens on the active session, wherever it is in the list.
  // Closed, it drops an edit left open, so it does not come back with it.
  useEffect(() => {
    if (!isMobile) return
    if (!isOpen) {
      setEditingKey(null)
      return
    }
    // Only the sheet's scroller moves: scrollIntoView would also scroll the
    // dialog itself when the row cannot be centred (the last one), pushing
    // the title and the current session off screen above an empty gap. A row
    // already in sight (below the pinned current session) keeps the list at
    // its top: centring a row near the end would scroll to the bottom and
    // show only the padding and the home indicator's inset under it.
    const list = sheetListRef.current
    const row = list?.querySelector('[aria-current="true"]')
    const scroller = sheetScrollerRef.current
    if (!list || !row || !scroller) return
    const r = row.getBoundingClientRect()
    const s = scroller.getBoundingClientRect()
    // A current row means an active session, so the pinned block holding it
    // sits right above the list
    const top = list.previousElementSibling!.getBoundingClientRect().bottom
    if (r.top >= top && r.bottom <= s.bottom) return
    scroller.scrollTop += r.top + r.height / 2 - (top + s.bottom) / 2
  }, [isMobile, isOpen])

  const handleAdd = () => {
    // The form shows only with onAdd. No name: the tab is named for it
    // (newTabName). The new session has no agent yet: clear the filter so
    // it shows, and the search, which it may not match.
    if (filtering) onFilterChange?.('all')
    setQuery('')
    onAdd!(newName.trim(), newIcon)
    setNewName('')
    setNewIcon(undefined)
    setShowAddForm(false)
  }

  // Mobile: a form the browser scrolls to on focus clears the pinned current
  // session and agent filter.
  const formClasses = `flex flex-col gap-2 rounded-control border border-border bg-bg p-2 ${isMobile ? 'scroll-mt-28' : ''}`

  const startEdit = (session: Session, inCurrent = false) => {
    setEditingInCurrent(inCurrent)
    setEditingKey(keyOf(session))
    setEditName(session.name)
    setEditIcon(session.icon)
    setEditIconChoice(undefined)
  }

  const saveEdit = () => {
    if (editingId && editName.trim() && onUpdate) {
      // The icon only once chosen: saving a name keeps it as it was
      onUpdate(editingId, {
        name: editName.trim(),
        ...(typeof editIconChoice === 'string' && { icon: editIconChoice }),
        ...(editIconChoice === null && { customIcon: false }),
      })
    }
    setEditingKey(null)
  }

  const cancelEdit = () => {
    setEditingKey(null)
  }

  // Edit form (shared)
  // A tab of a terminal without herdr's labels can always be renamed
  const nameFixed = !renameTab && !editingSession?.unlabeled
  const renderEditForm = () => (
    <div className={formClasses}>
      <div className="flex min-w-0 items-center gap-2">
        <IconPicker
          value={editAuto ? DEFAULT_TAB_ICON : editIcon}
          onChange={(icon) => {
            setEditIcon(icon)
            setEditIconChoice(icon)
          }}
          auto={editAuto}
          onAuto={() => setEditIconChoice(null)}
        />
        <input
          type="text"
          aria-label={t('shell.sidebar.sessionName')}
          value={editName}
          onChange={(e) => setEditName(e.target.value)}
          readOnly={nameFixed}
          aria-describedby={nameFixed ? 'tab-name-fixed' : undefined}
          className={INPUT_CLASSES}
          autoFocus
        />
      </div>
      {nameFixed && (
        <p id="tab-name-fixed" className="text-[11px] text-fg-subtle">
          {t('shell.sidebar.tabNameFixed')}
        </p>
      )}
      <div className="flex gap-2">
        <Button
          variant="primary"
          size="sm"
          onClick={saveEdit}
          className="flex-1"
        >
          {t('shell.sidebar.save')}
        </Button>
        <Button size="sm" onClick={cancelEdit}>
          {t('common.cancel')}
        </Button>
      </div>
    </div>
  )

  // Desktop session item; edit and remove show on hover or keyboard focus.
  // A touch screen (an iPad's desktop layout) has no hover and Safari does not
  // focus a tapped button: the row slides open on them, as a phone's does.
  // Drag it within its group, or Alt+Up/Down while its button has focus.
  const renderDesktopItem = (session: Session) => {
    const active = activeId === session.id
    const onlyPane = onlyPaneOf(session)
    const movable = canMoveTabs(session.groupId) && !session.unlabeled
    const key = keyOf(session)
    const onKeyDown = (e: KeyboardEvent) => {
      if (!movable || !e.altKey) return
      if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
      e.preventDefault()
      if (stepTab(session, e.key === 'ArrowUp' ? -1 : 1)) {
        refocusKey.current = key
      }
    }
    const row = (
      <div
        className={`group relative flex items-center rounded-control ${ROW_PRESS} ${
          active ? ACTIVE_ROW_CLASSES : ROW_CLASSES
        }`}
      >
        <button
          type="button"
          ref={(el) => {
            if (el) rowButtons.current.set(key, el)
            else rowButtons.current.delete(key)
          }}
          aria-current={active ? 'true' : undefined}
          aria-keyshortcuts={movable ? 'Alt+ArrowUp Alt+ArrowDown' : undefined}
          onClick={() => onSelect(session.id)}
          onKeyDown={onKeyDown}
          onDoubleClick={() => onUpdate && startEdit(session)}
          title={
            session.description
              ? `${visibleUnsafe(tabName(session))} - ${session.description}`
              : undefined
          }
          className={`flex min-w-0 flex-1 items-center gap-2.5 rounded-control px-2 text-left text-[14px] ${
            session.commands || onlyPane ? 'min-h-9 py-1' : 'h-9'
          } ${FOCUS_RING} focus-visible:-outline-offset-2`}
        >
          <span className="shrink-0 text-[15px] leading-none">
            <TabIcon session={session} />
          </span>
          <span className="min-w-0 flex-1">
            <span className="block truncate ui-terminal:font-label ui-terminal:text-[13px]">
              {visibleUnsafe(tabName(session))}
            </span>
            {/* A one-pane tab has no pane strip: its pane's name and
                metadata show here */}
            <OnlyPaneLine pane={onlyPane} />
            {session.commands && (
              <span className="block truncate text-[11px] font-normal text-fg-subtle">
                {visibleUnsafe(session.commands.join(', '))}
              </span>
            )}
          </span>
          <AgentStatusBadge status={session.agentStatus} />
        </button>
        <div className="absolute right-1 top-1/2 hidden -translate-y-1/2 gap-0.5 rounded-control bg-surface-raised group-focus-within:flex group-hover:flex">
          {onUpdate && (
            <IconButton
              size="sm"
              onClick={() => startEdit(session)}
              className="size-7!"
              title={t('shell.sidebar.editSession')}
              aria-label={t('shell.session.edit', { name: tabName(session) })}
            >
              <Pencil size={14} aria-hidden="true" />
            </IconButton>
          )}
          {canRemove && (
            <IconButton
              size="sm"
              variant="danger"
              onClick={() => onRemove?.(session.id)}
              className="size-7!"
              title={t('shell.sidebar.removeSession')}
              aria-label={t('shell.session.remove', { name: tabName(session) })}
            >
              <X size={14} aria-hidden="true" />
            </IconButton>
          )}
        </div>
      </div>
    )
    return (
      <div
        className="relative"
        {...dragProps(
          { kind: 'tab', id: session.id, groupId: session.groupId },
          movable,
          groupTabIds(session.groupId),
          reorder?.onMoveTab,
        )}
      >
        {dropLineFor(session.id)}
        {coarsePointer ? (
          <SwipeableSessionItem
            session={session}
            isActive={active}
            onEdit={() => startEdit(session)}
            onRemove={() => onRemove?.(session.id)}
            canRemove={canRemove}
            canEdit={!!onUpdate}
            surfaceClassName="bg-surface ui-terminal:bg-bg"
          >
            {row}
          </SwipeableSessionItem>
        ) : (
          row
        )}
      </div>
    )
  }

  const renderItem = (session: Session) => (
    <>
      {editingId === session.id && !editingInCurrent ? (
        renderEditForm()
      ) : isMobile ? (
        <SwipeableSessionItem
          session={session}
          isActive={activeId === session.id}
          onSelect={() => onSelect(session.id)}
          onEdit={() => startEdit(session)}
          onRemove={() => onRemove?.(session.id)}
          canRemove={canRemove}
          canEdit={!!onUpdate}
        />
      ) : (
        renderDesktopItem(session)
      )}
    </>
  )

  const rowGap = isMobile ? 'gap-1 ui-native:gap-px' : 'gap-0.5'
  // Every group has a header (and its actions) once groups can be managed;
  // otherwise a single group (tmux) keeps the flat 0.x list.
  const showGroups = groups.length > 1 || (!!groupActions && groups.length > 0)

  const startGroupRename = (group: SessionGroup) => {
    setRenamingGroup(group.id)
    setGroupName(group.name)
    setGroupNameProblem(undefined)
  }

  const saveGroupRename = async (
    actions: GroupActions,
    group: SessionGroup,
  ) => {
    const name = groupName.trim()
    if (savingGroup) return
    if (!name || name === group.name) {
      setRenamingGroup(null)
      return
    }
    if (nameTooLong(name)) {
      setGroupNameProblem(t('shell.group.tooLong', { n: MAX_GROUP_NAME_BYTES }))
      return
    }
    setSavingGroup(true)
    try {
      await actions.onRename(group.id, name)
      setRenamingGroup(null)
    } catch (err) {
      setGroupNameProblem(renameProblem(err, actions.kind, t))
    } finally {
      setSavingGroup(false)
    }
  }

  // The header of a group being renamed: its name in a field, in place
  const renderGroupRename = (actions: GroupActions, group: SessionGroup) => (
    <form
      className={`${formClasses} mb-1`}
      onSubmit={(e) => {
        e.preventDefault()
        saveGroupRename(actions, group)
      }}
    >
      <input
        type="text"
        aria-label={t('shell.group.newName', {
          noun: groupNoun(actions.kind, t),
          name: group.name,
        })}
        value={groupName}
        onChange={(e) => {
          setGroupName(e.target.value)
          setGroupNameProblem(undefined)
        }}
        onKeyDown={(e) => e.key === 'Escape' && setRenamingGroup(null)}
        aria-invalid={groupNameProblem ? true : undefined}
        aria-describedby={groupNameProblem ? groupErrorId : undefined}
        className={INPUT_CLASSES}
        autoFocus
      />
      {groupNameProblem && (
        <div id={groupErrorId} role="alert" className="text-[13px] text-danger">
          {groupNameProblem}
        </div>
      )}
      <div className="flex gap-2">
        <Button
          type="submit"
          variant="primary"
          size="sm"
          disabled={savingGroup}
          className="flex-1"
        >
          {t('shell.sidebar.save')}
        </Button>
        <Button size="sm" onClick={() => setRenamingGroup(null)}>
          {t('common.cancel')}
        </Button>
      </div>
    </form>
  )

  // A group's menu has items only with its actions or Hide
  const hasGroupMenu = !!(groupActions || hideActions)
  const groupMenuLabel = (name: string) =>
    t('shell.group.actions', {
      noun: groupNoun(
        groupActions?.kind ?? hideActions?.kind ?? 'workspace',
        t,
      ),
      name,
    })
  // Rename, Hide and Close of a group: the same items in the menu next to its
  // header and in the one opened on its row. Hide is offered on a view-only
  // device too: it changes nothing on the server.
  const groupMenuItems = (group: SessionGroup) => (
    <>
      {groupActions?.canRename(group.id) && (
        <MenuItem
          icon={<Pencil size={16} />}
          onSelect={() => startGroupRename(group)}
        >
          {t('shell.sidebar.rename')}
        </MenuItem>
      )}
      {canMoveGroup(group) && (
        <>
          <MenuItem
            icon={<ArrowUp size={16} />}
            disabled={groupStep(group, -1) === null}
            onSelect={() => stepGroup(group, -1)}
          >
            {t('shell.sidebar.moveUp')}
          </MenuItem>
          <MenuItem
            icon={<ArrowDown size={16} />}
            disabled={groupStep(group, 1) === null}
            onSelect={() => stepGroup(group, 1)}
          >
            {t('shell.sidebar.moveDown')}
          </MenuItem>
        </>
      )}
      {reorderPaused && (groupMovable(group) || tabsMovable(group.id)) && (
        <MenuItem icon={<ArrowUpDown size={16} />} disabled>
          {pausedHint}
        </MenuItem>
      )}
      {hideActions &&
        (hideActions.hiddenIds.has(group.id) ? (
          <MenuItem
            icon={<Eye size={16} />}
            onSelect={() => hideActions.onUnhide(group)}
          >
            {t('shell.hidden.unhide')}
          </MenuItem>
        ) : (
          <MenuItem
            icon={<EyeOff size={16} />}
            onSelect={() => hideActions.onHide(group)}
          >
            {t('shell.hidden.hide')}
          </MenuItem>
        ))}
      {groupActions?.onOpenHistory && (
        <MenuItem
          icon={<History size={16} />}
          onSelect={() => groupActions.onOpenHistory?.(group.id)}
        >
          {t('chat.history.title')}
        </MenuItem>
      )}
      {groupActions?.onNewWorktree &&
        !group.worktree?.linked &&
        !group.other && (
          <MenuItem
            icon={<FolderGit2 size={16} />}
            onSelect={() => groupActions.onNewWorktree?.(group.id)}
          >
            {t('shell.sidebar.newWorktree')}
          </MenuItem>
        )}
      {groupActions?.onOpenWorktree &&
        !group.worktree?.linked &&
        !group.other && (
          <MenuItem
            icon={<FolderOpen size={16} />}
            onSelect={() => groupActions.onOpenWorktree?.(group.id)}
          >
            {t('shell.sidebar.openWorktree')}
          </MenuItem>
        )}
      {groupActions && (
        <MenuItem
          icon={<Trash2 size={16} />}
          danger
          onSelect={() => groupActions.onClose(group.id)}
        >
          {t('common.close')}
        </MenuItem>
      )}
      {groupActions?.onRemoveWorktree && group.worktree?.linked && (
        <MenuItem
          icon={<Trash2 size={16} />}
          danger
          onSelect={() => groupActions.onRemoveWorktree?.(group.id)}
        >
          {t('shell.sidebar.removeWorktree')}
        </MenuItem>
      )}
    </>
  )
  const renderGroupMenu = (group: SessionGroup, name: string) =>
    hasGroupMenu &&
    !removing(group) && (
      <Menu
        label={groupMenuLabel(name)}
        trigger={<MoreHorizontal size={14} aria-hidden="true" />}
        triggerSize="sm"
      >
        {groupMenuItems(group)}
      </Menu>
    )
  // A group's row opens its menu on a right click at the pointer, and on
  // Shift+F10 or the menu key at the row. Not while a group is renamed, nor
  // with no item to offer: the browser's own menu shows then. A touch
  // screen's long press is left alone: the row's … button is the way there.
  const openGroupMenu = (
    group: SessionGroup,
    el: HTMLElement,
    point: { x: number; y: number } | null,
  ) => {
    groupMenuAnchor.current = el
    setGroupMenu({ id: group.id, point })
  }
  const canOpenGroupMenu = () => hasGroupMenu && renamingGroup === null
  const onGroupContextMenu =
    (group: SessionGroup) => (e: MouseEvent<HTMLElement>) => {
      if (!canOpenGroupMenu() || removing(group)) return
      if ((e.nativeEvent as { pointerType?: string }).pointerType === 'touch')
        return
      e.preventDefault()
      openGroupMenu(group, e.currentTarget, { x: e.clientX, y: e.clientY })
    }
  // Whether the key opened the menu
  const groupMenuKey = (group: SessionGroup, e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'ContextMenu' && !(e.key === 'F10' && e.shiftKey))
      return false
    if (!canOpenGroupMenu() || removing(group)) return false
    e.preventDefault()
    openGroupMenu(group, e.currentTarget, null)
    return true
  }
  const menuGroup = groupMenu ? groupById.get(groupMenu.id) : undefined
  // Its group gone (closed elsewhere), being removed or nothing left to
  // offer: the menu is forgotten, so a group coming back with the same id
  // does not open it again
  if (groupMenu && (!menuGroup || !hasGroupMenu || removing(menuGroup)))
    setGroupMenu(null)
  const groupContextMenu = groupMenu && menuGroup && hasGroupMenu && (
    <Menu
      label={groupMenuLabel(visibleUnsafe(menuGroup.name || menuGroup.id))}
      trigger={null}
      anchorRef={groupMenuAnchor}
      point={groupMenu.point}
      focusFirst={groupMenu.point === null}
      align="start"
      open
      onOpenChange={(open) => !open && setGroupMenu(null)}
    >
      {groupMenuItems(menuGroup)}
    </Menu>
  )

  // Mobile: Edit, Move up/down and Delete of the current session
  const renderCurrentMenu = (session: Session) => {
    const movable = canMoveTabs(session.groupId) && !session.unlabeled
    if (!onUpdate && !movable && !canRemove) return null
    const ids = groupTabIds(session.groupId)
    // Keyed by the session: another one becoming current closes the menu
    return (
      <Menu
        key={session.id}
        label={t('shell.sidebar.actions', { name: tabName(session) })}
        trigger={<MoreHorizontal size={18} aria-hidden="true" />}
      >
        {onUpdate && (
          <MenuItem
            icon={<Pencil size={16} />}
            onSelect={() => startEdit(session, true)}
          >
            {t('shell.sidebar.edit')}
          </MenuItem>
        )}
        {movable && (
          <>
            <MenuItem
              icon={<ArrowUp size={16} />}
              disabled={ids[0] === session.id}
              onSelect={() => stepTab(session, -1)}
            >
              {t('shell.sidebar.moveUp')}
            </MenuItem>
            <MenuItem
              icon={<ArrowDown size={16} />}
              disabled={ids[ids.length - 1] === session.id}
              onSelect={() => stepTab(session, 1)}
            >
              {t('shell.sidebar.moveDown')}
            </MenuItem>
          </>
        )}
        {canRemove && (
          <MenuItem
            icon={<Trash2 size={16} />}
            danger
            onSelect={() => onRemove?.(session.id)}
          >
            {t('shell.sidebar.delete')}
          </MenuItem>
        )}
      </Menu>
    )
  }

  // Opens the New group dialog; a filter or a search would hide the new
  // group's tab
  const newGroupButton = groupActions && (
    <Button
      size="sm"
      onClick={() => {
        if (filtering) onFilterChange?.('all')
        setQuery('')
        groupActions.onNew()
      }}
      className="w-full"
    >
      <FolderPlus size={14} aria-hidden="true" />
      {t('shell.group.new', { noun: groupNoun(groupActions.kind, t) })}
    </Button>
  )

  // A single group (tmux) keeps the flat 0.x list without a header.
  // While filtering or searching, a group with no match is hidden and one
  // with a match is open; the saved collapsed state is left as it was.
  const renderGroup = (group: SessionGroup) => {
    const tabs = arrange(sessions.filter((s) => s.groupId === group.id))
    if (narrowed && tabs.length === 0) return null
    const collapsed = !narrowed && isGroupCollapsed(group.id)
    const name = visibleUnsafe(group.name || group.id)
    // The server lists a checkout's worktrees right after it, as Herdr's
    // sidebar draws them; collapsing the checkout hides them too, and its
    // badge then speaks for them.
    const parent = group.worktree?.parent
    const nested = !narrowed && !!parent && groupById.has(parent)
    if (nested && isGroupCollapsed(parent)) return null
    const status = groupStatus(group, collapsed)
    const busy = removing(group)
    const rows = !collapsed && (
      <Rows
        sessions={tabs}
        gone={gone}
        isNew={isNew}
        // Desktop rows start under the header's name: its px-2, the
        // 12px chevron and gap-1.5 make 26px, the row's own px-2 the
        // rest. A phone's swipe rows keep the full width, drawn as one
        // rounded block on native; indented desktop rows keep their own
        // corners.
        className={`flex flex-col ${rowGap} ${
          isMobile
            ? 'ui-native:overflow-hidden ui-native:rounded-panel'
            : 'pl-4.5'
        }`}
        row={renderItem}
      />
    )
    return (
      <section
        key={group.id}
        aria-label={name}
        aria-busy={busy || undefined}
        // A line and a gap set each workspace apart; a worktree belongs to
        // its checkout, so it is indented under it instead.
        className={`relative pb-2 ${
          nested
            ? 'ml-3 border-l border-border pl-1.5'
            : 'mt-2 border-t border-border pt-1.5 first:mt-0 first:border-t-0 first:pt-0'
        }`}
      >
        {groupActions && renamingGroup === group.id ? (
          renderGroupRename(groupActions, group)
        ) : (
          <div
            className="group/grouphdr relative flex items-center gap-0.5"
            {...dragProps(
              { kind: 'group', id: group.id },
              !isMobile && canMoveGroup(group),
              movableIds,
              reorder?.onMoveGroup,
            )}
          >
            {dropTarget?.id === group.id &&
              !dropTarget.after &&
              dropLine(false)}
            <button
              type="button"
              onClick={() => toggleGroup(group.id)}
              onContextMenu={onGroupContextMenu(group)}
              onKeyDown={(e) => groupMenuKey(group, e)}
              // While filtering the group is held open; toggling would change
              // the saved state without showing it.
              disabled={narrowed}
              aria-expanded={!collapsed}
              className={`flex w-full min-w-0 items-center gap-1.5 rounded-control px-2 pb-1 pt-2 font-label text-[11px] font-semibold uppercase tracking-wider text-fg ${FOCUS_RING}`}
            >
              {collapsed ? (
                <ChevronRight size={12} aria-hidden="true" />
              ) : (
                <ChevronDown size={12} aria-hidden="true" />
              )}
              {/* The name, and a worktree's branch on a line of its own, as a
                  session's commands sit under its name */}
              <span className="flex min-w-0 flex-1 flex-col text-left">
                <span className="truncate">{name}</span>
                <MetaChips
                  tokens={group.meta}
                  className="font-normal normal-case tracking-normal"
                />
                {group.worktree?.branch && (
                  // relative: the sr-only label is absolute; without a
                  // containing block here it escapes the truncation and
                  // widens the list into a horizontal scroll past a long name
                  <span
                    title={visibleUnsafe(group.worktree.branch)}
                    className="relative truncate text-[11px] font-normal normal-case tracking-normal text-fg-subtle"
                  >
                    <GitBranch
                      size={11}
                      aria-hidden="true"
                      className="mr-0.5 inline align-[-1px]"
                    />
                    <span className="sr-only">
                      {t('shell.sidebar.branch')}{' '}
                    </span>
                    {visibleUnsafe(group.worktree.branch)}
                  </span>
                )}
                {busy && (
                  <span
                    role="status"
                    className="flex items-center gap-1 text-[11px] font-normal normal-case tracking-normal text-fg-muted"
                  >
                    <LoaderCircle
                      size={11}
                      aria-hidden="true"
                      className="shrink-0 motion-safe:animate-spin"
                    />
                    {t('shell.sidebar.removingWorktree')}
                  </span>
                )}
              </span>
              {/* A hidden workspace shown for a while */}
              {hideActions?.hiddenIds.has(group.id) && (
                <EyeOff
                  size={12}
                  role="img"
                  aria-label={t('shell.hidden.label')}
                  className="shrink-0 text-fg-subtle"
                />
              )}
              <AgentStatusBadge status={status} size={12} />
              <span className="ml-1 font-normal tabular-nums text-fg-muted">
                {tabs.length}
              </span>
            </button>
            {/* Shown on hover, with focus inside or while open, as a
                session's buttons; a touch screen (no hover) always shows it. opacity, not
                hidden: the button stays in the Tab order. */}
            <span
              className={
                isMobile
                  ? 'flex'
                  : 'flex opacity-0 pointer-coarse:opacity-100 group-hover/grouphdr:opacity-100 group-focus-within/grouphdr:opacity-100 has-[[aria-expanded=true]]:opacity-100'
              }
            >
              {renderGroupMenu(group, name)}
            </span>
          </div>
        )}
        {/* The tabs of a worktree being removed are closing: shown faded,
            out of reach */}
        {busy && rows ? (
          <div inert className="opacity-50">
            {rows}
          </div>
        ) : (
          rows
        )}
        {dropTarget?.after &&
          blockEnd(dropTarget.id) === group.id &&
          dropLine(true)}
      </section>
    )
  }

  // Compact: a workspace on one line, its tabs in the header's bar. A
  // worktree is indented under its checkout, hidden while it is collapsed;
  // a search lists every group with a match, worktrees held open.
  const renderCompactGroup = (group: SessionGroup) => {
    const shownTabs = (id: string) =>
      arrange(sessions.filter((s) => s.groupId === id))
    const tabs = shownTabs(group.id)
    if (narrowed && tabs.length === 0) return null
    // Indented only under a checkout on screen
    const parent = group.worktree?.parent
    const nested =
      !!parent &&
      groupById.has(parent) &&
      (!narrowed || shownTabs(parent).length > 0)
    if (nested && !narrowed && isGroupCollapsed(parent)) return null
    const collapsible = !nested && worktreesOf(group.id).length > 0
    const collapsed = collapsible && !narrowed && isGroupCollapsed(group.id)
    const name = visibleUnsafe(group.name || group.id)
    const movable = canMoveGroup(group)
    const rowKey = `group:${group.id}`
    if (groupActions && renamingGroup === group.id) {
      return <div key={group.id}>{renderGroupRename(groupActions, group)}</div>
    }
    const select = () => {
      // A search opens the group's first match, as Enter in the box does
      const match = searching ? tabs[0] : undefined
      if (match) onSelect(match.id)
      else if (onSelectGroup) onSelectGroup(group.id)
      else if (tabs[0]) onSelect(tabs[0].id)
    }
    const onKeyDown = (e: KeyboardEvent<HTMLElement>) => {
      if (groupMenuKey(group, e)) return
      if (!movable || !e.altKey) return
      if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
      e.preventDefault()
      const delta = e.key === 'ArrowUp' ? -1 : 1
      if (groupStep(group, delta) === null) return
      stepGroup(group, delta)
      refocusKey.current = rowKey
    }
    return (
      <div
        key={group.id}
        className="relative"
        {...dragProps(
          { kind: 'group', id: group.id },
          movable,
          movableIds,
          reorder?.onMoveGroup,
        )}
      >
        {dropTarget?.id === group.id && !dropTarget.after && dropLine(false)}
        <CompactGroupRow
          group={group}
          status={groupStatus(group, collapsed)}
          // A checkout whose hidden worktree holds the tab on screen stands
          // for it
          active={
            activeSession?.groupId === group.id ||
            (collapsed &&
              worktreesOf(group.id).some(
                (w) => w.id === activeSession?.groupId,
              ))
          }
          nested={nested}
          tabCount={groupTabIds(group.id).length}
          collapsible={collapsible}
          collapsed={collapsed}
          toggleDisabled={narrowed}
          onToggle={() => toggleGroup(group.id)}
          onSelect={select}
          onRename={
            groupActions?.canRename(group.id) && !removing(group)
              ? () => startGroupRename(group)
              : undefined
          }
          onKeyDown={onKeyDown}
          onContextMenu={onGroupContextMenu(group)}
          keyShortcuts={movable ? 'Alt+ArrowUp Alt+ArrowDown' : undefined}
          buttonRef={(el) => {
            if (el) rowButtons.current.set(rowKey, el)
            else rowButtons.current.delete(rowKey)
          }}
          menu={renderGroupMenu(group, name) || undefined}
          hidden={!!hideActions?.hiddenIds.has(group.id)}
          removing={removing(group)}
        />
        {dropTarget?.after &&
          blockEnd(dropTarget.id) === group.id &&
          dropLine(true)}
      </div>
    )
  }

  const addForm = (
    <div className={formClasses}>
      <div className="flex min-w-0 items-center gap-2">
        <IconPicker
          value={newIcon ?? DEFAULT_TAB_ICON}
          onChange={setNewIcon}
          auto={newIcon === undefined}
          onAuto={() => setNewIcon(undefined)}
        />
        <input
          type="text"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && handleAdd()}
          aria-label={t('shell.sidebar.sessionName')}
          placeholder={t('shell.sidebar.sessionName')}
          className={INPUT_CLASSES}
          autoFocus
        />
      </div>
      <div className="flex gap-2">
        <Button
          variant="primary"
          size="sm"
          onClick={handleAdd}
          className="flex-1"
        >
          {t('shell.sidebar.add')}
        </Button>
        <Button size="sm" onClick={() => setShowAddForm(false)}>
          {t('common.cancel')}
        </Button>
      </div>
    </div>
  )

  // Desktop: every agent at a glance
  const overviewButton = onOpenOverview && (
    <OverviewButton
      onClick={onOpenOverview}
      pressed={!!overviewOpen}
      hiddenGroupIds={hiddenSet}
    />
  )

  const filterBar = showFilterBar && (
    <AgentFilterBar
      summary={summary}
      filter={activeFilter}
      onChange={(f) => onFilterChange?.(f)}
    />
  )

  // The rows in the order on screen: by group when there are headers
  const shownSessions = showGroups
    ? listedGroups.flatMap((g) =>
        arrange(sessions.filter((s) => s.groupId === g.id)),
      )
    : visibleSessions

  const searchToggle = canSearch && (
    <SearchToggle
      controls={searchId}
      noun={t('shell.sidebar.searchNoun')}
      open={searchOpen}
      onToggle={() => {
        if (searchOpen) closeSearch()
        else {
          setSearchOpen(true)
          setFocusSearch(true)
        }
      }}
    />
  )
  // Enter opens the first match, ArrowDown moves to it (the desktop rows; a
  // phone's rows are swiped, not focused). Only with a query: an empty box
  // leaves collapsed groups closed. The row being edited is no match.
  const firstMatch = searching
    ? shownSessions.find((s) => s.id !== editingId)
    : undefined
  const searchField = searchOpen && (
    <SessionSearchField
      id={searchId}
      label={t('shell.sidebar.find')}
      value={query}
      onChange={setQuery}
      onClose={closeSearch}
      onSubmit={() => firstMatch && onSelect(firstMatch.id)}
      onArrowDown={() =>
        firstMatch &&
        rowButtons.current
          .get(
            compact && groups.length
              ? `group:${firstMatch.groupId}`
              : keyOf(firstMatch),
          )
          ?.focus()
      }
      autoFocus={focusSearch}
    />
  )

  // Under the list: how many workspaces are hidden, and the way to show
  // them for a while or hide them again
  const hiddenCount = hideActions?.hiddenIds.size ?? 0
  const hiddenLine = hideActions && hiddenCount > 0 && (
    <div className="flex items-center justify-between gap-2 px-2 pt-2 text-[12px] text-fg-muted">
      <span className="flex min-w-0 items-center gap-1.5">
        <EyeOff size={12} aria-hidden="true" className="shrink-0" />
        <span className="truncate">
          {hideActions.revealed
            ? t('shell.hidden.showing', { count: hiddenCount })
            : t('shell.hidden.count', { count: hiddenCount })}
        </span>
      </span>
      <Button
        size="sm"
        variant="ghost"
        onClick={
          hideActions.revealed ? hideActions.onRehide : hideActions.onReveal
        }
      >
        {hideActions.revealed
          ? t('shell.hidden.rehide')
          : t('shell.hidden.show')}
      </Button>
    </div>
  )

  // Session list content (shared between mobile and desktop)
  const sessionList =
    narrowed && visibleSessions.length === 0 ? (
      <div className="flex flex-col items-center gap-2 px-2 py-6 text-center text-[13px] text-fg-muted">
        {t('shell.sidebar.noMatch')}
        <Button
          size="sm"
          onClick={() => {
            // The compact layout applies no filter: the saved one stays
            if (!compact) onFilterChange?.('all')
            setQuery('')
          }}
        >
          {t('shell.sidebar.showAll')}
        </Button>
      </div>
    ) : compact && groups.length ? (
      // Even a single group (tmux): its tabs are in the header's bar
      <div className="flex flex-col gap-px">
        {listedGroups.map(renderCompactGroup)}
      </div>
    ) : showGroups ? (
      // Their own parent, so first: finds the first group shown, not a form
      // or a button the phone's sheet puts above the list
      <div>{listedGroups.map(renderGroup)}</div>
    ) : (
      <Rows
        sessions={visibleSessions}
        gone={gone}
        isNew={isNew}
        className={`flex flex-col ${rowGap} ui-native:overflow-hidden ui-native:rounded-panel`}
        row={renderItem}
      />
    )

  // Mobile: the session on screen on one line, its actions behind a menu, so
  // the agent filter fits under it and both stay in sight while the list
  // scrolls.
  const currentRow = activeSession && (
    <section
      aria-label={t('shell.sidebar.current')}
      className="flex flex-col gap-1"
    >
      {editingInCurrent && editingId === activeSession.id ? (
        renderEditForm()
      ) : (
        <div className="flex min-w-0 items-center gap-2">
          <span className="flex size-8 shrink-0 items-center justify-center rounded-control bg-surface text-[16px] ui-native:bg-bg">
            <TabIcon session={activeSession} />
          </span>
          <span className="min-w-0 truncate text-[15px] font-semibold ui-terminal:font-label ui-terminal:text-[14px]">
            {visibleUnsafe(tabName(activeSession))}
          </span>
          <span className="shrink-0 font-label text-[11px] uppercase tracking-wider text-fg-subtle">
            {t('shell.sidebar.currentTag')}
          </span>
          <span className="flex-1" />
          {renderCurrentMenu(activeSession)}
        </div>
      )}
      {reorderPaused && tabsMovable(activeSession.groupId) && (
        <p className="flex items-center gap-1.5 text-[12px] text-fg-subtle">
          <ArrowUpDown size={12} aria-hidden="true" />
          {pausedHint}
        </p>
      )}
    </section>
  )

  // Mobile: what stays at the top of the sheet while the list scrolls
  const pinned = (currentRow || filterBar) && (
    <div
      data-testid="sheet-pinned"
      className="sticky top-0 z-20 flex flex-col gap-2 border-b border-border bg-bg px-4 py-2 ui-native:border-0 ui-native:bg-surface"
    >
      {currentRow}
      {filterBar}
    </div>
  )

  // Mobile: bottom sheet; adding a session starts from its header
  if (isMobile) {
    return (
      <Sheet
        isOpen={isOpen}
        onClose={onClose}
        scrollerRef={sheetScrollerRef}
        title={t('shell.tabs.label')}
        closeLabel={t('shell.sidebar.close')}
        actions={
          <>
            {searchToggle}
            {canAdd && !showAddForm && (
              <Button
                variant="primary"
                size="sm"
                onClick={() => setShowAddForm(true)}
                title={t('shell.sidebar.addNew')}
                className="ui-native:rounded-full"
              >
                <Plus size={16} aria-hidden="true" />
                {t('shell.sidebar.new')}
              </Button>
            )}
          </>
        }
      >
        {/* At the sidebar text size too, under the sheet's own header */}
        {zoomSidebarBody(
          <>
            {pinned}
            {machines}
            <div
              ref={sheetListRef}
              className="flex flex-col gap-2 px-2 pb-3 pt-1"
            >
              {showAddForm && addForm}
              {newGroupButton}
              {searchField}
              {sessionList}
              {hiddenLine}
              {groupContextMenu}
            </div>
          </>,
        )}
      </Sheet>
    )
  }

  // Desktop, collapsed: a session's icon, its name in the tooltip
  const renderRailItem = (session: Session) => {
    const active = activeId === session.id
    return (
      <button
        type="button"
        aria-current={active ? 'true' : undefined}
        onClick={() => onSelect(session.id)}
        className={`flex size-10 shrink-0 items-center justify-center rounded-control ${FOCUS_RING} ${ROW_PRESS} ${
          active ? ACTIVE_ROW_CLASSES : ROW_CLASSES
        }`}
        title={visibleUnsafe(tabName(session))}
      >
        <span className="relative text-lg leading-none">
          <TabIcon session={session} />
          {session.agentStatus && (
            <span className="absolute -top-1.5 -right-2 flex size-3.5 items-center justify-center rounded-full bg-surface ui-terminal:bg-bg">
              <AgentStatusBadge status={session.agentStatus} size={10} />
            </span>
          )}
        </span>
      </button>
    )
  }

  // Desktop, collapsed: a group's icons under its name, cut to the rail's
  // width (the whole name and a worktree's branch in the tooltip), and a
  // line between groups, so the icons still say which group they are in. A
  // group with nothing to show is left out, as in the list.
  const renderRailGroup = (group: SessionGroup) => {
    const tabs = arrange(sessions.filter((s) => s.groupId === group.id))
    if (tabs.length === 0) return null
    const name = visibleUnsafe(group.name || group.id)
    const branch = group.worktree?.branch
    const busy = removing(group)
    const title = [
      name,
      branch && visibleUnsafe(branch),
      busy && t('shell.sidebar.removingWorktree'),
    ]
      .filter(Boolean)
      .join('\n')
    const rows = (
      <Rows
        sessions={tabs}
        gone={gone}
        isNew={isNew}
        className="contents"
        row={renderRailItem}
      />
    )
    return (
      <section
        key={group.id}
        aria-label={name}
        aria-busy={busy || undefined}
        className="flex w-full flex-col items-center gap-0.5 border-t border-border pt-1 first:border-t-0 first:pt-0"
      >
        <span
          aria-hidden="true"
          className="flex w-full items-center justify-center gap-0.5 px-1 font-label text-[10px] leading-4 text-fg-subtle"
        >
          {busy && (
            <LoaderCircle
              size={10}
              className="shrink-0 motion-safe:animate-spin"
            />
          )}
          <span title={title} className="truncate">
            {name}
          </span>
        </span>
        {busy && (
          <span role="status" className="sr-only">
            {t('shell.sidebar.removingWorktree')}
          </span>
        )}
        {busy ? (
          <div
            inert
            className="flex w-full flex-col items-center gap-0.5 opacity-50"
          >
            {rows}
          </div>
        ) : (
          rows
        )}
      </section>
    )
  }

  // Desktop: collapsible sidebar
  if (isCollapsed) {
    return (
      <aside hidden={hidden} className={`w-14 ${SIDEBAR_BASE_CLASSES}`}>
        <div
          // Below the window controls where they sit on the left (wco:)
          className={`w-14 items-center gap-1 py-2 wco:pt-[calc(0.5rem+var(--titlebar-left-height))] ${SIDEBAR_CONTENT_CLASSES}`}
        >
          <IconButton
            onClick={() => onToggleCollapse?.()}
            title={
              narrowed
                ? t('shell.sidebar.expandFilteredTitle')
                : t('shell.sidebar.expand')
            }
            aria-label={
              narrowed
                ? t('shell.sidebar.expandFiltered')
                : t('shell.sidebar.expand')
            }
            className="relative"
          >
            <PanelLeftOpen size={18} aria-hidden="true" />
            {narrowed && (
              <span
                aria-hidden="true"
                className="absolute right-1.5 top-1.5 size-2 rounded-full bg-accent"
              />
            )}
          </IconButton>
          {overviewButton}
          {canAdd && (
            <IconButton
              variant="primary"
              onClick={() => {
                onToggleCollapse?.()
                setShowAddForm(true)
              }}
              title={t('shell.sidebar.addNew')}
              aria-label={t('shell.sidebar.addNew')}
            >
              <Plus size={18} aria-hidden="true" />
            </IconButton>
          )}
          <div className="flex min-h-0 w-full flex-1 flex-col items-center gap-0.5 overflow-y-auto pt-1 scrollbar-hover scrollbar-hover-no-gutter">
            {showGroups ? (
              listedGroups.map(renderRailGroup)
            ) : (
              <Rows
                sessions={visibleSessions}
                gone={gone}
                isNew={isNew}
                className="contents"
                row={renderRailItem}
              />
            )}
          </div>
          <SidebarFooter rail>{railFooter}</SidebarFooter>
        </div>
      </aside>
    )
  }

  // Desktop: expanded sidebar
  return (
    <aside
      ref={resize.asideRef}
      hidden={hidden}
      data-tour="sidebar"
      // No width animation while dragging: the edge follows the pointer
      style={{
        width: resize.shown,
        transition: resize.dragging ? 'none' : undefined,
      }}
      className={`relative ${SIDEBAR_BASE_CLASSES}`}
    >
      {onWidthChange && (
        // biome-ignore lint/a11y/useSemanticElements: an <hr> cannot be focused or dragged
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label={t('shell.sidebar.resize')}
          aria-valuenow={resize.shown}
          aria-valuemin={SIDEBAR_MIN}
          aria-valuemax={resize.max}
          tabIndex={0}
          title={t('shell.panel.resizeHint')}
          {...resize.handleProps}
          className={`absolute inset-y-0 right-0 z-20 w-2 cursor-col-resize touch-none outline-none before:absolute before:inset-y-0 before:right-0 before:w-0.5 hover:before:bg-accent focus-visible:before:bg-accent ${
            resize.dragging ? 'before:bg-accent' : ''
          }`}
        />
      )}
      <div style={{ width: resize.shown }} className={SIDEBAR_CONTENT_CLASSES}>
        {/* The title bar's left part when it is folded into the page (wco:) */}
        <div
          data-titlebar
          // The buttons never shrink: dragged to its narrowest, the sidebar
          // drops the name and keeps the mark, so the collapse button stays
          // inside the edge instead of under the resize line
          className="@container flex h-12 shrink-0 items-center justify-between gap-1 pl-3 pr-1.5 wco:pl-[max(0.75rem,var(--titlebar-left))]"
        >
          <span className="flex min-w-0 items-center gap-2 text-[15px] font-semibold text-fg ui-terminal:font-label">
            <BrandMark className="size-6 shrink-0" blink="hover" />
            <span className="truncate @max-[15rem]:hidden">
              {/* i18n-ignore: the product's name */}
              Termote
            </span>
          </span>
          <span className="flex shrink-0 items-center">
            {searchToggle}
            {overviewButton}
            <IconButton
              onClick={() => onToggleCollapse?.()}
              title={t('shell.sidebar.collapse')}
              aria-label={t('shell.sidebar.collapse')}
            >
              <PanelLeftClose size={18} aria-hidden="true" />
            </IconButton>
          </span>
        </div>
        {/* Everything under the title bar, at the sidebar text size: its
            sizes are pixels, so it is zoomed (the title bar keeps the window
            buttons' height) */}
        {zoomSidebarBody(
          <>
            <div className="shrink-0 px-3 pb-2">
              {/* Compact: a tab is added from the header's bar; the form shows
                only when the rail's + asked for it */}
              {showAddForm
                ? addForm
                : canAdd &&
                  !compact && (
                    <Button
                      variant="primary"
                      onClick={() => setShowAddForm(true)}
                      title={t('shell.sidebar.addNew')}
                      className="w-full ui-native:rounded-full"
                    >
                      <Plus size={16} aria-hidden="true" />
                      {t('shell.sidebar.new')}
                    </Button>
                  )}
              {newGroupButton && <div className="mt-2">{newGroupButton}</div>}
              {searchField && <div className="mt-2">{searchField}</div>}
              {filterBar && <div className="mt-2">{filterBar}</div>}
            </div>
            {machines}
            <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2 scrollbar-hover">
              {sessionList}
              {hiddenLine}
              {groupContextMenu}
            </div>
            {compact && onOpenAgent && (
              <SidebarAgents
                sessions={listedSessions}
                groups={listedGroups}
                activePaneId={activePaneId}
                clockOffset={clockOffset}
                onOpen={onOpenAgent}
                onOpenOrchestrator={onOpenOrchestrator}
                hiddenGroupIds={hiddenSet}
              />
            )}
            <SidebarFooter>{footer}</SidebarFooter>
          </>,
        )}
      </div>
    </aside>
  )
}

// Rows of sessions: one added after the list first showed fades in, one
// closed (gone says so) fades out where it was, inert, before the rest close
// up. Each row is wrapped, so the wrapper carries the motion.
function Rows({
  sessions,
  gone,
  isNew,
  className,
  row,
}: {
  sessions: Session[]
  gone: (key: string) => boolean
  isNew: (key: string) => boolean
  className: string
  row: (session: Session) => ReactNode
}) {
  const { entries, ref } = usePresenceList(sessions, keyOf, gone)
  return (
    <div className={className}>
      {entries.map(({ item, key, leaving }) => (
        <div
          key={key}
          ref={ref(key)}
          inert={leaving}
          aria-hidden={leaving || undefined}
          data-leaving={leaving || undefined}
          className={`transition-[opacity,translate,scale] duration-(--duration-base) ease-standard ${isNew(key) ? ENTER_FROM : ''} ${leaving ? LEAVE_TO : ''}`}
        >
          {row(item)}
        </div>
      ))}
    </div>
  )
}
