import { fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import type { Settings } from '../hooks/use-settings'
import { BUILTIN_THEMES } from '../themes/builtin-themes'
import type { UiStyle } from '../ui-style'
import { APP_INFO } from '../utils/app-info'
import { ThemePicker } from './theme-picker'

const desktop = vi.hoisted(() => ({ isDesktop: vi.fn(() => false) }))
vi.mock('../utils/desktop', () => desktop)

function renderPicker(
  settings: Partial<Settings> = {},
  { compact = false, searched = [] as string[] } = {},
) {
  const onUpdateSetting = vi.fn()
  render(
    <ThemeProvider>
      <ThemePicker
        settings={
          {
            uiStyle: 'neutral',
            lightTheme: 'auto',
            darkTheme: 'auto',
            ...settings,
          } as Settings
        }
        onUpdateSetting={onUpdateSetting}
        compact={compact}
        searched={searched}
      />
    </ThemeProvider>,
  )
  return onUpdateSetting
}

const group = (name: string) => screen.getByRole('radiogroup', { name })
const names = (name: string) =>
  within(group(name))
    .getAllByRole('radio')
    .map((r) => r.textContent)
const card = (name: string, theme: string) =>
  within(group(name)).getByRole('radio', { name: theme })
const picture = (el: HTMLElement) =>
  el.querySelector<HTMLElement>('[data-theme-preview]')!

describe('ThemePicker', () => {
  beforeEach(() => {
    localStorage.setItem('termote-theme', 'dark')
    desktop.isDesktop.mockReturnValue(false)
  })

  it.each([
    ['Light theme', 'light'],
    ['Dark theme', 'dark'],
  ])('%s offers the style and every theme of its mode', (name, mode) => {
    renderPicker()
    expect(names(name)).toEqual([
      'Follow style',
      ...BUILTIN_THEMES.filter((t) => t.mode === mode).map((t) => t.name),
    ])
  })

  it.each([
    [
      'dark',
      'Dark theme',
      'Light theme',
      'Shows when the app is in light mode',
    ],
    [
      'light',
      'Light theme',
      'Dark theme',
      'Shows when the app is in dark mode',
    ],
  ])('puts the theme on screen first in %s mode', (mode, first, last, when) => {
    localStorage.setItem('termote-theme', mode)
    renderPicker()
    expect(
      screen
        .getAllByRole('radiogroup')
        .map((g) => g.getAttribute('aria-label')),
    ).toEqual([first, last])
    expect(group(first)).toHaveAccessibleDescription('In use now')
    expect(group(last)).toHaveAccessibleDescription(when)
  })

  it('saves a theme for its own mode only, and the style again', () => {
    const update = renderPicker({ darkTheme: 'nord' })
    expect(card('Dark theme', 'Nord')).toBeChecked()
    fireEvent.click(card('Dark theme', 'Gruvbox'))
    fireEvent.click(card('Light theme', 'Gruvbox Light'))
    fireEvent.click(card('Dark theme', 'Follow style'))
    expect(update.mock.calls).toEqual([
      ['darkTheme', 'gruvbox'],
      ['lightTheme', 'gruvbox-light'],
      ['darkTheme', 'auto'],
    ])
  })

  it('moves with the arrow keys from the chosen theme', () => {
    const update = renderPicker({ darkTheme: 'dracula' })
    expect(card('Dark theme', 'Dracula')).toHaveAttribute('tabindex', '0')
    fireEvent.keyDown(group('Dark theme'), { key: 'ArrowRight' })
    expect(update).toHaveBeenLastCalledWith('darkTheme', 'nord')
    expect(card('Dark theme', 'Nord')).toHaveFocus()
    fireEvent.keyDown(group('Dark theme'), { key: 'Home' })
    expect(update).toHaveBeenLastCalledWith('darkTheme', 'auto')
  })

  it.each(['custom:mine', 'one-light'])(
    'shows the style as chosen for %s, which is no dark theme here',
    (darkTheme) => {
      renderPicker({ darkTheme })
      expect(card('Dark theme', 'Follow style')).toBeChecked()
    },
  )

  it('draws a card in the colors of its theme', () => {
    renderPicker()
    const drawn = picture(card('Dark theme', 'Dracula'))
    expect(drawn).toHaveStyle({ background: '#282a36' })
    expect(drawn.querySelector('.size-2\\.5')).toHaveStyle({
      background: '#bd93f9',
    })
  })

  it.each<[UiStyle, string, string]>([
    ['neutral', '#f7f7f8', '#1a1a1d'],
    ['terminal', '#f7f8f6', '#0f1110'],
  ])('draws the first card in the colors of %s', (uiStyle, light, dark) => {
    renderPicker({ uiStyle })
    expect(picture(card('Light theme', 'Follow style'))).toHaveStyle({
      background: light,
    })
    expect(picture(card('Dark theme', 'Follow style'))).toHaveStyle({
      background: dark,
    })
  })

  it('links once to the credits Termote serves', () => {
    renderPicker()
    const link = () =>
      screen.getByRole('link', { name: /Sources and licenses/ })
    expect(link()).toHaveAttribute('href', '/theme-licenses.txt')
    expect(link()).toHaveAttribute('target', '_blank')
  })

  it('links to the credits on GitHub in the desktop app', () => {
    desktop.isDesktop.mockReturnValue(true)
    renderPicker()
    expect(
      screen.getByRole('link', { name: /Sources and licenses/ }),
    ).toHaveAttribute('href', APP_INFO.links.themeLicenses)
  })

  describe('on a phone', () => {
    const compact = { compact: true }
    const toggle = (name: string) => screen.getByRole('button', { name })

    it('folds the theme of the other mode to its name, and opens it', () => {
      renderPicker({ lightTheme: 'one-light' }, compact)
      expect(group('Dark theme')).toBeVisible()
      expect(
        screen.queryByRole('radiogroup', { name: 'Light theme' }),
      ).toBeNull()
      expect(screen.getAllByRole('button')).toHaveLength(1)
      const button = toggle('Light theme: One Light')
      expect(button).toHaveTextContent('One Light')
      expect(button).toHaveAttribute('aria-expanded', 'false')
      expect(button).toHaveClass('min-h-touch')
      fireEvent.click(button)
      expect(button).toHaveAttribute('aria-expanded', 'true')
      expect(
        document.getElementById(button.getAttribute('aria-controls')!),
      ).toContainElement(group('Light theme'))
      expect(card('Light theme', 'One Light')).toBeChecked()
      fireEvent.click(button)
      expect(button).toHaveAttribute('aria-expanded', 'false')
    })

    it('says so when the folded theme is the style', () => {
      localStorage.setItem('termote-theme', 'light')
      renderPicker({}, compact)
      expect(group('Light theme')).toBeVisible()
      expect(toggle('Dark theme: Follow style')).toBeInTheDocument()
    })

    it.each([
      [['gruvbox', 'light'], 'true'],
      [['language'], 'false'],
    ])('after a search for %j has it open: %s', (searched, expanded) => {
      renderPicker({}, { compact: true, searched })
      expect(toggle('Light theme: Follow style')).toHaveAttribute(
        'aria-expanded',
        expanded,
      )
    })

    it('keeps the credits in sight', () => {
      renderPicker({}, compact)
      expect(
        screen.getByRole('link', { name: /Sources and licenses/ }),
      ).toBeVisible()
    })
  })
})
