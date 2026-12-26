import { describe, expect, it } from 'vitest'
import { THEME_VARIABLES } from '../themes/apply-theme'
import { CODE_THEME, codeTheme } from './code-theme'
import type { LanguageId } from './highlight-langs'
import { tokenize } from './highlight-worker'

const v = (role: string) => `var(--tm-code-${role})`
// Each token's text with the variable that colours it
async function colors(text: string, lang: LanguageId) {
  // A grammar's first line compiles its rules
  await tokenize(text, lang, CODE_THEME)
  const lines = await tokenize(text, lang, CODE_THEME)
  return new Map(lines.flat().map(([t, color]) => [t.trim(), color]))
}

describe('code in a colour theme', () => {
  it('uses only variables a theme sets', () => {
    const used = JSON.stringify(codeTheme).match(/var\([^)]*\)/g)!
    const known = THEME_VARIABLES.map((n) => `var(${n})`)
    for (const name of used) expect(known).toContain(name)
    // Every role shows somewhere
    for (const name of known.filter((n) => n.includes('-code-')))
      expect(used).toContain(name)
  })

  it('colours a program by role, whatever the mode', async () => {
    const found = await colors(
      `const a = "text" // note\nfunction go() { return 1 }`,
      'typescript',
    )
    expect(found.get('const')).toBe(v('keyword'))
    expect(found.get('"text"')).toBe(v('string'))
    expect(found.get('// note')).toBe(v('comment'))
    expect(found.get('go')).toBe(v('fn'))
    expect(found.get('1')).toBe(v('constant'))
    for (const color of found.values()) expect(color).toMatch(/^var\(--tm-/)
  })

  it('tells tags and the lines of a diff apart', async () => {
    const page = await colors('<div class="x">hi</div>', 'html')
    expect(page.get('div')).toBe(v('tag'))
    const diff = await colors('-old\n+new\n', 'diff')
    expect(diff.get('old') ?? diff.get('-old')).toBe(v('deleted'))
    expect(diff.get('new') ?? diff.get('+new')).toBe(v('inserted'))
  })
})
