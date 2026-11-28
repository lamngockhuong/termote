import { act, render, screen, waitFor } from '@testing-library/react'
import type { RefObject } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useImageViewer, type ViewerImage } from './use-image-viewer'

const h = vi.hoisted(() => ({
  loaded: vi.fn(),
  fail: false,
  retried: vi.fn(),
  closing: false,
  onClose: (() => {}) as () => void,
  returnFocus: undefined as RefObject<HTMLElement | null> | undefined,
  actions: undefined as unknown,
  nav: undefined as unknown,
  errorText: undefined as string | undefined,
}))

vi.mock('../components/image-viewer', () => {
  h.loaded()
  return {
    default: (
      p: ViewerImage & {
        isOpen: boolean
        stale: boolean
        returnFocus?: RefObject<HTMLElement | null>
        actions?: unknown
        nav?: unknown
        errorText?: string
        onClose: () => void
      },
    ) => {
      if (h.fail) throw new Error('viewer broke')
      if (!p.isOpen) return null
      h.onClose = p.onClose
      h.returnFocus = p.returnFocus
      h.actions = p.actions
      h.nav = p.nav
      h.errorText = p.errorText
      return (
        <div
          data-testid="viewer"
          data-src={p.src}
          data-alt={p.alt}
          data-stale={String(p.stale)}
        />
      )
    },
  }
})
// The real lazyRetry, told when its retry() is called
vi.mock('../utils/lazy-retry', async (orig) => {
  const real = await orig<typeof import('../utils/lazy-retry')>()
  return {
    lazyRetry: (...a: Parameters<typeof real.lazyRetry>) => {
      const lazy = real.lazyRetry(...a)
      const retry = lazy.retry
      lazy.retry = () => {
        h.retried()
        retry()
      }
      return lazy
    },
  }
})
vi.mock('./use-history-close', () => ({ viewerClosing: () => h.closing }))

let open: (image: ViewerImage) => void = () => {}
let show: (image: ViewerImage) => void = () => {}
let failed = false
const home: RefObject<HTMLElement | null> = { current: null }
const actions = () => null
function Host({ src, withActions }: { src?: string; withActions?: boolean }) {
  const v = useImageViewer(src, home, withActions ? actions : undefined)
  open = v.open
  show = v.show
  failed = v.failed
  return <>{v.viewer}</>
}

const IMAGE: ViewerImage = { src: 'blob:a', alt: 'logo.png', isSvg: false }

beforeEach(() => {
  h.closing = false
  h.fail = false
  h.retried.mockClear()
})

describe('useImageViewer', () => {
  it('loads the viewer only once an image is opened, then closes it', async () => {
    render(<Host src="blob:a" />)
    expect(screen.queryByTestId('viewer')).toBeNull()
    expect(h.loaded).not.toHaveBeenCalled()
    act(() => open(IMAGE))
    const viewer = await screen.findByTestId('viewer')
    expect(h.loaded).toHaveBeenCalledTimes(1)
    expect(viewer).toHaveAttribute('data-alt', 'logo.png')
    expect(viewer).toHaveAttribute('data-stale', 'false')
    expect(h.returnFocus).toBe(home)
    act(() => h.onClose())
    expect(screen.queryByTestId('viewer')).toBeNull()
  })

  it('gives an image opened after a close a viewer of its own', async () => {
    render(<Host src="blob:a" />)
    act(() => open(IMAGE))
    const first = await screen.findByTestId('viewer')
    act(() => h.onClose())
    act(() => open({ ...IMAGE, alt: 'other.png' }))
    const second = await screen.findByTestId('viewer')
    expect(second).not.toBe(first)
    expect(second).toHaveAttribute('data-alt', 'other.png')
  })

  it('tells the viewer once the image shows another URL', async () => {
    const view = render(<Host src="blob:a" />)
    act(() => open(IMAGE))
    await screen.findByTestId('viewer')
    view.rerender(<Host src="blob:b" />)
    expect(screen.getByTestId('viewer')).toHaveAttribute('data-stale', 'true')
    expect(screen.getByTestId('viewer')).toHaveAttribute('data-src', 'blob:a')
  })

  it('opens nothing while the last viewer is still leaving the history', () => {
    h.closing = true
    render(<Host src="blob:a" />)
    act(() => open(IMAGE))
    expect(screen.queryByTestId('viewer')).toBeNull()
  })

  it('gives the viewer the actions for its bar', async () => {
    render(<Host src="blob:a" withActions />)
    act(() => open(IMAGE))
    await screen.findByTestId('viewer')
    expect(h.actions).toBe(actions)
  })

  it('closes when the viewer cannot be loaded, and loads it on the next open', async () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    h.fail = true
    render(<Host src="blob:a" />)
    expect(failed).toBe(false)
    act(() => open(IMAGE))
    await waitFor(() => expect(failed).toBe(true))
    expect(h.retried).toHaveBeenCalledTimes(1)
    expect(screen.queryByTestId('viewer')).toBeNull()
    expect(error).toHaveBeenCalledWith(
      'Could not load a lazy component',
      expect.any(Error),
    )
    h.fail = false
    act(() => open(IMAGE))
    expect(await screen.findByTestId('viewer')).toBeInTheDocument()
    expect(failed).toBe(false)
    error.mockRestore()
  })

  it('stops reporting the failure once the image shows another URL', async () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    h.fail = true
    const view = render(<Host src="blob:a" />)
    act(() => open(IMAGE))
    await waitFor(() => expect(failed).toBe(true))
    view.rerender(<Host src="blob:b" />)
    expect(failed).toBe(false)
    error.mockRestore()
  })

  it('swaps another image of the group into the open viewer, not a closed one', async () => {
    const nav = { index: 0, count: 2, label: '1 of 2', go: () => {} }
    function Group({ src }: { src: string }) {
      const v = useImageViewer(src, undefined, undefined, {
        nav,
        errorText: 'gone',
      })
      open = v.open
      show = v.show
      return <>{v.viewer}</>
    }
    const view = render(<Group src="blob:a" />)
    // Nothing open: nothing to swap
    act(() => show(IMAGE))
    expect(screen.queryByTestId('viewer')).toBeNull()
    act(() => open(IMAGE))
    const viewer = await screen.findByTestId('viewer')
    expect(h.nav).toBe(nav)
    expect(h.errorText).toBe('gone')
    act(() => {
      show({ ...IMAGE, src: 'blob:b' })
      view.rerender(<Group src="blob:b" />)
    })
    // The same viewer (no new history entry), on the new image
    expect(screen.getByTestId('viewer')).toBe(viewer)
    expect(viewer).toHaveAttribute('data-src', 'blob:b')
    expect(viewer).toHaveAttribute('data-stale', 'false')
    act(() => h.onClose())
    act(() => show({ ...IMAGE, src: 'blob:c' }))
    expect(screen.queryByTestId('viewer')).toBeNull()
  })
})
