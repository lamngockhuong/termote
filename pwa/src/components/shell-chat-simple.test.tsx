import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ViewProps } from '../app-views'
import { signedOut } from '../utils/files-persist'
import {
  clearShellRuns,
  recordSentCommand,
  resetShellRunsForTest,
  shellRuns,
} from '../utils/shell-chat'
import { MAX_KEYS_BYTES } from './shell-chat'
import {
  runSimpleCommand,
  SIMPLE_TEXT_LINES,
  SimpleShellChat,
} from './shell-chat-simple'

const mockText = vi.fn()
const mockKeys = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPaneText: (...a: unknown[]) => mockText(...a),
  typeKeys: (...a: unknown[]) => mockKeys(...a),
}))

const mockCopy = vi.fn(async (_text: string) => 'ok' as const)
vi.mock('../utils/copy-text', () => ({
  copyText: (text: string) => mockCopy(text),
}))

const PANE = 'w1:p1'
const showView = vi.fn()

function show() {
  return render(
    <SimpleShellChat
      {...({ showView } as unknown as ViewProps)}
      paneId={PANE}
      composer={<p>composer</p>}
    />,
  )
}

// Lets the timers and the reads they start run
async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}

let visibility: DocumentVisibilityState = 'visible'
beforeEach(() => {
  vi.useFakeTimers()
  sessionStorage.clear()
  resetShellRunsForTest()
  mockText.mockReset()
  mockKeys.mockReset()
  visibility = 'visible'
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(
    () => visibility,
  )
})
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('runSimpleCommand', () => {
  it('reads the pane, then types the command with its Enter and keeps it', async () => {
    mockText.mockResolvedValue({ text: 'me@box:~$' })
    mockKeys.mockResolvedValue('typed')
    expect(await runSimpleCommand(PANE, 'ls -la')).toBeNull()
    expect(mockText).toHaveBeenCalledWith(
      PANE,
      SIMPLE_TEXT_LINES,
      expect.any(AbortSignal),
    )
    expect(mockKeys).toHaveBeenCalledWith(
      PANE,
      'ls -la\r',
      expect.any(AbortSignal),
    )
    expect(shellRuns(PANE).map((r) => [r.command, r.done])).toEqual([
      ['ls -la', true],
    ])
  })

  it.each([
    ['echo a\necho b', 'multiline'],
    ['echo a\recho b', 'multiline'],
    ['x'.repeat(MAX_KEYS_BYTES), 'tooLong'],
  ])('refuses %j before reading anything: %s', async (command, refusal) => {
    expect(await runSimpleCommand(PANE, command)).toBe(refusal)
    expect(mockText).not.toHaveBeenCalled()
    expect(mockKeys).not.toHaveBeenCalled()
  })

  it('types nothing at a password prompt', async () => {
    mockText.mockResolvedValue({ text: '$ sudo true\n[sudo] password for me:' })
    expect(await runSimpleCommand(PANE, 'ls')).toBe('secret')
    expect(mockKeys).not.toHaveBeenCalled()
  })

  it('types nothing when the pane cannot be read', async () => {
    mockText.mockRejectedValue(new Error('down'))
    expect(await runSimpleCommand(PANE, 'ls')).toBe('failed')
    expect(mockKeys).not.toHaveBeenCalled()
  })

  it.each([
    ['refused', 'failed'],
    ['unknown', 'unknown'],
  ])(
    'answers a keys outcome %s as %s, keeping nothing',
    async (outcome, refusal) => {
      mockText.mockResolvedValue({ text: '$' })
      mockKeys.mockResolvedValue(outcome)
      expect(await runSimpleCommand(PANE, 'ls')).toBe(refusal)
      expect(shellRuns(PANE)).toEqual([])
    },
  )

  it('calls typed once the command is in the pane, before keeping it', async () => {
    mockText.mockResolvedValue({ text: '$' })
    mockKeys.mockResolvedValue('typed')
    const order: string[] = []
    const typed = vi.fn(() => order.push(`typed:${shellRuns(PANE).length}`))
    expect(await runSimpleCommand(PANE, 'ls', typed)).toBeNull()
    expect(order).toEqual(['typed:0'])
    expect(shellRuns(PANE)).toHaveLength(1)
  })

  it('keeps no command whose typing Clear overtook, and keeps the next', async () => {
    recordSentCommand(PANE, 'pwd')
    mockText.mockResolvedValue({ text: '$' })
    let typed: (o: string) => void = () => {}
    mockKeys.mockReturnValueOnce(
      new Promise((resolve) => {
        typed = resolve
      }),
    )
    const run = runSimpleCommand(PANE, 'ls')
    await vi.waitFor(() => expect(mockKeys).toHaveBeenCalled())
    clearShellRuns(PANE)
    typed('typed')
    expect(await run).toBeNull()
    expect(shellRuns(PANE)).toEqual([])
    // A command sent after Clear is kept
    mockKeys.mockResolvedValue('typed')
    expect(await runSimpleCommand(PANE, 'date')).toBeNull()
    expect(shellRuns(PANE).map((r) => r.command)).toEqual(['date'])
  })

  it('keeps no command typed while a sign-out cleared the device', async () => {
    mockText.mockResolvedValue({ text: '$' })
    let typed: (o: string) => void = () => {}
    mockKeys.mockReturnValue(
      new Promise((resolve) => {
        typed = resolve
      }),
    )
    const run = runSimpleCommand(PANE, 'ls')
    await vi.waitFor(() => expect(mockKeys).toHaveBeenCalled())
    signedOut(true)
    typed('typed')
    expect(await run).toBeNull()
    expect(shellRuns(PANE)).toEqual([])
  })
})

