import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ViewProps } from '../app-views'
import type { KeysOutcome } from '../hooks/use-mux-api'
import { signedOut } from '../utils/files-persist'
import {
  addShellRun,
  resetShellRunsForTest,
  shellRuns,
  updateShellRun,
} from '../utils/shell-chat'
import { runShellCommand, ShellChat } from './shell-chat'

const mockText = vi.fn()
const mockKeys = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPaneText: (...a: unknown[]) => mockText(...a),
  typeKeys: (...a: unknown[]) => mockKeys(...a),
}))

const PANE = 'w1:p1'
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
  it('types the command with Enter into the pane itself, at an empty prompt, and keeps it as a run', async () => {
    mockText.mockResolvedValue({ text: 'old\nme@box:~$ \n\n' })
    mockKeys.mockResolvedValue('typed')
    await expect(runShellCommand(PANE, 'ls')).resolves.toBeNull()
    expect(mockKeys).toHaveBeenCalledWith(PANE, 'ls\r')
    expect(shellRuns(PANE).map((r) => r.command)).toEqual(['ls'])
  })

  it('never adds a command to text already on the command line', async () => {
    for (const text of [
      '$ echo ',
      "$ printf 'P:%s\\n' ",
      // Typed text that ends as a prompt does
      '$ echo $',
      '$ echo >',
      'me@box:~$ ls #',
      // A continuation prompt
      '>',
      '>>',
      'Name? ',
      `$ ${'x'.repeat(300)}$`,
      '',
    ]) {
      mockText.mockResolvedValue({ text })
      await expect(runShellCommand(PANE, 'pwd')).resolves.toBe('pending')
    }
    expect(mockKeys).not.toHaveBeenCalled()
    expect(shellRuns(PANE)).toEqual([])
  })

  it('keeps nothing when the pane could not be read, typed into, or its outcome is unknown', async () => {
    mockText.mockRejectedValueOnce(new Error('offline'))
    await expect(runShellCommand(PANE, 'ls')).resolves.toBe('failed')
    mockText.mockResolvedValue({ text: '$ ' })
    mockKeys.mockResolvedValueOnce('refused')
    await expect(runShellCommand(PANE, 'ls')).resolves.toBe('failed')
    mockKeys.mockResolvedValueOnce('unknown')
    await expect(runShellCommand(PANE, 'ls')).resolves.toBe('unknown')
    expect(shellRuns(PANE)).toEqual([])
  })

  it('does not keep a command typed while the device was cleared', async () => {
    mockText.mockResolvedValue({ text: '$ ' })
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
    addShellRun(PANE, 'ls')
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt' })
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt\nb.txt\n$' })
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
    addShellRun(PANE, 'ls')
    mockText.mockRejectedValueOnce(new Error('offline'))
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt\n$' })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 1000)
    })
    expect(mockText).toHaveBeenCalledTimes(2)
    expect(screen.getByText('a.txt')).toBeTruthy()
  })

  it('stops reading once gone, a read under way too', async () => {
    addShellRun(PANE, 'ls')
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

  it('follows the output only while scrolled to the end', () => {
    addShellRun(PANE, 'ls')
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
    addShellRun(PANE, 'read x')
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
    addShellRun(PANE, 'read x')
    // The command ended while Chat was not shown; the pane is idle again
    mockText.mockResolvedValue({ text: '$ read x\nhi\n$' })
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
    addShellRun(PANE, 'read x')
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
      addShellRun(PANE, 'read y')
    })
    expect(box().value).toBe('')
  })

  it('types input into the running command, and Ctrl+C', async () => {
    addShellRun(PANE, 'read x')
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

  it('sends one reply at a time, the box not edited while it is on its way', async () => {
    addShellRun(PANE, 'read -r answer')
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
    addShellRun(PANE, 'read x')
    addShellRun(other, 'read y')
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
    addShellRun(PANE, 'make')
    let answer: (v: unknown) => void = () => {}
    mockText.mockImplementationOnce(
      () =>
        new Promise((ok) => {
          answer = ok
        }),
    )
    mockText.mockResolvedValue({ text: '$ make\nbuilt\nall done\n$' })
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
      answer({ text: '$ make\nbuilt\n$' })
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

  it('gives a command up once its echo is gone and the shell waits', async () => {
    addShellRun(PANE, 'clear')
    mockText.mockResolvedValue({ text: '$' })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 2000)
    })
    expect(screen.getByText(/no longer on the screen/)).toBeTruthy()
  })

  it('keeps what the screen ends with when the echo scrolled away', async () => {
    addShellRun(PANE, 'seq 5000')
    mockText.mockResolvedValue({ text: '4999\n5000\n$ ' })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 2000)
    })
    const [run] = shellRuns(PANE)
    expect(run).toMatchObject({ done: true, lost: true, output: '4999\n5000' })
    expect(screen.getByText(/4999\s+5000/)).toBeTruthy()
  })

  it('clears the runs once none runs, and opens the terminal', () => {
    addShellRun(PANE, 'ls')
    addShellRun(PANE, 'pwd')
    show(true)
    const clear = screen.getByRole('button', { name: 'Clear' })
    expect((clear as HTMLButtonElement).disabled).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: /Open terminal/ }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('clears the runs of a pane whose commands finished', () => {
    addShellRun(PANE, 'ls')
    addShellRun(PANE, 'pwd')
    // The second closes the first; mark the last one done too
    const [, last] = shellRuns(PANE)
    updateShellRun(PANE, last.id, { done: true })
    show(true)
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(shellRuns(PANE)).toEqual([])
  })
})
