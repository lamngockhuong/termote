import { createEvent, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { Job } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import { JobSearchField, jobNeedle, searchJobs } from './job-search-field'

const job = (id: string, title: string): Job => ({
  id,
  title,
  state: 'todo',
  updated: 'u',
  live: {},
})

const JOBS = [
  job('j1', 'Fix the Login page'),
  job('j2', 'Write docs'),
  job('j12', 'Ship the release'),
]

function Field({ initial = '' }: { initial?: string }) {
  const [value, setValue] = useState(initial)
  return <JobSearchField value={value} onChange={setValue} />
}

const box = () => screen.getByRole('searchbox', { name: 'Find a job' })

describe('job search', () => {
  it('trims the text and ignores its case', () => {
    expect(jobNeedle('  LoGin ')).toBe('login')
    expect(jobNeedle('   ')).toBe('')
  })

  it('finds the jobs whose title or id holds the text', () => {
    const ids = (q: string) => searchJobs(JOBS, q).map((j) => j.id)
    expect(ids('')).toEqual(['j1', 'j2', 'j12'])
    expect(ids('  ')).toEqual(['j1', 'j2', 'j12'])
    expect(ids('login')).toEqual(['j1'])
    expect(ids(' DOCS ')).toEqual(['j2'])
    expect(ids('j1')).toEqual(['j1', 'j12'])
    expect(ids('J12')).toEqual(['j12'])
    expect(ids('nothing')).toEqual([])
    // A copy: the caller may sort it
    expect(searchJobs(JOBS, '')).not.toBe(JOBS)
  })

  it('takes the text typed, with a button to clear it', () => {
    render(<Field />)
    expect(box()).toHaveAttribute('placeholder', 'Find a job by title or id…')
    expect(
      screen.queryByRole('button', { name: 'Clear the search' }),
    ).toBeNull()
    fireEvent.change(box(), { target: { value: 'docs' } })
    expect(box()).toHaveValue('docs')
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }))
    expect(box()).toHaveValue('')
    expect(box()).toHaveFocus()
    expect(
      screen.queryByRole('button', { name: 'Clear the search' }),
    ).toBeNull()
  })

  it('clears with Esc, and leaves Esc on an empty box to the page', () => {
    render(<Field initial="docs" />)
    const esc = createEvent.keyDown(box(), { key: 'Escape' })
    fireEvent(box(), esc)
    expect(box()).toHaveValue('')
    expect(esc.defaultPrevented).toBe(true)
    const again = createEvent.keyDown(box(), { key: 'Escape' })
    fireEvent(box(), again)
    expect(again.defaultPrevented).toBe(false)
  })

  it('leaves other keys, and an Esc ending an IME composition, alone', () => {
    render(<Field initial="docs" />)
    const enter = createEvent.keyDown(box(), { key: 'Enter' })
    fireEvent(box(), enter)
    expect(enter.defaultPrevented).toBe(false)
    fireEvent.keyDown(box(), { key: 'Escape', isComposing: true })
    expect(box()).toHaveValue('docs')
  })

  it('reads in Vietnamese', () => {
    renderWithLocale(<Field initial="x" />, 'vi')
    const vi = screen.getByRole('searchbox', { name: 'Tìm việc' })
    expect(vi).toHaveAttribute('placeholder', 'Tìm việc theo tiêu đề hoặc id…')
    expect(screen.getByRole('button', { name: 'Xóa ô tìm' })).toBeVisible()
  })
})
