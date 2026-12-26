import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { ThemeProvider, useTheme } from '../contexts/theme-context'
import { writeCustomThemes } from '../themes/custom-themes'
import { useActiveTheme, useApplyThemes } from './use-active-theme'
import { useSettings } from './use-settings'

const setup = () =>
  renderHook(
    () => {
      useApplyThemes()
      return { ...useSettings(), ...useTheme(), active: useActiveTheme() }
    },
    { wrapper: ThemeProvider },
  ).result
const css = () => document.getElementById('tm-theme')?.textContent ?? ''

beforeEach(() => localStorage.clear())
afterEach(() => {
  document.getElementById('tm-theme')?.remove()
  localStorage.clear()
})

describe('the themes chosen in Settings', () => {
  it('change nothing while both are auto', () => {
    const { current } = setup()
    expect(current.active).toBeUndefined()
    expect(document.getElementById('tm-theme')).toBeNull()
    expect(localStorage.getItem('termote-theme-paint')).toBeNull()
  })

  it('follow the mode, the theme and the accent', () => {
    const r = setup()
    act(() => r.current.setTheme('dark'))
    act(() => r.current.updateSetting('lightTheme', 'one-light'))
    // The theme of the mode that is not on screen changes no colour there
    expect(r.current.active).toBeUndefined()
    expect(css()).toContain('.light{')
    act(() => r.current.updateSetting('darkTheme', 'dracula'))
    expect(r.current.active?.terminal.background).toBe('#282a36')
    const accent = r.current.active?.tokens['--tm-accent']
    act(() => r.current.updateSetting('uiAccent', 'teal'))
    expect(r.current.active?.tokens['--tm-accent']).not.toBe(accent)
    expect(css()).toContain(
      `--tm-accent:${r.current.active?.tokens['--tm-accent']};`,
    )
    act(() => r.current.setTheme('light'))
    expect(r.current.active?.terminal.background).toBe('#fafafa')
    act(() => r.current.updateSetting('lightTheme', 'auto'))
    act(() => r.current.updateSetting('darkTheme', 'auto'))
    expect(r.current.active).toBeUndefined()
    expect(css()).toBe('')
  })

  it('follow a change made in another tab', () => {
    const r = setup()
    act(() => {
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ darkTheme: 'nord' }),
      )
      window.dispatchEvent(
        new StorageEvent('storage', { key: 'termote-settings' }),
      )
    })
    expect(r.current.settings.darkTheme).toBe('nord')
    expect(css()).toContain('.dark{')
  })

  it("follow a change of the colors of a theme of the user's own", () => {
    const r = setup()
    const night = { background: '#181613', foreground: '#d8d0c3' }
    act(() => r.current.setTheme('dark'))
    act(() => r.current.updateSetting('darkTheme', 'custom:night'))
    // Not here yet: the style's own colors
    expect(r.current.active).toBeUndefined()
    act(() => {
      writeCustomThemes({ night: { name: 'Night', dark: night } })
    })
    expect(r.current.active?.terminal.background).toBe('#181613')
    act(() => {
      writeCustomThemes({
        night: { name: 'Night', dark: { ...night, background: '#000000' } },
      })
    })
    expect(r.current.active?.terminal.background).toBe('#000000')
    expect(css()).toContain('--tm-bg:#000000;')
    // Kept for the next load too, under the same choice
    expect(localStorage.getItem('termote-theme-paint')).toContain(
      '"--tm-bg":"#000000"',
    )
    act(() => {
      writeCustomThemes({ night: null })
    })
    expect(r.current.active).toBeUndefined()
    expect(css()).toBe('')
  })
})
