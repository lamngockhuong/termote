import { ArrowUpRight, ChevronDown } from 'lucide-react'
import { useId, useState } from 'react'
import { useTheme } from '../contexts/theme-context'
import { RowHintId } from '../hooks/use-row-hint'
import type { Settings } from '../hooks/use-settings'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { useCustomThemes } from '../themes/custom-themes'
import type { ThemeMode, ThemePreview } from '../themes/derive-theme'
import { AUTO_THEME, themeName, themeOptions } from '../themes/theme-choice'
import { UI_STYLES, type UiStyle } from '../ui-style'
import { APP_INFO } from '../utils/app-info'
import { isDesktop } from '../utils/desktop'
import { SettingsRow } from './settings-row'
import { matchesSettings, useMessageTexts } from './settings-search'
import { FOCUS_RING } from './ui/button'
import { SegmentedControl } from './ui/segmented-control'

const ROW = {
  light: {
    setting: 'lightTheme',
    title: 'settings.lightTheme',
    when: 'settings.colorTheme.whenLight',
  },
  dark: {
    setting: 'darkTheme',
    title: 'settings.darkTheme',
    when: 'settings.colorTheme.whenDark',
  },
} as const

// The style's own colors, for the card that keeps them
function stylePreview(style: UiStyle, mode: ThemeMode): ThemePreview {
  const { ground, accent } = UI_STYLES.find((s) => s.id === style)!
  const [background, surface, foreground] = ground[mode]
  return { background, surface, foreground, accent: accent[mode] }
}

// The app drawn small in a theme's own colors, never the tokens on screen:
// the sidebar, two lines of text and a dot of the accent
function ThemeCard({ name, preview }: { name: string; preview: ThemePreview }) {
  const line = 'h-1 rounded-full'
  const text = { background: preview.foreground }
  return (
    <>
      <span
        aria-hidden="true"
        data-theme-preview
        className="flex h-14 overflow-hidden rounded-[calc(var(--radius-control)-2px)] ring-1 ring-border"
        style={{ background: preview.background }}
      >
        <span className="w-1/4" style={{ background: preview.surface }} />
        <span className="flex min-w-0 flex-1 flex-col justify-center gap-1.5 px-2.5">
          <span className={`${line} w-4/5`} style={text} />
          <span className={`${line} w-1/2 opacity-60`} style={text} />
          <span
            className="size-2.5 rounded-full"
            style={{ background: preview.accent }}
          />
        </span>
      </span>
      <span className="px-0.5 break-words">{name}</span>
    </>
  )
}

function ThemeRow({
  mode,
  settings,
  onUpdateSetting,
  licenses,
  folds,
  searched,
}: Props & {
  mode: ThemeMode
  licenses: boolean
  // Starts as one line, its theme named, with a button that opens it
  folds: boolean
}) {
  const { t, locale } = useT()
  const { resolvedTheme } = useTheme()
  const noteId = useId()
  const { setting, title, when } = ROW[mode]
  // The user's own come first, and may change in another tab
  useCustomThemes()
  const themes = themeOptions(mode)
  const names = themes.map((o) => o.name)
  const auto = t('settings.colorTheme.auto')
  const chosen = themeName(settings[setting], mode)
  // A search that names it, or a theme in it, opens it: in the results, and
  // in the page they lead to, where the words stay
  const texts = useMessageTexts()(title, 'settings.keywords.colorTheme')
  const found = searched.some((w) => matchesSettings([w], [...texts, ...names]))
  const [opened, setOpened] = useState(found)
  const open = !folds || opened
  const contentId = useId()
  const themeLabel = chosen ?? auto
  return (
    <SettingsRow
      title={title}
      keywords="settings.keywords.colorTheme"
      names={names}
      layout={folds ? 'inline' : 'stack'}
    >
      {folds && (
        <button
          type="button"
          aria-expanded={open}
          aria-controls={contentId}
          // Says which of the two themes it opens, read on its own
          aria-label={`${t(title)}${LANGUAGES[locale].colon}${themeLabel}`}
          onClick={() => setOpened(!open)}
          className={`flex min-h-touch items-center gap-2 rounded-control text-[13px] text-fg-muted hover:text-fg ${FOCUS_RING}`}
        >
          {themeLabel}
          <ChevronDown
            size={16}
            aria-hidden="true"
            className={`shrink-0 ${open ? 'rotate-180' : ''}`}
          />
        </button>
      )}
      <div
        id={contentId}
        hidden={!open}
        className="flex w-full flex-col gap-2 [&[hidden]]:hidden"
      >
        {/* In sight, not a hint: a theme of the other mode changes nothing on
          screen when it is picked */}
        <p
          id={noteId}
          className={`${folds ? 'mt-0' : '-mt-1.5'} mb-0 text-[12px] text-fg-muted`}
        >
          {t(mode === resolvedTheme ? 'settings.colorTheme.inUse' : when)}
        </p>
        <RowHintId.Provider value={noteId}>
          <SegmentedControl
            label={t(title)}
            variant="cards"
            className="lg:grid-cols-5"
            options={[
              {
                value: AUTO_THEME,
                content: (
                  <ThemeCard
                    name={auto}
                    preview={stylePreview(settings.uiStyle, mode)}
                  />
                ),
              },
              ...themes.map((o) => ({
                value: o.choice,
                content: <ThemeCard name={o.name} preview={o.preview} />,
              })),
            ]}
            // A saved theme that is not here draws the style's colors
            value={chosen ? settings[setting] : AUTO_THEME}
            onChange={(v) => onUpdateSetting(setting, v)}
          />
        </RowHintId.Provider>
        {licenses && (
          <a
            href={
              isDesktop()
                ? APP_INFO.links.themeLicenses
                : `${import.meta.env.BASE_URL}theme-licenses.txt`
            }
            target="_blank"
            rel="noopener noreferrer"
            className={`inline-flex min-h-6 items-center gap-1 self-start rounded-control text-[12px] text-fg-muted hover:text-fg pointer-coarse:min-h-touch ${FOCUS_RING}`}
          >
            {t('settings.colorTheme.licenses')}
            <ArrowUpRight size={12} aria-hidden="true" />
            <span className="sr-only"> {t('settings.newTab')}</span>
          </a>
        )}
      </div>
    </SettingsRow>
  )
}

interface Props {
  settings: Settings
  onUpdateSetting: <K extends keyof Settings>(
    key: K,
    value: Settings[K],
  ) => void
  // A phone: the theme that is not on screen folds away
  compact: boolean
  // The folded words of the search that led here (a phone's), none outside
  // one
  searched: readonly string[]
}

// One color theme for the light mode and one for the dark, the mode on screen
// first
export function ThemePicker(props: Props) {
  const { resolvedTheme } = useTheme()
  const other: ThemeMode = resolvedTheme === 'dark' ? 'light' : 'dark'
  return [resolvedTheme, other].map((mode) => (
    <ThemeRow
      // Over again with another search, which decides anew what is open
      key={`${mode} ${props.searched.join(' ')}`}
      mode={mode}
      folds={props.compact && mode === other}
      // At the end, or where they are always in sight
      licenses={props.compact ? mode !== other : mode === other}
      {...props}
    />
  ))
}
