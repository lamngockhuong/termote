import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  readSettings,
  useSettings,
  writeSettingsPatch,
} from '../hooks/use-settings'
import { renderWithLocale } from '../i18n/test-utils'
import {
  CUSTOM_THEMES_KEY,
  CUSTOM_THEMES_MAX,
  readCustomThemes,
  writeCustomThemes,
} from '../themes/custom-themes'
import {
  parseThemeFile,
  THEME_FILE_MAX_BYTES,
  themeFile,
} from '../themes/parse-theme'
import { SAMPLE_THEME } from '../themes/sample-theme'
import { themeFileName, YourThemes } from './your-themes'

const saved = vi.hoisted(() => vi.fn(async (_f: File) => {}))
vi.mock('../utils/download-file', () => ({ saveMadeFile: saved }))

const dark = { background: '#181613', foreground: '#d8d0c3' }
const light = { background: '#faf7f0', foreground: '#3a342a' }
const NIGHT = { name: 'Night', dark }
const DAY = { name: 'Day', light }

function Row() {
  return <YourThemes settings={useSettings().settings} />
}

async function pick(file: File | string | null) {
  const files =
    file === null
      ? []
      : [typeof file === 'string' ? new File([file], 't.json') : file]
  await act(async () => {
    fireEvent.change(screen.getByLabelText('Theme file to import'), {
      target: { files },
    })
  })
}
const press = (name: string, within_: HTMLElement = document.body) =>
  fireEvent.click(within(within_).getByRole('button', { name }))
const preview = () => screen.getByRole('dialog', { name: 'Theme preview' })
const list = () => screen.getByRole('list', { name: /Your themes/ })

const refuseWrites = () =>
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new DOMException('', 'QuotaExceededError')
  })

beforeEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
  saved.mockReset()
  saved.mockResolvedValue(undefined)
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
})

