import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AppLogText } from '../utils/desktop-app-log'
import type { Read, ToolError } from '../utils/desktop-tools'
import { DesktopAppLog } from './desktop-app-log'
import { FOLLOW_MIN } from './logs-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<Read<AppLogText>>>(),
  open: vi.fn<() => Promise<ToolError | null>>(),
  dump: vi.fn<() => Promise<Read<string>>>(),
  save: vi.fn<(name: string, from: { body: Blob }) => Promise<boolean>>(),
}))
vi.mock('../utils/desktop-app-log', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-app-log')>()),
  fetchAppLog: () => mock.read(),
  openAppLogFolder: () => mock.open(),
  writeAppLogDump: () => mock.dump(),
}))
vi.mock('../utils/desktop-save', () => ({
  desktopSave: (name: string, from: { body: Blob }) => mock.save(name, from),
}))

const text = (s: string, o: Partial<AppLogText> = {}): Read<AppLogText> => ({
  kind: 'ok',
  value: { text: s, cut: false, crash: '', dir: '/cfg/logs', ...o },
})

const click = async (name: string) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
}

beforeEach(() => {
  for (const f of Object.values(mock)) f.mockReset()
  mock.read.mockResolvedValue(text('one\ntwo\n'))
  mock.open.mockResolvedValue(null)
})
afterEach(() => {
  vi.useRealTimers()
})

