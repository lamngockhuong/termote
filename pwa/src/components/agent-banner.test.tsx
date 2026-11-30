import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type AgentBannerNotice, showAgentBanner } from '../utils/agent-banner'
import {
  AgentBanner,
  BANNER_ENTER_MS,
  BANNER_EXIT_MS,
  BANNER_FADE_MS,
  BANNER_HOLD_MS,
  BANNER_QUEUE_MAX,
  BANNER_QUEUED_HOLD_MS,
} from './agent-banner'
import { Toast } from './toast'

let seq = 0
// A notice for a pane no other case showed (the channel drops a repeat
// within its dedupe window)
function notice(more: Partial<AgentBannerNotice> = {}): AgentBannerNotice {
  seq++
  return {
    kind: 'blocked',
    pane: `p${seq}`,
    title: 'Agent needs you',
    detail: `claude · main / tab-${seq}`,
    agent: 'claude',
    link: `#/s/g/t/p${seq}`,
    ...more,
  }
}

function reduceMotion(on: boolean) {
  vi.stubGlobal(
    'matchMedia',
    vi.fn((q: string) => ({
      matches: on && q.includes('reduced-motion'),
      addEventListener: () => {},
      removeEventListener: () => {},
    })),
  )
}

const banner = () => screen.queryByTestId('agent-banner')
// jsdom takes a popover that its stub never opened as hidden
const card = () =>
  screen.getByRole('button', { name: /^Open the pane: /, hidden: true })

