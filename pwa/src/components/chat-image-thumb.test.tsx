import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetThumbnails } from '../utils/image-load-queue'
import { ChatImageThumb } from './chat-image-thumb'

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])

let observers: { cb: IntersectionObserverCallback; el?: Element }[] = []
let made: string[] = []
let revoked: string[] = []

const thumb = (props: Partial<Parameters<typeof ChatImageThumb>[0]> = {}) => (
  <ChatImageThumb
    url="/img?src=a"
    alt="Image #2"
    badge={2}
    title="Show the image"
    onOpen={vi.fn()}
    fallback={<span>chip</span>}
    {...props}
  />
)

beforeEach(() => {
  observers = []
  made = []
  revoked = []
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      o: (typeof observers)[number]
      constructor(cb: IntersectionObserverCallback) {
        this.o = { cb }
        observers.push(this.o)
      }
      observe(el: Element) {
        this.o.el = el
      }
      disconnect() {}
    },
  )
  URL.createObjectURL = vi.fn(() => {
    const u = `blob:thumb-${made.length}`
    made.push(u)
    return u
  })
  URL.revokeObjectURL = vi.fn((u: string) => {
    revoked.push(u)
  })
})
afterEach(() => {
  cleanup()
  resetThumbnails()
  vi.unstubAllGlobals()
})

const enter = () =>
  act(() =>
    observers[0].cb(
      [{ isIntersecting: true } as IntersectionObserverEntry],
      {} as IntersectionObserver,
    ),
  )

describe('ChatImageThumb', () => {
  it('reads nothing until it nears the screen, then shows the image', async () => {
    const fetchMock = vi.fn(async () => new Response(PNG))
    vi.stubGlobal('fetch', fetchMock)
    const onOpen = vi.fn()
    const { unmount } = render(thumb({ onOpen }))
    const button = screen.getByRole('button', { name: 'Image #2' })
    expect(button).toHaveAttribute('title', 'Show the image')
    expect(screen.getByText('#2')).toBeInTheDocument()
    expect(observers[0].el).toBe(button)
    expect(fetchMock).not.toHaveBeenCalled()
    expect(screen.queryByRole('img')).toBeNull()
    // Not yet near: still nothing
    act(() =>
      observers[0].cb(
        [{ isIntersecting: false } as IntersectionObserverEntry],
        {} as IntersectionObserver,
      ),
    )
    expect(fetchMock).not.toHaveBeenCalled()
    enter()
    const img = await screen.findByAltText('Image #2')
    expect(fetchMock).toHaveBeenCalledWith('/img?src=a', expect.anything())
    expect(img).toHaveAttribute('src', 'blob:thumb-0')
    fireEvent.click(button)
    expect(onOpen).toHaveBeenCalledTimes(1)
    unmount()
    expect(revoked).toEqual(['blob:thumb-0'])
  })

  it('shows no number without one', () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise(() => {})),
    )
    render(thumb({ badge: undefined, alt: 'Image' }))
    expect(screen.getByRole('button', { name: 'Image' })).toBeInTheDocument()
    expect(screen.queryByText(/^#/)).toBeNull()
  })

  it('shows its fallback when the read fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('', { status: 404 })),
    )
    render(thumb())
    enter()
    expect(await screen.findByText('chip')).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('shows its fallback when the image does not draw', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(PNG)),
    )
    render(thumb())
    enter()
    fireEvent.error(await screen.findByAltText('Image #2'))
    expect(screen.getByText('chip')).toBeInTheDocument()
  })

  it('makes no URL for a read that ends after it is gone, and drops one still waiting', async () => {
    let answer: (res: Response) => void = () => {}
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise<Response>((r) => {
            answer = r
          }),
      ),
    )
    const { unmount } = render(thumb())
    enter()
    await waitFor(() => expect(fetch).toHaveBeenCalled())
    unmount()
    answer(new Response(PNG))
    await new Promise((r) => setTimeout(r, 10))
    expect(made).toEqual([])
    expect(revoked).toEqual([])
  })

  it('makes no URL for a kept image when it is gone before it shows', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(PNG)),
    )
    const first = render(thumb())
    enter()
    await screen.findByAltText('Image #2')
    first.unmount()
    observers = []
    const second = render(thumb())
    // Kept: answered at once, but the thumbnail leaves first
    enter()
    second.unmount()
    await new Promise((r) => setTimeout(r, 10))
    expect(made).toEqual(['blob:thumb-0'])
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('reads a new image when its URL changes', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(PNG)),
    )
    const { rerender } = render(thumb())
    enter()
    await screen.findByAltText('Image #2')
    rerender(thumb({ url: '/img?src=b' }))
    await waitFor(() =>
      expect(screen.getByAltText('Image #2')).toHaveAttribute(
        'src',
        'blob:thumb-1',
      ),
    )
    expect(revoked).toEqual(['blob:thumb-0'])
  })
})
