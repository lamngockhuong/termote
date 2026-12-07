import { GitFork } from 'lucide-react'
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
): string {
  const parts = [
    o.jobs.length > 0 && t('shell.orchestrator.jobs', { count: o.jobs.length }),
    o.asks.length > 0 && t('shell.orchestrator.asks', { count: o.asks.length }),
    o.remote > 0 && t('shell.orchestrator.remote', { count: o.remote }),
  ].filter(Boolean)
  return `${t('shell.orchestrator.label')}: ${parts.join(' · ')}`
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
  const { t } = useT()
  const summary = orchestratorSummary(orchestration, t)
  return (
    <button
      type="button"
      onClick={onOpen}
      title={summary}
      aria-label={`${summary}. ${t('shell.orchestrator.open')}`}
      data-testid="orchestrator-icon"
      className={`flex size-4 shrink-0 items-center justify-center rounded-[calc(var(--radius-control)-2px)] text-accent-text hover:bg-surface-raised ${FOCUS_RING} ${className ?? ''}`}
    >
      <GitFork size={12} aria-hidden="true" />
    </button>
  )
}
