import { render, screen } from '@testing-library/react'
import { useEffect } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { searchTerms } from '../utils/text-fold'
import {
  matchesSettings,
  NO_WORDS,
  SearchGate,
  SettingsQuery,
  useSettingsWords,
} from './settings-search'

describe('matchesSettings', () => {
  it('matches anything without words', () => {
    expect(matchesSettings([], [])).toBe(true)
  })

  it('finds every word, in any order, across the texts', () => {
    const texts = ['Terminal font', 'A font installed on this device']
    expect(matchesSettings(searchTerms('device font'), texts)).toBe(true)
    expect(matchesSettings(searchTerms('font size'), texts)).toBe(false)
  })

  it('ignores case and diacritics on both sides', () => {
    expect(matchesSettings(searchTerms('giao dien'), ['Giao diện'])).toBe(true)
    expect(matchesSettings(searchTerms('GIAO DIỆN'), ['giao dien'])).toBe(true)
    expect(matchesSettings(searchTerms('dong bo'), ['Đồng bộ'])).toBe(true)
  })

  it('skips missing texts', () => {
    expect(matchesSettings(['x'], [undefined, false, 'x'])).toBe(true)
  })
})

describe('SearchGate', () => {
  // Stands for a section that fetches its own data once mounted
  function Section({ onMount }: { onMount: () => void }) {
    useEffect(() => onMount(), [onMount])
    return <p>section</p>
  }

  function Rows() {
    // What a row inside the gate reads
    return <p data-words={useSettingsWords().join(' ')}>row</p>
  }

  const gated = (words: readonly string[], onMount = vi.fn()) => (
    <SettingsQuery.Provider value={words}>
      <SearchGate>
        <Section onMount={onMount} />
        <Rows />
      </SearchGate>
    </SettingsQuery.Provider>
  )

  it('never mounts what it holds while a search is on', () => {
    const onMount = vi.fn()
    render(gated(['font'], onMount))
    expect(screen.queryByText('section')).toBeNull()
    expect(onMount).not.toHaveBeenCalled()
  })

  it('shows what it holds under a group whose title matched', () => {
    const onMount = vi.fn()
    render(gated(NO_WORDS, onMount))
    expect(screen.getByText('section')).toBeVisible()
    expect(onMount).toHaveBeenCalledOnce()
  })

  it('keeps what it holds mounted, hidden, while a search starts', () => {
    const onMount = vi.fn()
    const { rerender } = render(gated(NO_WORDS, onMount))
    rerender(gated(['font'], onMount))
    const section = screen.getByText('section')
    expect(section.closest('[hidden]')).not.toBeNull()
    // Its rows match nothing, so none is a result
    expect(screen.getByText('row').dataset.words).not.toBe('')
    rerender(gated(NO_WORDS, onMount))
    expect(section.closest('[hidden]')).toBeNull()
    expect(onMount).toHaveBeenCalledOnce()
  })
})
