// Shiki's theme for the files and code blocks shown while a colour theme is
// chosen: the variables that theme sets (themes/apply-theme.ts) instead of
// colours, so the tokens stay right when the theme changes. The roles are the
// editor's (cm-theme.ts) and the scopes those of GitHub's themes, which show
// without one.
import type { ThemeRegistration } from 'shiki/core'
import { codeVariable } from '../themes/apply-theme'
import type { CodePalette } from '../themes/derive-theme'

export const CODE_THEME = 'termote'

const rule = (role: keyof CodePalette, scope: string[]) => ({
  scope,
  settings: { foreground: `var(${codeVariable(role)})` },
})
const PLAIN = { foreground: 'var(--tm-fg)' }

export const codeTheme: ThemeRegistration = {
  name: CODE_THEME,
  type: 'dark',
  colors: {
    'editor.foreground': 'var(--tm-fg)',
    'editor.background': 'var(--tm-bg)',
  },
  tokenColors: [
    rule('comment', [
      'comment',
      'punctuation.definition.comment',
      'string.comment',
    ]),
    rule('constant', [
      'constant',
      'entity.name.constant',
      'variable.other.constant',
      'variable.other.enummember',
      'variable.language',
      'support',
      'meta.property-name',
      'meta.module-reference',
      'markup.inline.raw',
      'meta.diff.header',
      'meta.separator',
      'meta.output',
    ]),
    rule('fn', ['entity', 'entity.name', 'meta.diff.range']),
    rule('type', [
      'variable',
      'entity.name.type',
      'entity.name.class',
      'entity.name.namespace',
      'entity.other.inherited-class',
      'support.type',
      'support.class',
      'markup.changed',
      'punctuation.definition.changed',
      'punctuation.definition.list.begin.markdown',
    ]),
    {
      scope: [
        'variable.parameter.function',
        'variable.other',
        'storage.modifier.package',
        'storage.modifier.import',
        'storage.type.java',
      ],
      settings: PLAIN,
    },
    rule('constant', [
      'variable.other.constant',
      'variable.other.enummember',
      'support.type.property-name',
      'entity.other.attribute-name',
    ]),
    rule('tag', ['entity.name.tag', 'markup.quote']),
    rule('keyword', ['keyword', 'storage', 'storage.type']),
    rule('string', [
      'string',
      'punctuation.definition.string',
      'string punctuation.section.embedded source',
      'constant.other.reference.link',
      'string.other.link',
    ]),
    rule('constant', ['string variable']),
    rule('invalid', ['invalid', 'message.error']),
    rule('deleted', [
      'markup.deleted',
      'meta.diff.header.from-file',
      'punctuation.definition.deleted',
    ]),
    rule('inserted', [
      'markup.inserted',
      'meta.diff.header.to-file',
      'punctuation.definition.inserted',
    ]),
    {
      scope: ['markup.heading', 'markup.heading entity.name'],
      settings: {
        foreground: `var(${codeVariable('constant')})`,
        fontStyle: 'bold',
      },
    },
    { scope: ['markup.bold'], settings: { ...PLAIN, fontStyle: 'bold' } },
    { scope: ['markup.italic'], settings: { ...PLAIN, fontStyle: 'italic' } },
    { scope: ['markup.underline'], settings: { fontStyle: 'underline' } },
  ],
}
