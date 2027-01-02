import { LANGUAGES, type Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { CUSTOM_THEMES_MAX } from '../themes/custom-themes'
import { type CustomTheme, themeProblem } from '../themes/parse-theme'
import { themeName } from '../themes/theme-choice'
import { faintColors } from '../themes/theme-notes'
import { isApplePlatform } from '../utils/platform'
import {
  COMMAND_LABEL,
  SETTING_LABEL,
  VALUE_LABEL,
} from '../utils/setting-labels'
import {
  type SettingChange,
  type SkipReason,
  THEME_MODE,
} from '../utils/settings-registry'
import { formatChord, isCommandId } from '../utils/shortcuts'
import { themeProblemText } from '../utils/theme-problem-text'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { ThemeSwatches } from './theme-swatches'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

const SKIP_LABEL: Record<SkipReason, MessageKey> = {
  unknown: 'settings.diff.skip.unknown',
  invalid: 'settings.diff.skip.invalid',
  device: 'settings.diff.skip.device',
  deviceOnly: 'settings.diff.skip.deviceOnly',
  noTheme: 'settings.diff.skip.noTheme',
  themesFull: 'settings.diff.skip.themesFull',
}

function isObject(
  v: unknown,
): v is { key?: unknown; inTerminal?: unknown; name?: unknown } {
  return !!v && typeof v === 'object' && !Array.isArray(v)
}

// How a value shows in the table: words for on/off, empty and defaults, a
// chord as this platform writes it, every hidden character as ⟨U+XXXX⟩
export function formatSettingValue(
  row: SettingChange,
  v: unknown,
  t: Translate<MessageKey>,
  locale: Locale,
  apple: boolean,
): string {
  if (v === undefined) {
    if (row.themeId !== undefined) return t('settings.diff.themeNew')
    return row.command ? t('settings.diff.default') : t('settings.diff.unset')
  }
  const word =
    (typeof v === 'string' || typeof v === 'number') &&
    Object.hasOwn(VALUE_LABEL, row.key) &&
    Object.hasOwn(VALUE_LABEL[row.key], String(v))
      ? VALUE_LABEL[row.key][String(v)]
      : undefined
  if (word) return t(word)
  if (
    row.key === 'language' &&
    typeof v === 'string' &&
    Object.hasOwn(LANGUAGES, v)
  )
    return LANGUAGES[v as Locale].name
  if (row.themeId !== undefined) {
    // By its name, never as JSON; one without a name by its id
    const name = isObject(v) ? v.name : undefined
    return visibleUnsafe(typeof name === 'string' ? name : row.themeId)
  }
  // Added by the same rows, so not among the themes yet
  if (row.chosenName && v === row.after) return visibleUnsafe(row.chosenName)
  const mode = THEME_MODE[row.key]
  const theme = mode && typeof v === 'string' && themeName(v, mode)
  if (theme) return visibleUnsafe(theme)
  if (row.key === 'pollInterval' && typeof v === 'number')
    return v >= 60
      ? t('settings.pollMinutes', { n: v / 60 })
      : t('settings.pollSeconds', { n: v })
  if (typeof v === 'boolean')
    return t(v ? 'settings.diff.on' : 'settings.diff.off')
  if (typeof v === 'number') return String(v)
  if (typeof v === 'string')
    return v === '' ? t('settings.diff.empty') : visibleUnsafe(v)
  if (Array.isArray(v))
    return v.length
      ? v
          .map((x) => visibleUnsafe(typeof x === 'string' ? x : String(x)))
          .join(LANGUAGES[locale].listComma)
      : t('settings.diff.empty')
  if (row.command && isObject(v) && !row.skip) {
    const key =
      v.key === null
        ? t('settings.diff.none')
        : typeof v.key === 'string'
          ? formatChord(v.key, apple)
          : t('settings.diff.default')
    return v.inTerminal === true
      ? `${key} · ${t('settings.diff.inTerminal')}`
      : key
  }
  // Values come from JSON: they stringify
  return visibleUnsafe(JSON.stringify(v))
}

// The name a row shows: the setting as Settings names it, a shortcut by its
// command's title; a key this version does not know as it came, its hidden
// characters marked
export function settingName(
  row: SettingChange,
  t: Translate<MessageKey>,
): string {
  if (row.command !== undefined)
    return isCommandId(row.command)
      ? t('settings.key.shortcut', { command: t(COMMAND_LABEL[row.command]) })
      : visibleUnsafe(row.command)
  return Object.hasOwn(SETTING_LABEL, row.key)
    ? t(SETTING_LABEL[row.key])
    : visibleUnsafe(row.key)
}

// Under the name of a theme that applies: its colors, and on the new one
// those hard to read
function ThemeDetails({ theme, isNew }: { theme: CustomTheme; isNew?: true }) {
  const { t, locale } = useT()
  const faint = isNew && theme.dark ? faintColors(theme.dark) : []
  return (
    <>
      <ThemeSwatches theme={theme} />
      {faint.length > 0 && (
        <span className="block text-[12px] text-warning">
          {t('settings.themes.faint', {
            colors: faint.join(LANGUAGES[locale].listComma),
          })}
        </span>
      )}
    </>
  )
}

const NOTICE_LABEL = {
  changed: 'settings.diff.changed',
  failed: 'settings.diff.failed',
  partial: 'settings.themes.partial',
} as const satisfies Record<string, MessageKey>

interface Props {
  isOpen: boolean
  title: string
  rows: SettingChange[]
  // Applying is off: a newer proposal arrived since this one was opened,
  // or it is gone (expired, the server restarted, a machine opened)
  stale?: 'newer' | 'gone'
  // Why the last Apply did not go through (useSettingsReview)
  notice?: 'changed' | 'failed' | 'partial'
  onApply: () => void
  onCancel: () => void
}

// What a proposal or an import would change on this browser: each setting
// now and after, those that cannot apply marked with why. Nothing changes
// until Apply.
export function SettingsDiffDialog({
  isOpen,
  title,
  rows,
  stale,
  notice,
  onApply,
  onCancel,
}: Props) {
  const { t, locale } = useT()
  const [open, close] = LANGUAGES[locale].parens
  const apple = isApplePlatform()
  const applicable = rows.filter((r) => !r.skip).length
  return (
    <Sheet isOpen={isOpen} onClose={onCancel} title={title}>
      <div className="flex flex-col gap-3 p-4">
        <p className="m-0 text-sm text-fg-muted">{t('settings.diff.intro')}</p>
        {stale && (
          <p role="alert" className="m-0 text-sm text-warning">
            {t(stale === 'gone' ? 'settings.diff.gone' : 'settings.diff.stale')}
          </p>
        )}
        {notice && (
          <p role="alert" className="m-0 text-sm text-warning">
            {t(NOTICE_LABEL[notice])}
          </p>
        )}
        {applicable === 0 && (
          <p className="m-0 text-sm text-fg-muted">
            {t('settings.diff.nothing')}
          </p>
        )}
        {rows.length > 0 && (
          <div className="max-h-[50vh] overflow-auto">
            <table className="w-full border-collapse text-left text-[13px]">
              <thead>
                <tr className="text-fg-muted">
                  <th scope="col" className="py-1 pr-2 font-medium">
                    {t('settings.diff.setting')}
                  </th>
                  <th scope="col" className="py-1 pr-2 font-medium">
                    {t('settings.diff.before')}
                  </th>
                  <th scope="col" className="py-1 font-medium">
                    {t('settings.diff.after')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  // What is wrong with a theme, field by field
                  const problem =
                    row.themeId !== undefined && row.skip === 'invalid'
                      ? themeProblem(row.after)
                      : undefined
                  return (
                    <tr
                      key={`${row.key}/${row.command ?? row.themeId ?? row.skip ?? ''}`}
                      data-skip={row.skip}
                      className="border-t border-border align-top"
                    >
                      <th
                        scope="row"
                        className="py-1.5 pr-2 font-normal text-fg"
                      >
                        {settingName(row, t)}
                      </th>
                      <td className="py-1.5 pr-2 wrap-anywhere text-fg-muted">
                        {formatSettingValue(row, row.before, t, locale, apple)}
                        {row.inUse &&
                          open + t('settings.diff.themeInUse') + close}
                        {row.themeId !== undefined &&
                          !themeProblem(row.before) && (
                            <ThemeDetails theme={row.before as CustomTheme} />
                          )}
                      </td>
                      <td className="py-1.5 wrap-anywhere text-fg">
                        <span className={row.skip ? 'line-through' : ''}>
                          {formatSettingValue(row, row.after, t, locale, apple)}
                        </span>
                        {row.skip && (
                          <span className="block text-[12px] text-warning">
                            {t(SKIP_LABEL[row.skip], {
                              max: CUSTOM_THEMES_MAX,
                            })}
                          </span>
                        )}
                        {problem && (
                          <span className="block text-[12px] text-fg-muted">
                            {themeProblemText(problem, t, locale)}
                          </span>
                        )}
                        {row.themeId !== undefined &&
                          row.skip !== 'invalid' && (
                            <ThemeDetails
                              theme={row.after as CustomTheme}
                              isNew
                            />
                          )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <div className="flex justify-end gap-2">
          <Button onClick={onCancel}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={!!stale || applicable === 0}
            onClick={onApply}
          >
            {t('settings.diff.apply')}
          </Button>
        </div>
      </div>
    </Sheet>
  )
}
