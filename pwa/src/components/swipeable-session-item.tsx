import { Pencil, Trash2 } from 'lucide-react'
import { type ReactNode, useCallback, useRef, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import type { Session } from '../types/session'
import { tabName } from '../utils/tab-auto-name'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { AgentStatusBadge } from './agent-status-badge'
import { OnlyPaneLine, onlyPaneOf } from './meta-chips'
import { TabIcon } from './tab-icon'

interface Props {
  session: Session
  isActive: boolean
  // Left out with a given row, which selects itself
  onSelect?: () => void
  onEdit: () => void
  onRemove: () => void
  canRemove: boolean
  canEdit: boolean
  // The row to slide instead of the phone's: a tablet's sidebar keeps its
  // own row, whose button selects on a click (a trackpad or a keyboard has
  // no touch), so a tap here only closes an open row
  children?: ReactNode
  // The opaque layer under the row, matching what it sits on
  surfaceClassName?: string
}

const ACTION_WIDTH = 70
const SWIPE_THRESHOLD = 25

export function SwipeableSessionItem({
  session,
  isActive,
  onSelect,
  onEdit,
  onRemove,
  canRemove,
  canEdit,
  children,
  surfaceClassName = 'bg-bg ui-native:bg-surface-raised',
}: Props) {
  const { t } = useT()
  const [offsetX, setOffsetX] = useState(0)
  const [isAnimating, setIsAnimating] = useState(false)
  const touchStartRef = useRef({ x: 0, y: 0, time: 0 })
  const startOffsetRef = useRef(0)
  // The zoom of the row (Sidebar text size): the offset is in its own pixels,
  // the finger's move in the screen's
  const zoomRef = useRef(1)
  const isDraggingRef = useRef(false)
  // The action buttons are transparent while the row is closed: WebKit clips
  // the row's rounded corners per layer, so their colours would show round
  // it. Transparent, not invisible: a screen reader, which cannot swipe,
  // still reaches them.
  const [actionsShown, setActionsShown] = useState(false)

  const maxLeft = canRemove ? -ACTION_WIDTH : 0
  const maxRight = canEdit ? ACTION_WIDTH : 0

  const handleTouchStart = useCallback(
    (e: React.TouchEvent) => {
      const touch = e.touches[0]
      touchStartRef.current = {
        x: touch.clientX,
        y: touch.clientY,
        time: Date.now(),
      }
      startOffsetRef.current = offsetX
      zoomRef.current =
        (e.currentTarget as HTMLElement & { currentCSSZoom?: number })
          .currentCSSZoom || 1
      isDraggingRef.current = false
      setIsAnimating(false)
      // A touch cuts a slide back short, and a cut transition sends no
      // transitionend: hide the buttons here if the row is already at 0.
      if (offsetX === 0) setActionsShown(false)
    },
    [offsetX],
  )

  const handleTouchMove = useCallback(
    (e: React.TouchEvent) => {
      const touch = e.touches[0]
      const deltaX = touch.clientX - touchStartRef.current.x
      const deltaY = touch.clientY - touchStartRef.current.y

      // Determine if horizontal swipe (only on first significant movement)
      if (!isDraggingRef.current && Math.abs(deltaX) > 10) {
        // If more horizontal than vertical, start dragging
        if (Math.abs(deltaX) > Math.abs(deltaY)) {
          isDraggingRef.current = true
          setActionsShown(true)
        }
      }

      if (isDraggingRef.current) {
        e.preventDefault() // Prevent scroll when swiping horizontally
        const newOffset = startOffsetRef.current + deltaX / zoomRef.current
        const clampedOffset = Math.max(
          maxLeft * 1.2,
          Math.min(maxRight * 1.2, newOffset),
        )
        setOffsetX(clampedOffset)
      }
    },
    [maxLeft, maxRight],
  )

  const handleTouchEnd = useCallback(
    (e: React.TouchEvent) => {
      const touch = e.changedTouches[0]
      const deltaX = touch.clientX - touchStartRef.current.x
      const deltaY = touch.clientY - touchStartRef.current.y
      const deltaTime = Date.now() - touchStartRef.current.time
      const velocity = deltaX / deltaTime // px/ms

      setIsAnimating(true)

      if (isDraggingRef.current) {
        // Determine final position
        let finalOffset = 0

        if (velocity < -0.3 && canRemove) {
          finalOffset = maxLeft
        } else if (velocity > 0.3 && canEdit) {
          finalOffset = maxRight
          /* v8 ignore start */
        } else if (offsetX < -SWIPE_THRESHOLD && canRemove) {
          finalOffset = maxLeft
        } else if (offsetX > SWIPE_THRESHOLD && canEdit) {
          finalOffset = maxRight
        }
        /* v8 ignore stop */

        // Already at 0, no transition runs to hide the buttons afterwards.
        if (finalOffset === 0 && offsetX === 0) setActionsShown(false)
        setOffsetX(finalOffset)
      } else {
        // It was a tap only if the finger barely moved either way: a vertical
        // drag scrolls the list and must not select (and close the sheet).
        if (Math.abs(deltaX) < 10 && Math.abs(deltaY) < 10) {
          if (offsetX !== 0) {
            // No click after it: it would select the row it closes
            if (children) e.preventDefault()
            setOffsetX(0)
          } else {
            onSelect?.()
          }
        }
      }

      isDraggingRef.current = false
    },
    [offsetX, maxLeft, maxRight, canRemove, canEdit, onSelect, children],
  )

  // iPadOS cancels the touch when a long press starts dragging the row: slide
  // back rather than stop half open
  const handleTouchCancel = useCallback(() => {
    isDraggingRef.current = false
    setIsAnimating(true)
    if (offsetX === 0) setActionsShown(false)
    setOffsetX(0)
  }, [offsetX])

  const handleEdit = () => {
    setIsAnimating(true)
    setOffsetX(0)
    setTimeout(onEdit, 100)
  }

  const handleRemove = () => {
    setIsAnimating(true)
    setOffsetX(0)
    setTimeout(onRemove, 100)
  }

  // A given row brings its own edit and remove buttons for a keyboard: these
  // stay out of the Tab order. Not hidden from a screen reader, which cannot
  // swipe, and reaches the row's buttons only while they show (hover, focus).
  const fingerOnly = children ? { tabIndex: -1 } : {}

  return (
    <div className="relative isolate overflow-hidden rounded-control ui-native:rounded-none">
      {/* Action buttons layer */}
      <div
        className={`absolute inset-0 z-0 flex justify-between ${actionsShown || offsetX !== 0 ? '' : 'opacity-0'}`}
      >
        {canEdit && (
          <button
            type="button"
            onClick={handleEdit}
            aria-label={t('shell.session.edit', { name: tabName(session) })}
            {...fingerOnly}
            className="flex h-full w-[70px] items-center justify-center bg-accent text-accent-fg active:opacity-90"
          >
            <Pencil size={20} aria-hidden="true" />
          </button>
        )}
        <div className="flex-1" />
        {canRemove && (
          <button
            type="button"
            onClick={handleRemove}
            aria-label={t('shell.session.remove', { name: tabName(session) })}
            {...fingerOnly}
            className="flex h-full w-[70px] items-center justify-center bg-danger text-white active:opacity-90 dark:text-bg"
          >
            <Trash2 size={20} aria-hidden="true" />
          </button>
        )}
      </div>

      {/* Main content */}
      <div
        data-active={isActive}
        className={`relative z-10 ${surfaceClassName}`}
        style={{
          transform: `translateX(${offsetX}px)`,
          transition: isAnimating ? 'transform 200ms ease-out' : 'none',
        }}
        onTouchStart={handleTouchStart}
        onTouchMove={handleTouchMove}
        onTouchEnd={handleTouchEnd}
        onTouchCancel={handleTouchCancel}
        onTransitionEnd={() => {
          if (offsetX === 0) setActionsShown(false)
        }}
      >
        {/* The accent tint is translucent: it sits on the opaque layer above,
            which hides the action buttons. */}
        {children ?? (
          <div
            aria-current={isActive ? 'true' : undefined}
            className={`flex h-14 min-w-0 select-none items-center gap-3 px-3 text-left text-fg transition-[scale] duration-(--duration-fast) ease-standard motion-safe:active:scale-[0.98] ${
              isActive
                ? 'bg-accent-soft ui-terminal:bg-surface-raised ui-terminal:shadow-[inset_2px_0_0_var(--color-accent)]'
                : ''
            }`}
          >
            <span className="flex size-9 shrink-0 items-center justify-center rounded-control bg-surface text-[18px] ui-native:bg-bg">
              <TabIcon session={session} />
            </span>
            <span className="min-w-0 flex-1">
              <span
                className={`block truncate text-[15px] ui-terminal:font-label ui-terminal:text-[14px] ${isActive ? 'font-semibold' : ''}`}
              >
                {visibleUnsafe(tabName(session))}
              </span>
              <OnlyPaneLine pane={onlyPaneOf(session)} />
              {(session.description || session.commands) && (
                <span className="block truncate text-[12px] text-fg-muted">
                  {[
                    session.description,
                    session.commands &&
                      visibleUnsafe(session.commands.join(', ')),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              )}
            </span>
            <AgentStatusBadge status={session.agentStatus} size={16} />
          </div>
        )}
      </div>
    </div>
  )
}
