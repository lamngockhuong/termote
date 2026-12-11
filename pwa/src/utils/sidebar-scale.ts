// The size of the sidebar's text and rows, in percent of their own
// (Settings → Appearance): everything under its title bar is drawn at that
// zoom, its sizes being pixels a font size would not reach.
export const SIDEBAR_SCALES = [80, 85, 90, 95, 100, 110] as const
export type SidebarScale = (typeof SIDEBAR_SCALES)[number]
export const DEFAULT_SIDEBAR_SCALE: SidebarScale = 100

export function resolveSidebarScale(value: unknown): SidebarScale {
  return SIDEBAR_SCALES.find((s) => s === value) ?? DEFAULT_SIDEBAR_SCALE
}
