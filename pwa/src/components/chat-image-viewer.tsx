import { Download, ExternalLink } from 'lucide-react'
import {
  createContext,
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import type { ViewerImage } from '../hooks/use-image-viewer'
import { useImageViewer } from '../hooks/use-image-viewer'
import { agentImageUrl } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { saveMadeFile } from '../utils/download-file'
import { holdThumbnails, loadImage } from '../utils/image-load-queue'
import { FOCUS_RING } from './ui/button'

// The images of the conversation (those pasted into the agent), shown small
// in their message and full screen on a click: open takes the signed
// references of the images of that one message, in order, and the index of
// the one clicked; url is where one is read. Without a pane there is nothing
// to ask, and the chip stays plain text.
export interface ChatImages {
  open: (srcs: string[], index: number) => void
  url: (src: string) => string
}
export const ChatImageContext = createContext<ChatImages | undefined>(undefined)

const LINK = `inline-flex size-10 items-center justify-center rounded-control text-fg-muted hover:bg-surface-raised hover:text-fg pointer-coarse:size-touch ${FOCUS_RING}`

// The name an image is saved as from the desktop app, as the server's
// Content-Disposition gives it in a browser
function imageName(n: number, blob: Blob): string {
  const sub = blob.type.slice('image/'.length)
  return `image-${n}.${sub === 'jpeg' ? 'jpg' : sub}`
}

export function ChatImageViewer({
  paneId,
  notify,
  children,
}: {
  paneId: string
  // Says that the viewer's code could not be loaded
  notify: (message: string) => void
  children: ReactNode
}) {
  const { t } = useT()
  // The message's images and the one shown, kept while the viewer fades out
  const [group, setGroup] = useState<{ srcs: string[]; index: number } | null>(
    null,
  )
  // The image shown, read with fetch (the thumbnail's own read when kept):
  // the desktop app's proxy refuses an <img> pointed at the server. Each
  // open and each step through the group reads it: a read that failed is
  // tried again from the next open.
  type Group = NonNullable<typeof group>
  const [read, setRead] = useState<{
    group: Group
    url?: string
    blob?: Blob
  } | null>(null)
  const current = group?.srcs[group.index]
  const shown = read && read.group === group ? read : undefined
  // The server's URL of the image shown, for a browser's tab and download
  const href = current ? agentImageUrl(paneId, current) : undefined
  const alt = t('chat.image.title')
  const index = group?.index ?? 0
  const blob = shown?.blob
  const actions = useCallback(
    (say: (message: string) => void) =>
      href &&
      (import.meta.env.MODE === 'desktop' ? (
        // The app opens no window, and a link with download saves nothing
        // there: the bytes already read go to the system's save dialog
        blob && (
          <button
            type="button"
            className={LINK}
            aria-label={t('chat.image.download')}
            title={t('chat.image.download')}
            onClick={() =>
              saveMadeFile(
                new File([blob], imageName(index + 1, blob), {
                  type: blob.type,
                }),
              ).catch(() => say(t('chat.image.saveFailed')))
            }
          >
            <Download size={16} aria-hidden="true" />
          </button>
        )
      ) : (
        <>
          <a
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            className={LINK}
            aria-label={t('chat.image.openTab')}
            title={t('chat.image.openTab')}
          >
            <ExternalLink size={16} aria-hidden="true" />
          </a>
          <a
            href={href}
            download
            className={LINK}
            aria-label={t('chat.image.download')}
            title={t('chat.image.download')}
          >
            <Download size={16} aria-hidden="true" />
          </a>
        </>
      )),
    [href, blob, index, t],
  )
  // What the viewer shows of an image: '' while it is read
  const image = useCallback(
    (got?: { url?: string; failed?: boolean }): ViewerImage => ({
      src: got?.url ?? '',
      failed: got?.failed,
      alt,
      isSvg: false,
    }),
    [alt],
  )
  // The hook's show, given only once the hook has run (it takes nav)
  const showRef = useRef<(image: ViewerImage) => void>(undefined)
  // The way through the message's images when it has more than one: go
  // swaps the one shown in place
  const nav = useMemo(() => {
    if (!group || group.srcs.length < 2) return undefined
    const { srcs, index } = group
    return {
      index,
      count: srcs.length,
      label: t('chat.image.ofCount', {
        index: String(index + 1),
        count: String(srcs.length),
      }),
      go: (to: number) => {
        setGroup({ srcs, index: to })
        // Set by then: go runs only from the open viewer. Its URL comes
        // once read (the thumbnail's read when kept)
        showRef.current!(image())
      },
    }
  }, [group, image, t])
  const { open, show, viewer, failed, isOpen } = useImageViewer(
    current === undefined ? undefined : (shown?.url ?? ''),
    undefined,
    actions,
    { nav, errorText: t('chat.image.failed') },
  )
  useEffect(() => {
    showRef.current = show
  }, [show])
  // Reads the image shown; the open viewer takes its URL once read. Every
  // URL made is revoked once another open or image comes, or the chat goes.
  useEffect(() => {
    if (!group) return
    const ctl = new AbortController()
    let made: string | undefined
    loadImage(agentImageUrl(paneId, group.srcs[group.index]), ctl.signal).then(
      (blob) => {
        if (ctl.signal.aborted) return
        made = URL.createObjectURL(blob)
        setRead({ group, url: made, blob })
        showRef.current?.(image({ url: made }))
      },
      () => {
        if (ctl.signal.aborted) return
        setRead({ group })
        showRef.current?.(image({ failed: true }))
      },
    )
    return () => {
      ctl.abort()
      if (made) URL.revokeObjectURL(made)
    }
  }, [paneId, group, image])
  // The thumbnails wait while the viewer reads its image: the server
  // reads 2 at once at most
  useEffect(() => (isOpen ? holdThumbnails() : undefined), [isOpen])
  // The viewer's code could not be loaded: it closed, the chip stays
  useEffect(() => {
    if (failed) notify(t('files.imagePreview.openFailed'))
  }, [failed, notify, t])
  const openGroup = useCallback(
    (srcs: string[], index: number) => {
      setGroup({ srcs, index })
      open(image())
    },
    [open, image],
  )
  const images = useMemo(
    () =>
      paneId
        ? { open: openGroup, url: (src: string) => agentImageUrl(paneId, src) }
        : undefined,
    [paneId, openGroup],
  )
  return (
    <ChatImageContext.Provider value={images}>
      {children}
      {viewer}
    </ChatImageContext.Provider>
  )
}
