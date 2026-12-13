import { describe, expect, it } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { backgroundCount, backgroundJobs } from './chat-background'

describe('backgroundCount', () => {
  it('adds what the terminal counts', () => {
    expect(backgroundCount('1 shell')).toBe(1)
    expect(backgroundCount('2 shells, 1 monitor')).toBe(3)
    expect(backgroundCount('a shell')).toBe(1)
  })
})

describe('backgroundJobs', () => {
  const entries: TranscriptEntry[] = [
    {
      id: 'a',
      ts: '2026-12-11T01:00:00Z',
      role: 'assistant',
      parts: [
        {
          kind: 'tool',
          tool: 'Bash',
          toolId: 't1',
          input: 'pnpm build',
          background: true,
        },
        { kind: 'tool', tool: 'Bash', toolId: 't2', input: 'ls' },
      ],
    },
    {
      id: 'b',
      ts: '2026-12-11T01:05:00Z',
      role: 'assistant',
      parts: [
        {
          kind: 'tool',
          tool: 'Bash',
          toolId: 't3',
          input: 'pnpm test:integration',
          detail: { description: 'Run the integration suite' },
          background: true,
        },
      ],
    },
  ]

  it('names the last that many calls started in the background, newest first', () => {
    expect(backgroundJobs(entries, 1, new Set())).toEqual([
      {
        id: 't3',
        label: 'Run the integration suite',
        since: Date.parse('2026-12-11T01:05:00Z'),
      },
    ])
    expect(backgroundJobs(entries, 5, new Set()).map((j) => j.id)).toEqual([
      't3',
      't1',
    ])
  })

  it('leaves out the calls whose task has ended', () => {
    expect(backgroundJobs(entries, 1, new Set(['t3']))).toEqual([
      {
        id: 't1',
        label: 'pnpm build',
        since: Date.parse('2026-12-11T01:00:00Z'),
      },
    ])
    expect(backgroundJobs(entries, 5, new Set(['t1', 't3']))).toEqual([])
  })

  it('labels a call by its command, input or tool, first line only', () => {
    const part = (p: object) => ({
      kind: 'tool' as const,
      tool: 'Bash',
      background: true,
      ...p,
    })
    const jobs = backgroundJobs(
      [
        {
          id: 'x',
          ts: 'not a date',
          role: 'assistant',
          parts: [
            { kind: 'text', text: 'Starting them' },
            part({ tool: '' }),
            part({}),
            part({ input: 'pnpm dev\n--port 5173' }),
            part({ detail: { command: 'make watch' } }),
          ],
        },
      ],
      9,
      new Set(),
    )
    expect(jobs).toEqual([
      { id: 'x:4', label: 'make watch', since: undefined },
      { id: 'x:3', label: 'pnpm dev', since: undefined },
      { id: 'x:2', label: 'Bash', since: undefined },
      { id: 'x:1', label: '', since: undefined },
    ])
  })
})
