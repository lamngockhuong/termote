import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { SubagentNode } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  flattenSubagents,
  formatTokens,
  SUBAGENT_TREE_MAX,
  SubagentTree,
  subagentDuration,
  subagentFacts,
  subagentSummary,
} from './subagent-tree'

const en = tFor('en')

const NOW = Date.parse('2026-10-13T10:00:00Z')
const node = (over: Partial<SubagentNode>): SubagentNode => ({
  id: 'a',
  type: 'Explore',
  status: 'running',
  depth: 1,
  children: [],
  ...over,
})

const TREE = {
  nodes: [
    node({
      id: 'a1',
      type: 'code-reviewer',
      description: 'Review parser',
      status: 'done',
      startTs: '2026-10-13T09:50:00Z',
      endTs: '2026-10-13T09:53:30Z',
      lastTool: 'Read',
      tokens: 30_300,
    }),
    node({
      id: 'a2',
      description: 'Trace the lexer',
      startTs: '2026-10-13T09:59:18Z',
      lastTool: 'Grep',
      children: [
        node({
          id: 'a4',
          type: 'general-purpose',
          status: 'error',
          depth: 2,
          startTs: '2026-10-13T08:00:00Z',
          endTs: '2026-10-13T10:00:00Z',
        }),
      ],
    }),
    node({ id: 'a3', status: 'done', statusGuessed: true }),
    node({ id: 'a5', status: 'stopped', endTs: '2026-10-13T10:00:00Z' }),
  ],
}

describe('SubagentTree text', () => {
  it('shows the hidden characters of a description and a tool', () => {
    render(
      <SubagentTree
        tree={{
          nodes: [
            node({
              type: 'Ex\u202eplore',
              description: 'fix \u202etxt.exe',
              lastTool: 'Read\u061c',
            }),
          ],
        }}
        error={false}
        now={NOW}
      />,
    )
    expect(screen.getByText('fix ⟨U+202E⟩txt.exe')).toBeInTheDocument()
    expect(screen.getByText('Read⟨U+061C⟩')).toBeInTheDocument()
    expect(screen.getByText('Ex⟨U+202E⟩plore')).toBeInTheDocument()
  })
})

describe('subagent helpers', () => {
  it('counts and times subagents', () => {
    expect(flattenSubagents(TREE.nodes).map((n) => n.id)).toEqual([
      'a1',
      'a2',
      'a4',
      'a3',
      'a5',
    ])
    expect(subagentSummary(TREE, en)).toBe('5 subagents, 1 running')
    expect(subagentSummary({ nodes: [node({ status: 'done' })] }, en)).toBe(
      '1 subagent',
    )
    expect(subagentSummary({ nodes: [] }, en)).toBeUndefined()
    expect(subagentSummary(undefined, en)).toBeUndefined()
    const [a1, a2, a4, a3] = flattenSubagents(TREE.nodes)
    expect(subagentDuration(a1, NOW, en)).toBe('3 min')
    expect(subagentDuration(a2, NOW, en)).toBe('42 s')
    expect(subagentDuration(a4, NOW, en)).toBe('2 h')
    expect(subagentDuration(a3, NOW, en)).toBeUndefined()
    expect(
      subagentDuration(node({ status: 'done', startTs: 'x' }), NOW, en),
    ).toBeUndefined()
  })
})

