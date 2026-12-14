import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AgentStartFlagsSection, splitFlags } from './agent-start-flags-section'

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
    const { container } = render(<AgentStartFlagsSection />)
    await act(async () => {})
    expect(container.textContent).toBe('')
  })

  it('saves a list at the version read, then reads it again', async () => {
    const calls = stub(
      [view(['--verbose'], 1), view(['--model', 'opus'], 2)],
      [{ status: 200, body: { ok: true, kind: 'claude', version: 2 } }],
    )
    render(<AgentStartFlagsSection />)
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
    render(<AgentStartFlagsSection />)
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
    render(<AgentStartFlagsSection />)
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

  it('shows nothing where the server has no such route', async () => {
    stub([{ status: 404, body: { code: 'not_found', error: 'x' } }])
    const { container } = render(<AgentStartFlagsSection />)
    await act(async () => {})
    expect(container.textContent).toBe('')
  })

  it('says why the flags cannot be read', async () => {
    stub([{ status: 409, body: { code: 'flags_unreadable', error: 'x' } }])
    render(<AgentStartFlagsSection />)
    await act(async () => {})
    expect(screen.getByRole('alert').textContent).toBe(
      'The saved flags cannot be read. Fix or remove the file on the host',
    )
  })
})
