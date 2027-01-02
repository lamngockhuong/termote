import {
  Copy,
  Ellipsis,
  Pencil,
  Play,
  Save,
  Send,
  SquareArrowOutUpRight,
  Trash2,
} from 'lucide-react'
import {
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  useRef,
  useState,
} from 'react'
import { useLongPress } from '../hooks/use-long-press'
import type { TaskItem, TaskRunView } from '../hooks/use-tasks'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button, IconButton } from './ui/button'
import { Menu, MenuItem, MenuSeparator } from './ui/menu'

type Point = { x: number; y: number }

// Shift+F10 or the context menu key: the menu of the row
const isMenuKey = (e: KeyboardEvent) =>
  e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey)

// An event from inside the open menu (it sits in the row's DOM): never the
// row's own
const fromMenu = (e: { target: EventTarget }) =>
  !!(e.target as Element).closest?.('[role="menu"]')

// What a run's badge says, and its tone
export function runBadge(
  run: TaskRunView,
  t: Translate<MessageKey>,
): { text: string; tone: string } {
  switch (run.state) {
    case 'running':
      return { text: t('tasks.badge.running'), tone: 'text-info' }
    case 'exited':
      return {
        text: t('tasks.badge.exit', { code: String(run.code) }),
        tone: run.code === 0 ? 'text-success' : 'text-danger',
      }
    case 'ended':
      return { text: t('tasks.badge.ended'), tone: 'text-fg-muted' }
    case 'gone':
      return { text: t('tasks.badge.gone'), tone: 'text-fg-muted' }
    default:
      return { text: t('tasks.badge.unknown'), tone: 'text-fg-muted' }
  }
}

interface Props {
  item: TaskItem
  run?: TaskRunView
  // Run pressed and not answered yet
  starting: boolean
  sending: boolean
  // Send to agent is offered (pane text and the agent routes work)
  canSend: boolean
  onRun: () => void
  onOpen: () => void
  onSend: () => void
  // The row's menu: copy text (the command, the invocation); the writes are
  // absent where the user's tasks cannot change (view-only, a newer
  // Termote's store)
  onCopy: (text: string) => void
  onSaveAsMine?: () => void
  onEdit?: () => void
  onDelete?: () => void
}

