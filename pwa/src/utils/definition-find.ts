import { Language } from '@codemirror/language'
import {
  type FileContent,
  type FilesTarget,
  fetchFileContent,
  type SearchFile,
  type SearchResponse,
  searchFiles,
} from '../hooks/use-mux-api'
import { loadLanguage } from './cm-languages'
import {
  DEF_FILES,
  type DefLang,
  declarationPattern,
  defLangOf,
  NAME,
  nameAround,
  SEARCH_MAX_QUERY,
} from './definition-langs'
import {
  type DefSite,
  declarations,
  type Ident,
  identAt,
  importOf,
  resolveLocal,
  type Tree,
} from './definition-local'
import { HIGHLIGHT_MAX_BYTES } from './highlight'
import { languageFor } from './highlight-langs'

// Go to definition: the declarations a name at a place of a file means,
// found in the file itself, else among the files a files/search finds,
// each of the first of those parsed again to keep its real declarations.
// Every read goes through the files routes: no path the server does not
// check, nothing run on the host. No React.

// Files read and parsed to check their matches, the most likely first;
// the matches of the others are kept, marked as not checked
export const DEF_VERIFY_FILES = 10
// Places returned at most
export const DEF_MAX_RESULTS = 50

// A declaration: line 1-based, col 0-based (UTF-16), the line's text to
// show. verified: read in its file's tree; else a line the search pattern
// matched, not checked.
export interface DefLocation {
  path: string
  line: number
  col: number
  text: string
  verified: boolean
}

export type DefResult =
  // No name at the place (a keyword, a string, a comment, a language Go to
  // definition does not know)
  | { kind: 'none' }
  | {
      kind: 'found'
      name: string
      locations: DefLocation[]
      // The search stopped early (too many lines, or files it could not
      // finish): a declaration may be missing
      partial?: boolean
    }

export interface DefRequest {
  target: FilesTarget
  // The root the client saw (files/search answers 409 once it moved)
  root?: string
  path: string
  text: string
  // The offset clicked, in text
  pos: number
  // Folder names never searched (the user's Find setting)
  exclude: string[]
  signal?: AbortSignal
}

// The network, replaced in tests
export interface DefDeps {
  search: typeof searchFiles
  read: typeof fetchFileContent
}

const DEPS: DefDeps = { search: searchFiles, read: fetchFileContent }

// A file's tree, or null when it is not one of the three languages, is
// larger than a highlighted file (a parse would hold the page up), or its
// parser failed to load
export async function parseCode(
  path: string,
  text: string,
): Promise<{ tree: Tree; lang: DefLang } | null> {
  const id = languageFor(path)
  const lang = defLangOf(id)
  if (!lang || text.length > HIGHLIGHT_MAX_BYTES) return null
  const support = await loadLanguage(id)
  if (!(support instanceof Language)) return null
  return { tree: support.parser.parse(text), lang }
}

// Line (1-based) and column (0-based) of an offset of text
export function lineCol(text: string, offset: number) {
  let line = 1
  let start = 0
  for (let i = text.indexOf('\n'); i >= 0 && i < offset; ) {
    line++
    start = i + 1
    i = text.indexOf('\n', start)
  }
  return { line, col: offset - start, start }
}

// The line an offset is on, as shown in a list
function lineTextAt(text: string, start: number) {
  return text.slice(start).split('\n', 1)[0].trim().slice(0, 200)
}

function siteLocation(
  path: string,
  text: string,
  site: { from: number },
): DefLocation {
  const { line, col, start } = lineCol(text, site.from)
  return { path, line, col, text: lineTextAt(text, start), verified: true }
}

const dirOf = (path: string) => {
  const at = path.lastIndexOf('/')
  return at < 0 ? '' : path.slice(0, at)
}
const stripExt = (path: string) => {
  const slash = path.lastIndexOf('/')
  const dot = path.lastIndexOf('.')
  return dot > slash + 1 ? path.slice(0, dot) : path
}

