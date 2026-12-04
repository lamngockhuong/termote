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
import { saveMadeFile } from '../utils/download-file'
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

vi.mock('../utils/download-file', async (orig) => ({
  ...(await orig<typeof import('../utils/download-file')>()),
  saveMadeFile: vi.fn(async () => {}),
}))

// Whether the thumbnails are held back while a viewer is open; which URL
// each blob the viewer reads came from (its blob: URL names it)
const held = vi.hoisted(() => ({ released: 0 }))
const readFrom = vi.hoisted(() => new Map<Blob, string>())
vi.mock('../utils/image-load-queue', async (orig) => {
  const real = await orig<typeof import('../utils/image-load-queue')>()
  return {
    ...real,
    loadImage: vi.fn(async (url: string, signal: AbortSignal) => {
      const blob = await real.loadImage(url, signal)
      readFrom.set(blob, url)
      return blob
    }),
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
// What the viewer shows of the image read from href
const shownFrom = (href: string) => `blob:${href}`

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
// The server's answer to each image URL; none for the others (pending)
let answers: Record<string, () => Response | Promise<Response>>
let revoked: string[]

const popped = () =>
  new Promise<void>((r) =>
    window.addEventListener('popstate', () => r(), { once: true }),
  )

describe('ChatImageViewer', () => {
  beforeEach(() => {
    window.history.replaceState(null, '', '/#/s/main/0')
    // Every image answers a PNG unless a test says otherwise; the
    // thumbnails read them too (chat-image-thumb.test.tsx)
    answers = {}
    revoked = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (u: string) => (answers[u] ?? (() => new Response(PNG)))()),
    )
    readFrom.clear()
    URL.createObjectURL = vi.fn((b: Blob) => shownFrom(readFrom.get(b) ?? ''))
    URL.revokeObjectURL = vi.fn((u: string) => {
      revoked.push(u)
    })
    vi.mocked(saveMadeFile).mockClear()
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
    vi.unstubAllEnvs()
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
    // The bytes read with fetch, never an <img> pointed at the server: the
    // desktop app's proxy refuses a request without its token
    expect(await screen.findByAltText('Image')).toHaveAttribute(
      'src',
      shownFrom(href),
    )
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
    await waitFor(() =>
      expect(img()).toHaveAttribute('src', shownFrom(url('p1', 'b.sig'))),
    )
    fireEvent.click(screen.getByRole('button', { name: 'Next image' }))
    expect(screen.getByText('Image 3 of 3')).toBeInTheDocument()
    await waitFor(() =>
      expect(img()).toHaveAttribute('src', shownFrom(url('p1', 'c.sig'))),
    )
    // The last image's URL goes once another shows
    expect(revoked).toContain(shownFrom(url('p1', 'b.sig')))
    // The actions follow the image shown
    expect(screen.getByRole('link', { name: 'Download' })).toHaveAttribute(
      'href',
      url('p1', 'c.sig'),
    )
    expect(screen.getByRole('button', { name: 'Next image' })).toBeDisabled()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'ArrowLeft' })
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'ArrowLeft' })
    expect(screen.getByText('Image 1 of 3')).toBeInTheDocument()
    await waitFor(() =>
      expect(img()).toHaveAttribute('src', shownFrom(url('p1', 'a.sig'))),
    )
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

  it('says so when the server does not give the image', async () => {
    answers[url('p1', 'ref.sig')] = () => new Response('gone', { status: 404 })
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImage('ref.sig')}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #1' }))
    expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument()
    expect(screen.queryByAltText('Image')).toBeNull()
  })

  it('reads the image again from the next open when a read failed', async () => {
    const href = url('p1', 'ref.sig')
    answers[href] = () => new Response('busy', { status: 503 })
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImage('ref.sig')}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #1' }))
    expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    await waitFor(() => expect(viewerClosing()).toBe(false))
    delete answers[href]
    fireEvent.click(screen.getByRole('button', { name: 'Image #1' }))
    expect(await screen.findByAltText('Image')).toHaveAttribute(
      'src',
      shownFrom(href),
    )
  })

  it('drops a read that fails after another image shows', async () => {
    const fails: (() => void)[] = []
    answers[url('p1', 'a.sig')] = () =>
      new Promise((_, reject) => fails.push(() => reject(new Error('down'))))
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImages}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #3' }))
    expect(await screen.findByText('Image 1 of 3')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Next image' }))
    await waitFor(() =>
      expect(screen.getByAltText('Image')).toHaveAttribute(
        'src',
        shownFrom(url('p1', 'b.sig')),
      ),
    )
    for (const fail of fails) fail()
    await new Promise((r) => setTimeout(r, 0))
    expect(screen.getByAltText('Image')).toHaveAttribute(
      'src',
      shownFrom(url('p1', 'b.sig')),
    )
    expect(screen.queryByText(/could not be loaded/)).toBeNull()
  })

  it('saves the image through the desktop app, which opens no tab', async () => {
    vi.stubEnv('MODE', 'desktop')
    render(
      <ChatImageViewer paneId="p1" notify={vi.fn()}>
        {withImages}
      </ChatImageViewer>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Image #4' }))
    const save = await screen.findByRole('button', { name: 'Download' })
    expect(screen.queryByRole('link', { name: 'Open in new tab' })).toBeNull()
    fireEvent.click(save)
    const file = vi.mocked(saveMadeFile).mock.calls[0][0]
    expect(file.name).toBe('image-2.png')
    expect(file.type).toBe('image/png')
    // A JPEG keeps the extension a browser's download gives it
    answers[url('p1', 'c.sig')] = () =>
      new Response(new Uint8Array([0xff, 0xd8, 0xff, 0xe0]))
    fireEvent.click(screen.getByRole('button', { name: 'Next image' }))
    await waitFor(() =>
      expect(screen.getByAltText('Image')).toHaveAttribute(
        'src',
        shownFrom(url('p1', 'c.sig')),
      ),
    )
    fireEvent.click(screen.getByRole('button', { name: 'Download' }))
    expect(vi.mocked(saveMadeFile).mock.calls[1][0].name).toBe('image-3.jpg')
    vi.mocked(saveMadeFile).mockRejectedValueOnce(new Error('no'))
    fireEvent.click(screen.getByRole('button', { name: 'Download' }))
    expect(
      await screen.findByText('The image could not be saved.'),
    ).toBeInTheDocument()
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
