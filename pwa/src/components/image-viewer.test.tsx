import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { viewerClosing } from '../hooks/use-history-close'
import { SETTLE_MS } from '../hooks/use-zoom-pan'
import ImageViewer, { STATUS_MS } from './image-viewer'

const SRC = 'data:image/svg+xml;charset=utf-8,%3Csvg%3E'

// The stage's size, read through clientWidth/clientHeight
const stageSize = { width: 400, height: 300 }

function show(over: Partial<Parameters<typeof ImageViewer>[0]> = {}) {
  const onClose = vi.fn()
  const opener = document.createElement('button')
  document.body.append(opener)
  opener.focus()
  const view = render(
    <ImageViewer
      isOpen
      src={SRC}
      alt="Mermaid diagram 1"
      width={800}
      height={300}
      isSvg
      onClose={onClose}
      {...over}
    />,
  )
  const img = screen.getByAltText('Mermaid diagram 1') as HTMLImageElement
  return { ...view, onClose, opener, img, dialog: screen.getByRole('dialog') }
}

const popped = () =>
  new Promise<void>((r) =>
    window.addEventListener('popstate', () => r(), { once: true }),
  )

beforeEach(() => {
  window.history.replaceState(null, '', '/#/s/main/0')
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(
    () => stageSize.width,
  )
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(
    () => stageSize.height,
  )
})
afterEach(async () => {
  vi.useRealTimers()
  // A viewer still open takes its entry off as it unmounts: wait for that
  // popstate, or it would land in the next test
  const pop = popped()
  cleanup()
  if (viewerClosing()) await pop
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

describe('ImageViewer', () => {
  it('opens as a modal named by the image, fitted', () => {
    const { dialog, img } = show()
    expect(HTMLDialogElement.prototype.showModal).toHaveBeenCalled()
    expect(dialog).toHaveAccessibleName('Mermaid diagram 1')
    // 800×300 in 400×300: half size, centred up and down; an SVG at rest is
    // drawn at that size, not scaled
    expect(img.style.width).toBe('400px')
    expect(img.style.height).toBe('150px')
    expect(img.style.transform).toBe('translate(0px, 75px)')
    expect(screen.getByText('100%')).toHaveAttribute('aria-live', 'polite')
  })

  it('puts its bar in the title bar when that is folded into the page', () => {
    show()
    const bar = screen.getByText('100%').closest('[data-titlebar]')
    expect(bar).toHaveClass(
      'wco:min-h-(--titlebar-height)',
      'wco:pl-[max(0.75rem,var(--titlebar-left))]',
      'wco:pr-(--titlebar-right)',
    )
    expect(bar).toContainElement(screen.getByRole('button', { name: 'Close' }))
  })

  it('fades out once closed, giving focus back at once', () => {
    const real = window.getComputedStyle
    vi.spyOn(window, 'getComputedStyle').mockImplementation((el) =>
      el instanceof HTMLDialogElement
        ? ({
            transitionDuration: '0.2s',
            transitionDelay: '0s',
          } as CSSStyleDeclaration)
        : real(el),
    )
    const { rerender, dialog, opener } = show()
    rerender(
      <ImageViewer
        isOpen={false}
        src={SRC}
        alt="Mermaid diagram 1"
        isSvg
        onClose={vi.fn()}
      />,
    )
    expect(dialog).toHaveAttribute('data-closing', 'true')
    expect(dialog).toHaveAttribute('inert')
    expect(dialog).toHaveClass('pointer-events-none', 'opacity-0')
    expect((dialog as HTMLDialogElement).close).toHaveBeenCalled()
    expect(document.activeElement).toBe(opener)
    act(() => {
      dialog.dispatchEvent(new Event('transitionend'))
    })
    expect(dialog).not.toBeInTheDocument()
  })

  it('zooms with the buttons and keys, and Fit goes back', () => {
    const { dialog } = show()
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }))
    expect(screen.getByText('125%')).toBeInTheDocument()
    fireEvent.keyDown(dialog, { key: '+' })
    expect(screen.getByText('156%')).toBeInTheDocument()
    fireEvent.keyDown(dialog, { key: '-' })
    fireEvent.keyDown(dialog, { key: '=' })
    expect(screen.getByText('156%')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Zoom out' }))
    expect(screen.getByText('125%')).toBeInTheDocument()
    fireEvent.keyDown(dialog, { key: '0' })
    expect(screen.getByText('100%')).toBeInTheDocument()
    fireEvent.keyDown(dialog, { key: '+' })
    fireEvent.click(screen.getByRole('button', { name: 'Fit' }))
    expect(screen.getByText('100%')).toBeInTheDocument()
  })

  it('leaves the browser’s own zoom keys (Ctrl/Cmd/Alt) alone', () => {
    const { dialog } = show()
    for (const mod of ['ctrlKey', 'metaKey', 'altKey']) {
      fireEvent.keyDown(dialog, { key: '0', [mod]: true })
      fireEvent.keyDown(dialog, { key: '+', [mod]: true })
    }
    expect(screen.getByText('100%')).toBeInTheDocument()
  })

  it('reads the zoom out only once a gesture ends', () => {
    vi.useFakeTimers()
    show()
    const stage = screen.getByTestId('viewer-stage')
    HTMLElement.prototype.setPointerCapture = vi.fn()
    expect(screen.getByText('100%')).toHaveAttribute('aria-busy', 'false')
    fireEvent.pointerDown(stage, { pointerId: 1, clientX: 10, clientY: 10 })
    expect(screen.getByText('100%')).toHaveAttribute('aria-busy', 'true')
  })

  it('leaves other keys to the dialog', () => {
    const { dialog } = show()
    const ev = new KeyboardEvent('keydown', {
      key: 'a',
      bubbles: true,
      cancelable: true,
    })
    dialog.dispatchEvent(ev)
    expect(ev.defaultPrevented).toBe(false)
  })

  it('scales an SVG while a gesture runs, then draws it at its new size', () => {
    vi.useFakeTimers()
    const { img } = show()
    const stage = screen.getByTestId('viewer-stage')
    HTMLElement.prototype.setPointerCapture = vi.fn()
    fireEvent.pointerDown(stage, { pointerId: 1, clientX: 10, clientY: 10 })
    expect(img.style.width).toBe('800px')
    expect(img.style.transform).toBe('translate(0px, 75px) scale(0.5)')
    fireEvent.pointerUp(stage, { pointerId: 1, clientX: 10, clientY: 10 })
    act(() => vi.advanceTimersByTime(SETTLE_MS))
    expect(img.style.width).toBe('400px')
  })

  it('always scales a bitmap', () => {
    const { img } = show({ isSvg: false })
    expect(img.style.width).toBe('800px')
    expect(img.style.transform).toBe('translate(0px, 75px) scale(0.5)')
  })

  it('reads the size of an image once it loads', () => {
    const { img } = show({ width: undefined, height: undefined, isSvg: false })
    expect(img.style.visibility).toBe('hidden')
    Object.defineProperty(img, 'naturalWidth', { value: 200 })
    Object.defineProperty(img, 'naturalHeight', { value: 100 })
    fireEvent.load(img)
    expect(img.style.visibility).toBe('')
    // Smaller than the stage: its own size, centred
    expect(img.style.transform).toBe('translate(100px, 100px) scale(1)')
    // A second load (the same URL) changes nothing
    fireEvent.load(img)
    expect(img.style.width).toBe('200px')
  })

  it('an SVG without a size of its own takes the stage’s', () => {
    const { img } = show({ width: undefined, height: undefined })
    fireEvent.load(img)
    expect(img.style.width).toBe('400px')
    expect(img.style.height).toBe('300px')
  })

  it('X goes back through the history, then closes and returns focus', async () => {
    const { onClose, opener, unmount } = show()
    expect(window.history.state?.termoteViewer).toEqual(expect.any(String))
    const pop = popped()
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onClose).not.toHaveBeenCalled()
    await pop
    expect(onClose).toHaveBeenCalledTimes(1)
    unmount()
    expect(document.activeElement).toBe(opener)
  })

  it('Escape (the dialog’s cancel) closes the same way', async () => {
    const { onClose, dialog } = show()
    const pop = popped()
    const cancel = new Event('cancel', { cancelable: true })
    dialog.dispatchEvent(cancel)
    expect(cancel.defaultPrevented).toBe(true)
    await pop
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('closes through the history once its URL is stale', async () => {
    const { onClose, rerender } = show()
    const pop = popped()
    rerender(
      <ImageViewer
        isOpen
        src={SRC}
        alt="Mermaid diagram 1"
        width={800}
        height={300}
        isSvg
        stale
        onClose={onClose}
      />,
    )
    await pop
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('returns focus to returnFocus when its opener is gone', () => {
    const home = document.createElement('div')
    home.tabIndex = -1
    document.body.append(home)
    const { opener, unmount } = show({ returnFocus: { current: home } })
    opener.remove()
    unmount()
    expect(document.activeElement).toBe(home)
    home.remove()
  })

  it('Back closes it', async () => {
    const { onClose } = show()
    const pop = popped()
    window.history.back()
    await pop
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})

describe('ImageViewer: actions and messages', () => {
  // The say the actions were given, kept for the test to call
  let say: (message: string) => void = () => {}
  const withActions = () =>
    show({
      actions: (s) => {
        say = s
        return <button type="button">Save</button>
      },
    })
  const message = () => screen.getByRole('status')

  it('has no bottom bar without actions, and keeps the safe area on the stage', () => {
    show()
    expect(screen.queryByRole('status')).toBeNull()
    expect(screen.getByTestId('viewer-stage')).toHaveClass('pb-safe')
  })

  it('puts its actions in a bottom bar after the stage, the top bar unchanged', () => {
    withActions()
    const save = screen.getByRole('button', { name: 'Save' })
    const close = screen.getByRole('button', { name: 'Close' })
    const stage = screen.getByTestId('viewer-stage')
    expect(
      stage.compareDocumentPosition(save) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(
      close.compareDocumentPosition(stage) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(stage).not.toHaveClass('pb-safe')
  })

  it('shows a message in the bottom bar for STATUS_MS, the title staying', () => {
    vi.useFakeTimers()
    const { dialog } = withActions()
    act(() => say('Diagram copied'))
    expect(message()).toHaveTextContent('Diagram copied')
    expect(
      within(dialog).getByText('Mermaid diagram 1', { selector: 'span' }),
    ).toBeVisible()
    act(() => vi.advanceTimersByTime(STATUS_MS - 1))
    expect(message()).toHaveTextContent('Diagram copied')
    act(() => vi.advanceTimersByTime(1))
    expect(message()).toBeEmptyDOMElement()
  })

  it('a new message replaces the one shown and starts its own STATUS_MS', () => {
    vi.useFakeTimers()
    withActions()
    act(() => say('Could not share the diagram'))
    act(() => vi.advanceTimersByTime(STATUS_MS - 1000))
    act(() => say('Diagram copied'))
    act(() => vi.advanceTimersByTime(STATUS_MS - 1))
    expect(message()).toHaveTextContent('Diagram copied')
    act(() => vi.advanceTimersByTime(1))
    expect(message()).toBeEmptyDOMElement()
  })

  it('drops a pending message timer when the viewer closes', async () => {
    const { unmount } = withActions()
    const starts = vi.spyOn(window, 'setTimeout')
    const stops = vi.spyOn(window, 'clearTimeout')
    act(() => say('Diagram copied'))
    const at = starts.mock.calls.findIndex(([, ms]) => ms === STATUS_MS)
    expect(at).toBeGreaterThanOrEqual(0)
    unmount()
    expect(stops).toHaveBeenCalledWith(starts.mock.results[at].value)
  })

  it('goes through its group with the buttons and the arrow keys', () => {
    const go = vi.fn()
    const nav = { index: 0, count: 3, label: 'Image 1 of 3', go }
    const { dialog, rerender } = show({ nav })
    expect(screen.getByText('Image 1 of 3')).toBeInTheDocument()
    // The first has none before it
    expect(
      screen.getByRole('button', { name: 'Previous image' }),
    ).toBeDisabled()
    fireEvent.keyDown(dialog, { key: 'ArrowLeft' })
    expect(go).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Next image' }))
    expect(go).toHaveBeenLastCalledWith(1)
    fireEvent.keyDown(dialog, { key: 'ArrowRight' })
    expect(go).toHaveBeenCalledTimes(2)
    // The last has none after it
    rerender(
      <ImageViewer
        isOpen
        src={SRC}
        alt="Mermaid diagram 1"
        isSvg
        onClose={() => {}}
        nav={{ ...nav, index: 2, label: 'Image 3 of 3' }}
      />,
    )
    expect(screen.getByRole('button', { name: 'Next image' })).toBeDisabled()
    fireEvent.keyDown(dialog, { key: 'ArrowRight' })
    expect(go).toHaveBeenCalledTimes(2)
    fireEvent.click(screen.getByRole('button', { name: 'Previous image' }))
    expect(go).toHaveBeenLastCalledWith(1)
    // Ctrl with an arrow is not the viewer's
    fireEvent.keyDown(dialog, { key: 'ArrowLeft', ctrlKey: true })
    expect(go).toHaveBeenCalledTimes(3)
  })

  it('has no way through a group of one', () => {
    show({ nav: { index: 0, count: 1, label: 'Image 1 of 1', go: vi.fn() } })
    expect(screen.queryByRole('button', { name: 'Next image' })).toBeNull()
    expect(screen.queryByText('Image 1 of 1')).toBeNull()
  })

  it('fits another image of the group once it loads', () => {
    const props = {
      isOpen: true,
      alt: 'Mermaid diagram 1',
      isSvg: false,
      onClose: () => {},
    }
    const { rerender, img } = show({
      ...props,
      width: undefined,
      height: undefined,
    })
    Object.defineProperty(img, 'naturalWidth', { value: 200 })
    Object.defineProperty(img, 'naturalHeight', { value: 100 })
    fireEvent.load(img)
    expect(img.style.width).toBe('200px')
    rerender(<ImageViewer {...props} src="blob:other" />)
    const next = screen.getByAltText('Mermaid diagram 1') as HTMLImageElement
    expect(next).not.toBe(img)
    // Not shown at the last one's size while it loads
    expect(next.style.visibility).toBe('hidden')
    Object.defineProperty(next, 'naturalWidth', { value: 800 })
    Object.defineProperty(next, 'naturalHeight', { value: 300 })
    fireEvent.load(next)
    expect(next.style.width).toBe('800px')
    expect(next.style.transform).toBe('translate(0px, 75px) scale(0.5)')
  })

  it('says so in place of an image that does not load, the next one loading', () => {
    const props = {
      isOpen: true,
      alt: 'Mermaid diagram 1',
      isSvg: false,
      onClose: () => {},
    }
    const { rerender, img } = show({
      ...props,
      errorText: 'Gone from the transcript',
    })
    fireEvent.error(img)
    expect(screen.getByText('Gone from the transcript')).toBeInTheDocument()
    expect(screen.queryByAltText('Mermaid diagram 1')).toBeNull()
    rerender(<ImageViewer {...props} src="blob:other" />)
    expect(screen.getByAltText('Mermaid diagram 1')).toBeInTheDocument()
    rerender(<ImageViewer {...props} src={SRC} />)
    // Without errorText, the files' own sentence
    expect(screen.getByText('Could not load the image')).toBeInTheDocument()
  })

  it('shows nothing while the caller reads the image, then it or why not', () => {
    const props = {
      isOpen: true,
      alt: 'Image',
      isSvg: false,
      errorText: 'Gone from the transcript',
      onClose: () => {},
    }
    const { rerender } = render(<ImageViewer {...props} src="" />)
    expect(screen.getByRole('dialog', { hidden: true })).toBeInTheDocument()
    expect(screen.queryByAltText('Image')).toBeNull()
    expect(screen.queryByText('Gone from the transcript')).toBeNull()
    rerender(<ImageViewer {...props} src="" failed />)
    expect(screen.getByText('Gone from the transcript')).toBeInTheDocument()
    rerender(<ImageViewer {...props} src="blob:read" />)
    expect(screen.getByAltText('Image')).toHaveAttribute('src', 'blob:read')
  })

  it('takes focus on the dialog, not its first button, so a key shows no ring there', () => {
    const { dialog } = show()
    expect(document.activeElement).toBe(dialog)
    fireEvent.keyDown(dialog, { key: '+' })
    expect(document.activeElement).toBe(dialog)
  })

  it('keeps focus on the dialog through a press on a nav button and at either end', () => {
    const go = vi.fn()
    const nav = { index: 1, count: 3, label: 'Image 2 of 3', go }
    const { dialog } = show({ nav })
    const next = screen.getByRole('button', { name: 'Next image' })
    // A mouse press does not move focus to the button
    expect(fireEvent.mouseDown(next)).toBe(false)
    // A keyboard user on the button reaching the end, which disables it
    next.focus()
    fireEvent.click(next)
    expect(go).toHaveBeenLastCalledWith(2)
    expect(document.activeElement).toBe(dialog)
    const previous = screen.getByRole('button', { name: 'Previous image' })
    expect(fireEvent.mouseDown(previous)).toBe(false)
    previous.focus()
    fireEvent.click(previous)
    expect(go).toHaveBeenLastCalledWith(0)
    expect(document.activeElement).toBe(dialog)
  })

  it('leaves focus where it is on a step that is not an end', () => {
    const go = vi.fn()
    show({ nav: { index: 0, count: 4, label: 'Image 1 of 4', go } })
    const next = screen.getByRole('button', { name: 'Next image' })
    next.focus()
    fireEvent.click(next)
    expect(go).toHaveBeenLastCalledWith(1)
    expect(document.activeElement).toBe(next)
  })
})
