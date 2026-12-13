import { type ReactNode, useId } from 'react'
import { ITEM_LIST } from './settings-item-list'

// A titled card of rows, for a settings group that holds several parts
// (Termote on this computer, Devices & sign-in)
export function SettingsCard({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  const headingId = useId()
  return (
    <section aria-labelledby={headingId} className="flex flex-col">
      <h4
        id={headingId}
        className="m-0 px-4 pb-1.5 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle"
      >
        {title}
      </h4>
      <div className={ITEM_LIST}>{children}</div>
    </section>
  )
}
