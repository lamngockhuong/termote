import { afterEach, describe, expect, it, vi } from 'vitest'
import { buildSessions } from '../hooks/use-local-sessions'
import type { MuxPane, MuxSnapshot, MuxTab } from '../hooks/use-mux-api'
import {
  AUTO_NAME_MAX,
  autoTabName,
  shortenAutoName,
  tabName,
} from './tab-auto-name'
import cases from './tab-auto-name-cases.json'

const pane = (
  title: string,
  agent = 'claude',
  more: Partial<MuxPane> = {},
): MuxPane => ({
  id: '%1',
  active: true,
  title,
  agent: { name: agent, status: 'idle' },
  ...more,
})

const tab = (panes: MuxPane[], autoNamed = true): MuxTab => ({
  id: '$0:1',
  name: 'claude',
  active: true,
  autoNamed,
  panes,
})

const named = (title: string, agent = 'claude', more: Partial<MuxPane> = {}) =>
  autoTabName(tab([pane(title, agent, more)]))

describe('autoTabName', () => {
  // The same cases hold the service worker's copy (notify-sw.test.ts) and the
  // desktop app's (desktop/internal/core/tab_name_test.go): change them here.
  it.each(cases)('shared case: $name', ({ tab: shared, want }) => {
    expect(autoTabName(shared as unknown as MuxTab) ?? '').toBe(want)
  })

  it("names a tab after Claude Code's topic, without its spinner", () => {
    expect(named('✳ Fix the login bug')).toBe('Fix the login bug')
    expect(named('⠐ Fix the login bug')).toBe('Fix the login bug')
    expect(named('Fix   the\tlogin bug')).toBe('Fix the login bug')
  })

  it('takes a title in any script, one word too', () => {
    expect(named('✳ 修复登录错误')).toBe('修复登录错误')
    expect(named('Sửa lỗi đăng nhập')).toBe('Sửa lỗi đăng nhập')
  })

  it("keeps a tab's own name while it was given one, or the server says nothing", () => {
    expect(autoTabName(tab([pane('Fix the login bug')], false))).toBeUndefined()
    const old = tab([pane('Fix the login bug')])
    delete old.autoNamed
    expect(autoTabName(old)).toBeUndefined()
  })

  it.each([
    ['empty', ''],
    ['a spinner only', '✳ '],
    ["Claude Code's idle title", '✳ Claude Code'],
    ['the idle title in another case', 'claude code'],
    ["the agent's command", 'claude'],
    ['a command line', 'claude --resume abc'],
    ['a hostname', 'B121346-LT'],
    ['a lowercase host', 'devbox.local'],
    ['a lone word', 'Refactoring'],
    ['an absolute path', '/home/me/proj'],
    ['a home path', '~/proj'],
    ['home', '~'],
    ['a relative path', './src/app.ts'],
    ['a parent path', '../x y'],
    ['a Windows path', 'C:\\Users\\me'],
    ["a shell's title", 'me@box: ~/proj x'],
  ])('never names a tab after %s', (_, title) => {
    expect(named(title)).toBeUndefined()
  })

  it("never names a tab after the pane's folder", () => {
    const more = { process: { name: 'claude', cwd: '/home/me/acme api/' } }
    expect(named('acme api', 'claude', more)).toBeUndefined()
    expect(named('Acme  API', 'claude', more)).toBeUndefined()
    expect(named('acme api docs', 'claude', more)).toBe('acme api docs')
  })

  it("takes Codex's thread, not the folder after it", () => {
    expect(named('Add a retry to the upload | acme', 'codex')).toBe(
      'Add a retry to the upload',
    )
    expect(named('⠋ Add a retry | acme', 'codex')).toBe('Add a retry')
    expect(named('acme', 'codex')).toBeUndefined()
    expect(named('Codex', 'codex')).toBeUndefined()
  })

  it('ignores agents whose title states a status, and panes without one', () => {
    expect(named('Fix the login bug', 'opencode')).toBeUndefined()
    expect(
      autoTabName(
        tab([{ id: '%1', active: true, title: 'Fix the login bug' }]),
      ),
    ).toBeUndefined()
  })

  it("prefers the active pane's title, then the others in order", () => {
    const a = pane('Write the docs', 'claude', { id: '%1', active: false })
    const b = pane('Fix the login bug', 'claude', { id: '%2', active: true })
    expect(autoTabName(tab([a, b]))).toBe('Fix the login bug')
    const idle = pane('✳ Claude Code', 'claude', { id: '%2', active: true })
    expect(autoTabName(tab([a, idle]))).toBe('Write the docs')
  })

  it('shortens a long title', () => {
    const name = named(
      'Investigate why the upload retries forever on slow links',
    )
    expect(name).toBe('Investigate why the upload…')
  })
})

describe('shortenAutoName', () => {
  it('keeps a name that fits', () => {
    const fits = 'x'.repeat(AUTO_NAME_MAX)
    expect(shortenAutoName(fits)).toBe(fits)
  })

  it('cuts at a space past the middle, else mid-word', () => {
    expect(shortenAutoName('Investigate why the upload retries forever')).toBe(
      'Investigate why the upload…',
    )
    expect(shortenAutoName(`ab ${'c'.repeat(40)}`)).toBe(
      `ab ${'c'.repeat(AUTO_NAME_MAX - 4)}…`,
    )
  })

  it('counts graphemes, so CJK and emoji are never split', () => {
    const cjk = '修'.repeat(40)
    expect(shortenAutoName(cjk)).toBe(`${'修'.repeat(AUTO_NAME_MAX - 1)}…`)
    const family = '👨‍👩‍👧'
    const out = shortenAutoName(family.repeat(40))
    expect(out).toBe(`${family.repeat(AUTO_NAME_MAX - 1)}…`)
  })

  describe('without Intl.Segmenter', () => {
    afterEach(() => vi.unstubAllGlobals())

    it('counts code points, so CJK and a lone emoji are still never split', () => {
      vi.stubGlobal('Intl', { ...Intl, Segmenter: undefined })
      expect(typeof Intl.Segmenter).toBe('undefined')
      expect(shortenAutoName('修'.repeat(40))).toBe(
        `${'修'.repeat(AUTO_NAME_MAX - 1)}…`,
      )
      expect(shortenAutoName('😀'.repeat(40))).toBe(
        `${'😀'.repeat(AUTO_NAME_MAX - 1)}…`,
      )
      expect(shortenAutoName('short')).toBe('short')
    })
  })
})

describe('tabName', () => {
  it("shows the agent's title while there is one, else the name", () => {
    expect(tabName({ name: 'claude', autoName: 'Fix it now' })).toBe(
      'Fix it now',
    )
    expect(tabName({ name: 'claude' })).toBe('claude')
  })
})

describe('buildSessions', () => {
  it("gives an unnamed agent tab its title and keeps the backend's name", () => {
    const snap = {
      groups: [
        {
          id: 'main',
          name: 'main',
          tabs: [
            tab([pane('✳ Fix the login bug')]),
            {
              ...tab([pane('✳ Fix the login bug')], false),
              id: '$0:2',
              name: 'api',
            },
          ],
        },
      ],
    } as unknown as MuxSnapshot
    const [auto, kept] = buildSessions(snap, {}, (k) => k).sessions
    expect(auto.name).toBe('claude')
    expect(auto.autoName).toBe('Fix the login bug')
    expect(kept.name).toBe('api')
    expect(kept).not.toHaveProperty('autoName')
  })
})
