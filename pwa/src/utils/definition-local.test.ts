import { go } from '@codemirror/lang-go'
import { javascript } from '@codemirror/lang-javascript'
import { python } from '@codemirror/lang-python'
import { describe, expect, it } from 'vitest'
import type { DefLang } from './definition-langs'
import { declarations, identAt, resolveLocal } from './definition-local'

const PARSERS = {
  go: go().language.parser,
  js: javascript({ typescript: true, jsx: true }).language.parser,
  python: python().language.parser,
}

// src with ‸ before the name clicked and ¶ before each declaration it
// should mean (none: found in no scope of the file)
function marked(src: string) {
  let click = -1
  const defs: number[] = []
  let out = ''
  for (const ch of src) {
    if (ch === '‸') click = out.length
    else if (ch === '¶') defs.push(out.length)
    else out += ch
  }
  return { text: out, click, defs }
}

function resolve(lang: DefLang, src: string) {
  const { text, click, defs } = marked(src)
  const tree = PARSERS[lang].parse(text)
  const ident = identAt(tree, text, lang, click)
  const found = ident ? resolveLocal(tree, text, lang, ident) : null
  return { ident, found: found?.map((s) => s.from), defs, text, found2: found }
}

function expectResolved(lang: DefLang, src: string) {
  const { found, defs } = resolve(lang, src)
  expect(found).toEqual(defs)
}

describe('Go', () => {
  it('finds a parameter, a local and a package-level name', () => {
    expectResolved('go', 'package p\nfunc f(¶a int) { _ = ‸a }')
    expectResolved('go', 'package p\nfunc f() { ¶x := 1; _ = ‸x }')
    expectResolved('go', 'package p\nvar ¶X = 1\nfunc f() { _ = ‸X }')
    expectResolved(
      'go',
      'package p\nfunc f() { g() }\nfunc ¶g() {}\nvar _ = ‸g',
    )
    expectResolved('go', 'package p\ntype ¶T struct{}\nfunc f(t *‸T) {}')
    expectResolved('go', 'package p\nconst (\n\t¶A = iota\n\tB\n)\nvar _ = ‸A')
  })

  it('takes the innermost of names that shadow each other', () => {
    expectResolved(
      'go',
      'package p\nvar x = 1\nfunc f() {\n\tx := 2\n\t{\n\t\t¶x := 3\n\t\t_ = ‸x\n\t}\n}',
    )
    expectResolved(
      'go',
      'package p\nvar x = 1\nfunc f() {\n\t¶x := 2\n\t{\n\t\t_ = ‸x\n\t}\n}',
    )
  })

  it('finds range variables, receivers and type parameters', () => {
    expectResolved(
      'go',
      'package p\nfunc f(b []int) { for ¶i := range b { _ = ‸i } }',
    )
    expectResolved('go', 'package p\nfunc (¶t *T) M() { _ = ‸t }')
    expectResolved('go', 'package p\nfunc F[¶K any](k ‸K) {}')
  })

  it('finds methods and fields after a dot', () => {
    expectResolved(
      'go',
      'package p\ntype T struct{ N int }\nfunc (t T) ¶M() {}\nfunc f(t T) { t.‸M(); _ = t.N }',
    )
    expectResolved(
      'go',
      'package p\ntype T struct{ ¶N int }\nfunc f(t T) { _ = t.‸N }',
    )
  })

  it('leaves a package member to the search', () => {
    const r = resolve(
      'go',
      'package p\nimport "fmt"\nfunc Println() {}\nfunc f() { fmt.‸Println() }',
    )
    expect(r.found).toEqual([])
    expect(r.ident).toMatchObject({
      name: 'Println',
      member: true,
      qualifier: 'fmt',
    })
  })

  it('binds an import alias and an import path', () => {
    const alias = resolve(
      'go',
      'package p\nimport ¶al "os/exec"\nfunc f() { ‸al.Command() }',
    )
    expect(alias.found).toEqual(alias.defs)
    expect(alias.found2?.[0].import).toEqual({
      original: '*',
      source: 'os/exec',
    })
    const plain = resolve(
      'go',
      'package p\nimport ¶"a/b/fmt"\nfunc f() { ‸fmt.X() }',
    )
    expect(plain.found).toEqual(plain.defs)
  })

  it('reads no name in a keyword, a string, a comment or a number', () => {
    for (const src of [
      'package p\n‸func f() {}',
      'package p\nvar s = "‸abc"',
      'package p\n// ‸abc\n',
      'package p\nvar n = ‸12',
    ]) {
      const { text, click } = marked(src)
      expect(identAt(PARSERS.go.parse(text), text, 'go', click)).toBeNull()
    }
  })
})

