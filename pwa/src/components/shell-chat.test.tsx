import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ViewProps } from '../app-views'
import type { KeysOutcome } from '../hooks/use-mux-api'
import { signedOut } from '../utils/files-persist'
import {
  addShellRun,
  rememberPrompt,
  resetShellRunsForTest,
  shellRuns,
  updateShellRun,
} from '../utils/shell-chat'
import { MAX_KEYS_BYTES, runShellCommand, ShellChat } from './shell-chat'

// Where a test's commands were typed: at a bare $ prompt, the text's start
const AT = { prompt: '$', before: [] as string[] }
// The cursor at the end of the pane's last line
const END = { col: 0, row: 0, atEnd: true }

const mockText = vi.fn()
const mockKeys = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPaneText: (...a: unknown[]) => mockText(...a),
  typeKeys: (...a: unknown[]) => mockKeys(...a),
}))

const PANE = '%1'
// The pane's text with the cursor at the end of its last line (the server
// reads it, tmux only)
const atEnd = (text: string) => ({
  text,
  cursor: { col: 0, row: 0, atEnd: true },
})
const showView = vi.fn()

function show(
  idle: boolean,
  type = vi.fn(async (): Promise<KeysOutcome> => 'typed'),
) {
  render(
    <ShellChat
      {...({ showView } as unknown as ViewProps)}
      paneId={PANE}
      idle={idle}
      type={type}
      composer={<p>composer</p>}
    />,
  )
  return type
}

beforeEach(() => {
  vi.useFakeTimers()
  sessionStorage.clear()
  resetShellRunsForTest()
  mockText.mockReset()
  mockKeys.mockReset()
})
afterEach(() => vi.useRealTimers())

