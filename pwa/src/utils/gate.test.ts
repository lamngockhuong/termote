import { describe, expect, it, vi } from 'vitest'
import { isWaiting, parseGate, parseGateSlots, readUpTo } from './gate'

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

  it('refuses an answer that is no status', () => {
    for (const v of [
      null,
      'x',
      [],
      {},
      { error: 'x' },
      { verdict: '' },
      { verdict: 5 },
    ])
      expect(() => parseGate(v)).toThrow('not a gate status')
  })

  it('takes anything beside the verdict without failing', () => {
    for (const v of [
      { verdict: 'go' },
      { verdict: 'go', slots: 1, reasons: {}, psi: null },
    ]) {
      expect(parseGate(v)).toMatchObject({
        verdict: 'go',
        reasons: [],
        cpu: null,
        disks: [],
        stalled: null,
        slots: { limit: 0, used: null },
        running: null,
        unread: 0,
        missing: [
          { what: 'queue', why: 'failed' },
          { what: 'slots', why: 'failed' },
        ],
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
    expect(
      parseGate({ verdict: 'go', commands: [{}] }).commands?.[0].seconds,
    ).toBe(0)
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
    expect(gate.waiting).toBeNull()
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

it('tells a folder by its last name', () => {
  const at = (worktree: unknown) =>
    parseGate({ verdict: 'go', commands: [{ worktree }] }).commands?.[0]
      .worktree
  expect(at('/home/bob/api/')).toBe('api')
  expect(at('C:\\Users\\bob\\web')).toBe('web')
  expect(at('api')).toBe('api')
  expect(at(5)).toBe('')
})

describe('what an answer is without', () => {
  const known = {
    verdict: 'go',
    slots: { limit: 2, used: 0 },
    running: 0,
    waiting: 0,
  }
  const missing = (v: object) => parseGate({ ...known, ...v }).missing

  it('has a reason for each, and drops words it does not know', () => {
    expect(missing({})).toEqual([])
    expect(
      missing({
        missing: {
          cpu: 'timed_out',
          disk: 'no_disk',
          queue: 'constructor',
          other: 'failed',
        },
      }),
    ).toEqual([
      { what: 'cpu', why: 'timed_out' },
      { what: 'disk', why: 'no_disk' },
      { what: 'queue', why: 'failed' },
    ])
  })

  it('says nothing of what is still measured or few systems give', () => {
    expect(
      missing({ missing: { io: 'one_sample', psi: 'unsupported' } }),
    ).toEqual([])
    expect(missing({ missing: { psi: 'failed' } })).toHaveLength(1)
  })

  it('tells of free space only where it counts', () => {
    const at = (x: object) =>
      missing({ volumes: [{ total: null, free: null, ...x }] })
    expect(at({ counts: false, missing: 'timed_out' })).toEqual([])
    expect(at({ counts: true, missing: 'timed_out' })).toEqual([
      { what: 'space', why: 'timed_out' },
    ])
    expect(at({ counts: true })).toEqual([{ what: 'space', why: 'failed' }])
    expect(at({ counts: true, free: 5 })).toEqual([])
  })
})

describe('parseGateSlots', () => {
  const good = { slots: 2, default: 3, custom: true, max: 8, canChange: true }
  const advice = (a: object, slots = 2) =>
    parseGateSlots({ ...good, slots, advice: a }).advice

  it('takes whole numbers in range only', () => {
    expect(parseGateSlots(good)).toEqual({ ...good, advice: null })
    expect(parseGateSlots({ slots: 1, default: 1, max: 99 })).toEqual({
      slots: 1,
      default: 1,
      custom: false,
      max: 16,
      canChange: false,
      advice: null,
    })
    for (const bad of [
      null,
      {},
      { ...good, slots: 0 },
      { ...good, slots: 9 },
      { ...good, slots: 2.5 },
      { ...good, slots: '2' },
      { ...good, default: null },
    ])
      expect(() => parseGateSlots(bad), JSON.stringify(bad)).toThrow()
  })

  it('takes advice it knows, for a number that way', () => {
    const basis = { commands: 40, days: 5, waitedPercent: 135, x: 1 }
    expect(advice({ action: 'raise', suggested: 3, basis })).toEqual({
      action: 'raise',
      suggested: 3,
      basis: { commands: 40, days: 5, waitedPercent: 100 },
    })
    expect(advice({ action: 'lower', suggested: 1 })?.suggested).toBe(1)
    expect(advice({ action: 'keep', suggested: 3 })).toEqual({
      action: 'keep',
      suggested: null,
      basis: { commands: 0, days: 0, waitedPercent: 0 },
    })
    for (const bad of [
      { action: 'toString', suggested: 3 },
      { action: 'raise', suggested: 2 },
      { action: 'raise', suggested: 1 },
      { action: 'lower', suggested: 2 },
      { action: 'lower', suggested: 3 },
      { action: 'raise', suggested: 9 },
      { action: 'raise' },
    ])
      expect(advice(bad), JSON.stringify(bad)).toBeNull()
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
