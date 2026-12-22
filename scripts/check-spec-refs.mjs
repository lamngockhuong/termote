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
//
// It reads declarations line by line, without a parser, and proves only that
// the name is still there: not that the sentence citing it is still true.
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
