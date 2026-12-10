import { Check, SendHorizontal } from 'lucide-react'
import type { ReactNode } from 'react'

// The look shared by every answer of a question card: one wide row per
// answer, its number in a key on the left, the row tinted once picked. The
// card's buttons (a terminal dialog's options) and the form's inputs (a
// question held for its hook, OpenCode's) both draw their answers so.

// A row: wide, at least a tap tall on a touch screen. Focus is drawn by the
// row, whether it is the control or holds one (an input over it), inside its
// edge: the card's scrolling area would cut a ring drawn outside.
export const CHOICE_ROW =
  'relative flex w-full items-start gap-3 rounded-control border px-2.5 py-2 text-left text-sm transition-colors duration-(--duration-fast) ease-standard min-h-10 pointer-coarse:min-h-touch focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent has-[[data-choice]:focus-visible]:outline-2 has-[[data-choice]:focus-visible]:-outline-offset-2 has-[[data-choice]:focus-visible]:outline-accent'

// Picked or not; the text's colour is the caller's (a refusing option's is
// the danger colour)
export const choiceState = (on: boolean, busy = false) =>
  `${on ? 'border-accent/50 bg-accent-soft' : 'border-border-strong hover:border-fg-subtle/50 hover:bg-surface'} ${busy ? 'opacity-60' : ''}`

// The answer's number: the key that picks it
export function ChoiceKey({
  n,
  on = false,
  danger = false,
  hidden = false,
}: {
  n: ReactNode
  on?: boolean
  danger?: boolean
  // Out of the accessible name: the input is named by its text alone
  hidden?: boolean
}) {
  return (
    <span
      aria-hidden={hidden || undefined}
      className={`mt-px inline-flex size-6 shrink-0 items-center justify-center rounded-control border text-[12px] font-semibold tabular-nums ${
        on
          ? 'border-accent bg-accent text-accent-fg'
          : danger
            ? 'border-danger/40 text-danger'
            : 'border-border-strong bg-surface text-fg-muted'
      }`}
    >
      {n}
    </span>
  )
}

// What is picked, at the row's end: a tick for one choice, a box for
// several (ticked or empty)
export function ChoiceMark({ on, box }: { on: boolean; box: boolean }) {
  if (!box)
    return (
      <span aria-hidden="true" className="mt-1 size-4 shrink-0 text-accent">
        {on && <Check size={16} strokeWidth={2.5} />}
      </span>
    )
  return (
    <span
      aria-hidden="true"
      className={`mt-1 inline-flex size-4 shrink-0 items-center justify-center rounded-sm border ${
        on ? 'border-accent bg-accent text-accent-fg' : 'border-border-strong'
      }`}
    >
      {on && <Check size={12} strokeWidth={3} />}
    </span>
  )
}

// An answer's own words and what it means, the second line muted
export function ChoiceText({
  label,
  detail,
  children,
}: {
  label: ReactNode
  detail?: ReactNode
  children?: ReactNode
}) {
  return (
    <span className="min-w-0 flex-1 break-words">
      <span className="font-medium">{label}</span>
      {detail && (
        <span className="block break-words text-[13px] font-normal text-fg-muted">
          {detail}
        </span>
      )}
      {children}
    </span>
  )
}

// The row of tabs, its line drawn inside it: it scrolls sideways on a phone
// and is never wider than the card
export const TABLIST =
  'scrollbar-hide flex overflow-x-auto bg-surface-raised shadow-[inset_0_-1px_0_var(--color-border)] ui-terminal:bg-bg'

// A tab of the questions' row: underlined while shown, tall enough to tap,
// never wrapped. On a phone only the open tab shows its name (tabLabel), the
// others their dot, so the row fits.
export const TAB =
  'inline-flex min-h-9 max-w-[14rem] shrink-0 justify-center max-sm:min-w-touch items-center gap-1.5 whitespace-nowrap rounded-t-control border-b-2 px-2.5 text-[13px] font-medium transition-colors duration-(--duration-fast) ease-standard focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent pointer-coarse:min-h-touch'

export type DotState = 'done' | 'missing' | 'todo'

// A question's place: its number, a tick once answered, a warning colour
// when a send found it missing; the send tab's is the send arrow. The number
// is drawn by CSS, so it is not part of the tab's name.
export function StepDot({
  n,
  state,
  current = false,
  send = false,
}: {
  n: number
  state: DotState
  current?: boolean
  send?: boolean
}) {
  const tone =
    state === 'done'
      ? 'bg-success/15 text-success'
      : state === 'missing'
        ? 'bg-warning/15 text-warning'
        : current
          ? 'bg-accent text-accent-fg'
          : 'border border-border-strong text-fg-muted'
  return (
    <span
      aria-hidden="true"
      data-n={n}
      className={`inline-flex size-5 shrink-0 items-center justify-center rounded-full text-[11px] leading-none font-semibold tabular-nums ${tone} ${
        state === 'done' || send ? '' : 'before:content-[attr(data-n)]'
      }`}
    >
      {state === 'done' ? (
        <Check size={12} strokeWidth={3} />
      ) : (
        send && <SendHorizontal size={11} strokeWidth={2.5} />
      )}
    </span>
  )
}

// A tab's name: read out always, shown on a phone only for the open tab
export const tabLabel = (open: boolean) =>
  open ? 'truncate' : 'truncate max-sm:sr-only'

// The main button (Next, Send) at the end of the card's actions: the whole
// width of its own row on a phone
export const PRIMARY_ACTION = 'max-sm:w-full'