describe('runShellCommand', () => {
  it('types the command with Enter into the pane itself, at a prompt confirmed empty, and keeps it as a run', async () => {
    rememberPrompt(PANE, 'me@box:~$')
    mockText.mockResolvedValue(atEnd('old\nme@box:~$\n\n'))
    mockKeys.mockResolvedValue('typed')
    await expect(runShellCommand(PANE, 'ls')).resolves.toBeNull()
    // Both requests are bounded, so the composer never waits for ever
    // As many lines as the output's reads, so line numbers match
    expect(mockText).toHaveBeenCalledWith(PANE, 1000, expect.any(AbortSignal))
    expect(mockKeys).toHaveBeenCalledWith(PANE, 'ls\r', expect.any(AbortSignal))
    expect(shellRuns(PANE).map((r) => r.command)).toEqual(['ls'])
  })

  it('refuses a command longer than the keys route takes, Enter included', async () => {
    rememberPrompt(PANE, '$')
    mockText.mockResolvedValue(atEnd('$'))
    mockKeys.mockResolvedValue('typed')
    await expect(
      runShellCommand(PANE, 'x'.repeat(MAX_KEYS_BYTES)),
    ).resolves.toBe('tooLong')
    // Bytes, not characters: 2048 two-byte letters and Enter
    await expect(runShellCommand(PANE, 'é'.repeat(2048))).resolves.toBe(
      'tooLong',
    )
    expect(mockText).not.toHaveBeenCalled()
    await expect(
      runShellCommand(PANE, 'x'.repeat(MAX_KEYS_BYTES - 1)),
    ).resolves.toBeNull()
  })

  it('never adds a command to text already on the command line', async () => {
    // PS1='ready: ', with "echo >" typed after it: shaped as a prompt, the
    // cursor at its end, but not the prompt the user confirmed empty
    rememberPrompt(PANE, 'ready:')
    mockText.mockResolvedValue(atEnd('out\nready: echo >'))
    await expect(runShellCommand(PANE, 'pwd')).resolves.toEqual({
      confirm: 'ready: echo >',
    })
    // The cursor not at the end of the line, or not said where it is (a
    // server or backend that reads none): never typed
    for (const reply of [
      { text: 'ready:', cursor: { col: 2, row: 0, atEnd: false } },
      { text: 'ready:' },
      atEnd(''),
    ]) {
      mockText.mockResolvedValue(reply)
      await expect(runShellCommand(PANE, 'pwd')).resolves.toBe('pending')
    }
    expect(mockKeys).not.toHaveBeenCalled()
    expect(shellRuns(PANE)).toEqual([])
  })

  it('refuses a command whose JSON body is past the limit of the route', async () => {
    rememberPrompt(PANE, '$')
    mockText.mockResolvedValue(atEnd('$'))
    mockKeys.mockResolvedValue('typed')
    // 4095 backslashes and Enter: 4096 bytes, but 8203 once escaped
    await expect(runShellCommand(PANE, '\\'.repeat(4095))).resolves.toBe(
      'tooLong',
    )
    // Within both
    await expect(runShellCommand(PANE, '\\'.repeat(4000))).resolves.toBeNull()
    expect(mockKeys).toHaveBeenCalledTimes(1)
  })

  it('refuses a command that starts with "-", which tmux would refuse', async () => {
    rememberPrompt(PANE, '$')
    mockText.mockResolvedValue(atEnd('$'))
    await expect(runShellCommand(PANE, '-x')).resolves.toBe('dash')
    expect(mockText).not.toHaveBeenCalled()
  })

  it('keeps where a command was typed, to find its echo there only', async () => {
    rememberPrompt(PANE, '$')
    mockText.mockResolvedValue(atEnd('a\nb\nc\nd\n$'))
    mockKeys.mockResolvedValue('typed')
    await runShellCommand(PANE, 'ls')
    expect(shellRuns(PANE)[0]).toMatchObject({
      prompt: '$',
      before: ['b', 'c', 'd'],
      index: 4,
    })
    // A read that does not hold the whole history keeps no line number
    mockText.mockResolvedValue({ ...atEnd('d\n$'), more: true })
    await runShellCommand(PANE, 'pwd')
    expect(shellRuns(PANE)[1].index).toBeUndefined()
  })

  it('after a confirmation, types only at the line confirmed', async () => {
    rememberPrompt(PANE, 'a$')
    mockKeys.mockResolvedValue('typed')
    mockText.mockResolvedValue(atEnd('a$'))
    // Known, but not the line just confirmed: asked about again
    await expect(runShellCommand(PANE, 'ls', 'b$')).resolves.toEqual({
      confirm: 'a$',
    })
    expect(mockKeys).not.toHaveBeenCalled()
    await expect(runShellCommand(PANE, 'ls', 'a$')).resolves.toBeNull()
    expect(mockKeys).toHaveBeenCalledTimes(1)
  })

  it('asks about a command line it does not know, for this pane only', async () => {
    rememberPrompt('%2', '$')
    mockText.mockResolvedValue(atEnd('$'))
    await expect(runShellCommand(PANE, 'ls')).resolves.toEqual({
      confirm: '$',
    })
    expect(mockKeys).not.toHaveBeenCalled()
  })

  it('keeps nothing when the pane could not be read, typed into, or its outcome is unknown', async () => {
    rememberPrompt(PANE, '$')
    mockText.mockRejectedValueOnce(new Error('offline'))
    await expect(runShellCommand(PANE, 'ls')).resolves.toBe('failed')
    mockText.mockResolvedValue(atEnd('$'))
    mockKeys.mockResolvedValueOnce('refused')
    await expect(runShellCommand(PANE, 'ls')).resolves.toBe('failed')
    mockKeys.mockResolvedValueOnce('unknown')
    await expect(runShellCommand(PANE, 'ls')).resolves.toBe('unknown')
    expect(shellRuns(PANE)).toEqual([])
  })

  it('does not keep a command typed while the device was cleared', async () => {
    rememberPrompt(PANE, '$')
    mockText.mockResolvedValue(atEnd('$'))
    let answer: (v: KeysOutcome) => void = () => {}
    mockKeys.mockImplementation(
      () =>
        new Promise<KeysOutcome>((ok) => {
          answer = ok
        }),
    )
    const run = runShellCommand(PANE, 'cat secrets.env')
    await vi.waitFor(() => expect(mockKeys).toHaveBeenCalled())
    signedOut(true)
    answer('typed')
    await expect(run).resolves.toBeNull()
    expect(shellRuns(PANE)).toEqual([])
    expect(sessionStorage.getItem('termote-shell-chat')).toBeNull()
  })
})

