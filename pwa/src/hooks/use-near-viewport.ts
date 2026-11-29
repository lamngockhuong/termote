import { type RefObject, useEffect, useState } from 'react'

// Within 200px of the scroll box's visible part, once; true at once without
// IntersectionObserver. root null: the page's viewport, the element still
// clipped by the boxes it scrolls in.
export function useNearViewport(
  ref: RefObject<HTMLElement | null>,
  root: () => Element | null,
): boolean {
  const [near, setNear] = useState(
    () => typeof IntersectionObserver === 'undefined',
  )
  // biome-ignore lint/correctness/useExhaustiveDependencies: the scroll box never changes
  useEffect(() => {
    if (near) return
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setNear(true)
      },
      { root: root(), rootMargin: '200px' },
    )
    io.observe(ref.current as HTMLElement)
    return () => io.disconnect()
  }, [near])
  return near
}
