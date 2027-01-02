import { fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import type { SettingChange } from '../utils/settings-registry'
import {
  formatSettingValue,
  SettingsDiffDialog,
  settingName,
} from './settings-diff-dialog'

const t = tFor('en')

describe('formatSettingValue', () => {
  it('lists names with the comma of the language', () => {
    const row: SettingChange = { key: 'findExcludes', before: [], after: [] }
    const list = (locale: 'en' | 'vi' | 'zh-CN') =>
      formatSettingValue(row, ['a', 'b'], t, locale, false)
    expect([list('en'), list('vi'), list('zh-CN')]).toEqual([
      'a, b',
      'a, b',
      'a、b',
    ])
  })

  const row: SettingChange = { key: 'x', before: 1, after: 2 }
  const cmd: SettingChange = {
    key: 'shortcuts',
    command: 'tab.new',
    before: undefined,
    after: undefined,
  }
  it('words each kind of value', () => {
    expect(formatSettingValue(row, undefined, t, 'en', false)).toBe('not set')
    expect(formatSettingValue(cmd, undefined, t, 'en', false)).toBe('default')
    expect(formatSettingValue(row, true, t, 'en', false)).toBe('on')
    expect(formatSettingValue(row, false, t, 'en', false)).toBe('off')
    expect(formatSettingValue(row, 13, t, 'en', false)).toBe('13')
    expect(formatSettingValue(row, '', t, 'en', false)).toBe('empty')
    expect(formatSettingValue(row, 'Mono‮', t, 'en', false)).toBe('Mono⟨U+202E⟩')
    expect(formatSettingValue(row, [], t, 'en', false)).toBe('empty')
    expect(formatSettingValue(row, ['a', 1, 'b​'], t, 'en', false)).toBe(
      'a, 1, b⟨U+200B⟩',
    )
    expect(formatSettingValue(row, { a: 1 }, t, 'en', false)).toBe('{"a":1}')
    expect(formatSettingValue(row, null, t, 'en', false)).toBe('null')
  })

  it('names a color theme, and shows one not here as it came', () => {
    const dark: SettingChange = { key: 'darkTheme', before: 'auto', after: 'x' }
    expect(formatSettingValue(dark, 'auto', t, 'en', false)).toBe(
      'Follow style',
    )
    expect(formatSettingValue(dark, 'rose-pine', t, 'en', false)).toBe(
      'Rosé Pine',
    )
    expect(formatSettingValue(dark, 'custom:mine', t, 'en', false)).toBe(
      'custom:mine',
    )
    expect(formatSettingValue(dark, 5, t, 'en', false)).toBe('5')
  })

  it('writes a chord as the platform does', () => {
    expect(
      formatSettingValue(cmd, { key: 'Mod+Shift+K' }, t, 'en', false),
    ).toBe('Ctrl+Shift+K')
    expect(formatSettingValue(cmd, { key: 'Mod+Shift+K' }, t, 'en', true)).toBe(
      '⇧⌘K',
    )
    expect(
      formatSettingValue(cmd, { key: null, inTerminal: true }, t, 'en', false),
    ).toBe('none · in the terminal too')
    expect(formatSettingValue(cmd, { inTerminal: false }, t, 'en', false)).toBe(
      'default',
    )
    // A skipped entry shows as it came
    expect(
      formatSettingValue(
        { ...cmd, skip: 'invalid' },
        { key: 5 },
        t,
        'en',
        false,
      ),
    ).toBe('{"key":5}')
  })
})

describe('SettingsDiffDialog', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
  })

  const rows: SettingChange[] = [
    { key: 'theme', before: 'system', after: 'dark' },
    { key: 'editorFontSize', before: 13, after: 99, skip: 'invalid' },
    { key: 'future', before: undefined, after: 1, skip: 'unknown' },
    {
      key: 'shortcuts',
      command: 'pane.next',
      before: undefined,
      after: { key: 'Mod+Shift+C' },
      skip: 'device',
    },
    { key: 'notifyAgents', before: undefined, after: true, skip: 'deviceOnly' },
  ]

  it('lists each change, marks what cannot apply, and applies on Apply', () => {
    const onApply = vi.fn()
    const onCancel = vi.fn()
    render(
      <SettingsDiffDialog
        isOpen
        title="Settings an agent proposes"
        rows={rows}
        onApply={onApply}
        onCancel={onCancel}
      />,
    )
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveTextContent('Only this browser changes.')
    const table = within(dialog).getByRole('table')
    const theme = within(table).getByRole('row', { name: /Color mode/ })
    expect(theme).toHaveTextContent('SystemDark')
    for (const text of [
      'Skipped: not a value it can take',
      'Skipped: this version does not know it',
      'Skipped: not usable on this device',
      'Skipped: set on each device',
    ])
      expect(table).toHaveTextContent(text)
    expect(
      within(table).getByRole('rowheader', { name: 'Shortcut: Next pane' }),
    ).toBeVisible()
    // A key this version does not know shows as it came
    expect(
      within(table).getByRole('rowheader', { name: 'future' }),
    ).toBeVisible()
    // A key this version does not know shows as it came
    expect(
      within(table).getByRole('rowheader', { name: 'future' }),
    ).toBeVisible()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply' }))
    expect(onApply).toHaveBeenCalledOnce()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(onCancel).toHaveBeenCalled()
  })

  it('turns Apply off for a newer proposal, or nothing to apply', () => {
    const { rerender } = render(
      <SettingsDiffDialog
        isOpen
        title="T"
        rows={rows}
        stale="newer"
        onApply={vi.fn()}
        onCancel={vi.fn()}
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The agent proposed something newer',
    )
    expect(screen.getByRole('button', { name: 'Apply' })).toBeDisabled()
    rerender(
      <SettingsDiffDialog
        isOpen
        title="T"
        rows={rows}
        stale="gone"
        onApply={vi.fn()}
        onCancel={vi.fn()}
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      'This proposal expired or is no longer on the server',
    )
    expect(screen.getByRole('button', { name: 'Apply' })).toBeDisabled()
    rerender(
      <SettingsDiffDialog
        isOpen
        title="T"
        rows={[]}
        onApply={vi.fn()}
        onCancel={vi.fn()}
      />,
    )
    expect(screen.getByRole('dialog')).toHaveTextContent(
      'Nothing would change in this browser.',
    )
    expect(screen.queryByRole('table')).toBeNull()
    expect(screen.getByRole('button', { name: 'Apply' })).toBeDisabled()
  })
})

