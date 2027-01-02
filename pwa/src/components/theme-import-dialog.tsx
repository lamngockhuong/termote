import { type RefObject, useMemo, useState } from 'react'
import { readSettings, type Settings, useSettings } from '../hooks/use-settings'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import {
  CUSTOM_THEMES_MAX,
  type CustomThemes,
  readCustomThemes,
  replacedTheme,
  sameTheme,
  useCustomThemes,
} from '../themes/custom-themes'
import {
  ANSI_NAMES,
  deriveTheme,
  type ThemeMode,
  type ThemeSide,
  xtermName,
} from '../themes/derive-theme'
import { saveAndUse } from '../themes/manage-themes'
import type { CustomTheme } from '../themes/parse-theme'
import { modesWithout } from '../themes/theme-choice'
import { faintColors, fittedColors } from '../themes/theme-notes'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

// One side of the theme: the app and the terminal in the colors it would
// give them, and what to know about those colors
function SidePreview({ side, mode }: { side: ThemeSide; mode: ThemeMode }) {
  const { t, locale } = useT()
  // An accent the user picked stays over the theme's, and draws the cursor
  // and the selection, once it is saved
  const { uiAccent } = useSettings().settings
  const theme = useMemo(
    () => deriveTheme(side, mode, uiAccent),
    [side, mode, uiAccent],
  )
  const { tokens, terminal } = theme
  const fitted = fittedColors(side, mode, theme).filter(
    (field) =>
      uiAccent === 'auto' ||
      !['accent', 'cursorColor', 'selectionBackground'].includes(field),
  )
  const faint = mode === 'dark' ? faintColors(side) : []
  return (
    <section className="flex flex-col gap-2">
      <h3 className="m-0 text-[13px] font-medium text-fg">
        {t(mode === 'dark' ? 'settings.darkTheme' : 'settings.lightTheme')}
      </h3>
      <div
        aria-hidden="true"
        data-side-preview={mode}
        className="overflow-hidden rounded-control border border-border text-[13px]"
        style={{ background: tokens['--tm-bg'], color: tokens['--tm-fg'] }}
      >
        <div
          className="flex flex-wrap items-center gap-3 px-3 py-2"
          style={{ background: tokens['--tm-surface'] }}
        >
          <span>{t('settings.themes.previewText')}</span>
          <span style={{ color: tokens['--tm-fg-muted'] }}>
            {t('settings.themes.previewMuted')}
          </span>
          <span
            className="ml-auto rounded-control px-2.5 py-1"
            style={{
              background: tokens['--tm-accent'],
              color: tokens['--tm-accent-fg'],
            }}
          >
            {t('settings.themes.previewButton')}
          </span>
        </div>
        <div
          className="grid grid-cols-3 gap-x-2 gap-y-0.5 px-3 py-2 font-mono text-[11px] sm:grid-cols-4"
          style={{ background: terminal.background }}
        >
          {ANSI_NAMES.map((name) => (
            <span key={name} style={{ color: terminal[xtermName(name)] }}>
              {name}
            </span>
          ))}
        </div>
      </div>
      {fitted.length > 0 && (
        <p className="m-0 text-[12px] break-words text-fg-muted">
          {t('settings.themes.fitted', {
            colors: fitted.join(LANGUAGES[locale].listComma),
          })}
        </p>
      )}
      {faint.length > 0 && (
        <p className="m-0 text-[12px] break-words text-warning">
          {t('settings.themes.faint', {
            colors: faint.join(LANGUAGES[locale].listComma),
          })}
        </p>
      )}
    </section>
  )
}

// A theme read from a file, drawn before anything is saved
export function ThemeImportDialog({
  theme,
  onClose,
  onSaved,
  focusFallback,
}: {
  // null: closed
  theme: CustomTheme | null
  onClose: () => void
  onSaved: (theme: CustomTheme) => void
  focusFallback: RefObject<HTMLElement | null>
}) {
  const { t } = useT()
  return (
    <Sheet
      isOpen={theme !== null}
      onClose={onClose}
      title={t('settings.themes.previewTitle')}
      focusFallback={focusFallback}
    >
      {theme && (
        <ImportPreview theme={theme} onClose={onClose} onSaved={onSaved} />
      )}
    </Sheet>
  )
}

// What saving this theme takes away: the theme already here that it replaces
// and the modes that chose it and are left without colors. The same theme again
// replaces nothing, but a save that went through in part leaves such a mode.
function losses(
  theme: CustomTheme,
  themes: CustomThemes,
  settings: Settings,
): { replaced?: string; old?: CustomTheme; lost: ThemeMode[] } {
  const replaced = replacedTheme(theme, themes)
  if (replaced === undefined) return { lost: [] }
  const old = themes[replaced]
  return {
    replaced,
    ...(!sameTheme(old, theme) && { old }),
    lost: modesWithout({ [replaced]: theme }, settings),
  }
}

function ImportPreview({
  theme,
  onClose,
  onSaved,
}: {
  theme: CustomTheme
  onClose: () => void
  onSaved: (theme: CustomTheme) => void
}) {
  const { t, locale } = useT()
  const themes = useCustomThemes()
  const { settings } = useSettings()
  const [failed, setFailed] = useState<'failed' | 'partial' | null>(null)
  const [, setLooked] = useState(0)
  const shown = losses(theme, themes, settings)
  const { replaced, old, lost } = shown
  const full =
    replaced === undefined && Object.keys(themes).length >= CUSTOM_THEMES_MAX

  const save = () => {
    // Another tab may have changed the themes or the settings since this was
    // drawn: the user sees what would be lost before it is
    const now = losses(theme, readCustomThemes(), readSettings())
    if ((now.old || now.lost.length > 0) && !sameTheme(now, shown)) {
      setLooked((n) => n + 1)
      return
    }
    const written = saveAndUse(theme)
    if (written === 'ok') onSaved(theme)
    else setFailed(written === 'partial' ? 'partial' : 'failed')
  }

  return (
    <div className="flex flex-col gap-4 p-4">
      <p className="m-0 text-[15px] font-medium break-words text-fg">
        {visibleUnsafe(theme.name)}
      </p>
      {(['light', 'dark'] as const).map((mode) => {
        const side = theme[mode]
        return side && <SidePreview key={mode} side={side} mode={mode} />
      })}
      <p className="m-0 text-sm text-fg-muted">
        {t(
          theme.dark && theme.light
            ? 'settings.themes.usedBoth'
            : theme.dark
              ? 'settings.themes.usedDark'
              : 'settings.themes.usedLight',
        )}
      </p>
      {(old || lost.length > 0) && (
        <p role="alert" className="m-0 text-sm break-words text-warning">
          {old &&
            t('settings.themes.replaces', {
              name: visibleUnsafe(old.name),
            })}
          {lost.map(
            (mode) =>
              `${LANGUAGES[locale].sentenceGap}${t(mode === 'light' ? 'settings.themes.losesLight' : 'settings.themes.losesDark')}`,
          )}
        </p>
      )}
      {(full || failed) && (
        <p role="alert" className="m-0 text-sm text-danger">
          {full
            ? t('settings.themes.full', { max: CUSTOM_THEMES_MAX })
            : t(
                failed === 'partial'
                  ? 'settings.themes.partial'
                  : 'settings.themes.storageFailed',
              )}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="primary" disabled={full} onClick={save}>
          {t(old ? 'settings.themes.replaceUse' : 'settings.themes.saveUse')}
        </Button>
      </div>
    </div>
  )
}
