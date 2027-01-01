import { AppWindow } from 'lucide-react'
import {
  type ComponentProps,
  type ReactNode,
  useEffect,
  useMemo,
  useRef,
} from 'react'
import { useCompactLabels } from '../hooks/use-compact-labels'
import { useTabMoveSteps } from '../hooks/use-tab-move-steps'
import { useT } from '../i18n/i18n-context'
import type { Session } from '../types/session'
import { tabName } from '../utils/tab-auto-name'
import {
  rowMoveSteps,
  sortTabsByName,
  splitTabGroup,
  type TabGroupRow,
  tabGroupRows,
} from '../utils/tab-group'
import type { TabGroupsLayout } from '../utils/tab-groups-layout'
import type { ToolbarPosition } from '../utils/toolbar-position'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { BrandMark } from './brand-mark'
import {
  ConnectionIndicator,
  type ConnectionState,
  isDown,
} from './connection-indicator'
import { PanelToggles } from './panel-toggles'
import { SessionSwitcherChip } from './session-switcher-chip'
import { SessionTabs } from './session-tabs'
import { SettingsMenu } from './settings-menu'
import { TabGroupRows } from './tab-group-row'
import { TabIcon } from './tab-icon'
import { FOCUS_RING, IconButton } from './ui/button'
import { ViewMenu } from './ui/view-menu'
import { type ViewOption, ViewSwitcher } from './ui/view-switcher'

type MenuProps = Omit<ComponentProps<typeof SettingsMenu>, 'fontSize'>

interface Props {
  isMobile: boolean
  // Desktop: hidden while a side panel takes the whole window
  hidden?: boolean
  session: Session
  // Tabs of the session's group, and that group's name
  groupSessions: Session[]
  groupName?: string
  // Mobile: other tabs waiting on the user, counted on the session chip
  blockedElsewhere?: number
  // Desktop: the brand mark leads the row (the sidebar is collapsed)
  showBrand?: boolean
  // Desktop: tabs in the header row; off, the row names the session only
  showSessionTabs: boolean
  // The setting tabGroups; off, a tab named "review/PR 1" is a tab like any
  // other. Unset: on
  tabGroups?: boolean
  // The setting tabGroupsLayout: the groups' names in the tab bar (inline,
  // the default), or in a row above it that picks whose tabs the bar shows
  tabGroupsLayout?: TabGroupsLayout
  // The setting tabGroupsSort: a group's tabs show by name
  tabGroupsSort?: boolean
  canRemoveTab: boolean
  onSelectTab: (id: string) => void
  // Unset (view-only role): no Add button
  onAddTab?: (name?: string, icon?: string) => void
  // Set while there is no workspace to put a tab in: what + does instead
  onAddTabFirst?: () => void
  // The Add button asks for a name and icon first (compact sidebar)
  addTabAsksName?: boolean
  // Unset (view-only role): a tab's menu offers no rename and no icon.
  // Settles once done (a tab group's tabs are renamed one by one)
  onUpdateTab?: (
    id: string,
    updates: { name?: string; icon?: string; customIcon?: boolean },
  ) => unknown
  // The backend can rename tabs (caps.renameTab)
  renameTab?: boolean
  onRemoveTab: (id: string) => void
  // Unset (view-only role, or the server cannot move tabs): tabs do not drag
  // Settles once done: a tab group's tabs move one after the other
  onMoveTab?: (id: string, index: number) => unknown
  // A move is on its way to the server
  movingTab?: boolean
  connectionState: ConnectionState
  onRetry: () => void
  // Mobile: the sessions sheet
  sessionsOpen: boolean
  onOpenSessions: () => void
  fontSize: number
  // Off outside the terminal view, where the font size does nothing
  showFontSize: boolean
  onDecreaseFont: () => void
  onIncreaseFont: () => void
  isFullscreen: boolean
  // Unset (the browser cannot go fullscreen, e.g. iPhone): not offered
  onToggleFullscreen?: () => void
  // Desktop: its key as shown, if it has one
  fullscreenKey?: string
  // Views of the pane; the switcher shows once there are two
  views: ViewOption<string>[]
  viewId: string
  onViewChange: (id: string) => void
  // Opens the overview of every agent (mobile: from the view menu; the
  // desktop has it in the sidebar)
  onOpenOverview?: () => void
  // Workspaces hidden from what is drawn: the overview's count leaves out
  // their jobs' asks
  hiddenGroupIds?: ReadonlySet<string>
  // How full the open pane's agent is (HeaderUsageChip); renders nothing
  // when it has nothing to show
  usageChip?: ReactNode
  // How busy the machine running Termote is (HeaderHostChip), with the Host
  // sheet it opens
  hostChip?: ReactNode
  // The Pane menu (split, zoom, swap, resize, close); unset: no button
  paneMenu?: ReactNode
  viewPanelId: (id: string) => string
  // Desktop: views shown in the side panel, the one open, and its toggle
  panelViews?: ViewOption<string>[]
  sidePanelId?: string | null
  onTogglePanel?: (id: string | null) => void
  // Desktop: opens the command palette; its key as shown, if it has one
  onOpenPalette?: () => void
  paletteKey?: string
  // A focus window: its session can't be switched here, and this hands its
  // target back to the main window
  onOpenInMain?: () => void
  // Desktop: right leaves the views, panels, Pane menu, fullscreen and the
  // palette to the ToolbarRail, keeping only the tabs and what is about the
  // connection and the machine here
  toolbar?: ToolbarPosition
  // Desktop: what is left of the header, when the window controls can sit
  // over it (wco:): the window's edge (no sidebar) or the collapsed rail.
  // Undefined beside the expanded sidebar, which is wider than the controls
  leftEdge?: 'window' | 'rail'
  menu: MenuProps
}

