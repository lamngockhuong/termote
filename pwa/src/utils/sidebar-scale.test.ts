import { describe, expect, it } from 'vitest'
import { resolveSidebarScale } from './sidebar-scale'

describe('resolveSidebarScale', () => {
  it('keeps a size offered, else 100', () => {
    expect(resolveSidebarScale(85)).toBe(85)
    expect(resolveSidebarScale(110)).toBe(110)
    expect(resolveSidebarScale(70)).toBe(100)
    expect(resolveSidebarScale('90')).toBe(100)
  })
})
