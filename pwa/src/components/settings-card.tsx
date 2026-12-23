import { type ReactNode, useId } from 'react'
import { ITEM_LIST, SEARCHED_LIST } from './settings-item-list'
import { useSettingsWords } from './settings-search'

// A titled card of rows, for a settings group that holds several parts
// (Permissions, Termote on this computer, Devices & sign-in). desc: a line
// about all its rows, always in sight, whose id a function child is given for
// its fields. During a search the rows found stand on their own: no title, no
// line, and no card when none is found.
export function SettingsCard({
  title,
  desc,
  children,
}: {
  title: string
  desc?: string
  children: ReactNode | ((descId: string | undefined) => ReactNode)
}) {
  const id = useId()
  const headingId = `${id}-title`
  const descId = desc ? `${id}-desc` : undefined
  const searching = useSettingsWords().length > 0
  return (
    <section
      aria-labelledby={headingId}
      className={`flex flex-col ${
        searching ? '[&:not(:has([data-setting]:not([hidden])))]:hidden' : ''
      }`}
    >
      <h4
        id={headingId}
        hidden={searching}
        className={`m-0 px-4 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle ${
          desc ? 'pb-0.5' : 'pb-1.5'
        }`}
      >
        {title}
      </h4>
      {desc && (
        <p
          id={descId}
          hidden={searching}
          className="m-0 px-4 pb-2 text-[12px] text-fg-muted"
        >
          {desc}
        </p>
      )}
      <div className={searching ? SEARCHED_LIST : ITEM_LIST}>
        {typeof children === 'function' ? children(descId) : children}
      </div>
    </section>
  )
}