describe('settingName and value words', () => {
  it('names a setting and a shortcut as Settings does', () => {
    expect(settingName({ key: 'showHostChip', before: 1, after: 2 }, t)).toBe(
      'Host stats in the header',
    )
    expect(
      settingName(
        { key: 'shortcuts', command: 'palette.sessions', before: 1, after: 2 },
        t,
      ),
    ).toMatch(/^Shortcut: /)
    expect(
      settingName(
        { key: 'shortcuts', command: 'x\u202e', before: 1, after: 2 },
        t,
      ),
    ).toBe('x⟨U+202E⟩')
    expect(settingName({ key: 'a\u200bb', before: 1, after: 2 }, t)).toBe(
      'a⟨U+200B⟩b',
    )
    expect(tFor('vi')('settings.key.shortcut', { command: 'X' })).toBe(
      'Phím tắt: X',
    )
  })

  it('words a choice and an interval', () => {
    const row = (key: string): SettingChange => ({ key, before: 1, after: 2 })
    expect(formatSettingValue(row('theme'), 'dark', t, 'en', false)).toBe(
      'Dark',
    )
    expect(formatSettingValue(row('language'), 'auto', t, 'en', false)).toBe(
      'Auto',
    )
    expect(formatSettingValue(row('language'), 'vi', t, 'en', false)).toBe(
      'Tiếng Việt',
    )
    expect(formatSettingValue(row('language'), 'xx', t, 'en', false)).toBe('xx')
    expect(formatSettingValue(row('pasteSource'), 'tmux', t, 'en', false)).toBe(
      'Paste buffer',
    )
    expect(formatSettingValue(row('theme'), 'blue', t, 'en', false)).toBe(
      'blue',
    )
    expect(formatSettingValue(row('pollInterval'), 10, t, 'en', false)).toBe(
      '10s',
    )
    expect(formatSettingValue(row('pollInterval'), 120, t, 'en', false)).toBe(
      '2m',
    )
    expect(formatSettingValue(row('editorFontSize'), 14, t, 'en', false)).toBe(
      '14',
    )
  })

  const dark = { background: '#181613', foreground: '#d8d0c3' }
  const light = { background: '#747474', foreground: '#000000' }

  it('shows a color theme by name and colors, never as JSON', () => {
    const table = (rows: SettingChange[], notice?: 'changed' | 'failed') => (
      <SettingsDiffDialog
        isOpen
        title="T"
        rows={rows}
        notice={notice}
        onApply={vi.fn()}
        onCancel={vi.fn()}
      />
    )
    const { rerender } = render(
      table([
        {
          key: 'customThemes',
          themeId: 'a',
          before: { name: 'Old', dark },
          after: { name: 'New', dark: { ...dark, red: '#402020' } },
          inUse: true,
        },
        {
          key: 'customThemes',
          themeId: 'b',
          before: undefined,
          after: { name: 'Day', light },
          skip: 'invalid',
        },
        {
          key: 'customThemes',
          themeId: 'c',
          before: undefined,
          after: 5,
          skip: 'invalid',
        },
        {
          key: 'customThemes',
          themeId: 'd',
          before: { name: 'Newer', sepia: dark },
          after: { name: 'Thirteenth', dark },
          skip: 'themesFull',
        },
        {
          key: 'customThemes',
          themeId: 'Bad id',
          before: undefined,
          after: { name: 'Fine', dark },
          skip: 'invalid',
        },
        {
          key: 'darkTheme',
          before: 'auto',
          after: 'custom:a',
          chosenName: 'New',
        },
        {
          key: 'lightTheme',
          before: 'auto',
          after: 'custom:b',
          skip: 'noTheme',
        },
      ]),
    )
    const rows = screen.getAllByRole('row').slice(1)
    expect(rows[0]).toHaveTextContent('Your themeOld (in use)Dark')
    expect(rows[0]).toHaveTextContent(/New.*Hard to read.*: red/)
    expect(rows[0].querySelectorAll('[data-theme-swatches]')).toHaveLength(2)
    expect(rows[1]).toHaveTextContent('Your themenoneDaySkipped')
    expect(rows[1]).toHaveTextContent("light side's background is too dark")
    expect(rows[1].querySelector('[data-theme-swatches]')).toBeNull()
    expect(rows[2]).toHaveTextContent('Your themenonecSkipped')
    // An entry this version cannot read: its name, no colors
    expect(rows[3]).toHaveTextContent('Your themeNewerThirteenth')
    expect(rows[3].querySelectorAll('[data-theme-swatches]')).toHaveLength(1)
    expect(rows[3]).toHaveTextContent('Skipped: there are already 12 themes')
    expect(rows[5]).toHaveTextContent('Follow styleNew')
    expect(rows[6]).toHaveTextContent('no such theme for that mode')
    expect(screen.getByRole('table').textContent).not.toContain('{')
    rerender(table([], 'changed'))
    expect(screen.getByRole('alert')).toHaveTextContent('in another tab')
    rerender(table([], 'failed'))
    expect(screen.getByRole('alert')).toHaveTextContent('full or blocked')
  })
})
