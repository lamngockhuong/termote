import { FileText } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import {
  type Ask,
  askFileRawUrl,
  fetchAskFile,
  RequestError,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { currentMachine } from '../utils/api-base'
import { isImagePath } from '../utils/image-path'
import { isMarkdownPath } from '../utils/markdown-links'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { LazyMarkdownPreview } from './file-viewer'
import { FOCUS_RING } from './ui/button'

type Loaded =
  | { kind: 'loading' }
  | { kind: 'text'; text: string }
  | { kind: 'unpreviewable' }
  | { kind: 'failed'; message: string }

// The files a review ask names, each opened below the list read only: the
// server reads it from the job's worktree at each opening, and only the
// paths the ask holds. Markdown shows rendered (a link to another file
// leads nowhere),
// an image as itself, any other text as it is. On a machine's page they are
// only named: the machine proxy never forwards their reads, so they open in
// that machine's own Termote. reload: a new value reads the open file
// again (the server said it changed since the ask).
export function ReviewAskFiles({
  ask,
  reload = 0,
}: {
  ask: Ask
  reload?: number
}) {
  const { t } = useT()
  const ids = useId()
  const files = ask.files ?? []
  const [open, setOpen] = useState<string | null>(null)
  const [loaded, setLoaded] = useState<Loaded>({ kind: 'loading' })
  // The image the server refused (gone, or not an image after all): a
  // message instead of a broken picture, until a file is opened again.
  const [brokenImage, setBrokenImage] = useState<string | null>(null)

  // A file the server said changed is tried again, a refused image too.
  useEffect(() => {
    if (reload) setBrokenImage(null)
  }, [reload])

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload re-reads the open file the server said changed
  useEffect(() => {
    if (!open || isImagePath(open)) return
    let live = true
    setLoaded({ kind: 'loading' })
    fetchAskFile(ask.id, open).then(
      (r) => {
        if (!live) return
        setLoaded(
          r.kind === 'text'
            ? { kind: 'text', text: r.text }
            : { kind: 'unpreviewable' },
        )
      },
      (err) => {
        if (!live) return
        setLoaded({
          kind: 'failed',
          message:
            err instanceof RequestError
              ? serverErrorText(err, t)
              : t('jobs.asks.review.readFailed'),
        })
      },
    )
    return () => {
      live = false
    }
  }, [ask.id, open, t, reload])

  if (files.length === 0) return null
  if (currentMachine())
    return (
      <div className="flex min-w-0 flex-col gap-1">
        <ul
          aria-label={t('jobs.asks.review.files', {
            id: visibleUnsafe(ask.id),
          })}
          className="m-0 flex list-none flex-col gap-1 p-0 font-term text-[12px] text-fg"
        >
          {files.map((f) => (
            <li key={f} className="break-all">
              {visibleUnsafe(f)}
            </li>
          ))}
        </ul>
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.asks.review.onMachine')}
        </p>
      </div>
    )
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <ul
        aria-label={t('jobs.asks.review.files', { id: visibleUnsafe(ask.id) })}
        className="m-0 flex list-none flex-col gap-1 p-0"
      >
        {files.map((f) => (
          <li key={f} className="min-w-0">
            <button
              type="button"
              aria-expanded={open === f}
              aria-controls={`${ids}-view`}
              onClick={() => {
                // Each opening loads it again: an image that failed may
                // load now
                setBrokenImage(null)
                setOpen(open === f ? null : f)
              }}
              className={`flex max-w-full items-center gap-1.5 rounded-control text-left font-term text-[12px] text-accent hover:underline ${FOCUS_RING}`}
            >
              <FileText size={13} aria-hidden="true" className="shrink-0" />
              <span className="min-w-0 break-all">{visibleUnsafe(f)}</span>
            </button>
          </li>
        ))}
      </ul>
      {open && (
        <section
          id={`${ids}-view`}
          aria-label={t('jobs.asks.review.viewer', {
            path: visibleUnsafe(open),
          })}
          data-testid="review-ask-file"
          className="max-h-96 min-w-0 overflow-auto rounded-control border border-border bg-surface p-2 text-[13px]"
        >
          {isImagePath(open) && brokenImage === open ? (
            <p role="alert" className="m-0 text-danger">
              {t('jobs.asks.review.readFailed')}
            </p>
          ) : isImagePath(open) ? (
            <img
              key={reload}
              src={askFileRawUrl(ask.id, open)}
              alt={visibleUnsafe(open)}
              onError={() => setBrokenImage(open)}
              className="max-w-full"
            />
          ) : loaded.kind === 'loading' ? (
            <p className="m-0 text-fg-muted">{t('files.loading')}</p>
          ) : loaded.kind === 'failed' ? (
            <p role="alert" className="m-0 text-danger">
              {loaded.message}
            </p>
          ) : loaded.kind === 'unpreviewable' ? (
            <p className="m-0 text-fg-muted">
              {t('jobs.asks.review.unpreviewable')}
            </p>
          ) : isMarkdownPath(open) ? (
            <LazyMarkdownPreview
              text={loaded.text}
              path={open}
              wrap
              onFollow={() => {}}
              notify={() => {}}
            />
          ) : (
            <pre className="m-0 whitespace-pre-wrap break-words font-term text-[12px] text-fg">
              {visibleUnsafe(loaded.text, true)}
            </pre>
          )}
        </section>
      )}
    </div>
  )
}
