import { useEffect, useRef } from 'react'
import { useT } from '../i18n/i18n-context'

// A heading of the rendered file, as the outline lists it
export interface OutlineHeading {
  id: string
  level: number
  text: string
  // The chunk it is in, of a file drawn in chunks (markdown-chunks.tsx)
  chunk?: number
}

// What a Markdown preview tells the viewer around it about its outline:
// how many headings it lists, whether it shows, and how to show or hide it
export interface OutlineControl {
  count: number
  shown: boolean
  toggle: () => void
}

const HEADINGS = 'h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]'

// The headings rendered in container, in order (each has its id from
// rehypeHeadingIds)
export function readHeadings(container: ParentNode): OutlineHeading[] {
  const list: OutlineHeading[] = []
  for (const el of container.querySelectorAll<HTMLElement>(HEADINGS)) {
    const text = el.textContent.trim()
    if (!text) continue
    list.push({ id: el.id, level: Number(el.tagName[1]), text })
  }
  return list
}

// The heading being read: the last one at or above the top of the scroll
// box (with a little room), else the first. Headings not laid out (inside a
// closed disclosure) are passed over; one in a chunk not drawn yet is where
// the chunk's empty box is.
export function activeHeading(
  box: HTMLElement,
  headings: OutlineHeading[],
): string | undefined {
  const top = box.getBoundingClientRect().top + 8
  const byId = new Map<string, Element>()
  for (const el of box.querySelectorAll(HEADINGS)) byId.set(el.id, el)
  const chunks = box.querySelectorAll('[data-chunk]')
  let active = headings[0]?.id
  for (const h of headings) {
    const el = byId.get(h.id)
    if (!el && h.chunk !== undefined) {
      const place = chunks[h.chunk].getBoundingClientRect()
      if (place.top > top) break
      if (place.bottom <= top) active = h.id
    }
    if (!el || el.parentElement?.closest('details:not([open])')) continue
    if (el.getBoundingClientRect().top > top) break
    active = h.id
  }
  return active
}

// The list of the file's headings, indented by level from the highest one
// used; the one being read marked
export function MarkdownOutline({
  headings,
  active,
  onPick,
  overlay,
  onClose,
}: {
  headings: OutlineHeading[]
  active?: string
  onPick: (id: string) => void
  // Over the preview (a narrow viewer): Escape closes it
  overlay: boolean
  onClose: () => void
}) {
  const { t } = useT()
  const listRef = useRef<HTMLDivElement>(null)
  const top = Math.min(...headings.map((h) => h.level))

  // The heading being read stays in sight in a long outline
  // biome-ignore lint/correctness/useExhaustiveDependencies: each time it changes
  useEffect(() => {
    const el = listRef.current?.querySelector<HTMLElement>(
      '[aria-current="location"]',
    )
    el?.scrollIntoView?.({ block: 'nearest' })
  }, [active])

  // Opened over the preview: the focus goes to the heading being read
  useEffect(() => {
    if (!overlay) return
    const list = listRef.current
    ;(
      list?.querySelector<HTMLElement>('[aria-current="location"]') ??
      list?.querySelector<HTMLElement>('button')
    )?.focus({ preventScroll: true })
  }, [overlay])

  return (
    <nav
      aria-label={t('files.markdown.outline')}
      data-testid="markdown-outline"
      onKeyDown={(e) => {
        if (overlay && e.key === 'Escape') {
          e.stopPropagation()
          onClose()
        }
      }}
      className={`flex min-h-0 w-60 shrink-0 flex-col border-l border-border bg-surface ui-terminal:bg-bg ${
        overlay ? 'absolute inset-y-0 right-0 z-20 max-w-[85%] shadow-lg' : ''
      }`}
    >
      <div ref={listRef} className="min-h-0 flex-1 overflow-y-auto py-2">
        {headings.map((h) => (
          <button
            key={h.id}
            type="button"
            aria-current={h.id === active ? 'location' : undefined}
            onClick={() => onPick(h.id)}
            title={h.text}
            style={{ paddingLeft: `${12 + (h.level - top) * 12}px` }}
            className={`block w-full truncate py-1 pr-3 text-left text-[13px] hover:bg-surface-raised ${
              h.id === active ? 'font-medium text-accent' : 'text-fg-muted'
            }`}
          >
            {h.text}
          </button>
        ))}
      </div>
    </nav>
  )
}
