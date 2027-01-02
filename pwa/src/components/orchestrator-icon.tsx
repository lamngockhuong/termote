import { GitFork } from 'lucide-react'
import type { ReactNode } from 'react'
import { LANGUAGES, type Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { Orchestration } from '../utils/orchestrators'
import { FOCUS_RING } from './ui/button'

// What a pane orchestrates, in one line: "Orchestrator: 2 jobs · 1
// question waiting · 1 job on other machines"
export function orchestratorSummary(
  o: Orchestration,
  t: Translate<MessageKey>,
  locale: Locale,
): string {
  const parts = [
    o.jobs.length > 0 && t('shell.orchestrator.jobs', { count: o.jobs.length }),
    o.asks.length > 0 && t('shell.orchestrator.asks', { count: o.asks.length }),
    o.remote > 0 && t('shell.orchestrator.remote', { count: o.remote }),
  ].filter(Boolean)
  return `${t('shell.orchestrator.label')}${LANGUAGES[locale].colon}${parts.join(' · ')}`
}

interface Props {
  orchestration: Orchestration
  // Opens the Plan on this orchestrator's jobs and questions
  onOpen: () => void
  className?: string
}

// The mark beside an agent's status for a pane that orchestrates others: a
// button of its own, never inside another one, that opens the Plan
// filtered to it.
export function OrchestratorIcon({ orchestration, onOpen, className }: Props) {
  const { t, locale } = useT()
  const summary = orchestratorSummary(orchestration, t, locale)
  return (
    <button
      type="button"
      onClick={onOpen}
      title={summary}
      aria-label={`${summary}${LANGUAGES[locale].stop}${t('shell.orchestrator.open')}`}
      data-testid="orchestrator-icon"
      className={`flex size-4 shrink-0 items-center justify-center rounded-[calc(var(--radius-control)-2px)] text-accent-text hover:bg-surface-raised ${FOCUS_RING} ${className ?? ''}`}
    >
      <GitFork size={12} aria-hidden="true" />
    </button>
  )
}

// Several panes' orchestration as one (a tab's panes): their jobs, asks
// and machines' jobs together, a job two of them own counted once;
// undefined when none orchestrates
export function mergeOrchestrations(
  list: readonly (Orchestration | undefined)[],
): Orchestration | undefined {
  const some = list.filter((o): o is Orchestration => !!o)
  if (some.length === 0) return undefined
  return {
    jobs: [...new Set(some.flatMap((o) => o.jobs))],
    asks: [...new Set(some.flatMap((o) => o.asks))],
    remote: some.reduce((n, o) => n + o.remote, 0),
  }
}

// pointer-events-auto: the job card's content lets the pointer through to
// the card's button, but for this chip
const CHIP =
  'pointer-events-auto inline-flex min-w-0 max-w-full shrink items-center gap-1 rounded-full border border-accent/60 bg-accent-soft px-2 text-[11px] leading-[18px] text-accent-text'

interface ChipProps {
  // What it shows beside the branch mark; hidden from a screen reader,
  // which reads label instead
  children: ReactNode
  // Its tooltip and accessible name
  label: string
  // Opens the Plan on the orchestrator's jobs; without it the chip only
  // shows (no id to filter by)
  onOpen?: () => void
  testId?: string
  className?: string
}

// The one look of an orchestrator wherever it is named in a line (a job's
// card, the Chat view's header): an accent pill with the branch mark of
// OrchestratorIcon. With onOpen, a button of its own (never inside another)
// that opens the Plan filtered to that orchestrator; a finger's target
// grows to 32px without the line growing.
export function OrchestratorChip({
  children,
  label,
  onOpen,
  testId,
  className = '',
}: ChipProps) {
  const content = (
    <>
      <GitFork size={12} aria-hidden="true" className="shrink-0" />
      <span aria-hidden="true" className="flex min-w-0 items-center truncate">
        {children}
      </span>
    </>
  )
  if (!onOpen)
    return (
      <span
        data-testid={testId}
        title={label}
        className={`${CHIP} ${className}`}
      >
        {content}
        <span className="sr-only">{label}</span>
      </span>
    )
  return (
    <button
      type="button"
      data-testid={testId}
      onClick={(e) => {
        e.stopPropagation()
        onOpen()
      }}
      title={label}
      aria-label={label}
      className={`${CHIP} relative transition-colors duration-(--duration-fast) ease-standard before:absolute before:-inset-y-1.5 before:inset-x-0 before:content-[''] hover:border-accent hover:bg-surface-raised pointer-coarse:before:-inset-y-2 ${FOCUS_RING} ${className}`}
    >
      {content}
    </button>
  )
}

// A tab's quiet mark that one of its panes orchestrates: inside the tab's
// own button, so only shown, its summary in the tooltip and read with the
// tab's name
export function OrchestratorTabMark({
  orchestration,
}: {
  orchestration: Orchestration
}) {
  const { t, locale } = useT()
  const summary = orchestratorSummary(orchestration, t, locale)
  return (
    <span
      role="img"
      aria-label={summary}
      title={summary}
      data-testid="tab-orchestrator-mark"
      className="flex shrink-0 text-accent-text"
    >
      <GitFork size={12} aria-hidden="true" />
    </span>
  )
}