describe('DesktopAppLog', () => {
  it('shows the log, its folder and a crash', async () => {
    mock.read.mockResolvedValue(
      text('one\n', { crash: 'crash.txt.1', cut: true }),
    )
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(screen.getByRole('log').textContent).toBe('one\n')
    expect(screen.getByText('/cfg/logs')).toBeTruthy()
    expect(screen.getByRole('note').textContent).toMatch(/crash\.txt\.1 in/)
    expect(screen.getByText('Only their end is shown.')).toBeTruthy()
  })

  it('says when the log cannot be read', async () => {
    mock.read.mockResolvedValue({ kind: 'failed' })
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(screen.getByRole('alert').textContent).toBe(
      'The log could not be read.',
    )
  })

  it('follows the log while asked', async () => {
    vi.useFakeTimers()
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(mock.read).toHaveBeenCalledTimes(1)
    await act(async () => {
      fireEvent.click(screen.getByRole('checkbox'))
    })
    mock.read.mockResolvedValue(text('one\ntwo\nthree\n'))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
    })
    expect(mock.read).toHaveBeenCalledTimes(2)
    expect(screen.getByRole('log').textContent).toBe('one\ntwo\nthree\n')
  })

  it('saves the log as termote-desktop.log', async () => {
    mock.save.mockResolvedValue(true)
    await act(async () => {
      render(<DesktopAppLog />)
    })
    await click('Save as a file')
    expect(mock.save.mock.calls[0][0]).toBe('termote-desktop.log')
    expect(await mock.save.mock.calls[0][1].body.text()).toBe('one\ntwo\n')
    expect(screen.getByRole('status').textContent).toBe('Logs saved.')
  })

  it('opens the logs folder, quiet when it was just opened', async () => {
    await act(async () => {
      render(<DesktopAppLog />)
    })
    await click('Open logs folder')
    expect(mock.open).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('alert')).toBeNull()
    mock.open.mockResolvedValue({
      kind: 'refused',
      code: 'too_fast',
      message: '',
    })
    await click('Open logs folder')
    expect(screen.queryByRole('alert')).toBeNull()
    mock.open.mockResolvedValue({
      kind: 'refused',
      code: 'unavailable',
      message: '',
    })
    await click('Open logs folder')
    expect(screen.getByRole('alert').textContent).toBe(
      'This system has no file manager the app can open.',
    )
    mock.open.mockResolvedValue({ kind: 'failed' })
    await click('Open logs folder')
    expect(screen.getByRole('alert').textContent).toBe(
      'The logs folder could not be opened.',
    )
  })

  it('takes a crash note that went away though the text stayed', async () => {
    mock.read.mockResolvedValue(text('one\n', { crash: 'crash.txt' }))
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(screen.getByRole('note')).toBeTruthy()
    mock.read.mockResolvedValue(text('one\n'))
    await click('Read again')
    expect(screen.queryByRole('note')).toBeNull()
    // The same answer again keeps what is shown
    await click('Read again')
    expect(screen.getByRole('log').textContent).toBe('one\n')
  })

  it('shows an empty log, with nothing to save, and no folder line', async () => {
    mock.read.mockResolvedValue(text('', { dir: '' }))
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(screen.getByRole('log').textContent).toBe('The logs are empty.')
    expect(
      (
        screen.getByRole('button', {
          name: 'Save as a file',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true)
    expect(screen.queryByText(/Folder:/)).toBeNull()
  })

  it('says when saving failed, and nothing when it was cancelled', async () => {
    await act(async () => {
      render(<DesktopAppLog />)
    })
    mock.save.mockResolvedValue(false)
    await click('Save as a file')
    expect(screen.queryByRole('status')).toBeNull()
    mock.save.mockRejectedValue(new Error('disk'))
    await click('Save as a file')
    expect(screen.getByRole('alert').textContent).toBe(
      'The logs could not be saved.',
    )
  })

  it('reads one at a time, and slows the follow while nothing changes', async () => {
    vi.useFakeTimers()
    let answer: (v: Read<AppLogText>) => void = () => {}
    await act(async () => {
      render(<DesktopAppLog />)
    })
    mock.read.mockImplementation(
      () =>
        new Promise((r) => {
          answer = r
        }),
    )
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Read again' }))
      fireEvent.click(screen.getByRole('button', { name: 'Read again' }))
    })
    expect(mock.read).toHaveBeenCalledTimes(2)
    await act(async () => {
      answer(text('one\ntwo\n'))
    })
    mock.read.mockResolvedValue(text('one\ntwo\n'))
    await act(async () => {
      fireEvent.click(screen.getByRole('checkbox'))
    })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
    })
    expect(mock.read).toHaveBeenCalledTimes(3)
    // Unchanged: the next read waits twice as long
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
    })
    expect(mock.read).toHaveBeenCalledTimes(3)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
    })
    expect(mock.read).toHaveBeenCalledTimes(4)
  })

  it('does not read while the page is hidden', async () => {
    vi.useFakeTimers()
    await act(async () => {
      render(<DesktopAppLog />)
    })
    Object.defineProperty(document, 'hidden', {
      configurable: true,
      get: () => true,
    })
    try {
      await act(async () => {
        fireEvent.click(screen.getByRole('checkbox'))
      })
      await act(async () => {
        await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
      })
      expect(mock.read).toHaveBeenCalledTimes(1)
    } finally {
      Object.defineProperty(document, 'hidden', {
        configurable: true,
        get: () => false,
      })
    }
  })

  it('shows nothing once closed', async () => {
    let answer: (v: Read<AppLogText>) => void = () => {}
    let opened: (v: ToolError | null) => void = () => {}
    let saved: (v: boolean) => void = () => {}
    const view = await act(async () => render(<DesktopAppLog />))
    mock.read.mockImplementation(
      () =>
        new Promise((r) => {
          answer = r
        }),
    )
    mock.open.mockImplementation(
      () =>
        new Promise((r) => {
          opened = r
        }),
    )
    mock.save.mockImplementation(
      () =>
        new Promise((r) => {
          saved = r
        }),
    )
    await click('Read again')
    await click('Open logs folder')
    await click('Save as a file')
    view.unmount()
    await act(async () => {
      answer({ kind: 'failed' })
      opened({ kind: 'failed' })
      saved(true)
    })
    mock.save.mockRejectedValue(new Error('late'))
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('says nothing of a failed save once closed', async () => {
    let fail: (e: Error) => void = () => {}
    const view = await act(async () => render(<DesktopAppLog />))
    mock.save.mockImplementation(
      () =>
        new Promise((_, reject) => {
          fail = reject
        }),
    )
    await click('Save as a file')
    view.unmount()
    await act(async () => {
      fail(new Error('late'))
    })
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('stops following though a read was on its way', async () => {
    vi.useFakeTimers()
    let answer: (v: Read<AppLogText>) => void = () => {}
    await act(async () => {
      render(<DesktopAppLog />)
    })
    mock.read.mockImplementation(
      () =>
        new Promise((r) => {
          answer = r
        }),
    )
    await act(async () => {
      fireEvent.click(screen.getByRole('checkbox'))
    })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
    })
    expect(mock.read).toHaveBeenCalledTimes(2)
    await act(async () => {
      fireEvent.click(screen.getByRole('checkbox'))
    })
    await act(async () => {
      answer(text('late\n'))
    })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN * 8)
    })
    expect(mock.read).toHaveBeenCalledTimes(2)
  })

  it('writes a goroutine dump and says where, or why not', async () => {
    await act(async () => {
      render(<DesktopAppLog />)
    })
    const name = 'Write a goroutine dump'
    let finish: (r: Read<string>) => void = () => {}
    mock.dump.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve
      }),
    )
    await click(name)
    expect(
      (screen.getByRole('button', { name }) as HTMLButtonElement).disabled,
    ).toBe(true)
    await act(async () => {
      finish({ kind: 'ok', value: 'goroutines-20261218-093000.123.txt' })
    })
    expect(screen.getByRole('status').textContent).toMatch(
      /^Wrote goroutines-20261218-093000\.123\.txt in the logs folder/,
    )
    expect(
      (screen.getByRole('button', { name }) as HTMLButtonElement).disabled,
    ).toBe(false)
    for (const [answer, text] of [
      [
        { kind: 'refused', code: 'busy', message: '' },
        'A dump is being written. Try again in a moment.',
      ],
      [
        { kind: 'refused', code: 'too_fast', message: '' },
        'A dump was written a few seconds ago. Try again in a moment.',
      ],
      [
        { kind: 'refused', code: 'dump_failed', message: '' },
        'The dump could not be written.',
      ],
      [{ kind: 'failed' }, 'The dump could not be written.'],
    ] as const) {
      mock.dump.mockResolvedValue(answer)
      await click(name)
      expect(screen.getByRole('alert').textContent).toBe(text)
    }
  })

  it('says nothing of a dump once closed', async () => {
    let finish: (r: Read<string>) => void = () => {}
    mock.dump.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve
      }),
    )
    const { unmount } = await act(async () => render(<DesktopAppLog />))
    await click('Write a goroutine dump')
    unmount()
    await act(async () => {
      finish({ kind: 'ok', value: 'goroutines-20261218-093000.123.txt' })
    })
    expect(screen.queryByRole('status')).toBeNull()
  })
})
