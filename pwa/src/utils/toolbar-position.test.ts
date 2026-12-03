import { describe, expect, it } from 'vitest'
import {
  DEFAULT_TOOLBAR_POSITION,
  resolveToolbarPosition,
  TOOLBAR_POSITIONS,
} from './toolbar-position'

describe('resolveToolbarPosition', () => {
  it('keeps each known position', () => {
    for (const position of TOOLBAR_POSITIONS)
      expect(resolveToolbarPosition(position)).toBe(position)
  })

  it('falls back to the right bar for an unknown or missing value', () => {
    expect(DEFAULT_TOOLBAR_POSITION).toBe('right')
    expect(resolveToolbarPosition('left')).toBe('right')
    expect(resolveToolbarPosition(1)).toBe('right')
    expect(resolveToolbarPosition(null)).toBe('right')
    expect(resolveToolbarPosition(undefined)).toBe('right')
  })
})
