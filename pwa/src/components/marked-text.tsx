import type { ReactNode } from 'react'

// Text with its matches marked. The ranges index it as a JS string (UTF-16
// units).
export function MarkedText({
  text,
  ranges,
}: {
  text: string
  ranges: [number, number][]
}) {
  const parts: ReactNode[] = []
  let at = 0
  for (const [s, e] of ranges) {
    if (s < at) continue
    if (s > at) parts.push(text.slice(at, s))
    parts.push(
      <mark key={s} className="rounded-[2px] bg-accent/25 text-fg">
        {text.slice(s, e)}
      </mark>,
    )
    at = e
  }
  if (at < text.length) parts.push(text.slice(at))
  return <>{parts}</>
}