describe('YourThemes', () => {
  it('imports a file through a preview, and uses it', async () => {
    render(<Row />)
    expect(screen.queryByRole('list')).toBeNull()
    await pick(themeFile({ ...NIGHT, light }))
    const dialog = preview()
    expect(dialog).toHaveTextContent('Night')
    expect(dialog).toHaveTextContent('in light and dark mode')
    // Nothing is saved before the button
    expect(readCustomThemes()).toEqual({})
    press('Save and use', dialog)
    const [id] = Object.keys(readCustomThemes())
    expect(readSettings()).toMatchObject({
      lightTheme: `custom:${id}`,
      darkTheme: `custom:${id}`,
    })
    expect(screen.getByRole('status')).toHaveTextContent('Saved Night')
    expect(list()).toHaveTextContent('Night (in use)LightDark')
  })

  it('imports pasted text, and cancels without a change', async () => {
    render(<Row />)
    const toggle = screen.getByRole('button', { name: 'Paste JSON' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(toggle)
    const field = screen.getByLabelText('A theme as JSON')
    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled()
    fireEvent.change(field, { target: { value: themeFile(DAY) } })
    press('Preview')
    expect(preview()).toHaveTextContent('use it in light mode')
    press('Cancel', preview())
    expect(readCustomThemes()).toEqual({})
    press('Preview')
    press('Save and use', preview())
    expect(Object.values(readCustomThemes())).toEqual([DAY])
    expect(field).toHaveValue('')
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  it('draws the colors it would give, and names those to know about', async () => {
    render(<Row />)
    await pick(
      JSON.stringify({
        name: 'Dim',
        ...dark,
        red: '#402020',
        accent: '#181613',
      }),
    )
    const drawn = document.querySelector<HTMLElement>(
      '[data-side-preview="dark"]',
    )!
    expect(drawn).toHaveStyle({ background: '#181613' })
    expect(within(drawn).getByText('red')).toHaveStyle({ color: '#402020' })
    expect(within(drawn).getByText('purple')).toBeInTheDocument()
    expect(preview()).toHaveTextContent('use it in dark mode')
    expect(preview()).toHaveTextContent(/are readable: accent/)
    expect(preview()).toHaveTextContent(
      /Hard to read on the dark background: red/,
    )
  })

  it('says why a file cannot be a theme, by field', async () => {
    render(<Row />)
    const says = async (file: File | string, text: string) => {
      await pick(file)
      expect(screen.getByRole('alert')).toHaveTextContent(text)
      expect(screen.queryByRole('dialog')).toBeNull()
    }
    const of = (rest: object) =>
      JSON.stringify({ termote: 'theme', v: 1, name: 'X', ...rest })
    await says('{', 'This is not JSON')
    await says('{}', 'neither a Termote theme nor a Windows Terminal')
    await says(of({ v: 2 }), 'from a newer Termote')
    await says(of({ name: '' }), '"name" must be 1 to 40 characters')
    await says(of({}), 'needs "dark", "light" or both')
    await says(
      of({ dark: { ...dark, red: 'red' } }),
      '"dark.red" is not a color',
    )
    await says(of({ dark: {} }), '"dark.background" is missing')
    await says(of({ dark: light }), 'a background darker than its text')
    await says(of({ light: dark }), 'a background lighter than its text')
    await says(
      of({ dark: { background: '#000000', foreground: '#595959' } }),
      'contrast 2.99:1, at least 3:1',
    )
    await says(
      of({ light: { background: '#747474', foreground: '#000000' } }),
      "The light side's background is too dark: black text has a contrast of only 4.49:1 on it, at least 4.5:1 needed",
    )
    const big = new File(['{}'], 'x.json')
    Object.defineProperty(big, 'size', { value: THEME_FILE_MAX_BYTES + 1 })
    await says(big, 'larger than 64 KiB')
    const broken = new File(['x'], 'x.json')
    broken.text = () => Promise.reject(new Error('gone'))
    await says(broken, 'The file could not be read')
    // No file picked: what was said stays
    await pick(null)
    expect(screen.getByRole('alert')).toBeVisible()
  })

  it('asks before it replaces a theme of the same name', async () => {
    writeCustomThemes({ mine: NIGHT })
    render(<Row />)
    const other = { ...NIGHT, dark: { ...dark, red: '#ff0000' } }
    await pick(themeFile(other))
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      'You already have a theme called Night. Saving replaces it.',
    )
    press('Replace and use', preview())
    expect(readCustomThemes()).toEqual({ mine: other })
    expect(readSettings().darkTheme).toBe('custom:mine')
    // The same again takes nothing away
    await pick(themeFile(other))
    expect(within(preview()).queryByRole('alert')).toBeNull()
    press('Save and use', preview())
    expect(readCustomThemes()).toEqual({ mine: other })
  })

  it('asks too when another tab saved one while the preview was open', async () => {
    render(<Row />)
    await pick(themeFile(NIGHT))
    const other = { ...NIGHT, dark: { ...dark, red: '#ff0000' } }
    localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify({ x: other }))
    press('Save and use', preview())
    expect(readCustomThemes()).toEqual({ x: other })
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      'replaces it',
    )
    press('Replace and use', preview())
    expect(readCustomThemes()).toEqual({ x: NIGHT })
  })

  it('has no room for a thirteenth, but replaces one', async () => {
    writeCustomThemes(
      Object.fromEntries(
        Array.from({ length: CUSTOM_THEMES_MAX }, (_, i) => [
          `t${i}`,
          { name: `T${i}`, dark },
        ]),
      ),
    )
    render(<Row />)
    await pick(themeFile(NIGHT))
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      'You already have 12 themes. Delete one first.',
    )
    expect(
      within(preview()).getByRole('button', { name: 'Save and use' }),
    ).toBeDisabled()
    press('Cancel', preview())
    await pick(themeFile({ name: 'T3', light }))
    press('Replace and use', preview())
    expect(readCustomThemes().t3).toEqual({ name: 'T3', light })
  })

  it('keeps the preview open when the storage refuses', async () => {
    render(<Row />)
    await pick(themeFile(NIGHT))
    refuseWrites()
    press('Save and use', preview())
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      "This browser's storage is full or blocked: nothing was changed",
    )
  })

  it('exports a theme and the sample as files it reads back', async () => {
    writeCustomThemes({ a: { name: 'Hổ phách', dark } })
    render(<Row />)
    press('Export Hổ phách')
    press('Download a sample')
    const [[theme], [sample]] = saved.mock.calls
    expect(theme.name).toBe('termote-theme-ho-phach.json')
    expect(parseThemeFile(await theme.text())).toEqual({
      theme: { name: 'Hổ phách', dark },
    })
    expect(sample.name).toBe('termote-theme.json')
    expect(parseThemeFile(await sample.text())).toEqual({ theme: SAMPLE_THEME })
    saved.mockRejectedValue(new Error('denied'))
    await act(async () => press('Export Hổ phách'))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The file could not be saved',
    )
    expect(themeFileName('琥珀')).toBe('termote-theme.json')
  })

  it('deletes a theme once asked, and says so when it is in use', () => {
    writeCustomThemes({ night: NIGHT, day: DAY })
    writeSettingsPatch({ darkTheme: 'custom:night' })
    render(<Row />)
    press('Delete Day')
    expect(screen.getByRole('dialog')).not.toHaveTextContent('It is in use')
    press('Cancel', screen.getByRole('dialog'))
    expect(Object.keys(readCustomThemes())).toEqual(['night', 'day'])
    press('Delete Night')
    const dialog = screen.getByRole('dialog', { name: 'Delete Night?' })
    expect(dialog).toHaveTextContent('It is in use')
    press('Delete', dialog)
    expect(Object.keys(readCustomThemes())).toEqual(['day'])
    expect(readSettings().darkTheme).toBe('auto')
    expect(screen.getByRole('status')).toHaveTextContent('Deleted Night')
    expect(screen.getByRole('button', { name: 'Import a file…' })).toHaveFocus()
    // A theme the light mode uses
    act(() => writeSettingsPatch({ lightTheme: 'custom:day' }))
    expect(list()).toHaveTextContent('Day (in use)')
  })

  it('says when a theme could not be deleted', () => {
    writeCustomThemes({ night: NIGHT, day: DAY })
    render(<Row />)
    press('Delete Day')
    refuseWrites()
    press('Delete', screen.getByRole('dialog'))
    expect(screen.getByRole('alert')).toHaveTextContent('nothing was changed')
    expect(list()).toHaveTextContent('Day')
  })

  it('opens the file picker, and the docs in the language of the page', () => {
    const { unmount } = render(<Row />)
    const click = vi.spyOn(
      screen.getByLabelText('Theme file to import'),
      'click',
    )
    press('Import a file…')
    expect(click).toHaveBeenCalled()
    expect(screen.getByRole('link', { name: /File format/ })).toHaveAttribute(
      'href',
      'https://termote.ohnice.app/usage/themes/',
    )
    unmount()
    renderWithLocale(<Row />, 'vi')
    expect(
      screen.getByRole('link', { name: /Định dạng file/ }),
    ).toHaveAttribute('href', 'https://termote.ohnice.app/vi/usage/themes/')
    expect(screen.getByRole('button', { name: 'Tải file mẫu' })).toBeVisible()
  })

  it('links to the theme library in the language of the app', () => {
    const { unmount } = render(<Row />)
    const link = screen.getByRole('link', { name: /More themes/ })
    expect(link).toHaveAttribute('href', 'https://termote.ohnice.app/themes/')
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect(link).toHaveAccessibleName(/opens in a new tab/)
    unmount()
    renderWithLocale(<Row />, 'vi')
    expect(
      screen.getByRole('link', { name: /Xem thêm theme/ }),
    ).toHaveAttribute('href', 'https://termote.ohnice.app/vi/themes/')
  })

  it('says which mode loses its colors to a theme of one side', async () => {
    writeCustomThemes({ mine: { ...NIGHT, light } })
    writeSettingsPatch({ lightTheme: 'custom:mine', darkTheme: 'custom:mine' })
    render(<Row />)
    await pick(themeFile(NIGHT))
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      'Saving replaces it. Light mode uses it, and goes back to the colors',
    )
    press('Replace and use', preview())
    expect(readSettings()).toMatchObject({
      lightTheme: 'auto',
      darkTheme: 'custom:mine',
    })
    await pick(themeFile({ name: 'Night', light }))
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      'Dark mode uses it',
    )
  })

  it('does not ask again about a theme another tab deleted, once it is back', () => {
    writeCustomThemes({ night: NIGHT })
    render(<Row />)
    press('Delete Night')
    act(() => {
      writeCustomThemes({ night: null })
    })
    act(() => {
      writeCustomThemes({ night: NIGHT })
    })
    expect(list()).toHaveTextContent('Night')
    expect(screen.queryByRole('dialog', { name: 'Delete Night?' })).toBeNull()
  })

  it('previews with the accent the user picked, which stays', async () => {
    const pink = { ...NIGHT, dark: { ...dark, accent: '#ff70b0' } }
    const button = () => within(preview()).getByText('Button', { exact: false })
    render(<Row />)
    await pick(themeFile(pink))
    const own = button().style.background
    act(() => writeSettingsPatch({ uiAccent: 'teal' }))
    expect(button().style.background).not.toBe(own)
    // Nothing of the theme was adjusted: the accent is the user's
    expect(preview()).not.toHaveTextContent('accent')
  })

  it('asks again when the same theme gained a mode in another tab', async () => {
    writeCustomThemes({ mine: NIGHT })
    writeSettingsPatch({ darkTheme: 'custom:mine' })
    render(<Row />)
    const other = { ...NIGHT, dark: { ...dark, red: '#ff0000' } }
    await pick(themeFile(other))
    expect(within(preview()).getByRole('alert')).not.toHaveTextContent(
      'Light mode uses it',
    )
    const both = { ...NIGHT, light }
    localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify({ mine: both }))
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ ...readSettings(), lightTheme: 'custom:mine' }),
    )
    press('Replace and use', preview())
    expect(readCustomThemes()).toEqual({ mine: both })
    expect(within(preview()).getByRole('alert')).toHaveTextContent(
      'Light mode uses it',
    )
    press('Replace and use', preview())
    expect(readCustomThemes()).toEqual({ mine: other })
    expect(readSettings().lightTheme).toBe('auto')
  })

  it('does not delete what another tab put in the place of the theme asked about', () => {
    writeCustomThemes({ night: NIGHT })
    render(<Row />)
    const other = { ...NIGHT, dark: { ...dark, red: '#ff0000' } }
    press('Delete Night')
    const dialog = screen.getByRole('dialog', { name: 'Delete Night?' })
    // Not told yet: the storage event comes later
    localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify({ night: other }))
    press('Delete', dialog)
    expect(readCustomThemes()).toEqual({ night: other })
    // Told while the question shows: it goes
    press('Delete Night')
    act(() => {
      writeCustomThemes({ night: NIGHT })
    })
    expect(screen.queryByRole('dialog', { name: 'Delete Night?' })).toBeNull()
    expect(readCustomThemes()).toEqual({ night: NIGHT })
  })

  it('says when a part of a change went through and could not be undone', async () => {
    // Each key takes as many writes, then the storage is full
    const allow = (limits: Record<string, number>) => {
      const setItem = Storage.prototype.setItem
      return vi
        .spyOn(Storage.prototype, 'setItem')
        .mockImplementation(function (this: Storage, key, value) {
          if (!limits[key]) throw new DOMException('', 'QuotaExceededError')
          limits[key]--
          setItem.call(this, key, value)
        })
    }
    const partly = 'refused part of the change'
    writeCustomThemes({ night: NIGHT, day: DAY })
    writeSettingsPatch({ darkTheme: 'custom:night' })
    render(<Row />)
    press('Delete Night')
    const spy = allow({ 'termote-settings': 1 })
    press('Delete', screen.getByRole('dialog', { name: 'Delete Night?' }))
    expect(screen.getByRole('alert')).toHaveTextContent(partly)
    expect(list()).toHaveTextContent('Night')
    spy.mockRestore()
    await pick(themeFile({ ...NIGHT, dark: { ...dark, red: '#ff0000' } }))
    allow({ [CUSTOM_THEMES_KEY]: 1 })
    press('Replace and use', preview())
    expect(preview()).toHaveTextContent(partly)
  })

  it('says which mode is still to be reset when the same theme is saved again', async () => {
    writeCustomThemes({ night: NIGHT })
    writeSettingsPatch({ lightTheme: 'custom:night' })
    render(<Row />)
    await pick(themeFile(NIGHT))
    expect(preview()).toHaveTextContent('Light mode uses it')
    expect(preview()).not.toHaveTextContent('Saving replaces it')
    press('Save and use', preview())
    expect(readSettings()).toMatchObject({
      lightTheme: 'auto',
      darkTheme: 'custom:night',
    })
  })

  it('does not call the cursor adjusted when the user picked the accent', async () => {
    const theme = { ...NIGHT, dark: { ...dark, cursorColor: '#ffd000' } }
    writeSettingsPatch({ uiAccent: 'teal' })
    render(<Row />)
    await pick(themeFile(theme))
    expect(preview()).not.toHaveTextContent('cursorColor')
  })
})
