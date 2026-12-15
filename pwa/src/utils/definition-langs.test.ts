import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  DEF_FILES,
  declarationPattern,
  definitionClick,
  definitionModifier,
  defLangOf,
  escapeName,
  NAME,
  SEARCH_MAX_QUERY,
} from './definition-langs'
import PATTERNS from './definition-patterns.json'

describe('defLangOf', () => {
  it('reads Go, the JavaScript family and Python, nothing else', () => {
    expect(defLangOf('go')).toBe('go')
    for (const id of ['javascript', 'jsx', 'typescript', 'tsx'] as const)
      expect(defLangOf(id)).toBe('js')
    expect(defLangOf('python')).toBe('python')
    expect(defLangOf('rust')).toBeNull()
    expect(defLangOf(undefined)).toBeNull()
  })

  it('searches only files of the language', () => {
    expect(DEF_FILES.go).toEqual(['*.go'])
    expect(DEF_FILES.python).toContain('*.py')
    expect(DEF_FILES.js).toEqual(
      expect.arrayContaining(['*.ts', '*.tsx', '*.js']),
    )
  })
})

describe('declarationPattern', () => {
  it('puts the name in every place of the template', () => {
    const pat = declarationPattern('go', 'Foo')
    expect(pat).toBe(PATTERNS.go.split('{N}').join('Foo'))
    expect(pat).not.toContain('{N}')
  })

  it('escapes $ (the only identifier character RE2 reads)', () => {
    expect(escapeName('$el$')).toBe('\\$el\\$')
    expect(declarationPattern('js', '$x')).toContain('\\$x')
  })

  it('fits a query, else searches the name as a word', () => {
    for (const lang of ['go', 'js', 'python'] as const) {
      for (let n = 1; n <= 200; n++) {
        const pat = declarationPattern(lang, 'a'.repeat(n))
        if (new TextEncoder().encode(pat).length > SEARCH_MAX_QUERY)
          expect(n).toBeGreaterThan(200 - 30)
      }
      const long = declarationPattern(lang, 'b'.repeat(120))
      expect(long).toBe(
        `(?:^|[^\\pL\\pN_$])${'b'.repeat(120)}(?:[^\\pL\\pN_$]|$)`,
      )
    }
  })

  it('takes letters, digits, _ and $ as a name', () => {
    expect(NAME.test('café_1$')).toBe(true)
    expect(NAME.test('a.b')).toBe(false)
    expect(NAME.test('')).toBe(false)
  })
})

describe('definitionModifier', () => {
  afterEach(() => vi.restoreAllMocks())

  it('is Ctrl off Apple platforms and Cmd on them', () => {
    const ctrl = { ctrlKey: true, metaKey: false }
    const cmd = { ctrlKey: false, metaKey: true }
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Linux x86_64')
    expect(definitionModifier(ctrl)).toBe(true)
    expect(definitionModifier(cmd)).toBe(false)
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
    expect(definitionModifier(ctrl)).toBe(false)
    expect(definitionModifier(cmd)).toBe(true)
  })
})

describe('definitionClick', () => {
  afterEach(() => vi.restoreAllMocks())
  const click = (over: Partial<Parameters<typeof definitionClick>[0]>) => ({
    button: 0,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    altKey: false,
    ...over,
  })

  it('opens in the tab shown with Ctrl, in a new tab with Ctrl+Shift', () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Win32')
    expect(definitionClick(click({ ctrlKey: true }))).toBe('here')
    expect(definitionClick(click({ ctrlKey: true, shiftKey: true }))).toBe(
      'newTab',
    )
  })

  it('takes Cmd on Apple platforms, where Ctrl+click is a right click', () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
    expect(definitionClick(click({ metaKey: true }))).toBe('here')
    expect(definitionClick(click({ metaKey: true, shiftKey: true }))).toBe(
      'newTab',
    )
    expect(definitionClick(click({ ctrlKey: true }))).toBeNull()
  })

  it('opens a middle click in a new tab, whatever else is held but Alt', () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Linux x86_64')
    expect(definitionClick(click({ button: 1 }))).toBe('newTab')
    expect(definitionClick(click({ button: 1, ctrlKey: true }))).toBe('newTab')
    expect(definitionClick(click({ button: 1, altKey: true }))).toBeNull()
  })

  it('leaves every other click to the view or the editor', () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Linux x86_64')
    expect(definitionClick(click({}))).toBeNull()
    expect(definitionClick(click({ shiftKey: true }))).toBeNull()
    // Alt+click adds a cursor in the editor
    expect(definitionClick(click({ ctrlKey: true, altKey: true }))).toBeNull()
    expect(definitionClick(click({ button: 2, ctrlKey: true }))).toBeNull()
  })
})
