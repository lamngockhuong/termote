import {
  ChevronDown,
  ChevronRight,
  EyeOff,
  GitBranch,
  LoaderCircle,
} from 'lucide-react'
import type { KeyboardEvent, MouseEvent, ReactNode } from 'react'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { AgentStatus, SessionGroup } from '../types/session'
import { avatarLetter, avatarTone } from '../utils/group-avatar'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { AgentStatusBadge, agentStatusLabel } from './agent-status-badge'
import { MetaChips } from './meta-chips'
import {
  ACTIVE_ROW_CLASSES,
  ROW_CLASSES,
  ROW_PRESS,
} from './sidebar-row-classes'
import { FOCUS_RING } from './ui/button'

interface Props {
  group: SessionGroup
  // The badge: the group's own, or with its worktrees' while they are hidden
  status?: AgentStatus
  // The group of the tab on screen
  active: boolean
  // A linked worktree under its checkout: indented, its branch for a name
  nested: boolean
  tabCount: number
  // A checkout with worktrees under it: a chevron shows or hides them
  collapsible: boolean
  collapsed: boolean
  // While a search holds the worktrees open: toggling would change the
  // saved state without showing it
  toggleDisabled?: boolean
  onToggle: () => void
  onSelect: () => void
  // Double click: rename, where the group can be renamed
  onRename?: () => void
  // Alt+Up/Down moves the group, where it can move
  onKeyDown?: (e: KeyboardEvent<HTMLElement>) => void
  // A right click on the row: its menu at the pointer
  onContextMenu?: (e: MouseEvent<HTMLElement>) => void
  // The row's main button, for focus to come back to
  buttonRef?: (el: HTMLButtonElement | null) => void
  keyShortcuts?: string
  // The group's actions, shown on hover or with focus inside
  menu?: ReactNode
  // A hidden workspace shown for a while: an eye struck through by its name
  hidden?: boolean
  // A worktree being removed: a spinner for its badge, faded until the list
  // drops it
  removing?: boolean
}

// One workspace on one line (the compact sidebar): a letter on its colour,
// the name, its metadata (one chip, then +N), the branch on the right, the
// agents' badge and, on hover or with focus, its tab count and menu. Its tabs
// are in the header's bar, not here.
export function CompactGroupRow({
  group,
  status,
  active,
  nested,
  tabCount,
  collapsible,
  collapsed,
  toggleDisabled = false,
  onToggle,
  onSelect,
  onRename,
  onKeyDown,
  onContextMenu,
  buttonRef,
  keyShortcuts,
  menu,
  hidden = false,
  removing = false,
}: Props) {
  const { t, locale } = useT()
  const name = visibleUnsafe(group.name || group.id)
  const branch = group.worktree?.branch && visibleUnsafe(group.worktree.branch)
  const shownName = nested ? branch || name : name
  // Spoken as one: the parts on screen would run into each other
  // Room for the menu while it shows: the branch truncates before it
  // instead of running under it
  const menuRoom = menu
    ? 'pointer-coarse:pr-12 group-hover/crow:pr-8 group-focus-within/crow:pr-8 group-has-[[aria-expanded=true]]/crow:pr-8'
    : ''
  const label = [
    shownName,
    hidden && t('shell.hidden.label'),
    removing && t('shell.sidebar.removingWorktree'),
    t('shell.sidebar.tabCount', { count: tabCount }),
    !nested && branch && `${t('shell.sidebar.branch')} ${branch}`,
    status && t(agentStatusLabel(status)),
  ]
    .filter(Boolean)
    .join(LANGUAGES[locale].comma)
  return (
    <div
      aria-busy={removing || undefined}
      className={`group/crow relative flex items-center rounded-control ${ROW_PRESS} ${removing ? 'opacity-60' : ''} ${
        active ? ACTIVE_ROW_CLASSES : ROW_CLASSES
      } ${nested ? 'ml-3 border-l border-border' : ''}`}
    >
      {collapsible ? (
        <button
          type="button"
          onClick={onToggle}
          disabled={toggleDisabled}
          aria-expanded={!collapsed}
          aria-label={t('shell.sidebar.worktreesOf', { name })}
          className={`flex h-8 w-4 shrink-0 items-center justify-center rounded-control text-fg-subtle hover:text-fg ${FOCUS_RING}`}
        >
          {collapsed ? (
            <ChevronRight size={12} aria-hidden="true" />
          ) : (
            <ChevronDown size={12} aria-hidden="true" />
          )}
        </button>
      ) : (
        !nested && <span aria-hidden="true" className="w-4 shrink-0" />
      )}
      <button
        type="button"
        ref={buttonRef}
        aria-label={label}
        aria-current={active ? 'true' : undefined}
        aria-keyshortcuts={keyShortcuts}
        onClick={onSelect}
        onDoubleClick={onRename}
        onKeyDown={onKeyDown}
        onContextMenu={onContextMenu}
        title={[name, branch, removing && t('shell.sidebar.removingWorktree')]
          .filter(Boolean)
          .join('\n')}
        className={`flex h-8 min-w-0 flex-1 items-center gap-2 rounded-control pl-1 pr-2 text-left text-[13px] ${menuRoom} ${FOCUS_RING} focus-visible:-outline-offset-2`}
      >
        {nested ? (
          <GitBranch
            size={14}
            aria-hidden="true"
            className="shrink-0 text-fg-subtle"
          />
        ) : (
          <span
            aria-hidden="true"
            className={`flex size-5 shrink-0 items-center justify-center rounded-[5px] text-[11px] font-semibold leading-none text-white ${avatarTone(group.name || group.id)}`}
          >
            {avatarLetter(group.name || group.id)}
          </span>
        )}
        <span className="min-w-0 flex-1 truncate ui-terminal:font-label ui-terminal:text-[12px]">
          {shownName}
        </span>
        {hidden && (
          <EyeOff
            size={12}
            aria-hidden="true"
            className="shrink-0 text-fg-subtle"
          />
        )}
        {/* Already in the button's name */}
        <span
          aria-hidden="true"
          className="hidden shrink-0 text-[11px] tabular-nums text-fg-subtle group-hover/crow:inline group-focus-within/crow:inline"
        >
          {tabCount}
        </span>
        <MetaChips tokens={group.meta} shown={1} className="max-w-[40%]" />
        {!nested && branch && (
          <span className="min-w-0 max-w-[45%] shrink truncate text-[11px] font-normal text-fg-subtle">
            {branch}
          </span>
        )}
        {removing ? (
          <LoaderCircle
            size={12}
            aria-hidden="true"
            className="shrink-0 text-fg-muted motion-safe:animate-spin"
          />
        ) : (
          <AgentStatusBadge status={status} size={12} />
        )}
      </button>
      {/* opacity, not hidden: the button stays in the Tab order. No fill of
          its own: the row makes room for it. With a mouse its trigger is
          smaller than the row, so it reads as a button on the row rather than
          a block filling its height. */}
      {menu && (
        <span className="absolute right-1 top-1/2 pointer-fine:[&>div>button]:size-6 flex -translate-y-1/2 opacity-0 pointer-coarse:opacity-100 group-hover/crow:opacity-100 group-focus-within/crow:opacity-100 has-[[aria-expanded=true]]:opacity-100">
          {menu}
        </span>
      )}
    </div>
  )
}
