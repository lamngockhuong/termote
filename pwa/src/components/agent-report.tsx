import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { AgentKind } from '../types/session'
import { visibleUnsafe } from '../utils/unsafe-chars'

const KIND_LABEL: Record<AgentKind, MessageKey> = {
  permission: 'shell.agent.kind.permission',
  question: 'shell.agent.kind.question',
  auth: 'shell.agent.kind.auth',
  other: 'shell.agent.kind.other',
}

// What a blocked agent says it waits for, and the reason it gave. The reason
// is the program's own words (any program in the terminal can print it), so
// it shows as a quote of what the agent says, in its own type, never as
// Termote's words or as an action: one line, the whole of it on hover.
export function AgentReport({
  kind,
  message,
  className = '',
}: {
  kind?: AgentKind
  message?: string
  className?: string
}) {
  const { t } = useT()
  if (!kind && !message) return null
  const quote = message ? visibleUnsafe(message) : ''
  return (
    <span
      data-agent-report=""
      className={`flex min-w-0 items-baseline gap-1.5 text-[12px] text-fg-muted ${className}`}
    >
      {kind && (
        <span className="shrink-0 font-medium text-danger">
          {t(KIND_LABEL[kind])}
        </span>
      )}
      {message && (
        <span className="flex min-w-0 items-baseline gap-1" title={quote}>
          <span className="shrink-0">{t('shell.agent.reports')}</span>
          <q className="min-w-0 truncate font-mono text-[11px] italic text-fg">
            {quote}
          </q>
        </span>
      )}
    </span>
  )
}
