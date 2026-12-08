import { ImageIcon } from 'lucide-react'
import { useT } from '../i18n/i18n-context'
import { imageSegments, withImageTokens } from '../utils/chat-image-tokens'
import type { Outgoing, OutgoingImage } from '../utils/chat-outgoing'
import { UserText } from './chat-message'
import { ENTER_MESSAGE } from './chat-transcript-list'

// The messages just sent that the transcript does not show yet, drawn as the
// user's own at the end of the conversation: on screen the moment Send is
// pressed, "Sending…" under one until the server has it. The transcript's
// own message takes its place without a second fade.
export function ChatOutgoing({ list }: { list: Outgoing[] }) {
  const { t } = useT()
  if (list.length === 0) return null
  return list.map((o) => (
    <div
      key={o.key}
      data-role="outgoing"
      className={`flex items-end justify-end ${ENTER_MESSAGE}`}
    >
      <div
        aria-busy={o.state === 'sending'}
        className="w-fit min-w-0 max-w-[85%] space-y-1.5 rounded-control border border-border bg-surface px-3 py-2"
      >
        {sentRuns(o).map((run, i) =>
          run.kind === 'text' ? (
            // biome-ignore lint/suspicious/noArrayIndexKey: runs of one message
            <UserText key={i} text={run.text} />
          ) : (
            // biome-ignore lint/suspicious/noArrayIndexKey: runs of one message
            <div key={i} className="flex flex-wrap items-end gap-1.5">
              {run.images.map((image) => (
                <SentImage key={image.n} image={image} />
              ))}
            </div>
          ),
        )}
        {o.state === 'sending' && (
          <p className="chat-outgoing-late text-right text-[12px] text-fg-subtle">
            {t('chat.outgoing.sending')}
          </p>
        )}
      </div>
    </div>
  ))
}

type SentRun =
  | { kind: 'text'; text: string }
  | { kind: 'images'; images: OutgoingImage[] }

// A message's text and its images in the order the transcript shows them:
// each image where it went in the text, the ones next to each other side by
// side. An image with no place goes after the text.
export function sentRuns(o: Outgoing): SentRun[] {
  const placed = o.images.filter((i) => i.at !== undefined) as {
    n: number
    at: number
  }[]
  const byN = new Map(o.images.map((i) => [i.n, i]))
  const runs: SentRun[] = []
  const addImage = (image: OutgoingImage) => {
    const last = runs[runs.length - 1]
    if (last?.kind === 'images') last.images.push(image)
    else runs.push({ kind: 'images', images: [image] })
  }
  const text = withImageTokens(o.text, placed)
  for (const seg of imageSegments(text, (n) => byN.has(n))) {
    if (seg.kind === 'text') runs.push(seg)
    else {
      addImage(byN.get(seg.n) as OutgoingImage)
      byN.delete(seg.n)
    }
  }
  for (const image of byN.values()) addImage(image)
  return runs
}

// An image sent, from the composer's preview, in the box the transcript's
// image takes (ChatImageThumb), so nothing moves when it does
function SentImage({ image }: { image: OutgoingImage }) {
  const { t } = useT()
  const label = t('chat.image.numbered', { n: String(image.n) })
  return (
    <span
      role="img"
      aria-label={label}
      className="relative flex h-52 max-w-full shrink-0 items-center justify-center overflow-hidden rounded-control border border-border bg-surface-raised"
    >
      {image.thumb ? (
        <img
          src={image.thumb}
          alt=""
          className="h-full w-auto max-w-full object-contain"
        />
      ) : (
        <span className="flex w-52 max-w-full items-center justify-center text-fg-muted">
          <ImageIcon size={24} aria-hidden="true" />
        </span>
      )}
      <span
        aria-hidden="true"
        className="absolute top-1 left-1 rounded bg-black/60 px-1.5 text-white text-xs leading-5"
      >
        #{image.n}
      </span>
    </span>
  )
}
