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
import { holdThumbnails } from '../utils/image-load-queue'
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
  const url = group ? agentImageUrl(paneId, group.srcs[group.index]) : undefined
  const alt = t('chat.image.title')
  const actions = useCallback(
    () =>
      url && (
        <>
          <a
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className={LINK}
            aria-label={t('chat.image.openTab')}
            title={t('chat.image.openTab')}
          >
            <ExternalLink size={16} aria-hidden="true" />
          </a>
          <a
            href={url}
            download
            className={LINK}
            aria-label={t('chat.image.download')}
            title={t('chat.image.download')}
          >
            <Download size={16} aria-hidden="true" />
          </a>
        </>
      ),
    [url, t],
  )
  const image = useCallback(
    (src: string): ViewerImage => ({
      src: agentImageUrl(paneId, src),
      alt,
      isSvg: false,
    }),
    [paneId, alt],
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
        // Set by then: go runs only from the open viewer
        showRef.current!(image(srcs[to]))
      },
    }
  }, [group, image, t])
  const { open, show, viewer, failed, isOpen } = useImageViewer(
    url,
    undefined,
    actions,
    { nav, errorText: t('chat.image.failed') },
  )
  useEffect(() => {
    showRef.current = show
  }, [show])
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
      open(image(srcs[index]))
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
