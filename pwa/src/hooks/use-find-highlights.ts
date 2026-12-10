import { useCallback, useEffect, useRef } from 'react'

// The highlights a preview's find paints (index.css styles them)
export const FIND_HIGHLIGHT = 'termote-find'
export const FIND_CURRENT = 'termote-find-current'
// Set on the element of the current match where highlights are not
// supported: index.css draws a box around it
export const FIND_CURRENT_ATTR = 'data-find-current'

// Matches painted at most, around the current one: many more make every
// repaint slow
export const MAX_PAINTED = 2000

// The matches to paint, [from, to), of count with current among them
export function paintedWindow(count: number, current: number) {
  const from = Math.max(
    0,
    Math.min(current - MAX_PAINTED / 2, count - MAX_PAINTED),
  )
  return [from, Math.min(count, from + MAX_PAINTED)] as const
}

export function highlightsSupported() {
  return (
    typeof CSS !== 'undefined' &&
    'highlights' in CSS &&
    typeof Highlight !== 'undefined'
  )
}

// One name's highlight, shared by every view that paints it: each adds and
// removes its own ranges only, so two viewers never clear each other's
function highlightOf(name: string): Highlight {
  let h = CSS.highlights.get(name)
  if (!h) {
    h = new Highlight()
    CSS.highlights.set(name, h)
  }
  return h
}

function replace(name: string, old: Range[], next: Range[]) {
  if (!old.length && !next.length) return
  const h = highlightOf(name)
  for (const r of old) h.delete(r)
  for (const r of next) h.add(r)
  if (h.size === 0) CSS.highlights.delete(name)
}

// Paints the matches of a find (all: those to paint, current among them or
// not) without changing the page's text, and clears them on the next paint
// and on unmount. Without the Highlight API only the current match shows,
// boxed: its element gets FIND_CURRENT_ATTR.
export function useFindHighlights() {
  const painted = useRef<{ all: Range[]; current: Range[] }>({
    all: [],
    current: [],
  })
  const boxed = useRef<Element | null>(null)

  const paint = useCallback((all: Range[], current: Range | null) => {
    const old = painted.current
    const now = { all, current: current ? [current] : [] }
    painted.current = now
    if (highlightsSupported()) {
      replace(FIND_HIGHLIGHT, old.all, now.all)
      replace(FIND_CURRENT, old.current, now.current)
      return
    }
    painted.current = { all: [], current: [] }
    const el = current ? current.startContainer.parentElement : null
    if (boxed.current === el) return
    boxed.current?.removeAttribute(FIND_CURRENT_ATTR)
    el?.setAttribute(FIND_CURRENT_ATTR, '')
    boxed.current = el
  }, [])

  useEffect(() => () => paint([], null), [paint])
  return paint
}
