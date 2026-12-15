import { describe, expect, it, vi } from 'vitest'
import type {
  FileContent,
  SearchFile,
  SearchResponse,
} from '../hooks/use-mux-api'
import { RequestError } from '../hooks/use-mux-api'
import { loadLanguage } from './cm-languages'
import {
  DEF_VERIFY_FILES,
  type DefDeps,
  type DefRequest,
  findDefinition,
  joinRelative,
  lineCol,
} from './definition-find'
import { declarationPattern } from './definition-langs'

// The real loader, made to fail once where a test says so
vi.mock('./cm-languages', async (load) => {
  const real = await load<typeof import('./cm-languages')>()
  return { ...real, loadLanguage: vi.fn(real.loadLanguage) }
})

const target = { paneId: '%1' }

function request(path: string, src: string, extra: Partial<DefRequest> = {}) {
  const pos = src.indexOf('‸')
  return {
    target,
    root: '/r',
    path,
    text: src.replace('‸', ''),
    pos,
    exclude: ['node_modules'],
    ...extra,
  }
}

// A search that finds the lines of files holding name, as files/search
// would for a declaration pattern (each file's lines given whole)
function deps(
  files: Record<string, string>,
  opts: {
    failRead?: string[]
    // The search stopped early, so
    cut?: 'truncated' | 'incomplete'
    // Matches without the ranges of what matched
    noRanges?: boolean
  } = {},
) {
  const read = vi.fn(
    async (_t: unknown, path: string): Promise<FileContent> => {
      if (opts.failRead?.includes(path)) throw new Error('read failed')
      const text = files[path]
      return {
        root: '/r',
        path,
        size: text.length,
        text,
        hash: 'h',
        encoding: 'utf-8',
        editable: true,
      }
    },
  )
  const search = vi.fn(async (_t: unknown, _q: { q: string }) => {
    const out: SearchFile[] = []
    for (const [path, text] of Object.entries(files)) {
      const matches = text
        .split('\n')
        .map((line, i) => ({ line, i }))
        .filter(({ line }) => searchedName && line.includes(searchedName))
        .map(({ line, i }) => ({
          line: i + 1,
          text: line,
          col: 0,
          ranges: (opts.noRanges ? [] : [[0, line.length]]) as [
            number,
            number,
          ][],
        }))
      if (matches.length) out.push({ path, matches, more: 0 })
    }
    const res: SearchResponse = {
      root: '/r',
      isRepo: true,
      files: out,
      truncated: opts.cut === 'truncated',
      incomplete: opts.cut === 'incomplete',
      skipped: { sensitive: 0, hidden: 0, binary: 0, tooLarge: 0 },
    }
    return res
  })
  let searchedName = ''
  const d: DefDeps & { name: (n: string) => void } = {
    search: search as unknown as DefDeps['search'],
    read: read as unknown as DefDeps['read'],
    name: (n) => {
      searchedName = n
    },
  }
  return { d, search, read }
}

describe('lineCol and joinRelative', () => {
  it('gives a 1-based line and a 0-based column', () => {
    expect(lineCol('ab\ncd\nef', 4)).toMatchObject({ line: 2, col: 1 })
    expect(lineCol('ab', 0)).toMatchObject({ line: 1, col: 0 })
  })

  it('resolves . and .., refusing to leave the root', () => {
    expect(joinRelative('a/b', './c')).toBe('a/b/c')
    expect(joinRelative('a/b', '../c')).toBe('a/c')
    expect(joinRelative('', '../c')).toBeNull()
  })
})