describe('TypeScript and JavaScript', () => {
  it('finds parameters, locals and file-level names', () => {
    expectResolved('js', 'function f(¶p: number) { return ‸p }')
    expectResolved('js', 'function f({ ¶q }: O) { return ‸q }')
    expectResolved('js', 'function f(...¶r: R[]) { return ‸r }')
    expectResolved('js', 'const ¶g = (u) => u\ng(‸g)')
    expectResolved('js', 'function f() { ‸h() }\nfunction ¶h() {}')
    expectResolved('js', 'class ¶K {}\nnew ‸K()')
    expectResolved('js', 'interface ¶I { a: string }\nlet x: ‸I')
    expectResolved('js', 'type ¶T = number\nlet x: ‸T')
    expectResolved('js', 'enum ¶E { A }\n‸E.A')
    expectResolved('js', 'for (const ¶it of xs) { use(‸it) }')
    expectResolved('js', 'try {} catch (¶err) { use(‸err) }')
    expectResolved('js', 'function f<¶T>(x: ‸T) {}')
  })

  it('takes the innermost of names that shadow each other', () => {
    expectResolved(
      'js',
      'const x = 1\nfunction f() { const ¶x = 2; return ‸x }',
    )
    expectResolved(
      'js',
      'const ¶x = 1\nfunction f(y) { if (y) { const x = 2 } return ‸x }',
    )
  })

  it('finds class members after this', () => {
    expectResolved(
      'js',
      'class K { ¶m() { return this.‸w } ¶w = 1 }'.replace('¶m', 'm'),
    )
    expectResolved('js', 'class K { ¶m() {} n() { this.‸m() } }')
    // On a member's own name: that member
    expectResolved('js', 'class K { ‸¶m() {} }')
  })

  it('marks an import with the name it had and its module', () => {
    const named = resolve('js', "import { a as ¶b } from './m'\n‸b()")
    expect(named.found).toEqual(named.defs)
    expect(named.found2?.[0].import).toEqual({ original: 'a', source: './m' })
    const def = resolve('js', "import ¶d from './d'\n‸d()")
    expect(def.found2?.[0].import).toEqual({
      original: 'default',
      source: './d',
    })
    const ns = resolve('js', "import * as ¶ns from './n'\n‸ns.x")
    expect(ns.found2?.[0].import).toEqual({ original: '*', source: './n' })
    const plain = resolve('js', "import { ¶c } from 'lib'\n‸c()")
    expect(plain.found2?.[0].import).toEqual({ original: 'c', source: 'lib' })
  })

  it('leaves a module member to the search', () => {
    const r = resolve(
      'js',
      "import * as ns from './n'\nfunction x() {}\nns.‸x()",
    )
    expect(r.found).toEqual([])
    expect(r.ident).toMatchObject({ member: true, qualifier: 'ns' })
  })

  it('reads a component in JSX, not an element', () => {
    expectResolved('js', 'function ¶Foo() {}\nconst a = <‸Foo />')
    const { text, click } = marked('const a = <‸div />')
    expect(identAt(PARSERS.js.parse(text), text, 'js', click)).toBeNull()
  })

  it('reads no name in a keyword, a string or a comment', () => {
    for (const src of [
      '‸const a = 1',
      "const a = '‸abc'",
      '// ‸abc\n',
      'const a = `‸x`',
    ]) {
      const { text, click } = marked(src)
      expect(identAt(PARSERS.js.parse(text), text, 'js', click)).toBeNull()
    }
  })
})

