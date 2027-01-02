import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import {
  FIND_EXCLUDES_DEFAULT,
  FIND_EXCLUDES_MAX,
  findExcludeProblem,
  resolveEditorFontSize,
  resolveEditorTabSize,
  resolveFindExcludes,
  resolveMarkdownEditLayout,
  resolveNotifyDone,
  resolveSeenVersion,
  resolveTaskHistoryLines,
  TASK_HISTORY_LINES_DEFAULT,
  TASK_HISTORY_LINES_MAX,
  TASK_HISTORY_LINES_MIN,
  useSettings,
  writeSettingsPatch,
} from './use-settings'

const tEn = tFor('en')

// The English of why a name cannot be excluded
const excludeProblem = (name: string) => {
  const key = findExcludeProblem(name)
  return key && tEn(key)
}

describe('useSettings', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('returns defaults when no saved settings', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.imeSendBehavior).toBe('send-only')
    expect(result.current.settings.toolbarDefaultExpanded).toBe(false)
    expect(result.current.settings.disableContextMenu).toBe(true)
    expect(result.current.settings.pollInterval).toBe(5)
    expect(result.current.settings.fitPaneToDevice).toBe(false)
    expect(result.current.settings.sidePanelWidth).toBe(440)
    expect(result.current.settings.sidebarWidth).toBe(256)
  })

  it('keeps a known language and the welcome version seen', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ language: 'vi', welcomeSeenVersion: 1 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.language).toBe('vi')
    expect(result.current.settings.welcomeSeenVersion).toBe(1)
  })

  it('keeps the language notice unseen unless marked so', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ language: 'vi', languageNoticeSeen: 'yes' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.languageNoticeSeen).toBe(false)
    act(() => result.current.updateSetting('languageNoticeSeen', true))
    expect(result.current.settings.languageNoticeSeen).toBe(true)
  })

  it('marks the language notice seen when a language is picked', () => {
    localStorage.setItem('termote-settings', JSON.stringify({ language: 'vi' }))
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.languageNoticeSeen).toBe(false)
    act(() => result.current.updateSetting('language', 'en'))
    expect(result.current.settings).toMatchObject({
      language: 'en',
      languageNoticeSeen: true,
    })
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).languageNoticeSeen,
    ).toBe(true)
  })

  it('reads an unknown language as auto and a bad version as unseen', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ language: 'fr', welcomeSeenVersion: 'x' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.language).toBe('auto')
    expect(result.current.settings.welcomeSeenVersion).toBe(0)
  })

  it('keeps a language of a newer version through every write, until one is picked', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ language: 'zh-CN' }),
    )
    const saved = () =>
      JSON.parse(localStorage.getItem('termote-settings')!).language
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('sidePanelWidth', 600))
    act(() => result.current.updateSetting('pollInterval', 10))
    act(() => writeSettingsPatch({ copyOnSelect: true }))
    expect(result.current.settings.language).toBe('auto')
    expect(result.current.settings.copyOnSelect).toBe(true)
    expect(saved()).toBe('zh-CN')

    act(() => result.current.updateSetting('language', 'auto'))
    expect(saved()).toBe('auto')
    act(() => result.current.updateSetting('pollInterval', 5))
    expect(saved()).toBe('auto')
  })

  it("takes the language of a patch over an unknown one, and another tab's", () => {
    const saved = () =>
      JSON.parse(localStorage.getItem('termote-settings')!).language
    const store = (language: unknown) =>
      localStorage.setItem('termote-settings', JSON.stringify({ language }))
    const { result } = renderHook(() => useSettings())
    store('zh-CN')
    act(
      () =>
        void window.dispatchEvent(new StorageEvent('storage', { key: null })),
    )
    act(() => writeSettingsPatch({ language: 'vi' }))
    expect(saved()).toBe('vi')
    store('ja')
    act(
      () =>
        void window.dispatchEvent(new StorageEvent('storage', { key: null })),
    )
    act(() => result.current.updateSetting('pollInterval', 10))
    expect(saved()).toBe('ja')
    // Not a language at all
    store(7)
    act(
      () =>
        void window.dispatchEvent(new StorageEvent('storage', { key: null })),
    )
    act(() => result.current.updateSetting('pollInterval', 5))
    expect(saved()).toBe('auto')
  })

  it('updates sidePanelWidth and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('sidePanelWidth', 600))
    expect(result.current.settings.sidePanelWidth).toBe(600)
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).sidePanelWidth,
    ).toBe(600)
  })

  it('updates fitPaneToDevice and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('fitPaneToDevice', true))
    expect(result.current.settings.fitPaneToDevice).toBe(true)
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).fitPaneToDevice,
    ).toBe(true)
  })

  it('opens a config saved before uiStyle existed in the neutral style', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ imeSendBehavior: 'send-enter', pollInterval: 10 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.uiStyle).toBe('neutral')
    expect(result.current.settings.imeSendBehavior).toBe('send-enter')
    expect(result.current.settings.pollInterval).toBe(10)
  })

  it('keeps a saved chat send key, anything else is Ctrl+Enter', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.chatSendKey).toBe('ctrl-enter')
    act(() => result.current.updateSetting('chatSendKey', 'enter'))
    expect(result.current.settings.chatSendKey).toBe('enter')
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatSendKey: 'space' }),
    )
    const { result: again } = renderHook(() => useSettings())
    expect(again.current.settings.chatSendKey).toBe('ctrl-enter')
  })

  it('replaces an unknown saved uiStyle with neutral', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ uiStyle: 'fancy', pollInterval: 10 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.uiStyle).toBe('neutral')
    expect(result.current.settings.pollInterval).toBe(10)
  })

  it('updates uiStyle and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('uiStyle', 'terminal'))
    expect(result.current.settings.uiStyle).toBe('terminal')
    expect(JSON.parse(localStorage.getItem('termote-settings')!).uiStyle).toBe(
      'terminal',
    )
  })

  it('keeps the style accent unless a known accent was saved', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ uiAccent: 'gold', pollInterval: 10 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.uiAccent).toBe('auto')
    act(() => result.current.updateSetting('uiAccent', 'teal'))
    expect(result.current.settings.uiAccent).toBe('teal')
    expect(JSON.parse(localStorage.getItem('termote-settings')!).uiAccent).toBe(
      'teal',
    )
  })

  it('keeps a saved color theme it does not know through another change', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ lightTheme: 'Not One', darkTheme: 'custom:later' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.lightTheme).toBe('auto')
    act(() => result.current.updateSetting('uiAccent', 'teal'))
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).darkTheme,
    ).toBe('custom:later')
  })

  it('reads Markdown plain unless a known style was saved', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ markdownStyle: 'loud', pollInterval: 10 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.markdownStyle).toBe('plain')
    act(() => result.current.updateSetting('markdownStyle', 'tinted'))
    expect(result.current.settings.markdownStyle).toBe('tinted')
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).markdownStyle,
    ).toBe('tinted')
  })

  it('reads the chat width wide unless a known one was saved', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWidth: 'huge', pollInterval: 10 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.chatWidth).toBe('wide')
    act(() => result.current.updateSetting('chatWidth', 'full'))
    expect(result.current.settings.chatWidth).toBe('full')
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).chatWidth,
    ).toBe('full')
  })

  it('restores saved settings from localStorage', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({
        imeSendBehavior: 'send-enter',
        toolbarDefaultExpanded: true,
      }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.imeSendBehavior).toBe('send-enter')
    expect(result.current.settings.toolbarDefaultExpanded).toBe(true)
  })

  it('merges partial saved settings with defaults', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ imeSendBehavior: 'send-enter' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.imeSendBehavior).toBe('send-enter')
    expect(result.current.settings.toolbarDefaultExpanded).toBe(false)
    expect(result.current.settings.disableContextMenu).toBe(true)
    expect(result.current.settings.pollInterval).toBe(5)
  })

  it('handles corrupt localStorage gracefully', () => {
    localStorage.setItem('termote-settings', 'not-json')
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.imeSendBehavior).toBe('send-only')
  })

  it('updates a single setting and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('imeSendBehavior', 'send-enter'))

    expect(result.current.settings.imeSendBehavior).toBe('send-enter')
    // Other settings unchanged
    expect(result.current.settings.toolbarDefaultExpanded).toBe(false)

    const stored = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(stored.imeSendBehavior).toBe('send-enter')
  })

  it('syncs across multiple hook instances', () => {
    const { result: a } = renderHook(() => useSettings())
    const { result: b } = renderHook(() => useSettings())

    act(() => a.current.updateSetting('toolbarDefaultExpanded', true))

    expect(b.current.settings.toolbarDefaultExpanded).toBe(true)
  })

  it('updates disableContextMenu and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('disableContextMenu', false))

    expect(result.current.settings.disableContextMenu).toBe(false)

    const stored = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(stored.disableContextMenu).toBe(false)
  })

  it('restores disableContextMenu from localStorage', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ disableContextMenu: false }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.disableContextMenu).toBe(false)
  })

  it('updates pollInterval and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('pollInterval', 30))

    expect(result.current.settings.pollInterval).toBe(30)

    const stored = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(stored.pollInterval).toBe(30)
  })

  it('restores pollInterval from localStorage', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ pollInterval: 120 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.pollInterval).toBe(120)
  })

  it('returns default sidebarFilter of "all"', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.sidebarFilter).toBe('all')
  })

  it('updates sidebarFilter and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('sidebarFilter', 'needs-you'))
    expect(result.current.settings.sidebarFilter).toBe('needs-you')
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).sidebarFilter,
    ).toBe('needs-you')
  })

  it('replaces an unknown saved sidebarFilter with "all"', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarFilter: 'invalid-filter' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.sidebarFilter).toBe('all')
  })

  it('restores valid sidebarFilter from localStorage', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarFilter: 'working' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.sidebarFilter).toBe('working')
  })

  it('reads a config without sidebarLayout as compact', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarFilter: 'working' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.sidebarLayout).toBe('compact')
  })

  it('keeps a saved detailed layout and replaces an unknown one with compact', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarLayout: 'detailed' }),
    )
    const { result, unmount } = renderHook(() => useSettings())
    expect(result.current.settings.sidebarLayout).toBe('detailed')
    unmount()
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarLayout: 'grid' }),
    )
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings.sidebarLayout).toBe('compact')
  })

  it('reads a config without toolbarPosition as the right bar', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarFilter: 'working' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.toolbarPosition).toBe('right')
  })

  it('keeps a saved header and replaces an unknown position', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ toolbarPosition: 'header' }),
    )
    const { result, unmount } = renderHook(() => useSettings())
    expect(result.current.settings.toolbarPosition).toBe('header')
    unmount()
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ toolbarPosition: 'left' }),
    )
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings.toolbarPosition).toBe('right')
  })

  it('updates sidebarLayout and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('sidebarLayout', 'compact'))
    expect(result.current.settings.sidebarLayout).toBe('compact')
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).sidebarLayout,
    ).toBe('compact')
  })

  it('returns default sortBlockedFirst of false', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.sortBlockedFirst).toBe(false)
  })

  it('updates sortBlockedFirst and persists', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('sortBlockedFirst', true))
    expect(result.current.settings.sortBlockedFirst).toBe(true)
    expect(
      JSON.parse(localStorage.getItem('termote-settings')!).sortBlockedFirst,
    ).toBe(true)
  })

  it('restores sortBlockedFirst from localStorage', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sortBlockedFirst: true }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.sortBlockedFirst).toBe(true)
  })

  it('merges partial saved settings with new defaults', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ pollInterval: 30 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.pollInterval).toBe(30)
    expect(result.current.settings.sidebarFilter).toBe('all')
    expect(result.current.settings.sortBlockedFirst).toBe(false)
  })

  it('searches without ignored files and with the default exclusions', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.findIncludeIgnored).toBe(false)
    expect(result.current.settings.findExcludes).toEqual(FIND_EXCLUDES_DEFAULT)
    act(() => result.current.updateSetting('findIncludeIgnored', true))
    act(() => result.current.updateSetting('findExcludes', ['x']))
    const saved = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(saved.findIncludeIgnored).toBe(true)
    expect(saved.findExcludes).toEqual(['x'])
  })

  it('searches contents without the options until turned on, and keeps them', () => {
    const { result } = renderHook(() => useSettings())
    const { searchCase, searchWord, searchRegex } = result.current.settings
    expect([searchCase, searchWord, searchRegex]).toEqual([false, false, false])
    act(() => result.current.updateSetting('searchRegex', true))
    const saved = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(saved.searchRegex).toBe(true)
    expect(saved.searchCase).toBe(false)
  })

  it('reads a broken saved search setting as its default', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ findIncludeIgnored: 'yes', findExcludes: 'dist' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.findIncludeIgnored).toBe(false)
    expect(result.current.settings.findExcludes).toEqual(FIND_EXCLUDES_DEFAULT)
  })

  it('notifies about agents only once turned on', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ notifyAgents: 'yes' }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.notifyAgents).toBe(false)
    act(() => result.current.updateSetting('notifyAgents', true))
    expect(result.current.settings.notifyAgents).toBe(true)
    const saved = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(saved.notifyAgents).toBe(true)
  })

  it('keeps a stuck threshold from 3 to 60 minutes, else 10', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ stuckMinutes: 600 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.stuckMinutes).toBe(10)
    act(() => result.current.updateSetting('stuckMinutes', 30))
    expect(result.current.settings.stuckMinutes).toBe(30)
  })

  it('counts on the app icon unless turned off, for older settings too', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.appBadge).toBe(true)
    act(() => result.current.updateSetting('appBadge', false))
    expect(result.current.settings.appBadge).toBe(false)
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ notifyAgents: true }),
    )
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings.appBadge).toBe(true)
  })

  it('shows the usage chip unless turned off', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.showUsageChip).toBe(true)
    act(() => result.current.updateSetting('showUsageChip', false))
    expect(result.current.settings.showUsageChip).toBe(false)
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ showUsageChip: 0 }),
    )
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings.showUsageChip).toBe(true)
  })

  it('draws with the GPU unless turned off; a value of another type is the default', () => {
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.gpuRenderer).toBe(true)
    act(() => result.current.updateSetting('gpuRenderer', false))
    expect(result.current.settings.gpuRenderer).toBe(false)
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ gpuRenderer: 'no' }),
    )
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings.gpuRenderer).toBe(true)
  })

  it('copies on select only once turned on', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ copyOnSelect: 1 }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.copyOnSelect).toBe(false)
    act(() => result.current.updateSetting('copyOnSelect', true))
    expect(result.current.settings.copyOnSelect).toBe(true)
  })

  it('shows tables by default, also for a config saved before the setting', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ markdownPreview: false }),
    )
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.tablePreview).toBe(true)
    act(() => result.current.updateSetting('tablePreview', false))
    const saved = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(saved.tablePreview).toBe(false)
    expect(saved.markdownPreview).toBe(false)
  })
})

