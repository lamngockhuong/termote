import { describe, expect, it, vi } from 'vitest'
import { isWaiting, parseGate, readUpTo } from './gate'

describe('parseGate', () => {
  it('reads a full answer', () => {
    const gate = parseGate({
      verdict: 'hold',
      ioCounts: 'disk',
      measuring: false,
      reasons: [{ kind: 'disk', level: 'hold', value: 97 }],
      cpu: 20,
      memory: 40.5,
      disks: [{ name: 'sda', busy: 97, latencyMs: 3, readBps: 1, writeBps: 2 }],
      psi: { cpu: 1, memory: 2, io: 3 },
      slots: { limit: 2, used: 1 },
      running: 1,
      waiting: 1,
      commands: [
        {
          name: 'go build',
          label: 'nightly',
          state: 'running',
          seconds: 5,
          worktree: 'api',
          agent: 'claude',
        },
        { name: 'make', state: 'waiting-load', reason: 'disk', seconds: 1 },
      ],
      programs: [
        {
          name: 'go',
          readBps: 1,
          writeBps: 2,
          worktree: 'api',
          agent: 'codex',
        },
      ],
    })
    expect(gate).toMatchObject({
      verdict: 'hold',
      diskOnly: true,
      measuring: false,
      reasons: ['disk'],
      cpu: 20,
      stalled: { memory: 2, io: 3 },
      slots: { limit: 2, used: 1 },
      programs: [{ name: 'go', worktree: 'api', agent: 'codex' }],
    })
    expect(gate.commands?.map(isWaiting)).toEqual([false, true])
    expect(gate.commands?.[1]).toMatchObject({
      label: '',
      reason: 'disk',
      worktree: '',
      agent: '',
    })
  })

  it('takes nothing, or anything, without failing', () => {
    for (const v of [null, 'x', [], { slots: 1, reasons: {}, psi: null }]) {
      expect(parseGate(v)).toMatchObject({
        verdict: 'unknown',
        reasons: [],
        cpu: null,
        disks: [],
        stalled: null,
        slots: { limit: 0, used: 0 },
        running: 0,
        commands: null,
        programs: null,
      })
    }
  })

  it('bounds what another machine sends and drops words it does not know', () => {
    const many = Array(500).fill({
      name: 'x'.repeat(5000),
      kind: 'toString',
      state: 'constructor',
      reason: '__proto__',
      agent: 'constructor',
      seconds: -5,
      busy: Number.NaN,
    })
    expect(parseGate({ commands: [{}] }).commands?.[0].seconds).toBe(0)
    const gate = parseGate({
      verdict: 'valueOf',
      cpu: '20',
      waiting: Number.POSITIVE_INFINITY,
      reasons: many,
      disks: many,
      commands: many,
      programs: many,
    })
    expect(gate.verdict).toBe('unknown')
    expect(gate.reasons).toEqual([])
    expect(gate.cpu).toBeNull()
    expect(gate.waiting).toBe(0)
    expect(gate.disks).toHaveLength(16)
    expect(gate.disks[0].busy).toBeNull()
    expect(gate.programs).toHaveLength(16)
    expect(gate.programs?.[0].agent).toBe('')
    expect(gate.commands).toHaveLength(50)
    expect(gate.commands?.[0]).toMatchObject({
      name: 'x'.repeat(80),
      state: 'waiting-load',
      reason: null,
      agent: '',
      seconds: 0,
    })
  })
})

describe('readUpTo', () => {
  it('reads a small body whole, split characters too', async () => {
    const bytes = new TextEncoder().encode('đã')
    const body = new ReadableStream({
      start(c) {
        c.enqueue(bytes.slice(0, 1))
        c.enqueue(bytes.slice(1))
        c.close()
      },
    })
    expect(await readUpTo(new Response(body), 100)).toBe('đã')
    expect(await readUpTo(new Response(null), 100)).toBe('')
  })

  it('gives up on a large one', async () => {
    const cancel = vi.fn()
    const body = new ReadableStream({
      pull: (c) => c.enqueue(new Uint8Array(60)),
      cancel,
    })
    await expect(readUpTo(new Response(body), 100)).rejects.toThrow('too large')
    expect(cancel).toHaveBeenCalled()
  })
})