describe('Python', () => {
  it('finds parameters, locals and module-level names', () => {
    expectResolved('python', 'def f(¶p, q=1):\n    return ‸p')
    // A field declared with a type and no value (a dataclass's)
    expectResolved(
      'python',
      'class A:\n    ¶name: str\n    def g(self):\n        self.‸name',
    )
    expectResolved('python', 'def f(p, *¶args):\n    return ‸args')
    expectResolved('python', 'def f(p, **¶kw):\n    return ‸kw')
    expectResolved('python', '¶X = 1\ndef f():\n    return ‸X')
    expectResolved('python', 'def f():\n    ¶y = 1\n    return ‸y')
    expectResolved('python', 'def f(q):\n    for ¶i in q:\n        ‸i')
    expectResolved('python', 'def f(p):\n    with open(p) as ¶fh:\n        ‸fh')
    expectResolved('python', 'try:\n    pass\nexcept E as ¶err:\n    ‸err')
    expectResolved('python', 'class ¶K:\n    pass\nk = ‸K()')
    expectResolved('python', 'g()\ndef ¶g():\n    pass\n‸g')
  })

  it('takes a name where it was first assigned', () => {
    expectResolved('python', '¶x = 1\nx = 2\nprint(‸x)')
  })

  it('does not take a default value or an annotation for a parameter', () => {
    const r = resolve('python', 'def f(p: ‸T = 1):\n    pass')
    expect(r.found).toEqual([])
    const d = resolve('python', 'def f(q=‸X):\n    pass')
    expect(d.found).toEqual([])
  })

  it('takes the innermost of names that shadow each other', () => {
    expectResolved('python', 'x = 1\ndef f():\n    ¶x = 2\n    return ‸x')
  })

  it('does not see a class body from its methods', () => {
    expectResolved(
      'python',
      '¶attr = 0\nclass K:\n    attr = 2\n    def m(self):\n        return ‸attr',
    )
  })

  it('finds members after self', () => {
    expectResolved(
      'python',
      'class K:\n    ¶attr = 2\n    def m(self):\n        return self.‸attr',
    )
    expectResolved(
      'python',
      'class K:\n    def __init__(self):\n        self.¶v = 1\n    def m(self):\n        return self.‸v',
    )
    expectResolved(
      'python',
      'class K:\n    def ¶m(self):\n        pass\n    def n(self):\n        self.‸m()',
    )
  })

  it('marks imports with the name they had and their module', () => {
    const r = resolve('python', 'from .m import a as ¶b, c\n‸b()')
    expect(r.found).toEqual(r.defs)
    expect(r.found2?.[0].import).toEqual({ original: 'a', source: '.m' })
    const c = resolve('python', 'from .m import a as b, ¶c\n‸c()')
    expect(c.found2?.[0].import).toEqual({ original: 'c', source: '.m' })
    const mod = resolve('python', 'import ¶os\n‸os.path')
    expect(mod.found2?.[0].import).toEqual({ original: '*', source: 'os' })
  })

  it('reads no name in a keyword, a string or a comment', () => {
    for (const src of ['‸def f(): pass', "a = '‸abc'", '# ‸abc\n']) {
      const { text, click } = marked(src)
      expect(
        identAt(PARSERS.python.parse(text), text, 'python', click),
      ).toBeNull()
    }
  })
})

describe('declarations', () => {
  it('lists every declaration with its kind, at the top or not', () => {
    const text = 'package p\nfunc F(a int) { b := a }\ntype T struct{ N int }'
    const sites = declarations(PARSERS.go.parse(text), text, 'go')
    expect(sites.map((s) => [s.name, s.kind, s.member, s.topLevel])).toEqual([
      ['F', 'function', false, true],
      ['a', 'parameter', false, false],
      ['b', 'variable', false, false],
      ['T', 'type', false, true],
      ['N', 'field', true, false],
    ])
  })
})

describe('declarations of a file', () => {
  const sites = (lang: DefLang, text: string) =>
    declarations(PARSERS[lang].parse(text), text, lang).map((s) => ({
      name: s.name,
      kind: s.kind,
      member: s.member,
      ...(s.import && { import: s.import }),
    }))

  it("keeps a Go interface's methods as members", () => {
    expect(sites('go', 'package p\ntype I interface { M() }\n')).toEqual([
      { name: 'I', kind: 'type', member: false },
      { name: 'M', kind: 'method', member: true },
    ])
  })

  it('reads an import missing its module as from nowhere', () => {
    expect(sites('js', 'import x from\n')).toEqual([
      {
        name: 'x',
        kind: 'import',
        member: false,
        import: { original: 'default', source: '' },
      },
    ])
  })

  it('binds only what a Python import names', () => {
    expect(sites('python', 'import os.path\nfrom a.b import c\n')).toEqual([
      {
        name: 'os',
        kind: 'import',
        member: false,
        import: { original: '*', source: 'os' },
      },
      {
        name: 'c',
        kind: 'import',
        member: false,
        import: { original: 'c', source: 'a.b' },
      },
    ])
  })

  it('takes a Python name used, after = or in, for no declaration', () => {
    expect(
      sites('python', 'a, c = b\nfor i, j in xs:\n    pass\n').map(
        (s) => s.name,
      ),
    ).toEqual(['a', 'c', 'i', 'j'])
  })
})

describe('Python class bodies', () => {
  it('finds a class nested in a class from that class body', () => {
    expectResolved(
      'python',
      'class A:\n    class ¶B:\n        pass\n    b = ‸B',
    )
  })
})
