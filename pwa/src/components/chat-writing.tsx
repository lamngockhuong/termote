import { useAgentActivity } from '../hooks/use-agent-prompt'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { AgentStatus } from '../types/session'
import { inTranscript, unwrapRows } from '../utils/chat-writing'
import { visibleUnsafe } from '../utils/unsafe-chars'

// How many of the newest entries are looked through for the block
const RECENT = 6

// The reply the agent is writing, live from its terminal, under the
// conversation until the transcript gets it (each block lands there only
// once it is complete). A box of its own, dashed: it is not a message yet.
export function ChatWriting({
  paneId,
  status,
  agent,
  entries,
}: {
  paneId: string | undefined
  status: AgentStatus
  agent: string
  entries: TranscriptEntry[]
}) {
  const { t } = useT()
  const { activity, dialog } = useAgentActivity(paneId, status)
  const writing = activity?.writing
  if (dialog || !writing) return null
  const recent = entries
    .slice(-RECENT)
    .filter((e) => e.role === 'assistant')
    .map((e) =>
      e.parts
        .filter((p) => p.kind === 'text' && p.text)
        .map((p) => p.text)
        .join('\n'),
    )
  if (inTranscript(writing, recent)) return null
  return (
    <div
      data-chat-writing=""
      className="w-fit max-w-full rounded-[18px] rounded-bl-[4px] border border-dashed border-border-strong bg-surface px-4 py-2.5"
    >
      <p className="mb-1 text-[11px] font-semibold tracking-[0.04em] text-accent-text uppercase">
        {t('chat.writing', { agent })}
      </p>
      <p className="break-words whitespace-pre-wrap text-fg-muted leading-relaxed">
        {unwrapRows(writing)
          .split('\n')
          .map((row) => visibleUnsafe(row))
          .join('\n')}
      </p>
    </div>
  )
}
