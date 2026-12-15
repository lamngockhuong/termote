import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import type { DefinitionView } from '../hooks/use-go-to-definition'
import { useT } from '../i18n/i18n-context'
import type { DefLocation } from '../utils/definition-find'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { menuViewport, placeMenuAtPoint, topLayer } from './ui/menu'

// Go to definition at the point clicked: the search going on, or the
// declarations found when there are several, one picked with the pointer
// or the arrows and Enter. Escape, a click elsewhere or the code scrolling
// closes it (and stops a search). Shown in the top layer from where it is
// rendered, inside the viewer: a dialog around the viewer holds it too.
export function DefinitionPicker({
  view,
  onPick,
  onClose,
}: {
  view: DefinitionView
  onPick: (loc: DefLocation) => void
  onClose: () => void
}) {
  const { t } = useT()
  const ref = useRef<HTMLDivElement>(null)
  const closeRef = useRef(onClose)
  closeRef.current = onClose
  const [current, setCurrent] = useState(0)
  const ids = useId()
  // What had the focus when the list took it (the editor): Escape and a
  // pick give it back, a click elsewhere leaves it where the click put it
  const opener = useRef<HTMLElement | null>(null)
  const giveBack = () => {
    const el = opener.current
    opener.current = null
    if (el?.isConnected && el !== document.body)
      el.focus({ preventScroll: true })
  }
  const giveBackRef = useRef(giveBack)
  giveBackRef.current = giveBack
  const pick = (loc: DefLocation) => {
    giveBack()
    onPick(loc)
  }
  const inTopLayer = topLayer()
  const list = view.kind === 'list' ? view.locations : []

  useLayoutEffect(() => {
    const el = ref.current as HTMLDivElement
    if (inTopLayer && !el.matches?.(':popover-open')) el.showPopover()
    const at = placeMenuAtPoint(
      view.point,
      { width: el.offsetWidth, height: el.offsetHeight },
      menuViewport(),
    )
    el.style.left = `${at.left}px`
    el.style.top = `${at.top}px`
    el.style.maxHeight = at.maxHeight === undefined ? '' : `${at.maxHeight}px`
    if (view.kind === 'list' && document.activeElement !== el) {
      opener.current = document.activeElement as HTMLElement | null
      el.focus({ preventScroll: true })
    }
  }, [view, inTopLayer])

  useEffect(() => {
    const onDown = (e: PointerEvent) => {
      if (!ref.current?.contains(e.target as Node)) closeRef.current()
    }
    // The code moved under it (scrolled, the window resized)
    const close = (e: Event) => {
      if (!ref.current?.contains(e.target as Node)) closeRef.current()
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      e.stopPropagation()
      giveBackRef.current()
      closeRef.current()
    }
    document.addEventListener('pointerdown', onDown)
    document.addEventListener('scroll', close, true)
    window.addEventListener('resize', close)
    // Escape stops a search too, wherever the focus is
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('pointerdown', onDown)
      document.removeEventListener('scroll', close, true)
      window.removeEventListener('resize', close)
      document.removeEventListener('keydown', onKey, true)
    }
  }, [])

  // The row moved to with the arrows, kept in sight
  useEffect(() => {
    ref.current
      ?.querySelector(`[data-index="${current}"]`)
      ?.scrollIntoView?.({ block: 'nearest' })
  }, [current])

  const box =
    'fixed inset-auto z-50 m-0 max-w-[min(36rem,calc(100vw-16px))] overflow-y-auto rounded-panel border border-border bg-surface-raised font-sans text-[13px] text-fg shadow-xl outline-none'

  if (view.kind === 'searching')
    return (
      <div
        ref={ref}
        role="status"
        popover={inTopLayer ? 'manual' : undefined}
        data-testid="definition-searching"
        className={`${box} px-3 py-2 text-fg-muted`}
      >
        {t('files.definition.searching')}
      </div>
    )

  const label = t('files.definition.list', { name: view.name })
  return (
    <div
      ref={ref}
      role="listbox"
      aria-label={label}
      aria-activedescendant={`${ids}-${current}`}
      tabIndex={-1}
      popover={inTopLayer ? 'manual' : undefined}
      data-testid="definition-picker"
      className={`${box} w-[36rem] py-1`}
      // Tab moved the focus out: the list goes
      onBlur={(e) => {
        if (!ref.current?.contains(e.relatedTarget as Node | null)) onClose()
      }}
      onKeyDown={(e) => {
        if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
          e.preventDefault()
          const step = e.key === 'ArrowDown' ? 1 : -1
          setCurrent((c) => (c + step + list.length) % list.length)
        } else if (e.key === 'Home' || e.key === 'End') {
          e.preventDefault()
          setCurrent(e.key === 'Home' ? 0 : list.length - 1)
        } else if (e.key === 'Enter') {
          e.preventDefault()
          pick(list[current])
        }
      }}
    >
      <p className="px-3 pt-1 pb-1.5 text-[12px] text-fg-subtle">{label}</p>
      {list.map((loc, i) => {
        const slash = loc.path.lastIndexOf('/')
        return (
          // biome-ignore lint/a11y/useFocusableInteractive: the list has the focus, the arrows move among its options
          <div
            key={`${loc.path}:${loc.line}:${loc.col}`}
            id={`${ids}-${i}`}
            role="option"
            aria-selected={i === current}
            data-index={i}
            className={`cursor-pointer px-3 py-1 ${i === current ? 'bg-accent/15' : ''}`}
            onPointerMove={() => setCurrent(i)}
            onClick={() => pick(loc)}
          >
            <div className="flex items-baseline gap-2">
              <span className="min-w-0 truncate">
                <span className="text-fg-subtle">
                  {visibleUnsafe(loc.path.slice(0, slash + 1))}
                </span>
                {visibleUnsafe(loc.path.slice(slash + 1))}
                <span className="text-fg-subtle">:{loc.line}</span>
              </span>
              {!loc.verified && (
                <span
                  className="ml-auto shrink-0 rounded border border-border px-1 text-[11px] text-fg-subtle"
                  title={t('files.definition.unverifiedTitle', {
                    name: view.name,
                  })}
                >
                  {t('files.definition.unverified')}
                </span>
              )}
            </div>
            <code className="block truncate font-term text-[12px] text-fg-muted">
              {visibleUnsafe(loc.text)}
            </code>
          </div>
        )
      })}
      {view.partial && (
        <p
          data-testid="definition-partial"
          className="mt-1 border-t border-border px-3 pt-1.5 pb-1 text-[12px] text-fg-subtle"
        >
          {t('files.definition.partial')}
        </p>
      )}
    </div>
  )
}
