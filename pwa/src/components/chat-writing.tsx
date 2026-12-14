import { useEffect, useMemo, useRef, useState } from 'react'
import { useAgentActivity } from '../hooks/use-agent-prompt'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { AgentStatus } from '../types/session'
import {
  inTranscript,
  newTexts,
  opensAlike,
  turnTexts,
  unwrapRows,
  writingKey,
} from '../utils/chat-writing'
import { visibleUnsafe } from '../utils/unsafe-chars'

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
  const texts = useMemo(() => turnTexts(entries), [entries])
  // A block the transcript got but drew too unlike the screen for
  // inTranscript to find: the text that came in opening as it does takes it
  // away while the screen still shows that block. The next one Claude Code
  // writes reads otherwise and shows; a text already there is never new, so
  // a reply that only opens like an earlier one stays.
  const seen = useRef(texts)
  const [dismissed, setDismissed] = useState('')
  useEffect(() => {
    const added = newTexts(seen.current, texts)
    seen.current = texts
    if (writing && added.some((t) => opensAlike(writing, t)))
      setDismissed(writingKey(writing))
  }, [texts, writing])
  const shown =
    !dialog &&
    !!writing &&
    writingKey(writing) !== dismissed &&
    !inTranscript(writing, texts)
  // A polite live region, kept while the turn works, so a screen reader
  // hears the reply as it comes without the focus leaving the composer.
  // Empty, it takes no room: no margin from the list's space-y.
  return (
    <div
      aria-live="polite"
      data-chat-writing-live=""
      className={shown ? undefined : 'my-0'}
    >
      {shown && (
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
      )}
    </div>
  )
}
