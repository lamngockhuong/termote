import { ImageIcon } from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { useNearViewport } from '../hooks/use-near-viewport'
import { loadThumbnail } from '../utils/image-load-queue'
import { FOCUS_RING } from './ui/button'

// The page's viewport: the thumbnail is still clipped by the chat's list
const viewport = () => null

// An image the user pasted, shown small in its message. It is read only once
// it scrolls near the screen, one image at a time (image-load-queue), into a
// box of a fixed height so the conversation does not move as it arrives.
// A click opens it full screen; a read that fails shows fallback (the chip).
export function ChatImageThumb({
  url,
  alt,
  badge,
  title,
  onOpen,
  fallback,
}: {
  url: string
  alt: string
  // The image's number in its message, shown on it
  badge?: number
  title: string
  onOpen: () => void
  fallback: ReactNode
}) {
  const ref = useRef<HTMLButtonElement>(null)
  const near = useNearViewport(ref, viewport)
  const [shown, setShown] = useState<{ url?: string; failed?: boolean }>({})
  useEffect(() => {
    if (!near) return
    const ctl = new AbortController()
    let made: string | undefined
    loadThumbnail(url, ctl.signal).then(
      (blob) => {
        // A blob that arrives after cleanup makes no URL
        if (ctl.signal.aborted) return
        made = URL.createObjectURL(blob)
        setShown({ url: made })
      },
      () => {
        if (!ctl.signal.aborted) setShown({ failed: true })
      },
    )
    return () => {
      ctl.abort()
      if (made) URL.revokeObjectURL(made)
      setShown({})
    }
  }, [near, url])
  if (shown.failed) return fallback
  return (
    <button
      ref={ref}
      type="button"
      title={title}
      aria-label={alt}
      onClick={onOpen}
      data-testid="chat-image-thumb"
      className={`relative flex h-52 max-w-full shrink-0 cursor-zoom-in items-center justify-center overflow-hidden rounded-control border border-border bg-surface-raised ${FOCUS_RING}`}
    >
      {shown.url ? (
        <img
          src={shown.url}
          alt={alt}
          decoding="async"
          onError={() => setShown({ failed: true })}
          className="h-full w-auto max-w-full object-contain"
        />
      ) : (
        <span className="flex w-52 max-w-full items-center justify-center text-fg-muted">
          <ImageIcon size={24} aria-hidden="true" className="animate-pulse" />
        </span>
      )}
      {badge !== undefined && (
        <span
          aria-hidden="true"
          className="absolute top-1 left-1 rounded bg-black/60 px-1.5 text-white text-xs leading-5"
        >
          #{badge}
        </span>
      )}
    </button>
  )
}
