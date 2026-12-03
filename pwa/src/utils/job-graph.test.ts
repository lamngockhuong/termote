import { describe, expect, it } from 'vitest'
import type { Job } from '../hooks/use-mux-api'
import { type JobGraph, layoutJobGraph } from './job-graph'

const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: `Job ${id}`,
  state: 'todo',
  updated: '2026-12-01T00:00:00Z',
  live: {},
  ...over,
})

const ALL = { filter: 'all', hidden: new Set<string>() }

const layers = (g: JobGraph, b = 0) => g.blocks[b].layers
const outline = (g: JobGraph, b = 0) =>
  g.outline[b].map((r) => `${'  '.repeat(r.depth)}${r.id}${r.ref ? '*' : ''}`)

describe('layoutJobGraph', () => {
  it('lays a chain out left to right', () => {
    const g = layoutJobGraph(
      [
        job('c', { after: ['b'] }),
        job('b', { after: ['a'] }),
        job('a', { state: 'active' }),
      ],
      ALL,
    )
    expect(g.blocks).toHaveLength(1)
    expect(layers(g)).toEqual([['a'], ['b'], ['c']])
    expect(g.blocks[0].edges).toEqual([
      { from: 'b', to: 'c', kind: 'open' },
      { from: 'a', to: 'b', kind: 'open' },
    ])
    expect(g.blocks[0].nodes.get('b')).toEqual({
      id: 'b',
      job: expect.objectContaining({ id: 'b' }),
      outside: false,
      hidden: false,
      layer: 1,
    })
    expect(outline(g)).toEqual(['a', '  b', '    c'])
    expect(g.isolated).toBe(0)
  })

  it('puts a job waiting on several after the longest of them, once', () => {
    // d waits on a (layer 0) and c (layer 2)
    const g = layoutJobGraph(
      [
        job('a'),
        job('b', { after: ['a'] }),
        job('c', { after: ['b', 'b'] }),
        job('d', { after: ['a', 'c'] }),
      ],
      ALL,
    )
    expect(layers(g)).toEqual([['a'], ['b'], ['c'], ['d']])
    // Under the first parent reached, a ref row under the other
    expect(outline(g)).toEqual(['a', '  b', '    c', '      d', '  d*'])
    // A repeated id in after is one edge
    expect(g.blocks[0].edges.filter((e) => e.to === 'c')).toHaveLength(1)
  })

  it('splits unconnected chains into blocks, the most urgent first', () => {
    const g = layoutJobGraph(
      [
        job('a', { created: '2026-12-01T01:00:00Z' }),
        job('b', { after: ['a'] }),
        job('x', { created: '2026-12-01T00:00:00Z' }),
        job('y', { after: ['x'] }),
        job('p', { priority: 'high', created: '2026-12-02T00:00:00Z' }),
        job('q', { after: ['p'] }),
      ],
      ALL,
    )
    expect(g.blocks.map((b) => b.layers[0])).toEqual([['p'], ['x'], ['a']])
    expect(g.outline.map((o) => o[0].id)).toEqual(['p', 'x', 'a'])
  })

  it('orders a layer by priority then age, the next by where parents stand', () => {
    const g = layoutJobGraph(
      [
        job('low', { priority: 'low', created: '2026-11-01T00:00:00Z' }),
        job('new', { created: '2026-12-02T00:00:00Z' }),
        job('old', { created: '2026-11-30T00:00:00Z' }),
        job('nodate'),
        job('high', { priority: 'high', created: '2026-12-03T00:00:00Z' }),
        job('t', {
          after: ['low', 'new', 'old', 'nodate', 'high'],
        }),
        // Under the last root and the first: the mean puts it in the middle
        job('m', { after: ['low', 'high'] }),
        job('h', { after: ['high'] }),
        job('h2', { after: ['high'], priority: 'high' }),
        job('l', { after: ['low'] }),
      ],
      ALL,
    )
    expect(layers(g)[0]).toEqual(['high', 'old', 'new', 'nodate', 'low'])
    // Means: h, h2 0; m 2; t 2; l 4. Ties by priority, then age, then id
    expect(layers(g)[1]).toEqual(['h2', 'h', 'm', 't', 'l'])
  })

  it('keeps a finished job only while an unfinished one waits on it', () => {
    const g = layoutJobGraph(
      [
        job('done1', { state: 'done' }),
        job('next', { after: ['done1'] }),
        job('failed1', { state: 'failed' }),
        job('stuck', { after: ['failed1', 'gone1'] }),
        job('ab', { state: 'abandoned' }),
        job('stuck2', { state: 'review', after: ['ab'] }),
        // Finished waiting on finished, and finished waiting on open: none
        job('old1', { state: 'done' }),
        job('old2', { state: 'done', after: ['old1'] }),
        job('open1', { state: 'active' }),
        job('old3', { state: 'failed', after: ['open1'] }),
      ],
      ALL,
    )
    const ids = g.blocks.flatMap((b) => [...b.nodes.keys()]).sort()
    expect(ids).toEqual(['ab', 'done1', 'failed1', 'next', 'stuck', 'stuck2'])
    const kinds = Object.fromEntries(
      g.blocks.flatMap((b) => b.edges).map((e) => [e.from, e.kind]),
    )
    expect(kinds).toEqual({ done1: 'done', failed1: 'failed', ab: 'failed' })
    // open1 waits on none and none open waits on it
    expect(g.isolated).toBe(1)
  })

  it('counts the jobs with no dependency, and those waiting on a dialog', () => {
    const g = layoutJobGraph(
      [
        job('a'),
        job('b', { state: 'active', live: { status: 'blocked' } }),
        job('c', { state: 'review', live: { status: 'blocked' } }),
        job('d', { state: 'done', live: { status: 'blocked' } }),
        job('e', { after: ['gone'] }),
        job('self', { after: ['self'] }),
      ],
      ALL,
    )
    expect(g.blocks).toEqual([])
    expect(g.outline).toEqual([])
    expect(g.isolated).toBe(5)
    expect(g.dialogWaiting).toBe(2)
  })

  it('shows the jobs outside the filter that a shown one connects to', () => {
    const jobs = [
      job('a', { workspace: 'w1' }),
      job('b', { workspace: 'w2', after: ['a'] }),
      job('c', { workspace: 'w2', after: ['b'] }),
      job('x', { workspace: 'w2' }),
      job('y', { workspace: 'w2', after: ['x'] }),
      job('lone', { workspace: 'w1' }),
      job('other', { workspace: 'w2' }),
    ]
    const g = layoutJobGraph(jobs, { filter: 'ws:w1', hidden: new Set() })
    // b is drawn, outside; the b to c edge and the x, y block are not
    expect(g.blocks).toHaveLength(1)
    expect(layers(g)).toEqual([['a'], ['b']])
    expect(g.blocks[0].nodes.get('b')).toMatchObject({
      outside: true,
      hidden: false,
    })
    expect(g.blocks[0].nodes.get('a')?.outside).toBe(false)
    expect(g.isolated).toBe(1)
    const none = layoutJobGraph(
      [job('n'), job('m', { workspace: 'w1', after: ['n'] })],
      { filter: 'none', hidden: new Set() },
    )
    expect(none.blocks[0].nodes.get('m')?.outside).toBe(true)
    // The search narrows what is shown the same way
    const found = layoutJobGraph(jobs, {
      filter: 'all',
      hidden: new Set(),
      search: 'JOB Y',
    })
    expect(found.blocks).toHaveLength(1)
    expect(found.blocks[0].nodes.get('x')?.outside).toBe(true)
    expect(found.blocks[0].nodes.get('y')?.outside).toBe(false)
    expect(found.isolated).toBe(0)
  })

  it('never gives a hidden workspace job, nor draws a part of only those', () => {
    const jobs = [
      job('a', { title: 'Secret', workspace: 'h' }),
      job('b', { after: ['a'] }),
      job('c', { workspace: 'h', after: ['a'] }),
      job('d', { workspace: 'h', live: { status: 'blocked' } }),
      job('e', { workspace: 'h', after: ['d'] }),
    ]
    const g = layoutJobGraph(jobs, { filter: 'all', hidden: new Set(['h']) })
    expect(g.blocks).toHaveLength(1)
    expect([...g.blocks[0].nodes.keys()].sort()).toEqual(['a', 'b'])
    expect(g.blocks[0].nodes.get('a')).toEqual({
      id: 'a',
      job: undefined,
      outside: false,
      hidden: true,
      layer: 0,
    })
    expect(g.isolated).toBe(0)
    expect(g.dialogWaiting).toBe(0)
  })

  it('lays out a cycle a damaged file holds without looping', () => {
    const g = layoutJobGraph(
      [
        job('a'),
        job('b', { after: ['a', 'c'] }),
        job('c', { after: ['b'] }),
        job('x', { after: ['y'] }),
        job('y', { after: ['x'] }),
      ],
      ALL,
    )
    expect(g.blocks).toHaveLength(2)
    const chain = g.blocks.find((b) => b.nodes.has('a'))
    expect(chain?.layers).toEqual([['a'], ['b', 'c']])
    const ring = g.blocks.find((b) => b.nodes.has('x'))
    expect(ring?.layers).toEqual([['x', 'y']])
    const rows = g.outline.map((o) =>
      o.map((r) => `${r.depth}${r.id}${r.ref ? '*' : ''}`),
    )
    expect(rows).toContainEqual(['0a', '1b', '2c', '3b*'])
    expect(rows).toContainEqual(['0x', '1y', '2x*'])
  })
})