// One task: its name, what runs (with the hooks its package manager adds),
// its last run, and Run, Open and Send to agent. Send is offered once the
// run ended, whatever its code: a marker can be printed by the task itself.
// Its menu (a long press, a right click, the menu key, or the … button a
// mouse shows on hover) copies what it runs and saves, edits or deletes the
// user's tasks.
export function TaskRow({
  item,
  run,
  starting,
  sending,
  canSend,
  onRun,
  onOpen,
  onSend,
  onCopy,
  onSaveAsMine,
  onEdit,
  onDelete,
}: Props) {
  const { t, locale } = useT()
  const [menu, setMenu] = useState<{
    point: Point | null
    byKey: boolean
  } | null>(null)
  const rowRef = useRef<HTMLLIElement>(null)
  const dotsRef = useRef<HTMLButtonElement>(null)
  // Where the finger rests: a long press opens the menu there
  const pressAt = useRef<Point | null>(null)
  // Whether the menu was open as a press on … began: the press closes it
  // (outside the menu) before the click, which must not open it again
  const openAtPress = useRef(false)

  const user = item.kind === 'user'
  // A command the server cut is broken: never copied
  const copyCommand = !item.truncated
  // The invocation ("pnpm run dev"), when it differs from the command (a
  // make target's is the same; a user task's label is its name)
  const copyLabel = !user && item.label !== item.command
  const save = !user && onSaveAsMine
  const edit = user && onEdit
  const remove = user && onDelete
  const hasMenu = copyCommand || copyLabel || !!save || !!edit || !!remove

  // Opened without a pointer: by the … button where it shows (a mouse), else
  // under the row's start (a touch screen, where it does not)
  const keyPoint = (): Point | null => {
    if (dotsRef.current?.offsetParent) return null
    const r = (rowRef.current as HTMLLIElement).getBoundingClientRect()
    return { x: r.left + 12, y: r.bottom }
  }
  const open = (point: Point | null, byKey: boolean) =>
    setMenu({ point, byKey })

  const press = useLongPress(
    () => open(pressAt.current, false),
    (e: MouseEvent) => {
      if (fromMenu(e)) return
      e.preventDefault()
      open({ x: e.clientX, y: e.clientY }, false)
    },
  )
  const rowHandlers = hasMenu
    ? {
        ...press,
        onPointerDown(e: PointerEvent) {
          // A slow tap on an item is not a long press on the row
          if (fromMenu(e)) return
          pressAt.current = { x: e.clientX, y: e.clientY }
          press.onPointerDown(e)
        },
        // A press that opened the menu swallows the click after it, never
        // the one choosing an item
        onClickCapture(e: MouseEvent) {
          if (!fromMenu(e)) press.onClickCapture(e)
        },
        onKeyDown(e: KeyboardEvent) {
          if (!isMenuKey(e) || fromMenu(e)) return
          e.preventDefault()
          open(keyPoint(), true)
        },
      }
    : {}

  const badge = run && runBadge(run, t)
  const ended = run && run.state !== 'running' && run.state !== 'gone'
  const failed = run?.state === 'exited' && run.code !== 0
  return (
    <li
      ref={rowRef}
      className={`group flex flex-wrap items-center gap-2 border-b border-border px-3 py-2 select-none [-webkit-touch-callout:none] ${menu ? 'bg-accent/15' : ''}`}
      data-testid="task-row"
      data-menu-open={menu ? true : undefined}
      aria-keyshortcuts={hasMenu ? 'Shift+F10' : undefined}
      {...rowHandlers}
    >
      <div className="flex min-w-48 flex-1 flex-col">
        <span className="flex min-w-0 items-center gap-2">
          <span className="truncate text-sm text-fg">
            {visibleUnsafe(item.name)}
          </span>
          {badge && (
            <span
              className={`shrink-0 text-[11px] ${badge.tone}`}
              data-testid="task-run-state"
            >
              {badge.text}
            </span>
          )}
        </span>
        <span
          className="truncate font-term text-[12px] text-fg-muted"
          title={visibleUnsafe(item.command)}
        >
          {visibleUnsafe(item.command)}
          {item.truncated ? '…' : ''}
        </span>
        {item.hooks && item.hooks.length > 0 && (
          <span className="truncate text-[11px] text-fg-muted">
            {t('tasks.alsoRuns', {
              hooks: item.hooks.join(LANGUAGES[locale].listComma),
            })}
          </span>
        )}
      </div>
      {hasMenu && (
        // With a mouse only (no hover on a touch screen, where a long press
        // opens it); shown on the row's hover or focus, and while open. Its
        // place stays reserved, before the actions, so Run keeps the row's
        // end and nothing moves on hover
        <span className="hidden [@media(hover:hover)]:flex">
          <IconButton
            ref={dotsRef}
            size="sm"
            aria-label={t('tasks.menu', { name: item.name })}
            aria-haspopup="menu"
            aria-expanded={!!menu}
            className={
              menu
                ? ''
                : 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'
            }
            onPointerDown={() => {
              openAtPress.current = !!menu
            }}
            onClick={(e) => {
              const wasOpen = e.detail === 0 ? !!menu : openAtPress.current
              openAtPress.current = false
              if (wasOpen) setMenu(null)
              else open(null, e.detail === 0)
            }}
          >
            <Ellipsis size={15} aria-hidden="true" />
          </IconButton>
        </span>
      )}
      {run && run.state !== 'gone' && run.state !== 'unknown' && (
        <IconButton
          size="sm"
          aria-label={t('tasks.openTabOf', { name: item.name })}
          title={t('tasks.openTab')}
          onClick={onOpen}
        >
          <SquareArrowOutUpRight size={15} aria-hidden="true" />
        </IconButton>
      )}
      {canSend && ended && (
        <Button
          size="sm"
          variant={failed ? 'primary' : 'secondary'}
          disabled={sending}
          onClick={onSend}
          aria-label={t('tasks.sendOf', { name: item.name })}
        >
          <Send size={14} aria-hidden="true" />
          {t('tasks.send')}
        </Button>
      )}
      <Button
        size="sm"
        disabled={starting}
        onClick={onRun}
        aria-label={t('tasks.runName', { name: item.name })}
      >
        <Play size={14} aria-hidden="true" />
        {t('tasks.run')}
      </Button>
      {menu && (
        <Menu
          label={t('tasks.menu', { name: item.name })}
          trigger={null}
          anchorRef={dotsRef}
          point={menu.point}
          focusFirst={menu.byKey}
          open
          onOpenChange={(o) => !o && setMenu(null)}
        >
          {copyCommand && (
            <MenuItem
              icon={<Copy size={15} aria-hidden="true" />}
              onSelect={() => onCopy(item.command)}
            >
              {t('tasks.copyCommand')}
            </MenuItem>
          )}
          {copyLabel && (
            <MenuItem
              icon={<Copy size={15} aria-hidden="true" />}
              onSelect={() => onCopy(item.label)}
            >
              {t('tasks.copyLabel', { label: visibleUnsafe(item.label) })}
            </MenuItem>
          )}
          {(save || edit || remove) && (copyCommand || copyLabel) && (
            <MenuSeparator />
          )}
          {save && (
            <MenuItem
              icon={<Save size={15} aria-hidden="true" />}
              onSelect={save}
            >
              {t('tasks.saveAsMine')}
            </MenuItem>
          )}
          {edit && (
            <MenuItem
              icon={<Pencil size={15} aria-hidden="true" />}
              onSelect={edit}
            >
              {t('settings.edit')}
            </MenuItem>
          )}
          {remove && (
            <MenuItem
              icon={<Trash2 size={15} aria-hidden="true" />}
              danger
              onSelect={remove}
            >
              {t('settings.delete')}
            </MenuItem>
          )}
        </Menu>
      )}
    </li>
  )
}
