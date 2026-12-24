import { createEvent, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { renderWithLocale } from '../i18n/test-utils'
import { JobSearchField } from './job-search-field'

function Field({ initial = '' }: { initial?: string }) {
  const [value, setValue] = useState(initial)
  return <JobSearchField value={value} onChange={setValue} />
}

const box = () => screen.getByRole('searchbox', { name: 'Find a job' })

describe('job search field', () => {
  it('takes the text typed, with a button to clear it', () => {
    render(<Field />)
    expect(box()).toHaveAttribute(
      'placeholder',
      'Find a job by title, prompt, branch…',
    )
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
    expect(vi).toHaveAttribute(
      'placeholder',
      'Tìm theo tiêu đề, prompt, nhánh…',
    )
    expect(screen.getByRole('button', { name: 'Xóa ô tìm' })).toBeVisible()
  })
})
