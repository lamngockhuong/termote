import { X } from 'lucide-react'
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'
import {
  type Offset,
  swipeStyle,
  useSwipeDismiss,
} from '../hooks/use-swipe-dismiss'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { type AgentBannerNotice, onAgentBanner } from '../utils/agent-banner'
import { AgentLogo, hasAgentLogo } from './agent-logo'
import { FOCUS_RING } from './ui/button'
import { topLayer } from './ui/menu'

// How long the drop takes to spread into the card, how long the card stays,
// and how long it takes to draw back up (ms). With reduced motion, or when
// tapped or swiped away, it only fades (BANNER_FADE_MS).
export const BANNER_ENTER_MS = 550
export const BANNER_HOLD_MS = 3600
export const BANNER_EXIT_MS = 800
export const BANNER_FADE_MS = 160
// While others wait, the one showing stays this long instead (ms)
export const BANNER_QUEUED_HOLD_MS = 1500
// Alerts that wait their turn; one more is refused, so its caller notifies
export const BANNER_QUEUE_MAX = 3
// Between the header's bottom and the banner (px)
const BANNER_GAP_PX = 12

type Phase = 'enter' | 'shown' | 'exit'

interface Shown {
  notice: AgentBannerNotice
  id: number
  phase: Phase
  // Leaving at once (tapped, swiped, reduced motion): a fade, flung the
  // way it was swiped when it was
  fast?: boolean
  fling?: Offset
}

const reducedMotion = () =>
  window.matchMedia('(prefers-reduced-motion: reduce)').matches

// The open modal dialog on top, if any: everything outside it is inert, so
// the banner goes inside it (it stays in the top layer there, above it).
function topModal(): HTMLDialogElement | null {
  let open: HTMLDialogElement[]
  try {
    open = [...document.querySelectorAll<HTMLDialogElement>('dialog:modal')]
  } catch {
    // A browser without :modal
    open = [...document.querySelectorAll<HTMLDialogElement>('dialog[open]')]
  }
  return open.at(-1) ?? null
}

// The bottom of the app's header on screen (px), which already counts the
// safe area; null when no header shows.
function headerBottom(): number | null {
  let bottom = 0
  for (const h of document.querySelectorAll<HTMLElement>(
    'header[data-titlebar]',
  )) {
    const r = h.getBoundingClientRect()
    if (r.height > 0) bottom = Math.max(bottom, r.bottom)
  }
  return bottom > 0 ? bottom : null
}