describe('excluded folder names', () => {
  it('takes one folder name, never a path or a pattern', () => {
    expect(excludeProblem('node_modules')).toBeUndefined()
    expect(excludeProblem('')).toBe('Enter a folder name')
    for (const bad of ['.', '..', 'a\0b'])
      expect(excludeProblem(bad)).toBe('Not a folder name')
    expect(excludeProblem('a/b')).toBe('One folder name, not a path')
    expect(excludeProblem('a\\b')).toBe('One folder name, not a path')
    expect(excludeProblem('*.js')).toBe('A name, not a pattern')
    expect(excludeProblem('a'.repeat(256))).toBe('Name too long')
  })

  it('keeps the valid names of a saved list, each once, up to the cap', () => {
    expect(resolveFindExcludes(['a', 'a', 'b/c', 3, 'd'])).toEqual(['a', 'd'])
    expect(resolveFindExcludes([])).toEqual([])
    const many = Array.from(
      { length: FIND_EXCLUDES_MAX + 5 },
      (_, i) => `d${i}`,
    )
    expect(resolveFindExcludes(many)).toHaveLength(FIND_EXCLUDES_MAX)
    expect(resolveFindExcludes(null)).toBe(FIND_EXCLUDES_DEFAULT)
  })
})

describe('editor settings', () => {
  beforeEach(() => localStorage.clear())

  it('keeps a saved size only when it is one offered', () => {
    expect(resolveEditorFontSize(16)).toBe(16)
    expect(resolveEditorFontSize(40)).toBe(13)
    expect(resolveEditorFontSize('14')).toBe(13)
    expect(resolveEditorTabSize(2)).toBe(2)
    expect(resolveEditorTabSize(3)).toBe(4)
    expect(resolveEditorTabSize(undefined)).toBe(4)
  })

  it('reads a saved config, and repairs a broken one', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({
        editorFontSize: 18,
        editorTabSize: 8,
        editorWrap: true,
        editorVim: true,
      }),
    )
    const { result, unmount } = renderHook(() => useSettings())
    expect(result.current.settings).toMatchObject({
      editorFontSize: 18,
      editorTabSize: 8,
      editorWrap: true,
      editorVim: true,
    })
    unmount()
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({
        editorFontSize: 99,
        editorTabSize: 'x',
        editorWrap: 'yes',
        editorVim: 1,
      }),
    )
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings).toMatchObject({
      editorFontSize: 13,
      editorTabSize: 4,
      editorWrap: false,
      editorVim: false,
    })
  })
})

