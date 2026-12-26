import { ChevronLeft, ChevronRight } from 'lucide-react'
import { type RefObject, useLayoutEffect, useState } from 'react'
import { IconButton } from '../components/ui/button'
import { useT } from '../i18n/i18n-context'
import { scrollEdgeMask, useScrollEdges } from './use-scroll-edges'

// Width of an arrow (w-[24px], not in rem: the same at any browser font size):
// it covers that much of a row's end
export const ARROW_PX = 24

// Shows that a row of tabs, whose scrollbar is hidden, goes on past an end:
// that end fades and an arrow over it scrolls the row that way. style goes
// on the scroller, arrows after it in a positioned parent of the same box:
// they are laid over the row, so its width does not change with them.
// contentKey: see useScrollEdges. className: the arrows' height and place.
export function useScrollArrows(
  ref: RefObject<HTMLElement | null>,
  contentKey: unknown,
  className = 'inset-y-0 h-auto pointer-coarse:h-auto',
) {
  const { t } = useT()
  const [scroller, setScroller] = useState<HTMLElement | null>(null)
  useLayoutEffect(() => setScroller(ref.current), [ref])
  const edges = useScrollEdges(scroller, contentKey)
  const mask = scrollEdgeMask(edges, ARROW_PX)
  const scroll = (dir: -1 | 1) => {
    const el = ref.current!
    const still = window.matchMedia?.(
      '(prefers-reduced-motion: reduce)',
    ).matches
    el.scrollBy({
      left: dir * el.clientWidth * 0.75,
      behavior: still ? 'auto' : 'smooth',
    })
  }
  // Out of the Tab order: the arrow keys already reach every tab. A press
  // leaves the focus where it was (the terminal).
  const arrow = (dir: -1 | 1) => {
    const label = t(
      dir < 0 ? 'shell.tabs.scrollLeft' : 'shell.tabs.scrollRight',
    )
    const Icon = dir < 0 ? ChevronLeft : ChevronRight
    return (
      <IconButton
        size="sm"
        tabIndex={-1}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => scroll(dir)}
        className={`absolute z-10 w-[24px] pointer-coarse:w-[24px] ${className} ${dir < 0 ? 'left-0' : 'right-0'}`}
        aria-label={label}
        title={label}
      >
        <Icon size={16} aria-hidden="true" />
      </IconButton>
    )
  }
  return {
    style: { maskImage: mask, WebkitMaskImage: mask },
    arrows: (
      <>
        {edges.start && arrow(-1)}
        {edges.end && arrow(1)}
      </>
    ),
  }
}
