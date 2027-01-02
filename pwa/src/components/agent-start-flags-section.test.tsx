import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
} from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  AgentStartFlagsSection,
  agentStartFlagsShown,
  splitFlags,
  useAgentStartFlags,
} from './agent-start-flags-section'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

type Reply = { status: number; body: unknown }

function stub(gets: Reply[], puts: Reply[] = []) {
  const calls: { method: string; body?: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (_url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      calls.push({ method, body: init?.body as string | undefined })
      const r = (method === 'PUT' ? puts : gets).shift() ?? {
        status: 500,
        body: {},
      }
      return json(r.status, r.body)
    }),
  )
  return calls
}

const view = (claude: string[], version: number, editable = true) => ({
  status: 200,
  body: {
    kinds: {
      claude: { flags: claude, version, count: claude.length },
      codex: { flags: [], version: 0, count: 0 },
      opencode: { flags: [], version: 0, count: 0 },
    },
    editable,
  },
})

const claudeBox = () =>
  screen.getByRole('textbox', { name: 'Claude Code' }) as HTMLInputElement
const saveButtons = () => screen.getAllByRole('button', { name: 'Save' })

// Settings reads the flags and hands the read to the section
function Section({ enabled = true }: { enabled?: boolean }) {
  return <AgentStartFlagsSection read={useAgentStartFlags(enabled)} />
}

afterEach(() => vi.unstubAllGlobals())