// dir joined with a relative path, "." and ".." resolved; null when it
// leaves the root
export function joinRelative(dir: string, rel: string): string | null {
  const out = dir ? dir.split('/') : []
  for (const part of rel.split('/')) {
    if (part === '' || part === '.') continue
    if (part === '..') {
      if (!out.length) return null
      out.pop()
    } else out.push(part)
  }
  return out.join('/')
}

// The paths (without extension) an import names, from the file at path:
// the module itself, or its folder's index/__init__
function importedPaths(
  lang: DefLang,
  path: string,
  source: string,
): { exact: string[]; suffix?: string } | null {
  const dir = dirOf(path)
  if (lang === 'js') {
    if (!source.startsWith('.')) return null
    const base = joinRelative(dir, source)
    if (base === null) return null
    return { exact: [stripExt(base), base, `${base}/index`] }
  }
  if (lang === 'python') {
    // from ..a.b import x: one folder up per dot past the first
    const rest = source.replace(/^\.+/, '')
    const dots = source.length - rest.length
    const mod = rest.split('.').filter(Boolean).join('/')
    if (!dots) return { exact: [], suffix: mod }
    const full = joinRelative(dir, '../'.repeat(dots - 1) + mod)
    if (full === null) return null
    return { exact: [full, `${full}/__init__`] }
  }
  // Go: the import path's last folders are the package's folder here
  return { exact: [], suffix: source }
}

// A JavaScript line the declaration pattern takes, that starts a statement
// or an expression instead: return f(x), await f(), case F:
const JS_NOT_DECLARATION =
  /^\s*(?:return|await|case|throw|yield|else|typeof|new|delete|void|do|in|of|instanceof)\b/

// The files found, without the lines that cannot be a declaration, and
// without a file none is left of: they would take a file's turn to be read
function candidates(lang: DefLang, files: SearchFile[]): SearchFile[] {
  if (lang !== 'js') return files
  return files
    .map((f) => ({
      ...f,
      matches: f.matches.filter((m) => !JS_NOT_DECLARATION.test(m.text)),
    }))
    .filter((f) => f.matches.length)
}

// A test file of Go, JavaScript/TypeScript or Python, by its name
const TEST_FILE =
  /(?:_test\.go|\.(?:test|spec)\.[cm]?[jt]sx?|(?:^|\/)test_[^/]*\.py|_test\.py)$/
const isTest = (path: string) => TEST_FILE.test(path)

// How likely a file is to hold the declaration, lower first: the module
// the name was imported from, then the same folder (a Go package, a
// sibling module), then the rest
function rankOf(
  lang: DefLang,
  file: string,
  from: string,
  imported: { exact: string[]; suffix?: string } | null,
  qualified: boolean,
): number {
  const dir = dirOf(file)
  if (imported) {
    const bare = stripExt(file)
    if (imported.exact.includes(bare)) return 0
    const suffix = imported.suffix
    if (suffix !== undefined) {
      const of = lang === 'go' ? dir : bare.replace(/\/__init__$/, '')
      // a/b/c is in x/a/b/c, or ends there with fewer folders: x/b/c
      const parts = suffix.split('/')
      for (let n = parts.length; n > 0; n--) {
        const tail = parts.slice(-n).join('/')
        if (of === tail || of.endsWith(`/${tail}`)) return 0
      }
    }
  }
  // A Go name used without a package is its own package's
  if (dir === dirOf(from)) return lang === 'go' && !qualified ? 0 : 1
  return 2
}

// Where name is in a line of a search, at or after from, as a whole name
function nameIn(line: string, name: string, from: number) {
  const word = /[\p{L}\p{N}_$]/u
  for (let i = line.indexOf(name, from); i >= 0; ) {
    const before = i > 0 ? line[i - 1] : ''
    const after = line[i + name.length] ?? ''
    if (!word.test(before) && !word.test(after)) return i
    i = line.indexOf(name, i + 1)
  }
  return -1
}

