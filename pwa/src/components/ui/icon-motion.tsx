import type { ReactNode } from 'react'

export type IconMotionKind = 'spin' | 'pulse'

// Still when the user asks for reduced motion (motion-safe)
const MOTION: Record<IconMotionKind, string> = {
  spin: 'motion-safe:animate-icon-spin',
  pulse: 'motion-safe:animate-icon-pulse',
}

// Moves the icon inside it for as long as it shows: an agent working, a
// subagent running. The animation is on this span, never on the icon's
// <svg>: Chromium runs an SVG element's animation on the main thread and
// paints the whole page every frame (half a CPU core in the desktop app),
// while an HTML element's transform or opacity is the compositor's. It moves
// in steps (index.css), 8 frames a second instead of 60. inline-flex keeps
// the span the icon's own size, so it turns on the icon's centre.
export function IconMotion({
  motion,
  children,
}: {
  motion: IconMotionKind
  children: ReactNode
}) {
  return (
    <span
      data-motion={motion}
      className={`inline-flex shrink-0 ${MOTION[motion]}`}
    >
      {children}
    </span>
  )
}
