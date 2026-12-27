import { useT } from '../i18n/i18n-context'
import type { CustomTheme } from '../themes/parse-theme'
import { sidePreview } from '../themes/theme-choice'

// The modes a theme has, each with a few of its colors
export function ThemeSwatches({ theme }: { theme: CustomTheme }) {
  const { t } = useT()
  return (
    <span className="flex flex-wrap gap-x-3 gap-y-1 text-[12px] text-fg-muted">
      {(['light', 'dark'] as const).map((mode) => {
        const side = theme[mode]
        if (!side) return null
        const { background, surface, foreground, accent } = sidePreview(
          side,
          mode,
        )
        return (
          <span
            key={mode}
            className="inline-flex flex-wrap items-center gap-x-1.5 whitespace-nowrap"
          >
            {t(mode === 'light' ? 'shell.menu.light' : 'shell.menu.dark')}
            <span
              aria-hidden="true"
              data-theme-swatches={mode}
              className="inline-flex h-4 overflow-hidden rounded-sm ring-1 ring-border"
            >
              {[background, surface, foreground, accent].map((color, i) => (
                <span
                  // biome-ignore lint/suspicious/noArrayIndexKey: four fixed places, two of which may hold the same color
                  key={i}
                  className="w-4"
                  style={{ background: color }}
                />
              ))}
            </span>
          </span>
        )
      })}
    </span>
  )
}
