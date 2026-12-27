import { ArrowUpRight, Download, Trash2 } from 'lucide-react'
import { type ChangeEvent, useId, useRef, useState } from 'react'
import type { Settings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import { customTheme, useCustomThemes } from '../themes/custom-themes'
import { deleteTheme } from '../themes/manage-themes'
import {
  type CustomTheme,
  parseThemeFile,
  THEME_FILE_MAX_BYTES,
  type ThemeProblem,
  themeFile,
} from '../themes/parse-theme'
import { SAMPLE_THEME } from '../themes/sample-theme'
import { customChoice } from '../themes/theme-choice'
import { saveMadeFile } from '../utils/download-file'
import { fold } from '../utils/text-fold'
import { themeProblemText } from '../utils/theme-problem-text'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { SettingsRow } from './settings-row'
import { ThemeImportDialog } from './theme-import-dialog'
import { ThemeSwatches } from './theme-swatches'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

export const THEMES_DOCS_URL = {
  en: 'https://termote.ohnice.app/usage/themes/',
  vi: 'https://termote.ohnice.app/vi/usage/themes/',
}

// The website's theme library. Only a link: the app loads nothing from it.
export const THEME_LIBRARY_URL = {
  en: 'https://termote.ohnice.app/themes/',
  vi: 'https://termote.ohnice.app/vi/themes/',
}

// "Hổ phách" is saved as termote-theme-ho-phach.json
export function themeFileName(name: string): string {
  const words = fold(name)
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')
  return `termote-theme${words && `-${words}`}.json`
}

// Settings > Appearance, the themes the user brought: import one from a file
// or pasted text, through a preview, and export or delete those there are.
// Choosing one is the galleries' (theme-picker.tsx).
export function YourThemes({
  settings,
}: {
  settings: Pick<Settings, 'lightTheme' | 'darkTheme'>
}) {
  const { t, locale } = useT()
  const themes = useCustomThemes()
  const pasteId = useId()
  const importRef = useRef<HTMLButtonElement>(null)
  const fileRef = useRef<HTMLInputElement>(null)
  const [pasting, setPasting] = useState(false)
  const [pasted, setPasted] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const [done, setDone] = useState<string | null>(null)
  const [previewed, setPreviewed] = useState<CustomTheme | null>(null)
  const [deleting, setDeleting] = useState<{
    id: string
    theme: CustomTheme
  } | null>(null)
  // The question is about the theme it was asked for: another tab may have
  // put other colors under the id
  const doomed =
    deleting && customTheme(deleting.id, themes) === deleting.theme
      ? deleting
      : null
  // Nor does the question come back with a theme that another tab deleted
  if (deleting && !doomed) setDeleting(null)
  const inUse = (id: string) =>
    (themes[id].light && settings.lightTheme === customChoice(id)) ||
    (themes[id].dark && settings.darkTheme === customChoice(id))

  const tell = (p: string | null, d: string | null = null) => {
    setProblem(p)
    setDone(d)
  }
  const refuse = (p: ThemeProblem) => tell(themeProblemText(p, t, locale))

  const preview = (text: string) => {
    const parsed = parseThemeFile(text)
    if ('problem' in parsed) {
      refuse(parsed.problem)
      return
    }
    tell(null)
    setPreviewed(parsed.theme)
  }

  const onFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    if (file.size > THEME_FILE_MAX_BYTES) {
      refuse({ code: 'tooLarge' })
      return
    }
    let text: string
    try {
      text = await file.text()
    } catch {
      tell(t('settings.themes.readFailed'))
      return
    }
    preview(text)
  }

  const save = (theme: CustomTheme, name: string) => {
    tell(null)
    saveMadeFile(
      new File([themeFile(theme)], name, { type: 'application/json' }),
    ).catch(() => tell(t('settings.themes.exportFailed')))
  }

  const remove = (id: string, theme: CustomTheme) => {
    setDeleting(null)
    // Changed in another tab, which this one has not drawn yet
    if (customTheme(id) !== theme) return
    const written = deleteTheme(id)
    if (written === 'ok')
      tell(
        null,
        t('settings.themes.deleted', { name: visibleUnsafe(theme.name) }),
      )
    else
      tell(
        t(
          written === 'partial'
            ? 'settings.themes.partial'
            : 'settings.themes.storageFailed',
        ),
      )
  }

  return (
    <SettingsRow
      title="settings.yourThemes"
      keywords="settings.keywords.yourThemes"
      desc={t('settings.yourThemesDesc')}
      names={Object.values(themes).map((theme) => theme.name)}
      layout="stack"
    >
      <div className="flex w-full flex-col gap-2">
        {problem && (
          <p role="alert" className="m-0 text-sm break-words text-danger">
            {problem}
          </p>
        )}
        {done && (
          <p role="status" className="m-0 text-sm break-words text-fg-muted">
            {done}
          </p>
        )}
        {Object.keys(themes).length > 0 && (
          <ul
            aria-label={t('settings.themes.list')}
            className="m-0 flex list-none flex-col divide-y divide-border rounded-control border border-border p-0"
          >
            {Object.entries(themes).map(([id, theme]) => {
              const name = visibleUnsafe(theme.name)
              return (
                <li key={id} className="flex items-center gap-1 px-3 py-1.5">
                  <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className="text-[14px] break-words text-fg">
                      {name}
                      {inUse(id) && (
                        <span className="text-[12px] text-fg-muted">
                          {` (${t('settings.diff.themeInUse')})`}
                        </span>
                      )}
                    </span>
                    <ThemeSwatches theme={theme} />
                  </div>
                  <IconButton
                    aria-label={t('settings.themes.export', { name })}
                    title={t('settings.themes.export', { name })}
                    onClick={() => save(theme, themeFileName(theme.name))}
                  >
                    <Download size={16} aria-hidden="true" />
                  </IconButton>
                  <IconButton
                    variant="danger"
                    aria-label={t('settings.themes.delete', { name })}
                    title={t('settings.themes.delete', { name })}
                    onClick={() => setDeleting({ id, theme })}
                  >
                    <Trash2 size={16} aria-hidden="true" />
                  </IconButton>
                </li>
              )
            })}
          </ul>
        )}
        <div className="flex flex-wrap gap-2">
          <Button ref={importRef} onClick={() => fileRef.current?.click()}>
            {t('settings.themes.importFile')}
          </Button>
          <input
            ref={fileRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            aria-label={t('settings.themes.fileLabel')}
            onChange={(e) => void onFile(e)}
          />
          <Button
            aria-expanded={pasting}
            aria-controls={pasteId}
            onClick={() => setPasting(!pasting)}
          >
            {t('settings.themes.paste')}
          </Button>
          <Button onClick={() => save(SAMPLE_THEME, 'termote-theme.json')}>
            {t('settings.themes.sample')}
          </Button>
        </div>
        <div
          id={pasteId}
          hidden={!pasting}
          className="flex flex-col items-start gap-2 [&[hidden]]:hidden"
        >
          <textarea
            aria-label={t('settings.themes.pasteLabel')}
            value={pasted}
            onChange={(e) => setPasted(e.target.value)}
            rows={5}
            spellCheck={false}
            className={`w-full rounded border border-border bg-surface px-2 py-1 font-mono text-[12px] text-fg ${FOCUS_RING}`}
          />
          <Button disabled={!pasted.trim()} onClick={() => preview(pasted)}>
            {t('settings.themes.preview')}
          </Button>
        </div>
        <div className="flex flex-wrap gap-x-4">
          {(
            [
              ['settings.themes.more', THEME_LIBRARY_URL],
              ['settings.themes.format', THEMES_DOCS_URL],
            ] as const
          ).map(([label, url]) => (
            <a
              key={label}
              href={url[locale === 'vi' ? 'vi' : 'en']}
              target="_blank"
              rel="noopener noreferrer"
              className={`inline-flex min-h-6 items-center gap-1 rounded-control text-[12px] text-fg-muted hover:text-fg pointer-coarse:min-h-touch ${FOCUS_RING}`}
            >
              {t(label)}
              <ArrowUpRight size={12} aria-hidden="true" />
              <span className="sr-only"> {t('settings.newTab')}</span>
            </a>
          ))}
        </div>
        <ThemeImportDialog
          theme={previewed}
          // Saving folds the paste field with the button that opened this
          focusFallback={importRef}
          onClose={() => setPreviewed(null)}
          onSaved={(theme) => {
            setPreviewed(null)
            setPasted('')
            setPasting(false)
            tell(
              null,
              t('settings.themes.saved', { name: visibleUnsafe(theme.name) }),
            )
          }}
        />
        <ConfirmDialog
          isOpen={doomed !== null}
          title={t('settings.themes.deleteTitle', {
            name: visibleUnsafe(doomed?.theme.name ?? ''),
          })}
          confirmLabel={t('settings.themes.deleteConfirm')}
          destructive
          defaultAction="cancel"
          // A deleted theme's button is gone with it
          focusFallback={importRef}
          onConfirm={() => doomed && remove(doomed.id, doomed.theme)}
          onCancel={() => setDeleting(null)}
        >
          {doomed && inUse(doomed.id) && (
            <p className="mt-0">{t('settings.themes.deleteInUse')}</p>
          )}
          <p className="m-0">{t('settings.themes.deleteBody')}</p>
        </ConfirmDialog>
      </div>
    </SettingsRow>
  )
}