describe('markdown edit layout', () => {
  beforeEach(() => localStorage.clear())

  it('is split unless a saved layout is one of the three', () => {
    expect(resolveMarkdownEditLayout('source')).toBe('source')
    expect(resolveMarkdownEditLayout('preview')).toBe('preview')
    expect(resolveMarkdownEditLayout('split')).toBe('split')
    expect(resolveMarkdownEditLayout('wide')).toBe('split')
    expect(resolveMarkdownEditLayout(undefined)).toBe('split')
    const { result, unmount } = renderHook(() => useSettings())
    expect(result.current.settings.markdownEditLayout).toBe('split')
    act(() => result.current.updateSetting('markdownEditLayout', 'preview'))
    unmount()
    const again = renderHook(() => useSettings())
    expect(again.result.current.settings.markdownEditLayout).toBe('preview')
  })
})

describe('task history lines', () => {
  beforeEach(() => localStorage.clear())

  it('keeps a saved count only when it is a whole number in range', () => {
    expect(TASK_HISTORY_LINES_DEFAULT).toBe(400)
    expect(resolveTaskHistoryLines(1000)).toBe(1000)
    expect(resolveTaskHistoryLines(TASK_HISTORY_LINES_MIN)).toBe(
      TASK_HISTORY_LINES_MIN,
    )
    expect(resolveTaskHistoryLines(TASK_HISTORY_LINES_MAX)).toBe(
      TASK_HISTORY_LINES_MAX,
    )
    expect(resolveTaskHistoryLines(TASK_HISTORY_LINES_MIN - 1)).toBe(400)
    expect(resolveTaskHistoryLines(TASK_HISTORY_LINES_MAX + 1)).toBe(400)
    expect(resolveTaskHistoryLines(250.5)).toBe(400)
    expect(resolveTaskHistoryLines('1000')).toBe(400)
    expect(resolveTaskHistoryLines(undefined)).toBe(400)
    expect(resolveTaskHistoryLines(Number.NaN)).toBe(400)
  })

  it('defaults in the snapshot, reads a saved value, repairs a bad one', () => {
    const first = renderHook(() => useSettings())
    expect(first.result.current.settings.taskHistoryLines).toBe(400)
    first.unmount()
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ taskHistoryLines: 2000 }),
    )
    const saved = renderHook(() => useSettings())
    expect(saved.result.current.settings.taskHistoryLines).toBe(2000)
    saved.unmount()
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ taskHistoryLines: 7 }),
    )
    const bad = renderHook(() => useSettings())
    expect(bad.result.current.settings.taskHistoryLines).toBe(400)
  })

  it('updates and persists the count', () => {
    const { result } = renderHook(() => useSettings())
    act(() => result.current.updateSetting('taskHistoryLines', 200))
    expect(result.current.settings.taskHistoryLines).toBe(200)
    expect(
      JSON.parse(localStorage.getItem('termote-settings') ?? '{}')
        .taskHistoryLines,
    ).toBe(200)
  })
})