// The in-app alert for an agent of another pane that needs the user while
// the page is on screen: a drop falls from the header and spreads into a
// card (components fed by utils/agent-banner.ts). A tap opens the pane, a
// swipe up or the close button dismisses it; it leaves by itself after
// BANNER_HOLD_MS, held while the finger is on it. Alerts that come while it
// shows wait their turn (BANNER_QUEUE_MAX), each told shown only because it
// will show; the one showing then stays BANNER_QUEUED_HOLD_MS.
// It shows in the top layer (Popover API), inside an open modal dialog when
// there is one; without the Popover API it shows nothing and says so.
export function AgentBanner({
  onOpen,
}: {
  onOpen: (notice: AgentBannerNotice) => void
}) {
  const { t, locale } = useT()
  const { colon, comma } = LANGUAGES[locale]
  const [shown, setShownState] = useState<Shown | null>(null)
  const shownRef = useRef<Shown | null>(null)
  const setShown = useCallback((next: Shown | null) => {
    shownRef.current = next
    setShownState(next)
  }, [])
  // The alerts that came while one was showing, oldest first, and how many
  const queueRef = useRef<AgentBannerNotice[]>([])
  const [waiting, setWaiting] = useState(0)
  const idRef = useRef(0)
  const popRef = useRef<HTMLDivElement>(null)
  const cardRef = useRef<HTMLDivElement>(null)
  const [host, setHost] = useState<HTMLElement | null>(null)
  const [top, setTop] = useState<number | null>(null)
  const filterId = `agent-banner-goo-${useId().replace(/[^\w-]/g, '')}`

  const leave = useCallback(
    (how: { fast?: boolean; fling?: Offset } = {}) => {
      const cur = shownRef.current
      if (!cur || cur.phase === 'exit') return
      setShown({ ...cur, phase: 'exit', ...how })
    },
    [setShown],
  )

  const { offset, handlers, wasDrag } = useSwipeDismiss({
    sideways: false,
    disabled: shown?.phase === 'exit',
    onSwipe: (fling) => leave({ fast: true, fling }),
  })
  const held = offset !== null

  useEffect(
    () =>
      onAgentBanner((notice) => {
        if (!topLayer()) return false
        const cur = shownRef.current
        if (!cur) {
          setShown({ notice, id: ++idRef.current, phase: 'enter' })
          return true
        }
        // It waits its turn; past the queue's room it is refused, and its
        // caller notifies instead, so no alert is lost
        if (queueRef.current.length >= BANNER_QUEUE_MAX) return false
        queueRef.current.push(notice)
        setWaiting(queueRef.current.length)
        return true
      }),
    [setShown],
  )

  // Each phase's time: in, held while touched, out, then the next one.
  const phase = shown?.phase
  const fast = shown?.fast
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new banner (its id) restarts its time
  useEffect(() => {
    if (!phase) return
    const quick = reducedMotion()
    if (phase === 'enter') {
      const timer = setTimeout(
        // Still entering: a change of phase or banner clears this timer
        () => setShown({ ...(shownRef.current as Shown), phase: 'shown' }),
        quick ? BANNER_FADE_MS : BANNER_ENTER_MS,
      )
      return () => clearTimeout(timer)
    }
    if (phase === 'shown') {
      if (held) return
      const timer = setTimeout(
        () => leave(),
        waiting > 0 ? BANNER_QUEUED_HOLD_MS : BANNER_HOLD_MS,
      )
      return () => clearTimeout(timer)
    }
    const timer = setTimeout(
      () => {
        const next = queueRef.current.shift()
        setWaiting(queueRef.current.length)
        setShown(
          next ? { notice: next, id: ++idRef.current, phase: 'enter' } : null,
        )
      },
      quick || fast ? BANNER_FADE_MS : BANNER_EXIT_MS,
    )
    return () => clearTimeout(timer)
  }, [shown?.id, phase, fast, held, waiting > 0, leave, setShown])

  // Where it shows while it does: in the dialog on top, under the header.
  const showing = shown !== null
  useEffect(() => {
    if (!showing) return
    const place = () => {
      setHost(topModal() ?? document.body)
      setTop(headerBottom())
    }
    place()
    // A dialog opening or closing moves it at once; anything else added or
    // removed (a terminal writing, a dialog unmounted) at most once a frame
    let frame = 0
    const watch = new MutationObserver((records) => {
      if (records.some((r) => r.type === 'attributes')) {
        place()
        return
      }
      frame ||= requestAnimationFrame(() => {
        frame = 0
        place()
      })
    })
    watch.observe(document.body, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ['open', 'hidden'],
    })
    window.addEventListener('resize', place)
    return () => {
      watch.disconnect()
      cancelAnimationFrame(frame)
      window.removeEventListener('resize', place)
    }
  }, [showing])

  // Into the top layer; a move to another host is a new element to show.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new host or banner is a new element
  useLayoutEffect(() => {
    const el = popRef.current
    if (!el) return
    let open = false
    try {
      open = el.matches(':popover-open')
    } catch {
      // A browser that does not know the pseudo-class
    }
    try {
      if (!open) el.showPopover()
    } catch {
      // Not connected yet, or no Popover API
    }
  }, [host, shown?.id])

  // A toast moves down below the banner while it shows.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new banner or host is measured again
  useLayoutEffect(() => {
    const root = document.documentElement.style
    const h = cardRef.current?.offsetHeight
    if (!showing || !h) {
      root.removeProperty('--agent-banner-space')
      return
    }
    root.setProperty('--agent-banner-space', `${h + BANNER_GAP_PX}px`)
    return () => {
      root.removeProperty('--agent-banner-space')
    }
  }, [showing, shown?.id, host])

  if (!shown || !host) return null
  const { notice } = shown
  const sub = [notice.detail, notice.machineName].filter(Boolean).join(' · ')
  const initial = Array.from(notice.agent ?? notice.title)[0]?.toUpperCase()

  return createPortal(
    <div
      ref={popRef}
      popover="manual"
      data-testid="agent-banner"
      data-phase={shown.phase}
      data-exit={shown.fast ? 'fast' : undefined}
      className="agent-banner fixed inset-x-0 bottom-auto mx-auto my-0 w-fit max-w-[min(28rem,calc(100vw-2rem))] overflow-visible border-0 bg-transparent p-0 text-fg top-[calc(env(safe-area-inset-top)+12px)]"
      style={top === null ? undefined : { top: top + BANNER_GAP_PX }}
    >
      <svg width="0" height="0" aria-hidden="true" className="absolute">
        <filter
          id={filterId}
          x="-20%"
          y="-80%"
          width="140%"
          height="260%"
          colorInterpolationFilters="sRGB"
        >
          <feGaussianBlur in="SourceGraphic" stdDeviation="9" result="blur" />
          <feColorMatrix
            in="blur"
            values="1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  0 0 0 22 -9"
          />
        </filter>
      </svg>
      <div
        ref={cardRef}
        className="relative"
        style={swipeStyle(offset, shown.fling ?? null)}
      >
        {/* The drop and the card it spreads into, merged by the filter;
            the words sit above it, never blurred */}
        <div
          aria-hidden="true"
          className="agent-banner-goo pointer-events-none absolute inset-0"
          style={{
            filter: `url(#${filterId}) drop-shadow(0 6px 14px rgb(0 0 0 / 0.22))`,
          }}
        >
          <div className="agent-banner-blob absolute inset-0 rounded-panel bg-surface-raised" />
          <div className="agent-banner-drip absolute top-0 left-[calc(50%-0.75rem)] size-6 rounded-full bg-surface-raised" />
        </div>
        <div
          role="status"
          aria-live="polite"
          className="agent-banner-content relative flex items-center gap-1 pr-1"
        >
          <button
            type="button"
            aria-label={`${t('dialogs.agentBanner.open')}${colon}${notice.title}${comma}${sub}`}
            data-kind={notice.kind}
            {...handlers}
            onClick={() => {
              if (wasDrag()) return
              onOpen(notice)
              leave({ fast: true })
            }}
            className={`flex min-w-0 touch-none select-none items-center gap-3 rounded-panel py-2.5 pr-1 pl-3 text-left ${FOCUS_RING}`}
          >
            <span className="grid size-8 shrink-0 place-items-center rounded-full bg-surface text-base font-medium">
              {notice.agent && hasAgentLogo(notice.agent) ? (
                <AgentLogo agent={notice.agent} />
              ) : (
                <span aria-hidden="true">{initial}</span>
              )}
            </span>
            <span className="min-w-0">
              <span className="block truncate text-sm font-medium">
                {notice.title}
              </span>
              {sub && (
                <span className="block truncate text-xs text-fg-muted">
                  {sub}
                </span>
              )}
            </span>
          </button>
          <button
            type="button"
            aria-label={t('dialogs.agentBanner.dismiss')}
            onClick={() => leave()}
            className={`grid size-8 shrink-0 place-items-center rounded-full text-fg-muted hover:bg-surface hover:text-fg ${FOCUS_RING}`}
          >
            <X size={16} aria-hidden="true" />
          </button>
        </div>
      </div>
    </div>,
    host,
  )
}
