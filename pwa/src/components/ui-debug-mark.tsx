import { useEffect, useId, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import { measureLayout, type UiDebugNumbers } from '../utils/ui-debug-measure'
import { FOCUS_RING } from './ui/button'

interface Props {
  // When the UI debug mode ends, in ms since the epoch
  until: number
  onExtend: () => void
  onTurnOff: () => void
}

// Time left as h:mm, rounded up to the minute
export function timeLeft(ms: number): string {
  const minutes = Math.max(0, Math.ceil(ms / 60_000))
  return `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, '0')}`
}

const ITEM = `block w-full px-3 py-2 text-left text-sm text-fg hover:bg-surface pointer-coarse:min-h-touch ${FOCUS_RING}`

// The numbers the mode sends, as they are now, drawn over the page.
export function UiDebugPanel() {
  const [numbers, setNumbers] = useState<UiDebugNumbers>(() => measureLayout())
  useEffect(() => {
    let frame = 0
    const update = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => setNumbers(measureLayout()))
    }
    const vv = window.visualViewport
    vv?.addEventListener('resize', update)
    vv?.addEventListener('scroll', update)
    window.addEventListener('resize', update)
    window.addEventListener('scroll', update)
    return () => {
      cancelAnimationFrame(frame)
      vv?.removeEventListener('resize', update)
      vv?.removeEventListener('scroll', update)
      window.removeEventListener('resize', update)
      window.removeEventListener('scroll', update)
    }
  }, [])
  return (
    <pre
      data-testid="ui-debug-panel"
      className="pointer-events-none m-0 max-w-[90vw] whitespace-pre-wrap rounded-control bg-black/75 px-2 py-1 font-mono text-[10px] leading-tight text-white"
    >
      {Object.entries(numbers)
        .map(([k, v]) => `${k}=${Math.round(v * 100) / 100}`)
        .join(' ')}
    </pre>
  )
}

// The mark shown while the UI debug mode is on: the time left, and a menu
// to keep it on for two more hours, show the numbers, or turn it off.
export function UiDebugMark({ until, onExtend, onTurnOff }: Props) {
  const { t } = useT()
  const menuId = useId()
  const [now, setNow] = useState(() => Date.now())
  // A new end (extended) is measured from now, not from the last update up
  // to 15 s old: from that one two hours would round up to 2:01.
  const [shownUntil, setShownUntil] = useState(until)
  if (shownUntil !== until) {
    setShownUntil(until)
    setNow(Date.now())
  }
  const [menuOpen, setMenuOpen] = useState(false)
  const [panel, setPanel] = useState(false)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 15_000)
    return () => clearInterval(timer)
  }, [])
  const left = timeLeft(until - now)
  const choose = (action: () => void) => () => {
    setMenuOpen(false)
    action()
  }
  return (
    // Placed by its parent (the views' area): at its left edge, halfway
    // down, where it covers the terminal's first columns and no control
    <div className="pointer-events-none absolute left-[max(0.25rem,env(safe-area-inset-left))] top-1/2 z-[60] flex flex-col items-start gap-1">
      <button
        type="button"
        aria-expanded={menuOpen}
        aria-controls={menuOpen ? menuId : undefined}
        aria-label={t('shell.uiDebug.mark', { time: left })}
        onClick={() => setMenuOpen((o) => !o)}
        className={`pointer-events-auto rounded-full border border-warning bg-surface-raised px-2 py-0.5 font-mono text-[11px] text-warning shadow ${FOCUS_RING}`}
      >
        {t('shell.uiDebug.badge', { time: left })}
      </button>
      {menuOpen && (
        <div
          id={menuId}
          className="pointer-events-auto overflow-hidden rounded-panel border border-border bg-surface-raised shadow-lg"
        >
          <button type="button" className={ITEM} onClick={choose(onExtend)}>
            {t('shell.uiDebug.extend')}
          </button>
          <button
            type="button"
            className={ITEM}
            onClick={choose(() => setPanel((p) => !p))}
          >
            {panel
              ? t('shell.uiDebug.hideNumbers')
              : t('shell.uiDebug.showNumbers')}
          </button>
          <button type="button" className={ITEM} onClick={choose(onTurnOff)}>
            {t('shell.uiDebug.off')}
          </button>
        </div>
      )}
      {panel && <UiDebugPanel />}
    </div>
  )
}
