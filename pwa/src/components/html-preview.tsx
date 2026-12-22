import { useEffect, useRef, useState } from 'react'
import { filesError } from '../hooks/use-files'
import { type FilesTarget, RequestError } from '../hooks/use-mux-api'
import type { Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { formatSize } from '../utils/files-format'
import {
  checkHtmlPreview,
  htmlFrameSrc,
  htmlPreviewState,
  htmlPreviewUrl,
  setHtmlPreviewState,
  withRootId,
} from '../utils/html-preview'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { ViewMessage } from './pane-dir-header'
import { Button } from './ui/button'
import { SkeletonLines } from './ui/skeleton'

// Why an HTML file cannot be previewed, by the server's code
const CODES: Record<string, MessageKey> = {
  not_html: 'files.html.notHtml',
  lfs_pointer: 'files.document.lfsPointer',
  busy: 'files.document.busy',
  sensitive: 'files.viewer.sensitive',
}

const ERRORS = {
  'not-allowed': 'files.viewer.notAllowed',
  'view-only': 'files.find.viewOnly',
  'not-found': 'files.delete.fileNotFound',
  unsupported: 'files.find.unsupported',
  unavailable: 'files.viewer.failed',
} as const satisfies Record<string, MessageKey>

// What to say about a preview the server refused
export function htmlPreviewErrorText(
  error: unknown,
  t: Translate<MessageKey>,
  locale: Locale,
): string {
  const code = error instanceof RequestError ? error.code : ''
  if (code === 'too_large') {
    const size = (error as RequestError).size
    return size === undefined
      ? t('files.html.tooLarge')
      : t('files.html.tooLargeSize', { size: formatSize(size, locale) })
  }
  return t(CODES[code] ?? ERRORS[filesError(error)])
}

// The sandbox of the frame: never allow-same-origin (the page would be
// Termote's origin), allow-top-navigation*, allow-popups*, allow-forms or
// allow-modals; scripts only when the user ran them in this tab
export function htmlSandbox(scripts: boolean): string {
  return scripts ? 'allow-scripts' : ''
}

interface Props {
  target: FilesTarget
  root?: string
  path: string
  reveal: boolean
  // The tab showing the file (`${paneId}\0${tabId}`): scripts run per tab
  tab: string
  // The hash of the file's last read: a new one loads the frame again
  version?: string
  // A 409: the pane's root moved
  onRootChanged?: (root: string) => void
}

type Phase =
  | { kind: 'checking' }
  | { kind: 'error'; error: unknown }
  // rootId: the id the check gave, which src carries
  | { kind: 'ready'; src: string; rootId?: string }

// The pane's root now, when error says it is not the one sent; else ''
const movedRoot = (error: unknown): string =>
  error instanceof RequestError && error.status === 409
    ? (error.root ?? '')
    : ''

// An .html file shown as a page in a sandboxed frame (an opaque origin, the
// server's own policy: no network, inline scripts only when run here).
// Termote draws the label, the scripts' state and the border outside the
// frame, where the page cannot draw over them.
export function HtmlPreview({
  target,
  root,
  path,
  reveal,
  tab,
  version,
  onRootChanged,
}: Props) {
  const { t, locale } = useT()
  const file = `${root ?? ''}\u0000${path}`
  const [scripts, setScripts] = useState(
    () => htmlPreviewState(tab, file).scripts,
  )
  const [phase, setPhase] = useState<Phase>({ kind: 'checking' })
  // Reload after the page went elsewhere, or after a refusal
  const [reload, setReload] = useState(0)
  // The page left its own address (a link, a meta refresh, location=): a
  // frame that loads a second time no longer shows the file
  const [navigated, setNavigated] = useState(false)
  const loads = useRef(0)
  // The root was compared again once the frame loaded: hidden until then
  const [verified, setVerified] = useState(false)
  // Aborted once the file, its root or the frame is another
  const current = useRef<AbortSignal>(undefined)
  const { paneId, place } = target
  const at: FilesTarget = { paneId, place }
  const url = htmlPreviewUrl(at, path, { reveal, scripts, v: version })

  const check = (signal?: AbortSignal) =>
    checkHtmlPreview(at, path, { root, reveal }, signal)
  const refused = (error: unknown) => {
    if (movedRoot(error) && onRootChanged) onRootChanged(movedRoot(error))
    else setPhase({ kind: 'error', error })
  }

  // The root is compared again once the frame loaded: a server that knows no
  // rootId (an older one, maybe since the check) sent the page without
  // comparing it, and one started again since refused an id it no longer
  // knows. A check that fails takes the frame away, so no page is shown whose
  // root nobody compared.
  const checkLoaded = (rootId?: string) => {
    const signal = current.current
    check(signal).then(
      (now) => {
        if (signal?.aborted) return
        if (now.rootId === rootId) setVerified(true)
        else setReload((n) => n + 1)
      },
      (error) => {
        if (!signal?.aborted) refused(error)
      },
    )
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: reload checks again
  useEffect(() => {
    const ctl = new AbortController()
    current.current = ctl.signal
    setPhase({ kind: 'checking' })
    setNavigated(false)
    setVerified(false)
    loads.current = 0
    check(ctl.signal)
      .then(async ({ rootId }) => ({
        src: await htmlFrameSrc(withRootId(url, rootId)),
        rootId,
      }))
      .then(
        (ready) => {
          if (!ctl.signal.aborted) setPhase({ kind: 'ready', ...ready })
        },
        (error) => {
          if (!ctl.signal.aborted) refused(error)
        },
      )
    return () => ctl.abort()
  }, [url, root, reload, onRootChanged])

  const toggle = () => {
    setHtmlPreviewState(tab, file, { preview: true, scripts: !scripts })
    setScripts(!scripts)
  }
  const name = visibleUnsafe(path.slice(path.lastIndexOf('/') + 1))
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div
        className={`flex flex-wrap items-center gap-x-3 gap-y-1 border-b px-3 py-1.5 text-xs ${scripts ? 'border-warning/60 bg-warning/10' : 'border-border bg-surface-raised'}`}
        data-testid="html-preview-label"
      >
        <span className="font-medium text-fg">{t('files.html.label')}</span>
        <span className="min-w-0 truncate font-mono text-fg-muted">{name}</span>
        <span
          className={scripts ? 'text-warning' : 'text-fg-muted'}
          role="status"
        >
          {t(scripts ? 'files.html.scriptsOn' : 'files.html.scriptsOff')}
        </span>
        <Button
          size="sm"
          variant={scripts ? 'secondary' : 'ghost'}
          aria-pressed={scripts}
          onClick={toggle}
        >
          {t(scripts ? 'files.html.stopScripts' : 'files.html.runScripts')}
        </Button>
        <span className="text-fg-muted">{t('files.html.scriptsNote')}</span>
      </div>
      <div
        className={`relative flex min-h-0 flex-1 flex-col border-2 ${scripts ? 'border-warning' : 'border-border'}`}
      >
        {(phase.kind === 'checking' ||
          (phase.kind === 'ready' && !navigated && !verified)) && (
          <SkeletonLines label={t('files.html.loading')} className="flex-1" />
        )}
        {phase.kind === 'error' && (
          <ViewMessage>
            <span role="status">
              {htmlPreviewErrorText(phase.error, t, locale)}
            </span>
            {phase.error instanceof RequestError &&
              phase.error.code === 'busy' && (
                <Button size="sm" onClick={() => setReload((n) => n + 1)}>
                  {t('files.search.retry')}
                </Button>
              )}
          </ViewMessage>
        )}
        {phase.kind === 'ready' && navigated && (
          <ViewMessage>
            <span role="status">{t('files.html.navigated')}</span>
            <Button size="sm" onClick={() => setReload((n) => n + 1)}>
              {t('files.html.reload')}
            </Button>
          </ViewMessage>
        )}
        {phase.kind === 'ready' && !navigated && (
          <iframe
            // A new frame for each src: nothing of the last page stays
            key={`${phase.src}\u0000${reload}`}
            src={phase.src}
            sandbox={htmlSandbox(scripts)}
            referrerPolicy="no-referrer"
            allow=""
            loading="lazy"
            title={t('files.html.frameTitle', { name })}
            className={`min-h-0 w-full flex-1 bg-white ${verified ? '' : 'invisible absolute inset-0 h-full'}`}
            onLoad={() => {
              loads.current += 1
              if (loads.current > 1) setNavigated(true)
              else checkLoaded(phase.rootId)
            }}
          />
        )}
      </div>
    </div>
  )
}
