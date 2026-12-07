import { Clock } from 'lucide-react'
import { useEffect } from 'react'
import { useAgentActivity } from '../hooks/use-agent-prompt'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { AgentStatus } from '../types/session'
import { imageToken, withoutImageTokens } from '../utils/chat-image-tokens'
import { type Outgoing, removeOutgoing } from '../utils/chat-outgoing'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { chatSide } from './chat-message'

// The messages waiting in the agent's queue, under the conversation: a
// message queued is in no transcript until the agent takes it, so they are
// read off its screen, whoever sent them (this composer, another device,
// `termote agents send`, the terminal).

// The screen joins a message's rows with a space and Codex cuts a long one
// with "…": compared with whitespace collapsed, and a cut one by its start.
const squash = (s: string) => s.replace(/\s+/g, ' ').trim()

function sameMessage(queued: string, said: string) {
  const q = squash(queued)
  const s = squash(said)
  if (q === s) return true
  return q.endsWith('…') && s.startsWith(q.slice(0, -1).trimEnd())
}

// The queued messages the transcript does not have yet. The user messages at
// its end, after the agent's last entry, can be ones the screen still shows:
// the agent took them before the screen was read again, or one sent with
// nothing written under it yet sits right above the queue, drawn the same.
// An older message said again is queued again.
export function pendingQueued(
  queued: string[],
  entries: TranscriptEntry[],
): string[] {
  if (queued.length === 0) return queued
  const said: string[] = []
  for (let i = entries.length - 1; i >= 0; i--) {
    const e = entries[i]
    if (chatSide(e) !== 'user') break
    said.push(
      e.parts
        .filter((p) => p.kind === 'text' && p.text)
        .map((p) => p.text)
        .join('\n'),
    )
  }
  return queued.filter((q) => !said.some((s) => sameMessage(q, s)))
}

// sent: the messages this composer just sent that the agent queued, shown
// here until its screen shows them in the queue (then dropped) or the
// transcript has them
export function ChatQueued({
  paneId,
  status,
  agent,
  entries,
  sent = [],
}: {
  paneId: string
  status: AgentStatus | undefined
  agent: string
  entries: TranscriptEntry[]
  sent?: Outgoing[]
}) {
  const { queued } = useAgentActivity(paneId, status)
  const pending = pendingQueued(queued, entries)
  // The screen shows a message's images as their "[Image #n]" tokens,
  // which the text sent no longer has
  const onScreen = sent.filter((o) =>
    queued.some((q) => sameMessage(withoutImageTokens(q), o.text)),
  )
  useEffect(() => {
    for (const o of onScreen) removeOutgoing(o.key)
  }, [onScreen])
  const shown = [
    ...pending,
    ...sent
      .filter((o) => !onScreen.includes(o))
      .map((o) =>
        [...o.images.map((i) => imageToken(i.n)), o.text]
          .filter(Boolean)
          .join(' '),
      ),
  ]
  if (shown.length === 0) return null
  return <ChatQueuedList queued={shown} agent={agent} />
}

export function ChatQueuedList({
  queued,
  agent,
}: {
  queued: string[]
  agent: string
}) {
  const { t } = useT()
  const title = t('chat.queued.title', { agent })
  return (
    <ul aria-label={t('chat.queued.label')} className="space-y-2">
      {queued.map((text, i) => (
        // A message can be queued twice; the screen keeps their order
        // biome-ignore lint/suspicious/noArrayIndexKey: the queue's order
        <li key={i} data-role="queued" className="flex justify-end">
          <div
            title={title}
            className="w-fit min-w-0 max-w-[85%] space-y-1 rounded-control border border-border border-dashed bg-surface px-3 py-2 text-fg-muted"
          >
            <p className="whitespace-pre-wrap break-words">
              {visibleUnsafe(text)}
            </p>
            <p className="flex items-center justify-end gap-1 text-[12px] text-fg-subtle">
              <Clock size={12} aria-hidden="true" />
              {t('chat.queued.label')}
            </p>
          </div>
        </li>
      ))}
    </ul>
  )
}
