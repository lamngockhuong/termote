import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { viewerClosing } from '../hooks/use-history-close'
import type { TranscriptPart } from '../hooks/use-mux-api'
import { holdThumbnails, resetThumbnails } from '../utils/image-load-queue'
import { ChatImageViewer } from './chat-image-viewer'
import { ChatMessage } from './chat-message'

// The real viewer, unless a test makes its code fail to load
const h = vi.hoisted(() => ({ fail: false }))
vi.mock('./image-viewer', async (orig) => {
  const real = await orig<typeof import('./image-viewer')>()
  return {
    ...real,
    default: (p: Parameters<typeof real.default>[0]) => {
      if (h.fail) throw new Error('viewer broke')
      return real.default(p)
    },
  }
})

// Whether the thumbnails are held back while a viewer is open
const held = vi.hoisted(() => ({ released: 0 }))
vi.mock('../utils/image-load-queue', async (orig) => {
  const real = await orig<typeof import('../utils/image-load-queue')>()
  return {
    ...real,
    holdThumbnails: vi.fn(() => {
      const release = real.holdThumbnails()
      return () => {
        held.released++
        release()
      }
    }),
  }
})

const message = (parts: TranscriptPart[]) => (
  <ChatMessage entry={{ id: 'u', role: 'user', parts }} />
)
const withImage = (image?: string) =>
  message([
    { kind: 'text', text: '[Image #1] look' },
    { kind: 'image', image },
  ])
const withImages = message([
  { kind: 'text', text: '[Image #3] [Image #4] [Image #5] look' },
  { kind: 'image', image: 'a.sig' },
  { kind: 'image', image: 'b.sig' },
  { kind: 'image', image: 'c.sig' },
])
const url = (pane: string, src: string) =>
  `/api/mux/panes/${encodeURIComponent(pane)}/agent/image?src=${src}`

const popped = () =>
  new Promise<void>((r) =>
    window.addEventListener('popstate', () => r(), { once: true }),
  )

describe('ChatImageViewer', () => {
  beforeEach(() => {
    window.history.replaceState(null, '', '/#/s/main/0')
    // The thumbnails' reads never answer here (chat-image-thumb.test.tsx)
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise(() => {})),
    )
    held.released = 0
    vi.mocked(holdThumbnails).mockClear()
    // An open dialog is what makes its content reachable by role
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
  })
  afterEach(async () => {
    h.fail = false
    resetThumbnails()
    vi.unstubAllGlobals()
    // A viewer still open takes its history entry off as it unmounts
    const pop = popped()
    cleanup()
    if (viewerClosing()) await pop
  })

  it('opens an image of the transcript full screen from its thumbnail', async () => {
    render(
      <ChatImageViewer paneId="%3" notify={vi.fn()}>
        {withImage('ref.sig')}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #1' }))
    const href = url('%3', 'ref.sig')
    expect(await screen.findByAltText('Image')).toHaveAttribute('src', href)
    expect(await screen.findByRole('dialog')).toHaveAccessibleName('Image')
    expect(
      screen.getByRole('link', { name: 'Open in new tab' }),
    ).toHaveAttribute('href', href)
    expect(screen.getByRole('link', { name: 'Download' })).toHaveAttribute(
      'download',
    )
    // One image: nothing to go through
    expect(screen.queryByRole('button', { name: 'Next image' })).toBeNull()
  })

  it('goes through the images of the message, starting at the one clicked', async () => {
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImages}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #4' }))
    const img = () => screen.getByAltText('Image')
    expect(await screen.findByText('Image 2 of 3')).toBeInTheDocument()
    expect(img()).toHaveAttribute('src', url('p1', 'b.sig'))
    fireEvent.click(screen.getByRole('button', { name: 'Next image' }))
    expect(screen.getByText('Image 3 of 3')).toBeInTheDocument()
    expect(img()).toHaveAttribute('src', url('p1', 'c.sig'))
    // The actions follow the image shown
    expect(screen.getByRole('link', { name: 'Download' })).toHaveAttribute(
      'href',
      url('p1', 'c.sig'),
    )
    expect(screen.getByRole('button', { name: 'Next image' })).toBeDisabled()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'ArrowLeft' })
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'ArrowLeft' })
    expect(screen.getByText('Image 1 of 3')).toBeInTheDocument()
    expect(img()).toHaveAttribute('src', url('p1', 'a.sig'))
    // Still the same viewer: one history entry, open
    expect(screen.getAllByRole('dialog')).toHaveLength(1)
  })

  it('closes on its close button', async () => {
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImages}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #3' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Close' }))
    await waitFor(() => expect(screen.queryByAltText('Image')).toBeNull())
  })

  it('says so when the image does not load', async () => {
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImage('ref.sig')}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #1' }))
    fireEvent.error(await screen.findByAltText('Image'))
    expect(screen.getByText(/could not be loaded/)).toBeInTheDocument()
    expect(screen.queryByAltText('Image')).toBeNull()
  })

  it('keeps the chip plain without a reference or a pane', () => {
    const { unmount } = render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImage()}
      </ChatImageViewer>,
    )
    expect(screen.queryByRole('button', { name: '[image #1]' })).toBeNull()
    expect(screen.getByText('[image #1]')).toBeInTheDocument()
    unmount()
    render(
      <ChatImageViewer paneId="" notify={vi.fn()}>
        {withImage('ref.sig')}
      </ChatImageViewer>,
    )
    expect(screen.queryByRole('button', { name: '[image #1]' })).toBeNull()
    expect(screen.queryByTestId('chat-image-thumb')).toBeNull()
  })

  it('says so when the viewer cannot be loaded, the thumbnail staying', async () => {
    h.fail = true
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    const notify = vi.fn()
    render(
      <ChatImageViewer paneId="p1" notify={notify}>
        {withImage('ref.sig')}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #1' }))
    await waitFor(() =>
      expect(notify).toHaveBeenCalledWith('Could not open the image'),
    )
    expect(screen.getByRole('button', { name: 'Image #1' })).toBeVisible()
    error.mockRestore()
  })
})