describe('resolveSeenVersion', () => {
  it('keeps a whole number from 0', () => {
    expect(resolveSeenVersion(0)).toBe(0)
    expect(resolveSeenVersion(3)).toBe(3)
  })

  it('reads anything else as 0', () => {
    expect(resolveSeenVersion(-1)).toBe(0)
    expect(resolveSeenVersion(1.5)).toBe(0)
    expect(resolveSeenVersion(null)).toBe(0)
  })
})

describe('another tab', () => {
  it('shows settings another tab saved', () => {
    const { result } = renderHook(() => useSettings())
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ editorVim: true }),
    )
    act(() => {
      window.dispatchEvent(
        new StorageEvent('storage', { key: 'termote-settings' }),
      )
    })
    expect(result.current.settings.editorVim).toBe(true)
    // Another key's change is not one to read
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ editorVim: false }),
    )
    act(() => {
      window.dispatchEvent(new StorageEvent('storage', { key: 'other' }))
    })
    expect(result.current.settings.editorVim).toBe(true)
    act(() => {
      window.dispatchEvent(new StorageEvent('storage', { key: null }))
    })
    expect(result.current.settings.editorVim).toBe(false)
  })

  it('reads a stored value that is not an object as the defaults', () => {
    localStorage.setItem('termote-settings', '[1]')
    const { result } = renderHook(() => useSettings())
    expect(result.current.settings.editorFontSize).toBe(13)
  })
})