function matchLocations(file: SearchFile, name: string): DefLocation[] {
  return file.matches.map((m) => {
    const start = m.ranges[0]?.[0] ?? 0
    const at = nameIn(m.text, name, start)
    return {
      path: file.path,
      line: m.line,
      col: m.col + (at < 0 ? start : at),
      text: m.text.trim().slice(0, 200),
      verified: false,
    }
  })
}

// What a declaration found elsewhere has to be: a member for obj.name, a
// name at a file's top for the rest
function wanted(member: boolean, name: string, lang: DefLang) {
  const seen = new Set<string>()
  return (s: DefSite) => {
    if (s.name !== name || s.kind === 'import') return false
    if (member) return s.member
    if (s.member || !s.topLevel) return false
    // Python: a name assigned again is declared where it was first
    if (lang === 'python') {
      if (seen.has(s.name)) return false
      seen.add(s.name)
    }
    return true
  }
}

// The declarations of what is at req.pos
export async function findDefinition(
  req: DefRequest,
  deps: DefDeps = DEPS,
): Promise<DefResult> {
  const parsed = await parseCode(req.path, req.text)
  if (!parsed) return unparsed(req, deps)
  const { tree, lang } = parsed
  const ident = identAt(tree, req.text, lang, req.pos)
  if (!ident || !NAME.test(ident.name)) return { kind: 'none' }
  const sites = declarations(tree, req.text, lang)
  const local = resolveLocal(tree, req.text, lang, ident, sites)
  const viaImport = local.find((s) => s.import)
  if (local.length && !viaImport) {
    const here = local.map((s) => siteLocation(req.path, req.text, s))
    // obj.name: a member of that name here may be another type's, so the
    // ones elsewhere follow those here (none when it is the one clicked)
    if (!ident.member || local.some((s) => s.from === ident.from))
      return { kind: 'found', name: ident.name, locations: here }
    const more = await findElsewhere(req, lang, ident, sites, undefined, deps)
    return {
      kind: 'found',
      name: ident.name,
      locations: [...here, ...more.locations].slice(0, DEF_MAX_RESULTS),
      ...partial(more),
    }
  }
  const more = await findElsewhere(req, lang, ident, sites, viaImport, deps)
  const found = more.locations
  // Nowhere else: the import line, which says where it comes from
  if (!found.length && viaImport)
    found.push(siteLocation(req.path, req.text, viaImport))
  return { kind: 'found', name: ident.name, locations: found, ...partial(more) }
}

// A file too large to parse: the word clicked is looked for everywhere,
// this file too, every place unchecked
async function unparsed(req: DefRequest, deps: DefDeps): Promise<DefResult> {
  const lang = defLangOf(languageFor(req.path))
  const start = req.text.lastIndexOf('\n', req.pos - 1) + 1
  let end = req.text.indexOf('\n', req.pos)
  if (end < 0) end = req.text.length
  const at = lang && nameAround(req.text.slice(start, end), req.pos - start)
  if (!lang || !at) return { kind: 'none' }
  const name = req.text.slice(start + at[0], start + at[1])
  if (!NAME.test(name) || /^\p{N}/u.test(name)) return { kind: 'none' }
  const member = req.text[start + at[0] - 1] === '.'
  const more = await findElsewhere(
    req,
    lang,
    { name, from: start + at[0], to: start + at[1], member },
    [],
    undefined,
    deps,
    true,
  )
  return { kind: 'found', name, locations: more.locations, ...partial(more) }
}

interface Found {
  locations: DefLocation[]
  partial: boolean
}

// partial set only when the search stopped early
const partial = (f: Found) => (f.partial ? { partial: true } : {})

// The search's answer was cut at its line limit, or left files unread
const cut = (res: SearchResponse) => res.truncated || res.incomplete