describe('SimpleShellChat', () => {
  it('shows the pane text, read again every second, with the composer', async () => {
    recordSentCommand(PANE, 'ls')
    mockText.mockResolvedValue({ text: '$ ls\na b\n$  \n\n' })
    show()
    expect(screen.getByText('Reading the terminal…')).toBeTruthy()
    expect(screen.getByText('composer')).toBeTruthy()
    // At once after a command: a moment for its echo
    await advance(300)
    expect(document.querySelector('[data-shell-text]')?.textContent).toBe(
      '$ ls\na b\n$',
    )
    expect(mockText).toHaveBeenCalledTimes(1)
    await advance(1000)
    expect(mockText).toHaveBeenCalledTimes(2)
  })

  it('reads at once when no command was sent from here', async () => {
    mockText.mockResolvedValue({ text: 'out' })
    show()
    await advance(0)
    expect(screen.getByText('out')).toBeTruthy()
  })

  it('keeps the text shown when a read fails, and tries again', async () => {
    mockText.mockResolvedValueOnce({ text: 'first' })
    show()
    await advance(0)
    mockText.mockRejectedValueOnce(new Error('down'))
    await advance(1000)
    expect(screen.getByText('first')).toBeTruthy()
    mockText.mockResolvedValueOnce({ text: 'second' })
    await advance(1000)
    expect(screen.getByText('second')).toBeTruthy()
  })

  it('reads nothing while the page is hidden', async () => {
    visibility = 'hidden'
    mockText.mockResolvedValue({ text: 'out' })
    show()
    await advance(3000)
    expect(mockText).not.toHaveBeenCalled()
    visibility = 'visible'
    await advance(1000)
    expect(mockText).toHaveBeenCalledTimes(1)
  })

  it('stops reading once gone, the read on its way given up', async () => {
    let answer: (v: unknown) => void = () => {}
    let signal: AbortSignal | undefined
    mockText.mockImplementation((_p: string, _n: number, s: AbortSignal) => {
      signal = s
      return new Promise((resolve) => {
        answer = resolve
      })
    })
    const view = show()
    await advance(0)
    view.unmount()
    expect(signal?.aborted).toBe(true)
    answer({ text: 'late' })
    await advance(5000)
    expect(mockText).toHaveBeenCalledTimes(1)
  })

  it('gives up a read that fails once gone', async () => {
    let fail: (e: unknown) => void = () => {}
    mockText.mockImplementation(
      () =>
        new Promise((_resolve, reject) => {
          fail = reject
        }),
    )
    const view = show()
    await advance(0)
    view.unmount()
    fail(new Error('aborted'))
    await advance(5000)
    expect(mockText).toHaveBeenCalledTimes(1)
  })

  it('follows the end of the text unless scrolled up', async () => {
    mockText.mockResolvedValue({ text: 'one' })
    show()
    await advance(0)
    const box = document.querySelector('[data-shell-scroll]') as HTMLElement
    Object.defineProperty(box, 'scrollHeight', {
      value: 500,
      configurable: true,
    })
    Object.defineProperty(box, 'clientHeight', {
      value: 100,
      configurable: true,
    })
    // Scrolled up: the next text leaves it there
    box.scrollTop = 10
    fireEvent.scroll(box)
    mockText.mockResolvedValue({ text: 'two' })
    await advance(1000)
    expect(box.scrollTop).toBe(10)
    // Back at its end: followed again
    box.scrollTop = 400
    fireEvent.scroll(box)
    mockText.mockResolvedValue({ text: 'three' })
    await advance(1000)
    expect(box.scrollTop).toBe(500)
  })

  it('stays at the end when the text wraps onto more lines, unless scrolled up', async () => {
    let resized: () => void = () => {}
    const observed: Element[] = []
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          resized = cb
        }
        observe(el: Element) {
          observed.push(el)
        }
        disconnect = disconnect
      },
    )
    try {
      mockText.mockResolvedValue({ text: 'one' })
      const view = show()
      await advance(0)
      const box = document.querySelector('[data-shell-scroll]') as HTMLElement
      // The text, not only the view: its height changes as it wraps
      expect(observed).toContain(document.querySelector('[data-shell-text]'))
      let height = 500
      Object.defineProperty(box, 'scrollHeight', {
        get: () => height,
        configurable: true,
      })
      Object.defineProperty(box, 'clientHeight', {
        value: 100,
        configurable: true,
      })
      box.scrollTop = 400
      fireEvent.scroll(box)
      // Narrower: the same text on more lines
      height = 700
      resized()
      expect(box.scrollTop).toBe(700)
      // Scrolled up: left where it is
      box.scrollTop = 10
      fireEvent.scroll(box)
      height = 900
      resized()
      expect(box.scrollTop).toBe(10)
      view.unmount()
      expect(disconnect).toHaveBeenCalled()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('wraps the text in the chat column the settings name', async () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWidth: 'narrow' }),
    )
    try {
      mockText.mockResolvedValue({ text: 'out' })
      show()
      await advance(0)
      const text = document.querySelector('[data-shell-text]')
      expect(text).toHaveClass(
        'whitespace-pre-wrap',
        'mx-auto',
        'w-full',
        'max-w-[640px]',
      )
      // The view scrolls at its edge, wider than the column, the
      // scrollbar's room on both sides keeping the column centered
      const view = screen.getByRole('region', { name: 'Terminal' })
      expect(view).not.toHaveClass('max-w-[640px]')
      expect(view).toHaveClass('[scrollbar-gutter:stable_both-edges]')
      // The composer under it fills the same column
      expect(document.querySelector('[data-shell-composer]')).toHaveClass(
        'mx-auto',
        'w-full',
        'max-w-[640px]',
      )
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  it('wraps the text at the whole width at full', async () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWidth: 'full' }),
    )
    try {
      mockText.mockResolvedValue({ text: 'out' })
      show()
      await advance(0)
      const text = document.querySelector('[data-shell-text]')
      expect(text).toHaveClass('whitespace-pre-wrap')
      expect(text).not.toHaveClass('mx-auto')
      expect(screen.getByRole('region', { name: 'Terminal' })).not.toHaveClass(
        '[scrollbar-gutter:stable_both-edges]',
      )
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  it('copies the text it shows', async () => {
    mockText.mockResolvedValue({ text: '$ ls\na b\n' })
    show()
    await advance(0)
    await act(async () => {
      fireEvent.click(
        screen.getByRole('button', { name: 'Copy the terminal text' }),
      )
    })
    expect(mockCopy).toHaveBeenCalledWith('$ ls\na b')
  })

  it('forgets the commands on Clear, and opens the terminal', async () => {
    recordSentCommand(PANE, 'ls')
    mockText.mockResolvedValue({ text: '$' })
    show()
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(shellRuns(PANE)).toEqual([])
    fireEvent.click(screen.getByRole('button', { name: 'Open terminal' }))
    expect(showView).toHaveBeenCalled()
  })
})
