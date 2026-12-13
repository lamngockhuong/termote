import { type RefObject, useCallback, useEffect, useRef } from 'react'

// Scrolls an element now, or, while the page is hidden, keeps where to and
// scrolls there once it is shown. Chromium queues a scroll event for the
// next frame on every scroll, and a hidden page draws none: the element and
// everything in it stay in memory until the page is shown again, removed
// from it or not. shown runs after a kept position is put back.
export function useHiddenScroll(
  ref: RefObject<HTMLElement | null>,
  shown?: (el: HTMLElement) => void,
) {
  const kept = useRef<number | null>(null)
  const shownRef = useRef(shown)
  shownRef.current = shown

  useEffect(() => {
    const onVisibility = () => {
      const top = kept.current
      if (document.visibilityState === 'hidden' || top === null) return
      kept.current = null
      const el = ref.current
      if (!el) return
      el.scrollTop = top
      shownRef.current?.(el)
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [ref])

  return useCallback((el: HTMLElement, top: number) => {
    if (document.visibilityState === 'hidden') {
      kept.current = top
      return
    }
    kept.current = null
    el.scrollTop = top
  }, [])
}