async function findElsewhere(
  req: DefRequest,
  lang: DefLang,
  ident: Ident,
  sites: DefSite[],
  viaImport: DefSite | undefined,
  deps: DefDeps,
  self = false,
): Promise<Found> {
  // obj.name where obj is an imported package or module: a name of it
  const qualifier =
    ident.qualifier !== undefined ? importOf(sites, ident.qualifier) : undefined
  const from = viaImport ?? qualifier
  const original = viaImport?.import?.original
  const name =
    original && original !== '*' && original !== 'default'
      ? original
      : ident.name
  const member = ident.member && !qualifier
  const imported = from?.import
    ? importedPaths(lang, req.path, from.import.source)
    : null
  // import x from './m': the default export of that module
  if (lang === 'js' && original === 'default' && imported) {
    const found = await defaultExport(req, imported.exact, deps)
    if (found.locations.length) return found
  }
  const q = declarationPattern(lang, name)
  if (new TextEncoder().encode(q).length > SEARCH_MAX_QUERY)
    return { locations: [], partial: false }
  const res: SearchResponse = await deps.search(
    req.target,
    {
      q,
      root: req.root,
      matchCase: true,
      wholeWord: false,
      regex: true,
      files: DEF_FILES[lang],
      skip: [],
      exclude: req.exclude,
    },
    req.signal,
  )
  // A test's declarations come after the rest, unless the file is a test
  const tests = !isTest(req.path)
  const ranked = candidates(lang, res.files)
    .filter((f) => self || f.path !== req.path)
    .map((f) => ({
      file: f,
      rank: rankOf(lang, f.path, req.path, imported, !!qualifier),
      test: tests && isTest(f.path) ? 1 : 0,
    }))
    .sort(
      (a, b) =>
        a.rank - b.rank ||
        a.test - b.test ||
        (a.file.path < b.file.path ? -1 : 1),
    )
  const checked = await Promise.all(
    ranked
      .slice(0, DEF_VERIFY_FILES)
      .map(({ file }) => verify(req, res.root, file, name, member, deps)),
  )
  const sure: DefLocation[] = []
  const unsure: DefLocation[] = []
  ranked.forEach(({ file }, i) => {
    const got = i < checked.length ? checked[i] : null
    if (got) sure.push(...got)
    else unsure.push(...matchLocations(file, name))
  })
  return {
    locations: [...sure, ...unsure].slice(0, DEF_MAX_RESULTS),
    partial: cut(res),
  }
}

// Where the module imported as one of paths (without their extension)
// exports its default, found with one search of the files of those names
async function defaultExport(
  req: DefRequest,
  paths: string[],
  deps: DefDeps,
): Promise<Found> {
  const bases = new Set(paths.map((p) => p.slice(p.lastIndexOf('/') + 1)))
  const res = await deps.search(
    req.target,
    {
      q: String.raw`(?m)^\s*export\s+default\b`,
      root: req.root,
      matchCase: true,
      wholeWord: false,
      regex: true,
      files: [...bases].flatMap((b) => [
        `${b}.ts`,
        `${b}.tsx`,
        `${b}.js`,
        `${b}.jsx`,
        `${b}.mjs`,
        `${b}.cjs`,
      ]),
      skip: [],
      exclude: req.exclude,
    },
    req.signal,
  )
  const want = new Set(paths)
  return {
    locations: res.files
      .filter((f) => want.has(stripExt(f.path)))
      .flatMap((f) => matchLocations(f, 'default'))
      .map((l) => ({ ...l, verified: true })),
    partial: cut(res),
  }
}

// The declarations of name in a file the search found, read and parsed;
// null when it could not be (too large, not text, a read that failed):
// its matches are kept unchecked
async function verify(
  req: DefRequest,
  root: string,
  file: SearchFile,
  name: string,
  member: boolean,
  deps: DefDeps,
): Promise<DefLocation[] | null> {
  let content: FileContent
  try {
    content = await deps.read(req.target, file.path, {
      root,
      signal: req.signal,
    })
  } catch (err) {
    if (req.signal?.aborted) throw err
    return null
  }
  if (!('text' in content) || content.text.length > HIGHLIGHT_MAX_BYTES)
    return null
  const parsed = await parseCode(file.path, content.text)
  if (!parsed) return null
  const keep = wanted(member, name, parsed.lang)
  return declarations(parsed.tree, content.text, parsed.lang)
    .filter(keep)
    .map((s) => siteLocation(file.path, content.text, s))
}