describe('findDefinition', () => {
  it('finds a local name without searching', async () => {
    const { d, search } = deps({})
    const r = await findDefinition(
      request('a.ts', 'function f(p: number) {\n  return ‸p\n}'),
      d,
    )
    expect(r).toEqual({
      kind: 'found',
      name: 'p',
      locations: [
        {
          path: 'a.ts',
          line: 1,
          col: 11,
          text: 'function f(p: number) {',
          verified: true,
        },
      ],
    })
    expect(search).not.toHaveBeenCalled()
  })

  it('finds nothing to look for on a keyword, a comment, another language', async () => {
    const { d, search } = deps({})
    expect(await findDefinition(request('a.ts', '‸const a = 1'), d)).toEqual({
      kind: 'none',
    })
    expect(await findDefinition(request('a.ts', '// ‸abc'), d)).toEqual({
      kind: 'none',
    })
    expect(await findDefinition(request('a.rs', 'fn ‸f() {}'), d)).toEqual({
      kind: 'none',
    })
    expect(search).not.toHaveBeenCalled()
  })

  it('follows an import to the module it names, first among others', async () => {
    const files = {
      'src/b.ts': 'export function helper() {}\n',
      'lib/m.ts': 'export function helper() {}\n',
      'z/other.ts': 'export function helper() {}\n',
    }
    const { d, search } = deps(files)
    d.name('helper')
    const r = await findDefinition(
      request('src/a.ts', "import { helper } from '../lib/m'\n‸helper()"),
      d,
    )
    expect(search).toHaveBeenCalledWith(
      target,
      expect.objectContaining({
        q: declarationPattern('js', 'helper'),
        root: '/r',
        matchCase: true,
        regex: true,
        files: expect.arrayContaining(['*.ts']),
        exclude: ['node_modules'],
      }),
      undefined,
    )
    expect(r.kind === 'found' && r.locations.map((l) => l.path)).toEqual([
      'lib/m.ts',
      'src/b.ts',
      'z/other.ts',
    ])
    expect(r.kind === 'found' && r.locations[0]).toMatchObject({
      line: 1,
      col: 16,
      verified: true,
    })
  })

  it('searches the name an import had before its alias', async () => {
    const { d, search } = deps({ 'm.ts': 'export const orig = 1\n' })
    d.name('orig')
    const r = await findDefinition(
      request('a.ts', "import { orig as al } from './m'\n‸al"),
      d,
    )
    expect(search.mock.calls[0][1].q).toBe(declarationPattern('js', 'orig'))
    expect(r.kind === 'found' && r.locations[0]).toMatchObject({
      path: 'm.ts',
      line: 1,
      col: 13,
    })
  })

  it('keeps only real declarations of the files it checks', async () => {
    const files = {
      'b.ts': 'export function run() {}\n',
      // The pattern's line, but a call
      'c.ts': 'async run(\n',
    }
    const { d } = deps(files)
    d.name('run')
    const r = await findDefinition(request('a.ts', '‸run()'), d)
    expect(r.kind === 'found' && r.locations.map((l) => l.path)).toEqual([
      'b.ts',
    ])
  })

  it('goes to the default export of the module a default import names', async () => {
    const files = {
      'en/tasks.ts': '// Tasks\nexport default {\n  a: 1,\n}\n',
      // Another module of that name, not the one imported
      'vi/tasks.ts': 'export default {}\n',
    }
    const { d, search } = deps(files)
    d.name('export default')
    const r = await findDefinition(
      request('vi/x.ts', "import type en from '../en/tasks'\n‸en.a"),
      d,
    )
    expect(search.mock.calls[0][1]).toMatchObject({
      q: String.raw`(?m)^\s*export\s+default\b`,
      files: expect.arrayContaining(['tasks.ts', 'tasks.tsx', 'tasks.js']),
    })
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'en/tasks.ts', line: 2, col: 7, verified: true },
    ])
  })

  it('looks for a default export by its name when the module has none', async () => {
    const files = { 'z/en.ts': 'export const en = {}\n' }
    const { d, search } = deps(files)
    d.name('en')
    const r = await findDefinition(
      request('vi/x.ts', "import en from '../en/tasks'\n‸en"),
      d,
    )
    expect(search).toHaveBeenCalledTimes(2)
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'z/en.ts', line: 1 },
    ])
  })

  it('a member named here comes first, then those elsewhere', async () => {
    const files = { 'm.ts': 'interface M {\n  entries: string[]\n}\n' }
    const { d, search } = deps(files)
    d.name('entries')
    const src = 'interface P {\n  entries: number[]\n}\np.‸entries'
    const r = await findDefinition(request('a.ts', src), d)
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'a.ts', line: 2 },
      { path: 'm.ts', line: 2 },
    ])
    // The one clicked is its own declaration: no search
    search.mockClear()
    const self = await findDefinition(
      request('a.ts', 'interface P {\n  ‸entries: number[]\n}'),
      d,
    )
    expect(self.kind === 'found' && self.locations).toMatchObject([
      { path: 'a.ts', line: 2 },
    ])
    expect(search).not.toHaveBeenCalled()
  })

  it("puts a test's declarations after the rest, unless the file is a test", async () => {
    const files = {
      'a_test.go': 'func run() {}\n',
      'b.go': 'func run() {}\n',
    }
    const { d } = deps(files)
    d.name('run')
    const r = await findDefinition(request('z/c.go', 'package z\n‸run()'), d)
    expect(r.kind === 'found' && r.locations.map((l) => l.path)).toEqual([
      'b.go',
      'a_test.go',
    ])
    const t = await findDefinition(
      request('z/c_test.go', 'package z\n‸run()'),
      d,
    )
    expect(t.kind === 'found' && t.locations.map((l) => l.path)).toEqual([
      'a_test.go',
      'b.go',
    ])
  })

  it('searches a file too large to parse for the word clicked, itself too, unchecked', async () => {
    const big = `${'// x\n'.repeat(60_000)}export function huge() {}\nhuge()\n`
    const files = { 'big.ts': big, 'b.ts': 'export function huge() {}\n' }
    const { d, read } = deps(files)
    d.name('huge')
    const pos = big.lastIndexOf('huge') + 1
    const r = await findDefinition(
      { target, root: '/r', path: 'big.ts', text: big, pos, exclude: [] },
      d,
    )
    expect(r.kind === 'found' && r.locations.map((l) => l.path)).toEqual([
      'b.ts',
      'big.ts',
      'big.ts',
    ])
    expect(r.kind === 'found' && r.locations[1].verified).toBe(false)
    // Read again only to be found too large
    expect(read).toHaveBeenCalledWith(target, 'big.ts', expect.anything())
    // A member, a number, a space: obj.name, nothing, nothing
    const member = await findDefinition(
      {
        target,
        root: '/r',
        path: 'big.ts',
        text: `${big}o.huge`,
        pos: big.length + 3,
        exclude: [],
      },
      d,
    )
    expect(member.kind).toBe('found')
    for (const text of [`${big}12`, `${big} `])
      expect(
        await findDefinition(
          {
            target,
            root: '/r',
            path: 'big.ts',
            text,
            pos: big.length + 1,
            exclude: [],
          },
          d,
        ),
      ).toEqual({ kind: 'none' })
  })

  it('never reads a JavaScript file whose lines only use the name', async () => {
    const files = {
      'a/uses.ts': '  return run(x)\n  await run()\n',
      'b/decl.ts': 'export function run() {}\n  case run:\n',
    }
    const { d, read } = deps(files)
    d.name('run')
    const r = await findDefinition(request('z.ts', '‸run()'), d)
    expect(read.mock.calls.map((c) => c[1])).toEqual(['b/decl.ts'])
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'b/decl.ts', line: 1 },
    ])
  })

  it('wants members after a dot, top-level names otherwise', async () => {
    const files = {
      'k.ts': 'class K {\n  go() {}\n}\nexport function go() {}\n',
    }
    const { d } = deps(files)
    d.name('go')
    const member = await findDefinition(request('a.ts', 'x.‸go()'), d)
    expect(member.kind === 'found' && member.locations).toMatchObject([
      { path: 'k.ts', line: 2 },
    ])
    const plain = await findDefinition(request('a.ts', '‸go()'), d)
    expect(plain.kind === 'found' && plain.locations).toMatchObject([
      { path: 'k.ts', line: 4 },
    ])
  })

  it('puts a Go package first: its folder for a plain name, the import for pkg.Name', async () => {
    const files = {
      'other/x.go': 'package other\n\nfunc Run() {}\n',
      'cmd/y.go': 'package cmd\n\nfunc Run() {}\n',
      'lib/exec/z.go': 'package exec\n\nfunc Run() {}\n',
    }
    const { d } = deps(files)
    d.name('Run')
    const plain = await findDefinition(
      request('cmd/main.go', 'package cmd\nfunc f() { ‸Run() }'),
      d,
    )
    expect(plain.kind === 'found' && plain.locations[0].path).toBe('cmd/y.go')
    const qualified = await findDefinition(
      request(
        'cmd/main.go',
        'package cmd\nimport "example.com/lib/exec"\nfunc f() { exec.‸Run() }',
      ),
      d,
    )
    expect(qualified.kind === 'found' && qualified.locations[0].path).toBe(
      'lib/exec/z.go',
    )
  })

  it('ranks a Python relative import first', async () => {
    const files = {
      'pkg/m.py': 'def helper():\n    pass\n',
      'a/m.py': 'def helper():\n    pass\n',
    }
    const { d } = deps(files)
    d.name('helper')
    const r = await findDefinition(
      request('pkg/main.py', 'from .m import helper\n‸helper()'),
      d,
    )
    expect(r.kind === 'found' && r.locations.map((l) => l.path)).toEqual([
      'pkg/m.py',
      'a/m.py',
    ])
  })

  it('ranks a Python absolute import first, and one from a parent folder', async () => {
    const files = {
      'a/other.py': 'def helper():\n    pass\n',
      'pkg/m.py': 'def helper():\n    pass\n',
      'pkg/__init__.py': 'def helper():\n    pass\n',
    }
    const { d } = deps(files)
    d.name('helper')
    const paths = async (path: string, src: string) => {
      const r = await findDefinition(request(path, src), d)
      return r.kind === 'found' && r.locations.map((l) => l.path)
    }
    expect(
      await paths('main.py', 'from pkg.m import helper\n‸helper()'),
    ).toEqual(['pkg/m.py', 'a/other.py', 'pkg/__init__.py'])
    expect(
      await paths('pkg/sub/main.py', 'from .. import helper\n‸helper()'),
    ).toEqual(['pkg/__init__.py', 'a/other.py', 'pkg/m.py'])
    // Above the root (Python, then JavaScript; the fake search takes no
    // globs): no module ranked first
    expect(
      await paths('main.py', 'from ...m import helper\n‸helper()'),
    ).toEqual(['a/other.py', 'pkg/__init__.py', 'pkg/m.py'])
    expect(
      await paths('a.ts', "import { helper } from '../../m'\n‸helper()"),
    ).toEqual(['a/other.py', 'pkg/__init__.py', 'pkg/m.py'])
  })

  it('keeps the first of a Python name assigned again', async () => {
    const { d } = deps({ 'b.py': 'LIMIT = 1\nLIMIT = 2\n' })
    d.name('LIMIT')
    const r = await findDefinition(request('a.py', '‸LIMIT'), d)
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'b.py', line: 1, verified: true },
    ])
  })

  it('places an unchecked line at the name as a whole word, or its start', async () => {
    const files = {
      'b.ts': 'export const running = run',
      'c.ts': 'export const rerun = 1',
    }
    const { d } = deps(files, { failRead: ['b.ts', 'c.ts'] })
    d.name('run')
    const r = await findDefinition(request('a.ts', '‸run'), d)
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'b.ts', col: files['b.ts'].lastIndexOf('run'), verified: false },
      { path: 'c.ts', col: 0, verified: false },
    ])
    // A match without its ranges: from the line's start
    const bare = deps(
      { 'b.ts': 'export const x = run' },
      { failRead: ['b.ts'], noRanges: true },
    )
    bare.d.name('run')
    const r2 = await findDefinition(request('a.ts', '‸run'), bare.d)
    expect(r2.kind === 'found' && r2.locations).toMatchObject([
      { path: 'b.ts', col: 17 },
    ])
  })

  it('says when the search stopped early', async () => {
    for (const cut of ['truncated', 'incomplete'] as const) {
      const { d } = deps({ 'b.ts': 'export const val = 1\n' }, { cut })
      d.name('val')
      expect(await findDefinition(request('a.ts', '‸val'), d)).toMatchObject({
        kind: 'found',
        locations: [{ path: 'b.ts', verified: true }],
        partial: true,
      })
    }
    // A member found here, and the rest cut short
    const { d } = deps(
      { 'b.ts': 'class B { go() {} }\n' },
      { cut: 'truncated' },
    )
    d.name('go')
    const r = await findDefinition(
      request('a.ts', 'class A { go() {} }\nnew A().‸go()'),
      d,
    )
    expect(r).toMatchObject({ partial: true })
    expect(r.kind === 'found' && r.locations).toHaveLength(2)
    // A default export found in a search cut short
    const def = deps({ 'm.ts': 'export default 1\n' }, { cut: 'incomplete' })
    def.d.name('export default')
    expect(
      await findDefinition(request('a.ts', "import m from './m'\n‸m"), def.d),
    ).toMatchObject({ partial: true, locations: [{ path: 'm.ts' }] })
  })

  it('looks for no name too long for a search', async () => {
    const { d, search } = deps({})
    const long = 'n'.repeat(300)
    expect(await findDefinition(request('a.ts', `‸${long}()`), d)).toEqual({
      kind: 'found',
      name: long,
      locations: [],
    })
    expect(search).not.toHaveBeenCalled()
  })

  it('without a parser: the word searched, a file found left unchecked', async () => {
    const files = { 'b.ts': 'export const val = 1\n' }
    const { d } = deps(files)
    d.name('val')
    vi.mocked(loadLanguage).mockResolvedValueOnce(null)
    expect(await findDefinition(request('a.ts', '‸val'), d)).toMatchObject({
      locations: [{ path: 'b.ts', verified: true }],
    })
    // The file clicked parsed, the one found not
    const real = vi.mocked(loadLanguage).getMockImplementation()!
    vi.mocked(loadLanguage)
      .mockImplementationOnce(real)
      .mockResolvedValueOnce(null)
    expect(await findDefinition(request('a.ts', '‸val'), d)).toMatchObject({
      locations: [{ path: 'b.ts', verified: false }],
    })
  })

  it('keeps the files past those it checks, marked as not checked, after them', async () => {
    const files: Record<string, string> = {}
    for (let i = 0; i < DEF_VERIFY_FILES + 2; i++)
      files[`f${String(i).padStart(2, '0')}.ts`] = `export const val = ${i}\n`
    const { d, read } = deps(files)
    d.name('val')
    const r = await findDefinition(request('a.ts', '‸val'), d)
    expect(read).toHaveBeenCalledTimes(DEF_VERIFY_FILES)
    const locs = r.kind === 'found' ? r.locations : []
    expect(locs).toHaveLength(DEF_VERIFY_FILES + 2)
    expect(locs.slice(0, DEF_VERIFY_FILES).every((l) => l.verified)).toBe(true)
    expect(locs.slice(DEF_VERIFY_FILES)).toMatchObject([
      { path: 'f10.ts', verified: false, col: 13 },
      { path: 'f11.ts', verified: false },
    ])
  })

  it('keeps a file it could not read as not checked', async () => {
    const files = { 'b.ts': 'export const val = 1\n' }
    const { d } = deps(files, { failRead: ['b.ts'] })
    d.name('val')
    const r = await findDefinition(request('a.ts', '‸val'), d)
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'b.ts', verified: false },
    ])
  })

  it('goes to the import line when the module is not found', async () => {
    const { d } = deps({})
    const r = await findDefinition(
      request('a.ts', "import { x } from 'lib'\n‸x()"),
      d,
    )
    expect(r.kind === 'found' && r.locations).toMatchObject([
      { path: 'a.ts', line: 1, col: 9, verified: true },
    ])
  })

  it('finds nothing anywhere: an empty list', async () => {
    const { d } = deps({})
    expect(await findDefinition(request('a.ts', '‸nowhere()'), d)).toEqual({
      kind: 'found',
      name: 'nowhere',
      locations: [],
    })
  })

  it('leaves out the file itself, already read', async () => {
    const { d } = deps({ 'a.ts': 'nowhere()\n' })
    d.name('nowhere')
    const r = await findDefinition(request('a.ts', '‸nowhere()'), d)
    expect(r.kind === 'found' && r.locations).toEqual([])
  })

  it('passes a busy server on', async () => {
    const { d } = deps({})
    d.search = vi.fn(async () => {
      throw new RequestError(429, 'busy', 'busy')
    }) as unknown as DefDeps['search']
    await expect(
      findDefinition(request('a.ts', '‸x()'), d),
    ).rejects.toMatchObject({
      code: 'busy',
    })
  })

  it('stops when aborted', async () => {
    const { d } = deps(
      { 'b.ts': 'export const val = 1\n' },
      { failRead: ['b.ts'] },
    )
    d.name('val')
    const abort = new AbortController()
    abort.abort()
    await expect(
      findDefinition(request('a.ts', '‸val', { signal: abort.signal }), d),
    ).rejects.toThrow('read failed')
  })
})