describe('ShellChat', () => {
  it('reads the running command its output until the prompt comes back', async () => {
    addShellRun(PANE, 'ls', AT)
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt' })
    mockText.mockResolvedValueOnce({
      text: '$ ls\na.txt\nb.txt\n$',
      cursor: END,
    })
    show(true)
    expect(screen.getByText('Running…')).toBeTruthy()
    expect(screen.queryByText('composer')).toBeNull()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(screen.getByText('a.txt')).toBeTruthy()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(screen.getByText(/a\.txt\s+b\.txt/)).toBeTruthy()
    expect(screen.queryByText('Running…')).toBeNull()
    expect(screen.getByText('composer')).toBeTruthy()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000)
    })
    expect(mockText).toHaveBeenCalledTimes(2)
  })

  it('reads again after a failed read', async () => {
    addShellRun(PANE, 'ls', AT)
    mockText.mockRejectedValueOnce(new Error('offline'))
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt\n$', cursor: END })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 1000)
    })
    expect(mockText).toHaveBeenCalledTimes(2)
    expect(screen.getByText('a.txt')).toBeTruthy()
  })

  it('stops reading once gone, a read under way too', async () => {
    addShellRun(PANE, 'ls', AT)
    for (const settle of ['reject', 'resolve'] as const) {
      mockText.mockReset()
      let done: (v?: unknown) => void = () => {}
      mockText.mockImplementation(
        () =>
          new Promise((ok, fail) => {
            done = settle === 'reject' ? fail : () => ok({ text: '$ ls\nx' })
          }),
      )
      const view = render(
        <ShellChat
          {...({ showView } as unknown as ViewProps)}
          paneId={PANE}
          idle={false}
          type={vi.fn(async (): Promise<KeysOutcome> => 'typed')}
          composer={null}
        />,
      )
      await act(async () => {
        await vi.advanceTimersByTimeAsync(300)
      })
      view.unmount()
      await act(async () => {
        done(new Error('aborted'))
        await vi.advanceTimersByTimeAsync(5000)
      })
      expect(mockText).toHaveBeenCalledTimes(1)
    }
    expect(shellRuns(PANE)[0].output).toBe('')
  })

  it('follows the end of a long output inside its box, not after its reader scrolled up', () => {
    addShellRun(PANE, 'ls', AT)
    mockText.mockResolvedValue({ text: '$ ls' })
    show(false)
    const run = shellRuns(PANE)[0]
    act(() => updateShellRun(PANE, run.id, { output: 'a' }))
    const box = document.querySelector(
      `[data-shell-run="${run.id}"] pre`,
    ) as HTMLPreElement
    Object.defineProperty(box, 'scrollHeight', { value: 900 })
    Object.defineProperty(box, 'clientHeight', { value: 300 })
    act(() => updateShellRun(PANE, run.id, { output: 'a\nb' }))
    expect(box.scrollTop).toBe(900)
    // Scrolled up to read: kept there
    box.scrollTop = 100
    fireEvent.scroll(box)
    act(() => updateShellRun(PANE, run.id, { output: 'a\nb\nc' }))
    expect(box.scrollTop).toBe(100)
    // Back at the end: followed again
    box.scrollTop = 600
    fireEvent.scroll(box)
    act(() => updateShellRun(PANE, run.id, { output: 'a\nb\nc\nd' }))
    expect(box.scrollTop).toBe(900)
  })

  it('follows the output only while scrolled to the end', () => {
    addShellRun(PANE, 'ls', AT)
    mockText.mockResolvedValue({ text: '$ ls' })
    show(false)
    const log = screen.getByRole('log')
    Object.defineProperty(log, 'scrollHeight', { value: 500 })
    Object.defineProperty(log, 'clientHeight', { value: 100 })
    log.scrollTop = 0
    fireEvent.scroll(log)
    const run = shellRuns(PANE)[0]
    act(() => updateShellRun(PANE, run.id, { output: 'more' }))
    expect(log.scrollTop).toBe(0)
    log.scrollTop = 400
    fireEvent.scroll(log)
    act(() => updateShellRun(PANE, run.id, { output: 'more and more' }))
    expect(log.scrollTop).toBe(500)
  })

  it('keeps the input and says so when the terminal took nothing, and sends only on the send key', async () => {
    addShellRun(PANE, 'read x', AT)
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(
      false,
      vi.fn(async (): Promise<KeysOutcome> => 'refused'),
    )
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    }) as HTMLTextAreaElement
    fireEvent.change(input, { target: { value: 'yes' } })
    fireEvent.keyDown(input, { key: 'a' })
    expect(type).not.toHaveBeenCalled()
    expect(screen.queryByRole('alert')).toBeNull()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    })
    expect(type).toHaveBeenCalledWith('yes\r')
    expect(input.value).toBe('yes')
    expect(screen.getByRole('alert').textContent).toMatch(/not typed/)
    // Ctrl+C refused too: said, not a silent no-op
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ctrl+C' }))
    })
    expect(type).toHaveBeenCalledWith('\x03')
    expect(screen.getByRole('alert')).toBeTruthy()
  })

  it('offers no input or Ctrl+C until a read found the command still running', async () => {
    addShellRun(PANE, 'read x', AT)
    // The command ended while Chat was not shown; the pane is idle again
    mockText.mockResolvedValue({ text: '$ read x\nhi\n$', cursor: END })
    const type = show(true)
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    })
    expect(input.getAttribute('placeholder')).toBe(
      'Checking that it still runs…',
    )
    const stop = screen.getByRole('button', { name: 'Ctrl+C' })
    expect((stop as HTMLButtonElement).disabled).toBe(true)
    expect(
      (screen.getByRole('button', { name: 'Send' }) as HTMLButtonElement)
        .disabled,
    ).toBe(true)
    fireEvent.change(input, { target: { value: 'yes' } })
    fireEvent.keyDown(input, { key: 'Enter', ctrlKey: true })
    expect(type).not.toHaveBeenCalled()
    expect(screen.queryByRole('alert')).toBeNull()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    // The fresh read found it done: the composer, nothing typed
    expect(screen.getByText('composer')).toBeTruthy()
    expect(type).not.toHaveBeenCalled()
  })

  it('a new run starts with an empty input, the draft of the last one not carried over', async () => {
    addShellRun(PANE, 'read x', AT)
    mockText.mockResolvedValue({ text: '$ read x' })
    show(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const box = () =>
      screen.getByRole('textbox', {
        name: 'Input to the running command',
      }) as HTMLTextAreaElement
    fireEvent.change(box(), { target: { value: 'my password' } })
    act(() => {
      addShellRun(PANE, 'read y', AT)
    })
    expect(box().value).toBe('')
  })

  it('types input into the running command, and Ctrl+C', async () => {
    addShellRun(PANE, 'read x', AT)
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    })
    expect(input.getAttribute('placeholder')).toBe(
      'Input to the running command',
    )
    fireEvent.change(input, { target: { value: 'yes' } })
    await act(async () => {
      fireEvent.keyDown(input, { key: 'Enter', ctrlKey: true })
    })
    expect(type).toHaveBeenCalledWith('yes\r')
    expect((input as HTMLTextAreaElement).value).toBe('')
    expect(screen.queryByRole('alert')).toBeNull()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ctrl+C' }))
    })
    expect(type).toHaveBeenCalledWith('\x03')
  })

  it('says a reply is too long instead of sending it', async () => {
    addShellRun(PANE, 'read x', AT)
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    }) as HTMLTextAreaElement
    fireEvent.change(input, { target: { value: 'y'.repeat(MAX_KEYS_BYTES) } })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    })
    expect(type).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toMatch(/at most 4095 bytes/)
    expect(input.value).toHaveLength(MAX_KEYS_BYTES)
  })

  it('does not end a run when the shell stops waiting while a read is on its way', async () => {
    addShellRun(PANE, 'make', AT)
    let answer: (v: unknown) => void = () => {}
    mockText.mockImplementationOnce(
      () =>
        new Promise((ok) => {
          answer = ok
        }),
    )
    mockText.mockResolvedValue({ text: '$ make\nbuilding' })
    const view = (idle: boolean) => (
      <ShellChat
        {...({ showView } as unknown as ViewProps)}
        paneId={PANE}
        idle={idle}
        type={vi.fn(async (): Promise<KeysOutcome> => 'typed')}
        composer={null}
      />
    )
    const { rerender } = render(view(true))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    // A program took the pane while the read asked at the prompt was out
    rerender(view(false))
    await act(async () => {
      answer({ text: '$ make\n$', cursor: END })
    })
    expect(shellRuns(PANE)[0].done).toBe(false)
  })

  it('sends one reply at a time, the box not edited while it is on its way', async () => {
    addShellRun(PANE, 'read -r answer', AT)
    mockText.mockResolvedValue({ text: '$ read -r answer' })
    let answer: (v: KeysOutcome) => void = () => {}
    const type = vi.fn(
      () =>
        new Promise<KeysOutcome>((ok) => {
          answer = ok
        }),
    )
    show(false, type)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    }) as HTMLTextAreaElement
    const sendButton = () =>
      screen.getByRole('button', { name: 'Send' }) as HTMLButtonElement
    fireEvent.change(input, { target: { value: 'whoami' } })
    fireEvent.click(sendButton())
    // A second press, with the key and the button, sends nothing more
    fireEvent.keyDown(input, { key: 'Enter', ctrlKey: true })
    fireEvent.click(sendButton())
    expect(type).toHaveBeenCalledTimes(1)
    expect(input.readOnly).toBe(true)
    expect(sendButton().disabled).toBe(true)
    expect(
      (screen.getByRole('button', { name: 'Ctrl+C' }) as HTMLButtonElement)
        .disabled,
    ).toBe(true)
    await act(async () => {
      answer('typed')
    })
    expect(input.value).toBe('')
    expect(input.readOnly).toBe(false)
    // An outcome no answer told: look at the terminal before sending again
    fireEvent.change(input, { target: { value: 'again' } })
    fireEvent.click(sendButton())
    await act(async () => {
      answer('unknown')
    })
    expect(screen.getByRole('alert').textContent).toMatch(/could not tell/)
    expect(input.value).toBe('again')
  })

  it('reads again before input is offered when Chat comes back to a pane', async () => {
    const other = 'w1:p2'
    addShellRun(PANE, 'read x', AT)
    addShellRun(other, 'read y', AT)
    mockText.mockImplementation((pane: string) =>
      Promise.resolve({ text: pane === PANE ? '$ read x' : '$ read y' }),
    )
    const view = (pane: string) => (
      <ShellChat
        {...({ showView } as unknown as ViewProps)}
        paneId={pane}
        idle={false}
        type={vi.fn(async (): Promise<KeysOutcome> => 'typed')}
        composer={null}
      />
    )
    const { rerender } = render(view(PANE))
    const stop = () =>
      screen.getByRole('button', { name: 'Ctrl+C' }) as HTMLButtonElement
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(stop().disabled).toBe(false)
    // To the other pane and straight back, before its first read
    rerender(view(other))
    rerender(view(PANE))
    expect(stop().disabled).toBe(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(stop().disabled).toBe(false)
  })

  it('ends a run only on a read asked once the shell was seen waiting', async () => {
    addShellRun(PANE, 'make', AT)
    let answer: (v: unknown) => void = () => {}
    mockText.mockImplementationOnce(
      () =>
        new Promise((ok) => {
          answer = ok
        }),
    )
    mockText.mockResolvedValue({
      text: '$ make\nbuilt\nall done\n$',
      cursor: END,
    })
    const view = (idle: boolean) => (
      <ShellChat
        {...({ showView } as unknown as ViewProps)}
        paneId={PANE}
        idle={idle}
        type={vi.fn(async (): Promise<KeysOutcome> => 'typed')}
        composer={null}
      />
    )
    const { rerender } = render(view(false))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    // The shell is seen waiting while the read asked before is on its way
    rerender(view(true))
    await act(async () => {
      answer({ text: '$ make\nbuilt\n$', cursor: END })
    })
    expect(shellRuns(PANE)[0].done).toBe(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(shellRuns(PANE)[0]).toMatchObject({
      done: true,
      output: 'built\nall done',
    })
  })

  // The owner's review: tmux shows bash while a script, a read or a
  // continuation runs, the cursor at the end of a line ending in a mark
  it.each([
    ['./build.sh', 'step 1\nDownloading 100%'],
    ['read -p "Value> " v', 'Value>'],
    ['echo "abc', '>'],
  ])(
    'keeps %s running at a line that only looks like a prompt, typing nothing',
    async (command, shown) => {
      addShellRun(PANE, command, AT)
      mockText.mockResolvedValue({
        text: `$ ${command}\n${shown}`,
        cursor: END,
      })
      const type = show(true)
      await act(async () => {
        await vi.advanceTimersByTimeAsync(300 + 5000)
      })
      expect(shellRuns(PANE)[0]).toMatchObject({ done: false })
      expect(shellRuns(PANE)[0].lost).toBeUndefined()
      // Still running: Ctrl+C offered, no composer for a next command
      expect(screen.queryByText('composer')).toBeNull()
      expect(screen.getByRole('button', { name: 'Ctrl+C' })).toBeTruthy()
      expect(type).not.toHaveBeenCalled()
      expect(mockKeys).not.toHaveBeenCalled()
    },
  )

  it('finds the echo of a run under the lines that were above its prompt', async () => {
    addShellRun(PANE, 'ls', { prompt: '$', before: ['old'] })
    mockText.mockResolvedValue({ text: 'old\n$ ls\nout\n$', cursor: END })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(shellRuns(PANE)[0]).toMatchObject({ done: true, output: 'out' })
  })

  it('finds the echo under one blank line above its prompt, not at the text start', async () => {
    addShellRun(PANE, 'ls', { prompt: '$', before: [''] })
    mockText.mockResolvedValue({ text: '\n$ ls\nout\n$', cursor: END })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(shellRuns(PANE)[0]).toMatchObject({ done: true, output: 'out' })
  })

  it('takes input back after a read that failed or did not find the command', async () => {
    addShellRun(PANE, 'read x', AT)
    mockText.mockResolvedValue({ text: '$ read x\n', cursor: END })
    const type = show(false)
    const stop = () =>
      (screen.getByRole('button', { name: 'Ctrl+C' }) as HTMLButtonElement)
        .disabled
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(stop()).toBe(false)
    // A failed read: not confirmed running any more
    mockText.mockRejectedValueOnce(new Error('offline'))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(stop()).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Ctrl+C' }))
    expect(type).not.toHaveBeenCalled()
    // Found again
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(stop()).toBe(false)
    // Its echo not found (the screen cleared): not confirmed either
    mockText.mockResolvedValue({ text: 'x', cursor: END })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(stop()).toBe(true)
    expect(shellRuns(PANE)[0].done).toBe(false)
  })

  it('stops tracking a run on request: nothing typed, nothing said about its end', () => {
    addShellRun(PANE, 'bash --norc', AT)
    const type = show(true)
    expect(screen.queryByText('composer')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Stop tracking' }))
    expect(type).not.toHaveBeenCalled()
    expect(shellRuns(PANE)[0]).toMatchObject({ done: true, stopped: true })
    expect(
      screen.getByText(/No longer followed here: it may still run/),
    ).toBeTruthy()
    // The composer back, which asks again before the next command; no
    // Stop tracking without a run
    expect(screen.getByText('composer')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Stop tracking' })).toBeNull()
  })

  it('gives each read of the output a deadline, then reads again', async () => {
    addShellRun(PANE, 'ls', AT)
    // A body that stalls until its read is aborted
    mockText.mockImplementationOnce(
      (_p: string, _l: number, signal: AbortSignal) =>
        new Promise((_ok, fail) => {
          signal.addEventListener('abort', () => fail(new Error('aborted')))
        }),
    )
    mockText.mockResolvedValue({ text: '$ ls\na\n$', cursor: END })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 5000)
    })
    expect(mockText).toHaveBeenCalledTimes(1)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000 + 1000)
    })
    expect(mockText).toHaveBeenCalledTimes(2)
    expect(shellRuns(PANE)[0]).toMatchObject({ done: true, output: 'a' })
  })

  it('ends a run only with the cursor at the end of the prompt', async () => {
    addShellRun(PANE, 'ls', AT)
    mockText.mockResolvedValue({
      text: '$ ls\na\n$',
      cursor: { col: 0, row: 2, atEnd: false },
    })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 3000)
    })
    expect(shellRuns(PANE)[0].done).toBe(false)
  })

  it('refuses a reply that starts with "-" on tmux, saying why', async () => {
    addShellRun(PANE, 'read x', AT)
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    fireEvent.change(
      screen.getByRole('textbox', { name: 'Input to the running command' }),
      { target: { value: '-1' } },
    )
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    })
    expect(type).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toMatch(/starts with "-"/)
  })

  it('gives a command up once its echo is gone and the shell waits', async () => {
    addShellRun(PANE, 'clear', AT)
    mockText.mockResolvedValue({ text: '$', cursor: END })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 2000)
    })
    expect(screen.getByText(/no longer on the screen/)).toBeTruthy()
  })

  it('keeps what the screen ends with when the echo scrolled away', async () => {
    addShellRun(PANE, 'seq 5000', AT)
    mockText.mockResolvedValue({ text: '4999\n5000\n$ ', cursor: END })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 2000)
    })
    const [run] = shellRuns(PANE)
    expect(run).toMatchObject({ done: true, lost: true, output: '4999\n5000' })
    expect(screen.getByText(/4999\s+5000/)).toBeTruthy()
  })

  it('clears the runs once none runs, and opens the terminal', () => {
    addShellRun(PANE, 'ls', AT)
    addShellRun(PANE, 'pwd', AT)
    show(true)
    const clear = screen.getByRole('button', { name: 'Clear' })
    expect((clear as HTMLButtonElement).disabled).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: /Open terminal/ }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('clears the runs of a pane whose commands finished', () => {
    addShellRun(PANE, 'ls', AT)
    addShellRun(PANE, 'pwd', AT)
    // The second closes the first; mark the last one done too
    const [, last] = shellRuns(PANE)
    updateShellRun(PANE, last.id, { done: true })
    show(true)
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(shellRuns(PANE)).toEqual([])
  })
})