// With the title bar folded into the page (wco:), the header is the title
// bar: as tall as the controls' row at least, clear of them on each side
const TITLEBAR_RIGHT = 'wco:pr-[max(0.5rem,var(--titlebar-right))]'
const TITLEBAR_LEFT = {
  window: 'wco:pl-[max(0.5rem,var(--titlebar-left))]',
  // The rail is 3.5rem wide
  rail: 'wco:pl-[max(0.5rem,calc(var(--titlebar-left)_-_3.5rem))]',
}

// The top bar. Mobile: the session chip, the view menu and the overflow
// menu (which also holds the font size). Desktop: one row with the session
// tabs, the view switcher, the side panel toggles, font size, connection and
// the menu (which also holds the command palette and fullscreen). The tabs
// show their tab groups ("review/PR 1"), each after its coloured name.
export function AppHeader(props: Props) {
  return props.isMobile ? (
    <MobileHeader {...props} />
  ) : (
    <DesktopHeader {...props} />
  )
}

function MobileHeader(p: Props) {
  // The chip's dot shows the state; the retry button appears once it is down.
  const down = isDown(p.connectionState)
  return (
    <header
      data-titlebar
      className={`relative z-10 flex shrink-0 items-center gap-1 border-b border-border bg-bg px-2 ui-native:border-0 ${TITLEBAR_LEFT.window} ${TITLEBAR_RIGHT}`}
      style={{
        paddingTop: 'env(safe-area-inset-top)',
        minHeight: 'calc(3rem + env(safe-area-inset-top))',
      }}
    >
      {p.onOpenInMain ? (
        <>
          <SessionName session={p.session} />
          <OpenInMainButton onClick={p.onOpenInMain} />
        </>
      ) : (
        <SessionSwitcherChip
          session={p.session}
          groupName={p.groupName}
          sessionCount={p.groupSessions.length}
          blockedElsewhere={p.blockedElsewhere}
          connectionState={p.connectionState}
          expanded={p.sessionsOpen}
          onClick={p.onOpenSessions}
        />
      )}
      {down && (
        <ConnectionIndicator state={p.connectionState} onRetry={p.onRetry} />
      )}
      {p.hostChip}
      {p.usageChip}
      {p.paneMenu}
      <ViewMenu
        views={p.views}
        value={p.viewId}
        onChange={p.onViewChange}
        onOpenOverview={p.onOpenOverview}
        hiddenGroupIds={p.hiddenGroupIds}
      />
      <SettingsMenu
        {...p.menu}
        gestures
        fontSize={
          p.showFontSize
            ? {
                value: p.fontSize,
                onDecrease: p.onDecreaseFont,
                onIncrease: p.onIncreaseFont,
              }
            : undefined
        }
      />
    </header>
  )
}

