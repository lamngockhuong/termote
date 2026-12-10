import type { ComponentProps } from 'react'

// Keyboard focus ring shared by every primitive.
export const FOCUS_RING =
  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent'

export type ButtonVariant =
  | 'primary'
  | 'secondary'
  | 'ghost'
  | 'danger'
  | 'dangerSolid'
  | 'onSurface'
// grow: at least md's height, taller for content on several lines
export type ButtonSize = 'sm' | 'md' | 'grow'

// A press shrinks the button a little, unless motion is reduced
const BASE = `inline-flex shrink-0 items-center justify-center gap-1.5 rounded-control font-medium select-none transition-[color,background-color,border-color,opacity,scale] duration-(--duration-fast) ease-standard motion-safe:active:scale-[0.97] disabled:pointer-events-none disabled:opacity-50 ${FOCUS_RING}`

const VARIANTS: Record<ButtonVariant, string> = {
  primary: 'bg-accent text-accent-fg hover:opacity-90',
  secondary:
    'border border-border bg-surface text-fg hover:border-border-strong hover:bg-surface-raised',
  // A toggle that is on (aria-pressed) shows in the accent: a text-accent
  // passed in className would lose to text-fg-muted, which the CSS puts later
  ghost:
    'text-fg-muted hover:bg-surface hover:text-fg aria-pressed:text-accent',
  danger: 'text-danger hover:bg-danger/10',
  // Filled, for the one action that must stand out (stopping a working agent)
  dangerSolid: 'bg-danger text-white hover:opacity-90 dark:text-bg',
  // A ghost on a surface (a card): ghost's hover is that surface, so it
  // lights a step above it, and darker while pressed. On, its text is the
  // accent made for the tint its hover may put under it
  onSurface:
    'text-fg-muted hover:bg-surface-raised hover:text-fg active:bg-border ui-terminal:hover:bg-accent-soft aria-pressed:text-accent-text',
}

// 32px / 36px with a mouse; 44px on touch screens (pointer: coarse).
const SIZES: Record<ButtonSize, string> = {
  sm: 'h-8 px-2.5 text-[13px] pointer-coarse:h-touch',
  md: 'h-9 px-3.5 text-sm pointer-coarse:h-touch',
  grow: 'min-h-9 px-3.5 py-2 text-sm pointer-coarse:min-h-touch',
}

const ICON_SIZES: Record<ButtonSize, string> = {
  sm: 'size-8 pointer-coarse:size-touch',
  md: 'size-10 pointer-coarse:size-touch',
  grow: 'size-10 pointer-coarse:size-touch',
}

// className is appended, not merged: an override of a class the variant or
// size already sets (h-*, px-*) is not guaranteed to win.
interface ButtonProps extends ComponentProps<'button'> {
  variant?: ButtonVariant
  size?: ButtonSize
}

export function Button({
  variant = 'secondary',
  size = 'md',
  type = 'button',
  className = '',
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={`${BASE} ${VARIANTS[variant]} ${SIZES[size]} ${className}`}
      {...props}
    />
  )
}

// An icon has no text, so the accessible name is required.
interface IconButtonProps extends Omit<ButtonProps, 'aria-label'> {
  'aria-label': string
}

export function IconButton({
  variant = 'ghost',
  size = 'md',
  type = 'button',
  className = '',
  ...props
}: IconButtonProps) {
  return (
    <button
      type={type}
      className={`${BASE} ${VARIANTS[variant]} ${ICON_SIZES[size]} ${className}`}
      {...props}
    />
  )
}
