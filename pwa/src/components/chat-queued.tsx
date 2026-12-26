import { Clock } from 'lucide-react'
import { useEffect } from 'react'
import { useAgentActivity } from '../hooks/use-agent-prompt'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { AgentStatus } from '../types/session'
import { imageSegments, withoutImageTokens } from '../utils/chat-image-tokens'
import { leftQueue, type Outgoing, seeOutgoing } from '../utils/chat-outgoing'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { chatSide, ImageChip } from './chat-message'
import { SentImage, sentRuns } from './chat-outgoing'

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

// sent: the messages this composer just sent that the agent queued. One the
// screen shows in the queue is drawn there as sent, with its images, until
// the transcript has it; one it does not show yet goes after the queue.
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
  // Each message of the queue is the first sent one it matches, if any. The
  // screen shows a message's images as their "[Image #n]" tokens, which the
  // text sent no longer has.
  const claimed = new Set<Outgoing>()
  const items: QueuedItem[] = pending.map((q) => {
    const o = sent.find(
      (s) => !claimed.has(s) && sameMessage(withoutImageTokens(q), s.text),
    )
    if (!o) return q
    claimed.add(o)
    return o
  })
  // One seen in the queue and gone from it is not shown again
  const notYet = sent.filter((o) => !claimed.has(o) && !o.seen)
  const seen = [...claimed].map((o) => o.key)
  const left = sent.filter((o) => !claimed.has(o) && o.seen).map((o) => o.key)
  const keys = `${seen.join()}/${left.join()}`
  // biome-ignore lint/correctness/useExhaustiveDependencies: keys names both lists
  useEffect(() => {
    for (const key of seen) seeOutgoing(key)
    for (const key of left) leftQueue(key)
  }, [keys])
  const shown = [...items, ...notYet]
  if (shown.length === 0) return null
  return <ChatQueuedList queued={shown} agent={agent} />
}

// A message of the queue: as its screen shows it, or as this composer sent it
export type QueuedItem = string | Outgoing

export function ChatQueuedList({
  queued,
  agent,
}: {
  queued: QueuedItem[]
  agent: string
}) {
  const { t } = useT()
  const title = t('chat.queued.title', { agent })
  return (
    <ul aria-label={t('chat.queued.label')} className="space-y-2">
      {queued.map((item, i) => (
        // A message can be queued twice; the screen keeps their order
        // biome-ignore lint/suspicious/noArrayIndexKey: the queue's order
        <li key={i} data-role="queued" className="flex justify-end">
          <div
            title={title}
            className="w-fit min-w-0 max-w-[85%] space-y-1 rounded-control border border-border border-dashed bg-surface px-3 py-2 text-fg-muted"
          >
            {typeof item === 'string' ? (
              <ScreenMessage text={item} />
            ) : (
              <SentMessage message={item} />
            )}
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

const QUEUED_TEXT = 'whitespace-pre-wrap break-words'
const QUEUED_IMAGES = 'flex flex-wrap items-end gap-1.5'

// A message as the agent's screen shows it: each "[Image #n]" token an image
// chip where it is (the screen has no image to show)
function ScreenMessage({ text }: { text: string }) {
  const runs: ({ text: string } | { images: number[] })[] = []
  for (const seg of imageSegments(text, () => true)) {
    const last = runs[runs.length - 1]
    if (seg.kind === 'text') runs.push({ text: seg.text })
    else if (last && 'images' in last) last.images.push(seg.n)
    else runs.push({ images: [seg.n] })
  }
  return runs.map((run, i) =>
    'text' in run ? (
      // biome-ignore lint/suspicious/noArrayIndexKey: runs of one message
      <p key={i} className={QUEUED_TEXT}>
        {visibleUnsafe(run.text, true)}
      </p>
    ) : (
      // biome-ignore lint/suspicious/noArrayIndexKey: runs of one message
      <div key={i} className={QUEUED_IMAGES}>
        {run.images.map((n) => (
          <ImageChip key={n} n={n} srcs={[]} />
        ))}
      </div>
    ),
  )
}

// A message this composer sent: its text and its images, each where it went
function SentMessage({ message }: { message: Outgoing }) {
  return sentRuns(message).map((run, i) =>
    run.kind === 'text' ? (
      // biome-ignore lint/suspicious/noArrayIndexKey: runs of one message
      <p key={i} className={QUEUED_TEXT}>
        {visibleUnsafe(run.text, true)}
      </p>
    ) : (
      // biome-ignore lint/suspicious/noArrayIndexKey: runs of one message
      <div key={i} className={QUEUED_IMAGES}>
        {run.images.map((image) => (
          <SentImage key={image.n} image={image} />
        ))}
      </div>
    ),
  )
}