// The pseudo-element widens the hit area to 44px; on a touch screen the
// button is 36px tall, like the view switcher beside it
const FONT_BUTTON = `relative flex h-8 w-7 pointer-coarse:h-9 before:absolute before:-inset-2 before:content-[''] items-center justify-center text-[12px] text-fg-muted hover:text-fg rounded-[calc(var(--radius-control)-2px)] ${FOCUS_RING}`

function DesktopHeader(p: Props) {
  const { t } = useT()
  const { session } = p
  // The view and panel buttons drop their labels while the tabs overflow,
  // and take them back once the tabs would still fit with them
  const labels = useCompactLabels()
  const compact = p.showSessionTabs && labels.compact
  const inHeader = p.toolbar !== 'right'
  // The row layout: the groups in a row above the tab bar, which shows the
  // tabs of the group of the tab on screen. No row while no tab is in a
  // group, nor for a tab that is not among these (a focus window's)
  const wantsRow =
    p.showSessionTabs &&
    p.tabGroups !== false &&
    p.tabGroupsLayout === 'row' &&
    p.groupSessions.some((s) => s.id === session.id)
  const rows = useMemo(
    () => (wantsRow ? tabGroupRows(p.groupSessions) : []),
    [wantsRow, p.groupSessions],
  )
  const inRow = rows.length > 0
  const rowGroup = inRow ? splitTabGroup(session.name).group : undefined
  // The tab last shown in each group, which picking the group opens again
  const rowKey = (name?: string) => `${session.groupId ?? ''}\n${name ?? ''}`
  const shownKey = rowKey(rowGroup)
  const lastShown = useRef(new Map<string, string>())
  useEffect(() => {
    lastShown.current.set(shownKey, session.id)
  }, [shownKey, session.id])
  const selectRow = (row: TabGroupRow) => {
    const last = lastShown.current.get(rowKey(row.name))
    // Else the first tab its bar shows
    const first =
      p.tabGroupsSort && row.name !== undefined
        ? sortTabsByName(row.sessions)[0]
        : row.sessions[0]
    p.onSelectTab(row.sessions.find((s) => s.id === last)?.id ?? first.id)
  }
  // A group moved along the row: its tabs moved together on the server, one
  // after the other, so every device shows the groups in that order
  const rowMoving = useRef(false)
  const runRowSteps = useTabMoveSteps(p.groupSessions, p.onMoveTab, rowMoving)
  const moveRow = (from: number, to: number) => {
    if (rowMoving.current || p.movingTab) return
    void runRowSteps(rowMoveSteps(p.groupSessions, rows, from, to))
  }
  return (
    // At least 44px, padded below the status bar of an installed iPad app;
    // it grows when touch-sized controls are taller than the row, instead of
    // cutting off their top. A container: below 60rem the view and panel
    // buttons drop their labels too, so the session tabs keep room (an iPad
    // beside the sidebar). Its bottom line is drawn over the row, not as a
    // border, so the active tab covers it and joins the terminal below
    <header
      hidden={p.hidden}
      data-titlebar
      className={`@container relative z-10 flex min-h-11 shrink-0 items-end gap-x-2 bg-surface px-2 after:pointer-events-none after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-border pt-[env(safe-area-inset-top)] ui-terminal:bg-bg wco:min-h-[max(2.75rem,var(--titlebar-height))] ${p.leftEdge ? TITLEBAR_LEFT[p.leftEdge] : ''} ${TITLEBAR_RIGHT} ${inRow ? 'flex-wrap' : ''}`}
    >
      {/* The row layout: the groups on a line of their own, the header's
          whole width (the tabs may have little of it left) */}
      {inRow && (
        <TabGroupRows
          rows={rows}
          active={rowGroup}
          onSelect={selectRow}
          onAdd={p.onAddTab}
          onAddFirst={p.onAddTabFirst}
          onMove={p.onMoveTab && moveRow}
        />
      )}
      {/* The expanded sidebar carries the brand; the phone header has no
          room to spare */}
      {p.showBrand && (
        <BrandMark
          className="mb-2.5 ml-1 size-5 shrink-0 text-fg"
          blink="hover"
        />
      )}
      {p.showSessionTabs ? (
        <SessionTabs
          // Another group's tabs are another list: none of them fades in,
          // and the last group's do not fade out among them. So are those
          // of another tab group in the row layout
          key={inRow ? shownKey : (session.groupId ?? '')}
          sessions={p.groupSessions}
          activeId={session.id}
          onSelect={p.onSelectTab}
          onAdd={p.onAddTab}
          onAddFirst={p.onAddTabFirst}
          askName={p.addTabAsksName}
          onRemove={p.onRemoveTab}
          canRemove={p.canRemoveTab}
          onMove={p.onMoveTab}
          moving={p.movingTab}
          onUpdate={p.onUpdateTab}
          renameTab={p.renameTab}
          onSpareChange={labels.onSpareChange}
          tabGroups={p.tabGroups !== false}
          onlyGroup={inRow ? { name: rowGroup } : undefined}
          sortGroups={p.tabGroupsSort}
          workspace={session.groupId}
          hiddenGroupIds={p.hiddenGroupIds}
        />
      ) : (
        <SessionName session={session} className="mb-2" />
      )}
      {/* 2px above the border: the controls' middle then sits between the
          middle of the active tab (on the border) and of the others (4px up) */}
      <div
        ref={labels.controlsRef}
        className="mb-0.5 flex shrink-0 items-center gap-1"
      >
        {p.hostChip}
        {p.usageChip}
        {inHeader && (
          <ViewSwitcher
            views={p.views}
            value={p.viewId}
            onChange={p.onViewChange}
            panelId={p.viewPanelId}
            compact={compact}
          />
        )}
        {inHeader && p.onTogglePanel && (
          <PanelToggles
            views={p.panelViews ?? []}
            open={p.sidePanelId ?? null}
            onToggle={p.onTogglePanel}
            compact={compact}
          />
        )}
        {p.showFontSize && (
          <div className="flex items-center gap-0.5 rounded-control border border-border px-1 pointer-coarse:py-0.5 ui-native:border-0 ui-native:bg-bg">
            <button
              type="button"
              onClick={p.onDecreaseFont}
              className={FONT_BUTTON}
              aria-label={t('shell.header.fontSmaller')}
            >
              A−
            </button>
            <span
              data-testid="font-size"
              className="w-6 text-center font-label text-[12px] text-fg"
            >
              {p.fontSize}
            </span>
            <button
              type="button"
              onClick={p.onIncreaseFont}
              className={FONT_BUTTON}
              aria-label={t('shell.header.fontLarger')}
            >
              A+
            </button>
          </div>
        )}
        {inHeader && p.paneMenu}
        {p.onOpenInMain && <OpenInMainButton onClick={p.onOpenInMain} />}
        <ConnectionIndicator state={p.connectionState} onRetry={p.onRetry} />
        {/* With the toolbar here, the palette and fullscreen are in the
            menu, so the tabs keep the room; the tour points at it for the
            palette */}
        <SettingsMenu
          {...p.menu}
          tourAnchor={inHeader && p.onOpenPalette ? 'palette' : undefined}
          onOpenPalette={inHeader ? p.onOpenPalette : undefined}
          paletteKey={p.paletteKey}
          fullscreen={
            inHeader && p.onToggleFullscreen
              ? {
                  active: p.isFullscreen,
                  onToggle: p.onToggleFullscreen,
                  key: p.fullscreenKey,
                }
              : undefined
          }
        />
      </div>
    </header>
  )
}

// The tab's icon, name and description, where its tabs are not shown
function SessionName({
  session,
  className = '',
}: {
  session: Session
  className?: string
}) {
  return (
    <div
      className={`flex min-w-0 flex-1 items-center gap-2 px-1 ${className}`}
      title={`${visibleUnsafe(tabName(session))}${session.description ? ` - ${session.description}` : ''}`}
    >
      <span className="shrink-0 text-lg leading-none">
        <TabIcon session={session} />
      </span>
      <span className="truncate font-medium ui-terminal:font-label">
        {visibleUnsafe(tabName(session))}
      </span>
      {session.description && (
        <span className="truncate text-sm text-fg-muted">
          {session.description}
        </span>
      )}
    </div>
  )
}

function OpenInMainButton({ onClick }: { onClick: () => void }) {
  const { t } = useT()
  return (
    <IconButton
      size="sm"
      onClick={onClick}
      aria-label={t('shell.header.openInMain')}
      title={t('shell.header.openInMain')}
    >
      <AppWindow size={16} aria-hidden="true" />
    </IconButton>
  )
}
