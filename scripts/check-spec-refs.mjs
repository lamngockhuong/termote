#!/usr/bin/env node
// Checks the code references of the feature specs (docs/features): each is
// a file of the repository, `path`, or a name it declares, `path#name`,
// never a line number, which goes stale with the next edit above it.
//
// A `#name` right after a reference (a comma between them) is a name of the
// same file. What counts as a name:
//
// - Go: a top-level declaration; a method or a field as `Type.name`.
// - TypeScript, JavaScript: a declaration at any depth, a member or a key,
//   or a component the file renders (`<Name`); a member may be `Type.name`.
// - Shell, PowerShell: a function or a variable set at the start of a line.
// - Markdown: a heading, as its GitHub anchor.
// - YAML, JSON, TOML: a key by its whole path, `jobs.build.steps`. A list is
//   cited by its own key: the keys of its items are no names, since they
//   repeat. Nor are those of an inline map (`{a: 1}`) in YAML or TOML, nor a
//   key with a dot in it, which would read as two.
//
// It reads declarations line by line, without a parser (but for JSON), and
// proves only that the name is still there: not that the sentence citing it
// is still true.
//
// Usage: node scripts/check-spec-refs.mjs [root]

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = process.argv[2] ?? fileURLToPath(new URL('..', import.meta.url))
const specs = 'docs/features'

const EXT = 'tsx?|go|sh|ps1|mjs|js|css|ya?ml|json|mdx?|html|toml|txt'
const LINE_REF = new RegExp(
  `^(?:[\\w./-]+\\.(?:${EXT}))?:\\d+(?:-\\d+)?$|^[\\w./-]+\\.(?:${EXT})#L\\d+`,
)
const NAME_REF = new RegExp(`^([\\w./-]+\\.(?:${EXT}))#([\\w$][\\w$.-]*)$`)
const FILE_REF = new RegExp(`^(?:[\\w.-]+/)+[\\w.-]+\\.(?:${EXT})$`)
const SAME_FILE = /^#([\w$][\w$.-]*)$/