describe('AgentStartFlagsSection', () => {
  it('splits a line into its flags', () => {
    expect(splitFlags('  --model   opus\t--verbose ')).toEqual([
      '--model',
      'opus',
      '--verbose',
    ])
    expect(splitFlags('')).toEqual([])
  })

  it('shows nothing where the flags cannot be changed', async () => {
    stub([view(['--verbose'], 1, false)])
    const { container } = render(<Section />)
    await act(async () => {})
    expect(container.textContent).toBe('')
  })

  it('saves a list at the version read, then reads it again', async () => {
    const calls = stub(
      [view(['--verbose'], 1), view(['--model', 'opus'], 2)],
      [{ status: 200, body: { ok: true, kind: 'claude', version: 2 } }],
    )
    render(<Section />)
    await act(async () => {})
    expect(claudeBox().value).toBe('--verbose')
    expect((saveButtons()[0] as HTMLButtonElement).disabled).toBe(true)
    fireEvent.change(claudeBox(), { target: { value: '--model  opus' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    expect(calls[1]).toEqual({
      method: 'PUT',
      body: JSON.stringify({
        kind: 'claude',
        flags: ['--model', 'opus'],
        version: 1,
      }),
    })
    expect(claudeBox().value).toBe('--model opus')
    expect(screen.getByRole('status').textContent).toBe('Saved')
  })

  it('names the flag the server refused', async () => {
    stub(
      [view([], 0)],
      [
        {
          status: 400,
          body: { code: 'invalid_flag', error: 'x', index: 1 },
        },
      ],
    )
    render(<Section />)
    await act(async () => {})
    fireEvent.change(claudeBox(), {
      target: { value: '--verbose --settings' },
    })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    expect(screen.getByRole('alert').textContent).toBe(
      'Flag 2 is not allowed: --settings',
    )
  })

  it('reads the list again when it changed elsewhere', async () => {
    const calls = stub(
      [view([], 0), view(['--verbose'], 1)],
      [{ status: 409, body: { code: 'flags_conflict', error: 'x' } }],
    )
    render(<Section />)
    await act(async () => {})
    fireEvent.change(claudeBox(), { target: { value: '--debug' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    expect(screen.getByRole('alert').textContent).toBe(
      'The flags were changed elsewhere. Load them again',
    )
    expect(calls.filter((c) => c.method === 'GET')).toHaveLength(2)
    expect(claudeBox().value).toBe('--verbose')
  })

  it('saves with Enter and stays busy until the list was read again', async () => {
    let reread!: (r: Response) => void
    let gets = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          return json(200, { ok: true, kind: 'claude', version: 2 })
        }
        gets++
        if (gets === 1) return json(200, view([], 1).body)
        return new Promise<Response>((r) => {
          reread = r
        })
      }),
    )
    render(<Section />)
    await act(async () => {})
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    // Safari's Enter that confirms an IME word (keyCode 229) saves nothing
    await act(async () => {
      fireEvent.keyDown(claudeBox(), { key: 'Enter', keyCode: 229 })
    })
    expect(fetch).toHaveBeenCalledTimes(1)
    await act(async () => {
      fireEvent.keyDown(claudeBox(), { key: 'Enter' })
    })
    // Nothing typed now can be replaced by the read under way
    expect(claudeBox().disabled).toBe(true)
    await act(async () => {
      reread(json(200, view(['--verbose'], 2).body))
    })
    expect(claudeBox().disabled).toBe(false)
    expect(claudeBox().value).toBe('--verbose')
  })

  it('says a save that never reached the server failed', async () => {
    let first = true
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        if (!first) throw new TypeError('network')
        first = false
        return json(200, view([], 1).body)
      }),
    )
    render(<Section />)
    await act(async () => {})
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    // Enter with nothing changed saves nothing
    fireEvent.change(screen.getByRole('textbox', { name: 'Codex' }), {
      target: { value: '' },
    })
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'Codex' }), {
      key: 'Enter',
    })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    expect(screen.getByRole('alert').textContent).toBeTruthy()
    expect(claudeBox().value).toBe('--verbose')
  })

  it("says the server's reason a save failed, and drops a read after it closed", async () => {
    stub(
      [
        {
          status: 200,
          body: {
            kinds: { claude: { flags: [], version: 0 } },
            editable: true,
          },
        },
      ],
      [{ status: 500, body: { code: 'flags_save_failed', error: 'x' } }],
    )
    render(<Section />)
    await act(async () => {})
    // A kind the server did not list starts empty
    expect(
      (screen.getByRole('textbox', { name: 'Codex' }) as HTMLInputElement)
        .value,
    ).toBe('')
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    expect(screen.getByRole('alert').textContent).toBeTruthy()
    expect(claudeBox().value).toBe('--verbose')
    let late!: (r: Response) => void
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise<Response>((r) => {
            late = r
          }),
      ),
    )
    const gone = render(<Section />)
    gone.unmount()
    await act(async () => {
      late(json(200, view(['--verbose'], 1).body))
    })
  })

  it('shows nothing where the server has no such route', async () => {
    stub([{ status: 404, body: { code: 'not_found', error: 'x' } }])
    const { container } = render(<Section />)
    await act(async () => {})
    expect(container.textContent).toBe('')
  })

  it('shows the page only where the flags can be changed, or a read failed', async () => {
    const shown = async (reply: Reply) => {
      stub([reply])
      const { result, unmount } = renderHook(() => useAgentStartFlags(true))
      await act(async () => {})
      const on = agentStartFlagsShown(result.current)
      unmount()
      return on
    }
    expect(
      await shown({ status: 404, body: { code: 'not_found', error: 'x' } }),
    ).toBe(false)
    expect(await shown(view([], 0, false))).toBe(false)
    expect(await shown(view([], 0))).toBe(true)
    expect(
      await shown({
        status: 409,
        body: { code: 'flags_unreadable', error: 'x' },
      }),
    ).toBe(true)
  })

  it('reads nothing until enabled, and forgets the read once disabled', async () => {
    const calls = stub([view([], 0)])
    const { result, rerender } = renderHook(
      ({ on }) => useAgentStartFlags(on),
      { initialProps: { on: false } },
    )
    await act(async () => {})
    expect(calls).toHaveLength(0)
    expect(agentStartFlagsShown(result.current)).toBe(false)
    rerender({ on: true })
    await act(async () => {})
    expect(calls).toHaveLength(1)
    expect(agentStartFlagsShown(result.current)).toBe(true)
    // Closed: the next opening shows nothing until its own read answers
    rerender({ on: false })
    expect(result.current.view).toBeNull()
    expect(agentStartFlagsShown(result.current)).toBe(false)
  })

  it('says why the flags cannot be read', async () => {
    stub([{ status: 409, body: { code: 'flags_unreadable', error: 'x' } }])
    render(<Section />)
    await act(async () => {})
    expect(screen.getByRole('alert').textContent).toBe(
      'The saved flags cannot be read. Fix or remove the file on the host Read again',
    )
  })

  it('says the flags could not be read without a reason, and drops a late failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('network')
      }),
    )
    render(<Section />)
    await act(async () => {})
    expect(screen.getByRole('alert').textContent).toBeTruthy()
    let fail!: (e: Error) => void
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise<Response>((_, reject) => {
            fail = reject
          }),
      ),
    )
    const gone = render(<Section />)
    gone.unmount()
    await act(async () => {
      fail(new TypeError('network'))
    })
  })

  it('keeps the rows and what is typed when a read after a save fails', async () => {
    let gets = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          return json(200, { ok: true, kind: 'claude', version: 2 })
        }
        gets++
        if (gets === 2) throw new TypeError('network')
        return json(200, view(gets === 1 ? [] : ['--verbose'], gets).body)
      }),
    )
    render(<Section />)
    await act(async () => {})
    const codex = () =>
      screen.getByRole('textbox', { name: 'Codex' }) as HTMLInputElement
    fireEvent.change(codex(), { target: { value: '--oss' } })
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    expect(screen.getByRole('alert').textContent).toContain(
      'Could not read the extra flags',
    )
    expect(codex().value).toBe('--oss')
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Read again' }))
    })
    expect(screen.queryByRole('alert')).toBeNull()
    expect(codex().value).toBe('--oss')
    expect(claudeBox().value).toBe('--verbose')
  })

  it('takes a list saved as saved even when the read after it fails', async () => {
    let gets = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          return json(200, { ok: true, kind: 'claude', version: 2 })
        }
        gets++
        if (gets === 2) throw new TypeError('network')
        return json(200, view([], 1).body)
      }),
    )
    render(<Section />)
    await act(async () => {})
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    // The server holds --verbose: emptying the box is a change to save
    fireEvent.change(claudeBox(), { target: { value: '' } })
    expect((saveButtons()[0] as HTMLButtonElement).disabled).toBe(false)
  })

  it('keeps a row busy until the newest read, not an older one, is in', async () => {
    const pending: ((r: Response) => void)[] = []
    let gets = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          return json(200, { ok: true, kind: 'x', version: 2 })
        }
        gets++
        if (gets === 1) return json(200, view([], 1).body)
        return new Promise<Response>((r) => pending.push(r))
      }),
    )
    render(<Section />)
    await act(async () => {})
    const codex = () =>
      screen.getByRole('textbox', { name: 'Codex' }) as HTMLInputElement
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    fireEvent.change(codex(), { target: { value: '--oss' } })
    await act(async () => {
      fireEvent.click(saveButtons()[1])
    })
    expect(pending).toHaveLength(2)
    // The older read answers first: the first row still waits
    await act(async () => {
      pending[0](json(200, view(['--verbose'], 2).body))
    })
    expect(claudeBox().disabled).toBe(true)
    await act(async () => {
      pending[1](json(200, view(['--verbose'], 2).body))
    })
    expect(claudeBox().disabled).toBe(false)
    expect(codex().disabled).toBe(false)
  })

  it('takes what a newer version holds as saved, after a read that failed', async () => {
    let gets = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          return json(200, { ok: true, kind: 'claude', version: 2 })
        }
        gets++
        if (gets === 2) throw new TypeError('network')
        // Changed back elsewhere: the same empty list, at a newer version
        return json(200, view([], gets === 1 ? 1 : 3).body)
      }),
    )
    render(<Section />)
    await act(async () => {})
    fireEvent.change(claudeBox(), { target: { value: '--verbose' } })
    await act(async () => {
      fireEvent.click(saveButtons()[0])
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Read again' }))
    })
    expect(claudeBox().value).toBe('')
    expect((saveButtons()[0] as HTMLButtonElement).disabled).toBe(true)
    expect(screen.queryByRole('status')).toBeNull()
  })
})
