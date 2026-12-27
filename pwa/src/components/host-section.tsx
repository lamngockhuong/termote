import type { ReactNode } from 'react'

// A titled part of the Host sheet
export function Section({
  title,
  aside,
  children,
}: {
  title: string
  aside?: ReactNode
  children: ReactNode
}) {
  return (
    <section className="flex flex-col gap-1.5">
      <div className="flex items-baseline justify-between gap-2">
        <h3 className="m-0 text-xs font-medium uppercase tracking-wide text-fg-muted ui-terminal:font-label">
          {title}
        </h3>
        {aside && (
          <span className="text-xs tabular-nums text-fg-muted">{aside}</span>
        )}
      </div>
      {children}
    </section>
  )
}
