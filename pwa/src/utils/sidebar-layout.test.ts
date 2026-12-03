import { describe, expect, it } from 'vitest'
import {
  DEFAULT_SIDEBAR_LAYOUT,
  resolveSidebarLayout,
  SIDEBAR_LAYOUTS,
} from './sidebar-layout'

describe('resolveSidebarLayout', () => {
  it('keeps each known layout', () => {
    for (const layout of SIDEBAR_LAYOUTS)
      expect(resolveSidebarLayout(layout)).toBe(layout)
  })

  it('falls back to compact for an unknown or missing value', () => {
    expect(DEFAULT_SIDEBAR_LAYOUT).toBe('compact')
    expect(resolveSidebarLayout('grid')).toBe('compact')
    expect(resolveSidebarLayout(1)).toBe('compact')
    expect(resolveSidebarLayout(null)).toBe('compact')
    expect(resolveSidebarLayout(undefined)).toBe('compact')
  })
})
