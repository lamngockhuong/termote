import PATTERNS from './definition-patterns.json'
import type { LanguageId } from './highlight-langs'
import { isApplePlatform } from './platform'

// What Go to definition knows of each language it works in: the Lezer nodes
// that name something, the nodes that open a scope, the files a search
// reads and the pattern of a declaration's line. No React.

export type DefLang = 'go' | 'js' | 'python'

// The languages a file of highlight-langs.ts is read as, or null for the
// ones Go to definition does not know
export function defLangOf(id: LanguageId | undefined): DefLang | null {
  switch (id) {
    case 'go':
      return 'go'
    case 'javascript':
    case 'jsx':
    case 'typescript':
    case 'tsx':
      return 'js'
    case 'python':
      return 'python'
    default:
      return null
  }
}

// The key held for a click that goes to a definition: Ctrl on most
// systems, Cmd on Apple's (Ctrl+click is a right click there)
export const definitionModifier = (e: {
  ctrlKey: boolean
  metaKey: boolean
}) => (isApplePlatform() ? e.metaKey : e.ctrlKey)

// Where a click on a name opens its definition: in the tab shown
// (Ctrl/Cmd+click), in a new tab (Ctrl/Cmd+Shift+click, a middle click), or
// nowhere (any other click, Alt held: the editor's own)
export type DefinitionClick = 'here' | 'newTab'

export function definitionClick(e: {
  button: number
  ctrlKey: boolean
  metaKey: boolean
  shiftKey: boolean
  altKey: boolean
}): DefinitionClick | null {
  if (e.altKey) return null
  if (e.button === 1) return 'newTab'
  if (e.button !== 0 || !definitionModifier(e)) return null
  return e.shiftKey ? 'newTab' : 'here'
}

// The files a search for a declaration reads (files/search globs, matched
// against the base name)
export const DEF_FILES: Record<DefLang, string[]> = {
  go: ['*.go'],
  js: ['*.ts', '*.tsx', '*.mts', '*.cts', '*.js', '*.jsx', '*.mjs', '*.cjs'],
  python: ['*.py', '*.pyi'],
}

// The nodes a name can be (where a click can start)
export const IDENT_NODES: Record<DefLang, ReadonlySet<string>> = {
  go: new Set(['DefName', 'VariableName', 'TypeName', 'FieldName']),
  js: new Set([
    'VariableName',
    'VariableDefinition',
    'TypeName',
    'TypeDefinition',
    'PropertyName',
    'PropertyDefinition',
    'JSXIdentifier',
  ]),
  python: new Set(['VariableName', 'PropertyName']),
}

// The nodes whose names are seen only inside them
export const SCOPE_NODES: Record<DefLang, ReadonlySet<string>> = {
  go: new Set([
    'SourceFile',
    'FunctionDecl',
    'MethodDecl',
    'FunctionLiteral',
    'FuncLiteral',
    'Block',
    'ForStatement',
    'IfStatement',
    'SwitchStatement',
    'TypeSwitchStatement',
    'SelectStatement',
    'CaseClause',
    'CommClause',
  ]),
  js: new Set([
    'Script',
    'FunctionDeclaration',
    'FunctionExpression',
    'ArrowFunction',
    'MethodDeclaration',
    'ClassBody',
    'Block',
    'ForStatement',
    'CatchClause',
  ]),
  python: new Set([
    'Script',
    'FunctionDefinition',
    'ClassDefinition',
    'LambdaExpression',
    'ArrayComprehensionExpression',
    'DictionaryComprehensionExpression',
    'SetComprehensionExpression',
    'ComprehensionExpression',
  ]),
}

// A files/search query is at most this many bytes (findMaxQuery)
export const SEARCH_MAX_QUERY = 256

const TEMPLATES = PATTERNS as Record<DefLang, string>

// name as a literal of a pattern: only an identifier's characters reach
// here, and of those only $ means something to RE2
export function escapeName(name: string): string {
  return name.replace(/\$/g, '\\$')
}

// The characters a name is made of, in the three languages
export const NAME = /^[\p{L}\p{N}_$]+$/u

// The files/search pattern (RE2, multi-line) of a line that declares name
// in lang. A name too long for the pattern to fit a query is searched as a
// word alone: such names are rare, and each match is checked anyway.
export function declarationPattern(lang: DefLang, name: string): string {
  const literal = escapeName(name)
  const pat = TEMPLATES[lang].split('{N}').join(literal)
  if (new TextEncoder().encode(pat).length <= SEARCH_MAX_QUERY) return pat
  return `(?:^|[^\\pL\\pN_$])${literal}(?:[^\\pL\\pN_$]|$)`
}

// A character of a name, in the three languages
const NAME_CHAR = /[\p{L}\p{N}_$]/u

// The name around col in line ([from, to), touching it on either side), or
// null where there is none
export function nameAround(line: string, col: number): [number, number] | null {
  let from = col
  let to = col
  while (from > 0 && NAME_CHAR.test(line[from - 1])) from--
  while (to < line.length && NAME_CHAR.test(line[to])) to++
  return to > from ? [from, to] : null
}
