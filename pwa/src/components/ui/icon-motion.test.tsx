import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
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
})