describe('resolveNotifyDone', () => {
  it('keeps a known mode, anything else is always', () => {
    expect(resolveNotifyDone('off')).toBe('off')
    expect(resolveNotifyDone('long')).toBe('long')
    expect(resolveNotifyDone('always')).toBe('always')
    expect(resolveNotifyDone('LONG')).toBe('always')
    expect(resolveNotifyDone(undefined)).toBe('always')
  })
})

describe('fitPaneToDevice default', () => {
  const realMatchMedia = window.matchMedia
  // A mouse or trackpad (a desktop), or a touch screen
  const pointer = (fine: boolean) => {
    window.matchMedia = ((query: string) => ({
      ...realMatchMedia(query),
      matches: fine && query === '(pointer: fine)',
    })) as typeof window.matchMedia
  }
  // Each case stores its own JSON: the snapshot is cached by it
  const read = (saved: Record<string, unknown>) => {
    localStorage.setItem('termote-settings', JSON.stringify(saved))
    return renderHook(() => useSettings()).result.current
  }

  afterEach(() => {
    window.matchMedia = realMatchMedia
    localStorage.clear()
  })

  it('is on with a mouse or trackpad, off on a touch screen', () => {
    pointer(true)
    expect(read({ pollInterval: 10 }).settings.fitPaneToDevice).toBe(true)
    pointer(false)
    expect(read({ pollInterval: 15 }).settings.fitPaneToDevice).toBe(false)
  })

  it('keeps a choice saved on this device', () => {
    pointer(true)
    expect(read({ fitPaneToDevice: false }).settings.fitPaneToDevice).toBe(
      false,
    )
    pointer(false)
    expect(read({ fitPaneToDevice: true }).settings.fitPaneToDevice).toBe(true)
  })

  it('keeps an on saved under the old key, and drops that key', () => {
    pointer(false)
    const { settings, updateSetting } = read({ driveTerminalSize: true })
    expect(settings.fitPaneToDevice).toBe(true)
    act(() => updateSetting('pollInterval', 30))
    const saved = JSON.parse(localStorage.getItem('termote-settings')!)
    expect(saved.fitPaneToDevice).toBe(true)
    expect(saved).not.toHaveProperty('driveTerminalSize')
  })

  it('reads an off saved under the old key as the device default', () => {
    pointer(true)
    expect(
      read({ driveTerminalSize: false, pollInterval: 60 }).settings
        .fitPaneToDevice,
    ).toBe(true)
    pointer(false)
    expect(
      read({ driveTerminalSize: false, pollInterval: 120 }).settings
        .fitPaneToDevice,
    ).toBe(false)
  })

  it('reads the device default from a storage that cannot be parsed', () => {
    pointer(true)
    localStorage.setItem('termote-settings', '{broken')
    expect(
      renderHook(() => useSettings()).result.current.settings.fitPaneToDevice,
    ).toBe(true)
  })
})