// The code spans of a markdown text, paired as CommonMark does: runs of
// backticks of one length within a paragraph, fenced blocks left out.
function codeSpans(text) {
  const spans = []
  let fence = false
  let block = null
  let pos = 0
  const close = () => {
    if (block === null) return
    const runs = [...text.slice(block, pos).matchAll(/`+/g)].map((m) => ({
      at: block + m.index,
      len: m[0].length,
    }))
    for (let i = 0; i < runs.length; i++) {
      const j = runs.findIndex((r, k) => k > i && r.len === runs[i].len)
      if (j < 0) continue
      const start = runs[i].at
      const end = runs[j].at + runs[j].len
      const code = text.slice(start + runs[i].len, runs[j].at)
      spans.push({ start, end, code })
      i = j
    }
    block = null
  }
  for (const line of text.split(/(?<=\n)/)) {
    const s = line.trim()
    if (/^```[^`]*$/.test(s)) {
      close()
      fence = !fence
    } else if (fence || s === '') close()
    else block ??= pos
    pos += line.length
  }
  close()
  return spans
}

function goNames(text) {
  const names = new Set()
  let group = ''
  let type = ''
  const list = (s) => s.split(',').map((n) => n.trim())
  for (const line of text.split('\n')) {
    let m
    if ((m = /^func (?:\(\s*(?:\w+\s+)?\*?(\w+)[^)]*\)\s*)?(\w+)/.exec(line)))
      names.add(m[1] ? `${m[1]}.${m[2]}` : m[2])
    else if ((m = /^(type|const|var) \($/.exec(line))) group = m[1]
    else if (/^[)}]/.test(line)) group = type = ''
    else if ((m = /^type (\w+)/.exec(line))) {
      names.add(m[1])
      if (/(struct|interface) \{$/.test(line)) type = m[1]
    } else if ((m = /^(?:const|var) (\w+(?:, \w+)*)/.exec(line)))
      for (const n of list(m[1])) names.add(n)
    else if (type && (m = /^\t(\w+(?:, \w+)*)/.exec(line)))
      for (const n of list(m[1])) names.add(`${type}.${n}`)
    else if (group && (m = /^\t(\w+(?:, \w+)*)/.exec(line)))
      for (const n of list(m[1])) names.add(n)
  }
  return names
}

function tsNames(text) {
  const names = new Set()
  const code = text.replace(/^\s*(?:\/\/|\/?\*).*$/gm, '')
  const add = (re) => {
    for (const m of code.matchAll(re)) names.add(m[1])
  }
  // On one line: `as const` may end the line before a declaration.
  add(
    /\b(?:function\*?|const|let|var|class|interface|type|enum)[ \t]+([\w$]+)/g,
  )
  // const [a, b] = ..., const { a, b: c } = ...
  for (const m of code.matchAll(/\b(?:const|let|var)\s*[[{]([^=;]*)[\]}]/g))
    for (const n of m[1].matchAll(/[\w$]+/g)) names.add(n[0])
  // Members and keys, one to a line.
  add(
    /^\s*(?:(?:export|public|private|readonly|static|async)\s+)*['"]?([\w$][\w$.-]*)['"]?\??\s*[:(,]/gm,
  )
  add(/<([A-Z]\w*)/g)
  return names
}

function shellNames(text) {
  const names = new Set()
  for (const re of [
    /^(?:function\s+)?([\w-]+)\s*\(\)/gm,
    /^function\s+([\w-]+)/gim,
    /^(?:export\s+|readonly\s+)?(\w+)=/gm,
    /^\$(?:script:)?(\w+)\s*=/gim,
  ])
    for (const m of text.matchAll(re)) names.add(m[1])
  return names
}

function headingAnchors(text) {
  const names = new Set()
  let fence = false
  for (const line of text.split('\n')) {
    if (line.startsWith('```')) fence = !fence
    const m = fence ? null : /^#+ (.*)$/.exec(line)
    if (!m) continue
    const title = m[1]
      .trim()
      .replace(/\]\([^)]*\)|[`*[\]]/g, '')
      .toLowerCase()
    names.add(title.replace(/[^\p{L}\p{N}_\- ]/gu, '').replaceAll(' ', '-'))
  }
  return names
}

// The keys of a JSON file. tsconfig.json and the like allow comments and a
// comma at the end.
function jsonNames(text) {
  const names = new Set()
  const walk = (value, prefix) => {
    if (value === null || typeof value !== 'object' || Array.isArray(value))
      return
    for (const [key, v] of Object.entries(value)) {
      if (key.includes('.')) continue
      names.add(prefix + key)
      walk(v, `${prefix}${key}.`)
    }
  }
  const plain = text
    .replace(/("(?:\\.|[^"\\])*")|\/\/.*|\/\*[\s\S]*?\*\//g, '$1')
    .replace(/("(?:\\.|[^"\\])*")|,(?=\s*[}\]])/g, '$1')
  try {
    walk(JSON.parse(plain), '')
  } catch {
    // Not JSON: it declares nothing.
  }
  return names
}

// A key as YAML and TOML read it. An escape that stands for a control
// character stays as written: no reference can hold one.
function unquote(key) {
  if (key[0] === "'") return key.slice(1, -1).replaceAll("''", "'")
  if (key[0] !== '"') return key
  return key
    .slice(1, -1)
    .replace(
      /\\(?:x([\da-fA-F]{2})|u([\da-fA-F]{4})|U([\da-fA-F]{8})|(["\\/]))/g,
      (_, x, u, U, c) => c ?? String.fromCodePoint(parseInt(x ?? u ?? U, 16)),
    )
}

// YAML and TOML are read here, not by a package: CI runs this script without
// installing anything.
const YAML_KEY =
  /^("(?:\\.|[^"\\])*"|'(?:[^']|'')*'|[^\s'"[\]{}].*?)\s*:(?:\s+(.*))?$/
// What opens or closes a YAML value: a quote inside a word is a letter.
const YAML_TOKEN =
  /(?<=^|[\s,:[{])(?:"(?:\\[\s\S]|[^"\\])*"|'(?:[^']|'')*'(?!')|["'])|(?<=\s)#.*|[[\]{}]/g

// Whether a quoted text or an inline list or map goes on after this text.
function yamlOpen(value) {
  if (!/^["'[{]/.test(value)) return false
  let depth = 0
  for (const [token] of value.matchAll(YAML_TOKEN)) {
    if (token === '"' || token === "'") return true
    if (token === '[' || token === '{') depth++
    else if (token === ']' || token === '}') depth--
    if (depth === 0) return false
  }
  return true
}

function yamlNames(text) {
  const names = new Set()
  // The keys the line is under: their indent and path, null for no name.
  let open = []
  // Lines indented more than this belong to a value or a list item.
  let inside = Infinity
  let value = '' // one that goes on over several lines, so far
  for (const line of text.split('\n')) {
    const start = /^(?:---|\.\.\.)(?:\s+(.*))?$/.exec(line)
    if (start) {
      open = []
      value = ''
      // Text after the dashes is the whole document, unless a map follows.
      inside = /^(?:[&!]\S*(?:\s+|$))*(?:#.*)?$/.test(start[1] ?? '')
        ? Infinity
        : -1
      continue
    }
    if (value) {
      value += `\n${line}`
      if (!yamlOpen(value)) value = ''
      continue
    }
    if (/^\s*(?:#|$)/.test(line)) continue
    const indent = line.search(/\S/)
    if (indent > inside) continue
    inside = Infinity
    const body = line.trim().replace(/^(?:-(?:\s+|$))+/, '')
    const m = YAML_KEY.exec(body)
    // An anchor, a tag or a comment is not the value: a map may follow.
    const held = (m ? (m[2] ?? '') : body)
      .replace(/^(?:[&!]\S*(?:\s+|$))*/, '')
      .replace(/^#.*/, '')
    if (yamlOpen(held)) value = held
    if (/^\s*-(?:\s|$)/.test(line)) {
      inside = indent
      continue
    }
    if (!m) continue
    while (open.length > 0 && open.at(-1).indent >= indent) open.pop()
    const key = unquote(m[1])
    const above = open.length > 0 ? open.at(-1).path : ''
    const path = above === null || key.includes('.') ? null : above + key
    if (path !== null) names.add(path)
    if (held) inside = indent
    else open.push({ indent, path: path === null ? null : `${path}.` })
  }
  return names
}

const TOML_KEY = `(?:[\\w-]+|"(?:\\\\.|[^"\\\\])*"|'[^']*')`
const TOML_PATH = `${TOML_KEY}(?:\\s*\\.\\s*${TOML_KEY})*`
const TOML_TABLE = new RegExp(`^\\s*(\\[\\[?)\\s*(${TOML_PATH})\\s*\\]`)
const TOML_PAIR = new RegExp(`^\\s*(${TOML_PATH})\\s*=`)

function tomlNames(text) {
  const names = new Set()
  const lists = new Set() // whole paths, as JSON: a key may hold a dot
  const keys = (path) => path.match(new RegExp(TOML_KEY, 'g')).map(unquote)
  // Adds a path and what holds it, down to the first list or dotted key.
  const add = (path) => {
    for (let i = 1; i <= path.length; i++) {
      if (path[i - 1].includes('.')) return
      const name = path.slice(0, i).join('.')
      names.add(name)
      if (lists.has(JSON.stringify(path.slice(0, i)))) return
    }
  }
  // Long strings and comments go first: what they hold is no key.
  const code = text.replace(
    /("{3}(?:\\[\s\S]|[^\\])*?"{3,5}|'{3}[\s\S]*?'{3,5})|#.*|"(?:\\.|[^"\\\n])*"|'[^'\n]*'/g,
    (s, long) => (long ? '0' : s[0] === '#' ? '' : s),
  )
  let table = []
  let depth = 0 // of the brackets of a value over several lines
  for (const line of code.split('\n')) {
    let m
    if (depth === 0 && (m = TOML_TABLE.exec(line))) {
      table = keys(m[2])
      if (m[1] === '[[') lists.add(JSON.stringify(table))
      add(table)
      continue
    }
    if (depth === 0 && (m = TOML_PAIR.exec(line)))
      add([...table, ...keys(m[1])])
    for (const [c] of line.matchAll(/"(?:\\.|[^"\\])*"|'[^']*'|[[\]{}]/g))
      depth += c === '[' || c === '{' ? 1 : c === ']' || c === '}' ? -1 : 0
  }
  return names
}

const cache = new Map()
function declared(path, name) {
  if (!cache.has(path)) {
    const text = readFileSync(join(root, path), 'utf8').replaceAll('\r', '')
    const read = /\.go$/.test(path)
      ? goNames
      : /\.(tsx?|m?js)$/.test(path)
        ? tsNames
        : /\.(sh|ps1)$/.test(path)
          ? shellNames
          : /\.mdx?$/.test(path)
            ? headingAnchors
            : /\.json$/.test(path)
              ? jsonNames
              : /\.ya?ml$/.test(path)
                ? yamlNames
                : /\.toml$/.test(path)
                  ? tomlNames
                  : () => new Set()
    cache.set(path, read(text))
  }
  const names = cache.get(path)
  if (names.has(name)) return true
  return (
    /\.tsx?$/.test(path) &&
    name.includes('.') &&
    name.split('.').every((n) => names.has(n))
  )
}

const isFile = (path) =>
  existsSync(join(root, path)) && statSync(join(root, path)).isFile()
// A path is taken for a reference only under a folder of the repository, so
// an example (`~/notes/a.md`, `src/app.ts`) is not one.
const inRepo = (path) => existsSync(join(root, path.split('/')[0]))

const errors = []
let count = 0
const files = readdirSync(join(root, specs)).filter((f) => f.endsWith('.md'))
for (const file of files.sort()) {
  const text = readFileSync(join(root, specs, file), 'utf8')
  let prev = null // the reference just before: its file, and where it ends
  for (const { start, end, code } of codeSpans(text)) {
    const fail = (why) => {
      const line = text.slice(0, start).split('\n').length
      errors.push(`${specs}/${file}:${line}: \`${code}\`: ${why}`)
    }
    let path = null
    let name = null
    let m
    if (LINE_REF.test(code)) {
      fail('a line number goes stale: cite the declaration, `path#name`')
      continue
    }
    if ((m = NAME_REF.exec(code))) [, path, name] = m
    else if (FILE_REF.test(code) && inRepo(code)) path = code
    else if (
      (m = SAME_FILE.exec(code)) &&
      prev &&
      /^,\s+$/.test(text.slice(prev.end, start))
    ) {
      path = prev.path
      name = m[1]
    } else continue
    prev = { path, end }
    count++
    if (!isFile(path)) fail(`no file ${path}`)
    else if (name && !declared(path, name))
      fail(`${path} declares no ${name}: renamed, moved or removed?`)
  }
}

if (errors.length > 0) {
  for (const e of errors) console.error(e)
  console.error(
    `\n${errors.length} of the references in ${specs} do not hold (see ${specs}/README.md, Code references).`,
  )
  process.exit(1)
}
console.log(`${count} references in ${files.length} files hold.`)
