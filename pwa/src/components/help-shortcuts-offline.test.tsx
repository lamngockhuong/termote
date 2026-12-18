import { render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { HelpShortcuts } from './help-shortcuts'

// The editor's chunk could not load (offline, not cached)
vi.mock('../utils/editor-shortcuts', () => {
  throw new Error('offline')
})

describe('HelpShortcuts without the editor keymap', () => {
  it('still lists the other keys, and stops waiting for it', async () => {
    render(<HelpShortcuts />)
    await waitFor(() =>
      expect(
        screen.queryByText('Loading the editor keys…'),
      ).not.toBeInTheDocument(),
    )
    expect(screen.getByText('Save')).toBeInTheDocument()
    expect(screen.queryByText('Undo')).not.toBeInTheDocument()
  })
})
