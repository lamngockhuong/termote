import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { TranscriptPart } from '../hooks/use-mux-api'
import { answeredOptions, SkillChip, ToolCard, toolDot } from './chat-tool-card'

const questions = [
  {
    header: 'Kind',
    question: 'Which kind of question do you want?',
    options: [
      { label: 'Try the box', description: 'Only see how it works' },
      { label: 'For an issue' },
    ],
  },
  {
    header: 'Parts',
    question: 'Which parts?',
    multiSelect: true,
    options: [{ label: 'Server' }, { label: 'PWA' }, { label: 'Docs, site' }],
  },
]

const ask = (more?: Partial<TranscriptPart>): TranscriptPart => ({
  kind: 'tool',
  tool: 'AskUserQuestion',
  toolId: 't1',
  input: 'Which kind of question do you want?',
  detail: { questions },
  ...more,
})

const rejected =
  "The user doesn't want to proceed with this tool use. The tool use was rejected"

describe('AskUserQuestion card', () => {
  it('shows each question with its header and options', () => {
    const { container } = render(<ToolCard part={ask()} />)
    expect(container.querySelectorAll('[data-question]')).toHaveLength(2)
    expect(screen.getByText('Kind')).toBeInTheDocument()
    expect(
      screen.getByText('Which kind of question do you want?'),
    ).toBeInTheDocument()
    expect(screen.getByText('Try the box')).toBeInTheDocument()
    expect(screen.getByText('— Only see how it works')).toBeInTheDocument()
    expect(container.querySelector('[data-picked]')).toBeNull()
    // The line above does not repeat the first question
    expect(
      screen.getAllByText('Which kind of question do you want?'),
    ).toHaveLength(1)
  })

  it('answered: marks the picked options, an answer typed in under them, no output', () => {
    const { container } = render(
      <ToolCard
        part={ask({
          result: 'Your questions have been answered: ...',
          answers: [
            {
              question: 'Which kind of question do you want?',
              answer: 'Something else entirely',
            },
            { question: 'Which parts?', answer: 'Server, Docs, site' },
          ],
        })}
      />,
    )
    const picked = [...container.querySelectorAll('[data-picked]')].map(
      (li) => li.textContent,
    )
    expect(picked).toEqual(['Server', 'Docs, site'])
    expect(container.querySelector('[data-answer]')).toHaveTextContent(
      'Answer: Something else entirely',
    )
    expect(screen.queryByText(/Your questions have been answered/)).toBeNull()
    expect(screen.queryByRole('button', { name: /output/i })).toBeNull()
  })

  it('declined: a neutral label, the questions still shown, no error colour', () => {
    const part = ask({ declined: true, result: rejected })
    const { container } = render(<ToolCard part={part} />)
    const label = container.querySelector('[data-declined]')
    expect(label).toHaveTextContent('declined')
    expect(label).toHaveClass('text-fg-subtle')
    expect(container.querySelector('.text-danger')).toBeNull()
    expect(container.querySelectorAll('[data-question]')).toHaveLength(2)
    expect(toolDot(part)).toBe('bg-fg-subtle')
    expect(toolDot({ ...part, declined: false, isError: true })).toBe(
      'bg-danger',
    )
    expect(toolDot({ ...part, declined: false })).toBe('bg-success')
  })

  it('a declined skill says so, not as a failure', () => {
    const { container } = render(
      <SkillChip
        part={{
          kind: 'tool',
          tool: 'Skill',
          toolId: 's',
          input: 'ak-cook',
          declined: true,
          result: rejected,
        }}
      />,
    )
    expect(container.querySelector('[data-declined]')).toBeInTheDocument()
    expect(container.querySelector('.text-danger')).toBeNull()
  })

  it('a declined call of another tool keeps its output folded, not in red', () => {
    const { container } = render(
      <ToolCard
        part={{
          kind: 'tool',
          tool: 'Bash',
          toolId: 'b',
          input: 'rm -rf build',
          detail: { command: 'rm -rf build' },
          declined: true,
          result: rejected,
        }}
      />,
    )
    expect(container.querySelector('[data-declined]')).toBeInTheDocument()
    expect(container.querySelector('.text-danger')).toBeNull()
    expect(screen.queryByText(rejected)).toBeNull()
  })
})

describe('answeredOptions', () => {
  const q = questions[1]
  it('reads a label whole, several joined, and what was typed in', () => {
    expect(answeredOptions(q, 'Docs, site')).toEqual({
      picked: new Set(['Docs, site']),
      other: '',
    })
    expect(answeredOptions(q, 'Server, PWA')).toEqual({
      picked: new Set(['Server', 'PWA']),
      other: '',
    })
    expect(answeredOptions(q, 'PWA, only the chat')).toEqual({
      picked: new Set(['PWA']),
      other: 'only the chat',
    })
    expect(answeredOptions({ question: 'Free?' }, 'yes')).toEqual({
      picked: new Set(),
      other: 'yes',
    })
  })
})