describe('AgentBanner', () => {
  let show: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.useFakeTimers()
    reduceMotion(false)
    show = vi.fn()
    Object.defineProperty(HTMLElement.prototype, 'showPopover', {
      configurable: true,
      value: show,
    })
  })

  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    delete (HTMLElement.prototype as Partial<HTMLElement>).showPopover
    document.documentElement.style.removeProperty('--agent-banner-space')
  })

  function setup() {
    const onOpen = vi.fn()
    render(<AgentBanner onOpen={onOpen} />)
    return { onOpen }
  }

  // Shows n and runs the timers by ms
  const tell = (n: AgentBannerNotice) => {
    let shown = false
    act(() => {
      shown = showAgentBanner(n)
    })
    return shown
  }
  // Each phase's timer starts once the last one's change rendered: one
  // step per phase.
  const pass = (...steps: number[]) => {
    for (const ms of steps) act(() => vi.advanceTimersByTime(ms))
  }

  it('shows a notice in the top layer, then leaves by itself', () => {
    setup()
    const n = notice({ machineName: 'pi' })
    expect(tell(n)).toBe(true)
    expect(banner()).toHaveAttribute('popover', 'manual')
    expect(banner()).toHaveAttribute('data-phase', 'enter')
    expect(show).toHaveBeenCalledTimes(1)
    expect(card()).toHaveAccessibleName(
      `Open the pane: Agent needs you, ${n.detail} · pi`,
    )
    expect(screen.getByRole('status', { hidden: true })).toHaveTextContent(
      'Agent needs you',
    )
    pass(BANNER_ENTER_MS)
    expect(banner()).toHaveAttribute('data-phase', 'shown')
    pass(BANNER_HOLD_MS)
    expect(banner()).toHaveAttribute('data-phase', 'exit')
    pass(BANNER_EXIT_MS)
    expect(banner()).toBeNull()
  })

  it('cannot show without the Popover API', () => {
    delete (HTMLElement.prototype as Partial<HTMLElement>).showPopover
    setup()
    expect(tell(notice())).toBe(false)
    expect(banner()).toBeNull()
  })

  it('opens the pane on a tap', () => {
    const { onOpen } = setup()
    const n = notice()
    tell(n)
    fireEvent.click(card())
    expect(onOpen).toHaveBeenCalledWith(n)
    expect(banner()).toHaveAttribute('data-exit', 'fast')
    pass(BANNER_FADE_MS)
    expect(banner()).toBeNull()
  })

  it('closes on the close button', () => {
    const { onOpen } = setup()
    tell(notice())
    fireEvent.click(
      screen.getByRole('button', { name: 'Dismiss', hidden: true }),
    )
    expect(banner()).toHaveAttribute('data-phase', 'exit')
    pass(BANNER_EXIT_MS)
    expect(banner()).toBeNull()
    expect(onOpen).not.toHaveBeenCalled()
  })

  it('closes on a swipe up; a drag is no tap', () => {
    const { onOpen } = setup()
    tell(notice())
    const c = card()
    fireEvent.pointerDown(c, {
      pointerId: 1,
      button: 0,
      clientX: 0,
      clientY: 0,
    })
    fireEvent.pointerMove(c, { pointerId: 1, clientX: 0, clientY: -60 })
    fireEvent.pointerUp(c, { pointerId: 1, clientX: 0, clientY: -60 })
    fireEvent.click(c)
    expect(onOpen).not.toHaveBeenCalled()
    expect(banner()).toHaveAttribute('data-exit', 'fast')
    pass(BANNER_FADE_MS)
    expect(banner()).toBeNull()
  })

  it('springs back from a short or sideways drag, and stays while held', () => {
    setup()
    tell(notice())
    pass(BANNER_ENTER_MS)
    const c = card()
    fireEvent.pointerDown(c, {
      pointerId: 1,
      button: 0,
      clientX: 0,
      clientY: 0,
    })
    // Held: its time waits for the finger
    pass(BANNER_HOLD_MS * 2)
    expect(banner()).toHaveAttribute('data-phase', 'shown')
    // Sideways does not count: up only
    fireEvent.pointerMove(c, { pointerId: 1, clientX: 90, clientY: -10 })
    fireEvent.pointerUp(c, { pointerId: 1, clientX: 90, clientY: -10 })
    expect(banner()).toHaveAttribute('data-phase', 'shown')
    // Let go: its time starts again
    pass(BANNER_HOLD_MS)
    expect(banner()).toHaveAttribute('data-phase', 'exit')
  })

  it('shows alerts that come while one shows in turn, none lost', () => {
    setup()
    const [first, second, third] = [notice(), notice(), notice()]
    tell(first)
    pass(BANNER_ENTER_MS)
    expect(tell(second)).toBe(true)
    expect(tell(third)).toBe(true)
    // Others wait: the one showing stays a shorter while
    expect(banner()).toHaveAttribute('data-phase', 'shown')
    pass(BANNER_QUEUED_HOLD_MS)
    expect(banner()).toHaveAttribute('data-phase', 'exit')
    expect(card()).toHaveAccessibleName(new RegExp(first.detail))
    pass(BANNER_EXIT_MS)
    expect(card()).toHaveAccessibleName(new RegExp(second.detail))
    pass(BANNER_ENTER_MS, BANNER_QUEUED_HOLD_MS, BANNER_EXIT_MS)
    expect(card()).toHaveAccessibleName(new RegExp(third.detail))
    // The last one alone again: its full time
    pass(BANNER_ENTER_MS, BANNER_QUEUED_HOLD_MS)
    expect(banner()).toHaveAttribute('data-phase', 'shown')
    pass(BANNER_HOLD_MS - BANNER_QUEUED_HOLD_MS, BANNER_EXIT_MS)
    expect(banner()).toBeNull()
  })

  it('refuses an alert past the queue, so its caller notifies', () => {
    setup()
    tell(notice())
    for (let i = 0; i < BANNER_QUEUE_MAX; i++) expect(tell(notice())).toBe(true)
    expect(tell(notice())).toBe(false)
  })

  it('only fades with reduced motion', () => {
    reduceMotion(true)
    setup()
    tell(notice())
    pass(BANNER_FADE_MS)
    expect(banner()).toHaveAttribute('data-phase', 'shown')
    pass(BANNER_HOLD_MS)
    pass(BANNER_FADE_MS)
    expect(banner()).toBeNull()
  })

  it('goes inside an open modal dialog, which leaves the rest inert', async () => {
    setup()
    const dialog = document.createElement('dialog')
    document.body.append(dialog)
    // jsdom has no modal dialogs: as in a browser without :modal, the
    // query throws and an open dialog is taken as the modal one
    const all = document.querySelectorAll.bind(document)
    vi.spyOn(document, 'querySelectorAll').mockImplementation(((
      sel: string,
    ) => {
      if (sel === 'dialog:modal') throw new SyntaxError('unknown pseudo-class')
      return all(sel)
    }) as never)
    dialog.setAttribute('open', '')
    try {
      tell(notice())
      expect(dialog.contains(banner())).toBe(true)
      expect(show).toHaveBeenCalledTimes(1)
      // Closed: back on the page, shown again there
      await act(async () => dialog.removeAttribute('open'))
      expect(dialog.contains(banner())).toBe(false)
      expect(document.body.contains(banner())).toBe(true)
      expect(show).toHaveBeenCalledTimes(2)
      // Another opens while it shows: it moves in
      await act(async () => dialog.setAttribute('open', ''))
      expect(dialog.contains(banner())).toBe(true)
      // One added already open (no attribute change) is found within a frame
      await act(async () => dialog.removeAttribute('open'))
      const added = document.createElement('dialog')
      added.setAttribute('open', '')
      await act(async () => document.body.append(added))
      expect(added.contains(banner())).toBe(false)
      await act(async () => vi.advanceTimersByTime(20))
      expect(added.contains(banner())).toBe(true)
      added.remove()
    } finally {
      dialog.remove()
    }
  })

  it('names an agent without a logo by its initial', () => {
    setup()
    tell(notice({ agent: 'aider' }))
    expect(banner()?.querySelector('[data-agent-logo]')).toBeNull()
    expect(card()).toHaveTextContent(/^AAgent needs you/)
    cleanup()
    setup()
    // No agent at all: the title's
    tell(notice({ agent: undefined, title: 'needs you' }))
    expect(card()).toHaveTextContent(/^Nneeds you/)
  })

  it('never shows again a popover open already', () => {
    const matches = HTMLElement.prototype.matches
    vi.spyOn(HTMLElement.prototype, 'matches').mockImplementation(function (
      this: HTMLElement,
      sel: string,
    ) {
      return sel === ':popover-open' || matches.call(this, sel)
    })
    setup()
    tell(notice())
    expect(banner()).not.toBeNull()
    expect(show).not.toHaveBeenCalled()
  })

  it('leaves once, however often it is closed', () => {
    setup()
    tell(notice())
    const close = screen.getByRole('button', { name: 'Dismiss', hidden: true })
    fireEvent.click(close)
    fireEvent.click(close)
    pass(BANNER_EXIT_MS)
    expect(banner()).toBeNull()
  })

  it('sits below the header and keeps a toast below it', () => {
    const header = document.createElement('header')
    header.setAttribute('data-titlebar', '')
    document.body.append(header)
    // A header that is hidden (the other layout's) counts for nothing
    const hidden = document.createElement('header')
    hidden.setAttribute('data-titlebar', '')
    document.body.append(hidden)
    vi.spyOn(hidden, 'getBoundingClientRect').mockReturnValue({
      bottom: 300,
      height: 0,
    } as DOMRect)
    vi.spyOn(header, 'getBoundingClientRect').mockReturnValue({
      bottom: 60,
      height: 60,
    } as DOMRect)
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(52)
    try {
      setup()
      render(<Toast message="Saved" onClose={vi.fn()} />)
      tell(notice())
      expect(banner()?.style.top).toBe('72px')
      expect(
        document.documentElement.style.getPropertyValue('--agent-banner-space'),
      ).toBe('64px')
      // The toast's row moves down by it
      expect(
        screen.getByText('Saved').closest('div[role]')?.parentElement
          ?.className,
      ).toContain('var(--agent-banner-space,0px)')
      pass(BANNER_ENTER_MS, BANNER_HOLD_MS, BANNER_EXIT_MS)
      expect(
        document.documentElement.style.getPropertyValue('--agent-banner-space'),
      ).toBe('')
    } finally {
      header.remove()
      hidden.remove()
    }
  })
})