describe('SubagentTree', () => {
  it('lists each subagent with its status, indented by depth', () => {
    render(<SubagentTree tree={TREE} error={false} now={NOW} />)
    const items = within(
      screen.getByRole('list', { name: 'Subagents' }),
    ).getAllByRole('listitem')
    expect(items.map((li) => li.getAttribute('data-status'))).toEqual([
      'done',
      'running',
      'error',
      'done',
      'stopped',
    ])
    expect(items[0]).toHaveTextContent(
      'code-reviewer· done · 3 min · ↓ 30k tokens',
    )
    // No count without a request read
    expect(items[1]).not.toHaveTextContent('tokens')
    expect(items[0]).toHaveTextContent('Review parser')
    expect(items[1]).toHaveTextContent('Grep')
    expect(items[2]).toHaveTextContent('failed')
    expect(items[2].style.marginLeft).toBe('12px')
    expect(items[3]).toHaveTextContent('done (guessed)')
    expect(items[4]).toHaveTextContent('stopped')
    expect(items[4]).not.toHaveTextContent('failed')
    // Only a running subagent's icon glows, and only with motion allowed
    const pulsing = document.querySelectorAll('[data-motion]')
    expect(pulsing).toHaveLength(1)
    expect(pulsing[0]).toHaveAttribute('data-motion', 'pulse')
    expect(pulsing[0]).toHaveClass('motion-safe:animate-icon-pulse')
    expect(items[1].contains(pulsing[0])).toBe(true)
    // It only glows, so it is not drawn as a spinner that never turns
    expect(pulsing[0].querySelector('svg')?.getAttribute('class')).not.toMatch(
      /lucide-loader|animate/,
    )
  })

  it('counts what it does not draw', () => {
    const many = Array.from({ length: SUBAGENT_TREE_MAX + 3 }, (_, i) =>
      node({ id: `n${i}` }),
    )
    const { rerender } = render(
      <SubagentTree tree={{ nodes: many }} error={false} now={NOW} />,
    )
    expect(screen.getAllByRole('listitem')).toHaveLength(SUBAGENT_TREE_MAX)
    expect(screen.getByText('and 3 more')).toBeInTheDocument()
    rerender(
      <SubagentTree
        tree={{ nodes: [node({})], truncated: true }}
        error={false}
        now={NOW}
      />,
    )
    expect(
      screen.getByText('Older or deeper subagents not shown'),
    ).toBeInTheDocument()
  })

  it('waits, fails or has none', () => {
    const { container, rerender } = render(
      <SubagentTree error={false} now={NOW} />,
    )
    expect(
      container.querySelector('.motion-safe\\:animate-pulse'),
    ).not.toBeNull()
    rerender(<SubagentTree error now={NOW} />)
    expect(screen.getByText('Could not read subagents.')).toBeInTheDocument()
    rerender(<SubagentTree tree={{ nodes: [] }} error={false} now={NOW} />)
    expect(screen.getByText('No subagents.')).toBeInTheDocument()
  })
})

describe('SubagentTree rows that open', () => {
  it('makes each row a named button', () => {
    const onOpen = vi.fn()
    render(<SubagentTree tree={TREE} error={false} now={NOW} onOpen={onOpen} />)
    const list = screen.getByRole('list', { name: 'Subagents' })
    const rows = within(list).getAllByRole('button')
    expect(rows).toHaveLength(5)
    // A native button: Enter and Space press it
    expect(rows[0].tagName).toBe('BUTTON')
    expect(rows[0]).toHaveAttribute('type', 'button')
    // A hover a card's background shows, and no margin past its row (a
    // scrollbar for a single subagent)
    expect(rows[0].className).toContain('hover:bg-surface-raised')
    expect(rows[0].className).not.toMatch(/-my-/)
    // Named by type and description, or the type alone
    expect(rows[0]).toHaveAccessibleName(
      'Open the conversation of code-reviewer: Review parser',
    )
    expect(rows[2]).toHaveAccessibleName(
      'Open the conversation of general-purpose',
    )
    expect(rows[0]).toHaveTextContent('code-reviewer· done · 3 min')
    fireEvent.click(rows[0])
    expect(onOpen).toHaveBeenLastCalledWith(TREE.nodes[0])
    fireEvent.click(rows[2])
    expect(onOpen).toHaveBeenLastCalledWith(TREE.nodes[1].children[0])
  })

  it('has no button without onOpen', () => {
    render(<SubagentTree tree={TREE} error={false} now={NOW} />)
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('says what a subagent did after its type', () => {
    expect(subagentFacts(TREE.nodes[0], NOW, en, 'en')).toBe(
      'done · 3 min · ↓ 30k tokens',
    )
    expect(subagentFacts(TREE.nodes[2], NOW, en, 'en')).toBe('done (guessed)')
  })
})

describe('formatTokens', () => {
  it('fits the count in a few characters', () => {
    expect(formatTokens(950)).toBe('950')
    expect(formatTokens(12_345)).toBe('12k')
    expect(formatTokens(1_234)).toBe('1.2k')
    expect(formatTokens(184_400)).toBe('184k')
    expect(formatTokens(1_250_000)).toBe('1.3M')
  })
})
