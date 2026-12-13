import { render } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { IconMotion } from './icon-motion'

describe('IconMotion', () => {
  it.each([
    ['spin', 'motion-safe:animate-icon-spin'],
    ['pulse', 'motion-safe:animate-icon-pulse'],
  ] as const)(
    'moves (%s) the span around the icon, never the icon',
    (motion, cls) => {
      const { container } = render(
        <IconMotion motion={motion}>
          <svg data-testid="icon" />
        </IconMotion>,
      )
      const span = container.firstElementChild!
      expect(span.tagName).toBe('SPAN')
      expect(span).toHaveAttribute('data-motion', motion)
      // Its own size, so a spin turns on the icon's centre
      expect(span).toHaveClass('inline-flex', 'shrink-0', cls)
      expect(span.querySelector('svg')?.getAttribute('class')).toBeNull()
    },
  )

  it('steps with every other moving icon, from the timeline start', () => {
    const anim = { startTime: 1234 as number | null }
    // jsdom has no Web Animations
    Object.defineProperty(HTMLElement.prototype, 'getAnimations', {
      configurable: true,
      value: vi.fn(() => [anim]),
    })
    try {
      render(
        <IconMotion motion="spin">
          <svg />
        </IconMotion>,
      )
      expect(anim.startTime).toBe(0)
    } finally {
      delete (HTMLElement.prototype as { getAnimations?: unknown })
        .getAnimations
    }
  })
})
