import type { Language } from '@codemirror/language'
import { type DefLang, IDENT_NODES, SCOPE_NODES } from './definition-langs'

// Go to definition inside one file: the name at a place, every declaration
// of the file and the one a name means where it is used, read from the
// file's Lezer tree. No React.

export type Tree = ReturnType<Language['parser']['parse']>
export type SyntaxNode = Tree['topNode']

export type DefKind =
  | 'function'
  | 'method'
  | 'class'
  | 'type'
  | 'variable'
  | 'constant'
  | 'parameter'
  | 'field'
  | 'import'

// A name in the text, [from, to). member: after a dot (obj.name), found
// among the fields and methods; qualifier: the name before that dot
export interface Ident {
  name: string
  from: number
  to: number
  member: boolean
  qualifier?: string
}

// What an import brings in: the name it has where it comes from ('default'
// and '*' for a default and a namespace import) and the module written
export interface ImportOf {
  original: string
  source: string
}

// A declaration of the file: its name at [from, to). member: a field or a
// method, seen as obj.name. scope: the node it is seen in, as [from, to)
// of that node, [0, length] for the file. topLevel: not a member, seen in
// the whole file.
export interface DefSite {
  name: string
  from: number
  to: number
  kind: DefKind
  member: boolean
  scope: readonly [number, number]
  topLevel: boolean
  import?: ImportOf
}

const text = (src: string, n: { from: number; to: number }) =>
  src.slice(n.from, n.to)

// The name node at pos (on it, or right after its last character), or
// null on anything else: a keyword, a string, a comment, a number. slice
// reads the text (the editor's document, without making one string).
export function nameNodeAt(
  tree: Tree,
  lang: DefLang,
  pos: number,
  slice: (from: number, to: number) => string,
): SyntaxNode | null {
  const names = IDENT_NODES[lang]
  for (const side of [1, -1] as const) {
    const node = tree.resolveInner(pos, side)
    if (!names.has(node.name) || node.from === node.to) continue
    // A tag's name: a component (capitalized), not an HTML element
    if (
      node.name === 'JSXIdentifier' &&
      !/^[\p{Lu}_$]/u.test(slice(node.from, node.to))
    )
      return null
    return node
  }
  return null
}

// The name at pos, as nameNodeAt finds it
export function identAt(
  tree: Tree,
  src: string,
  lang: DefLang,
  pos: number,
): Ident | null {
  const node = nameNodeAt(tree, lang, pos, (a, b) => src.slice(a, b))
  if (!node) return null
  return {
    name: text(src, node),
    from: node.from,
    to: node.to,
    ...memberOf(node, src),
  }
}

// After a dot: obj.name, and the name before the dot when it is one
function memberOf(
  node: SyntaxNode,
  src: string,
): { member: boolean; qualifier?: string } {
  // A name is never the tree's top
  const parent = node.parent as SyntaxNode
  const isAccess =
    parent.name === 'SelectorExpr' ||
    parent.name === 'MemberExpression' ||
    parent.name === 'QualifiedType'
  if (!isAccess || node.name === 'VariableName') return { member: false }
  // The name is the part after the dot
  const before = node.prevSibling?.prevSibling
  const qualifier =
    before && before.name === 'VariableName' ? text(src, before) : undefined
  // A type of a package (pkg.Type) is never a member
  const member = parent.name !== 'QualifiedType'
  return { member, ...(qualifier !== undefined && { qualifier }) }
}

// What a name node declares, or null when it is a use
interface DeclInfo {
  kind: DefKind
  member?: boolean
  // Seen around the node that it names (a function's name, outside it)
  outside?: boolean
  import?: ImportOf
}

// Patterns a JS/TS name of a declaration sits in: { a }, [a], { a: b }
const JS_PATTERNS = new Set([
  'ObjectPattern',
  'ArrayPattern',
  'PatternProperty',
  'AssignmentPattern',
])

function stringValue(src: string, node: SyntaxNode | null | undefined) {
  if (node?.name !== 'String') return ''
  return text(src, node).slice(1, -1)
}

function goDecl(node: SyntaxNode, src: string): DeclInfo | null {
  const parent = node.parent as SyntaxNode
  if (node.name === 'DefName') {
    switch (parent.name) {
      case 'PackageClause':
        return null
      case 'ImportSpec':
        return {
          kind: 'import',
          import: {
            original: '*',
            source: stringValue(src, parent.getChild('String')),
          },
        }
      case 'TypeSpec':
        return { kind: 'type' }
      case 'ConstSpec':
        return { kind: 'constant' }
      case 'FunctionDecl':
        return { kind: 'function', outside: true }
      case 'Parameter':
        return { kind: 'parameter' }
      default:
        return { kind: 'variable' }
    }
  }
  if (node.name === 'FieldName') {
    if (parent.name === 'MethodDecl')
      return { kind: 'method', member: true, outside: true }
    if (parent.name === 'FieldDecl') return { kind: 'field', member: true }
    if (parent.name === 'MethodElem') return { kind: 'method', member: true }
    return null
  }
  // A type parameter: func F[K any]
  if (
    node.name === 'TypeName' &&
    parent.name === 'TypeParam' &&
    parent.firstChild?.from === node.from
  )
    return { kind: 'parameter' }
  return null
}

function jsDecl(node: SyntaxNode, src: string): DeclInfo | null {
  if (node.name === 'PropertyDefinition') {
    const parent = node.parent
    const method =
      parent?.name === 'MethodDeclaration' || parent?.name === 'MethodType'
    return { kind: method ? 'method' : 'field', member: true }
  }
  if (node.name === 'PropertyName' && node.parent?.name === 'EnumBody')
    return { kind: 'constant', member: true }
  if (node.name === 'TypeDefinition') {
    const parent = node.parent
    return {
      kind: parent?.name === 'TypeParamList' ? 'parameter' : 'type',
    }
  }
  if (node.name !== 'VariableDefinition') return null
  let parent = node.parent
  while (parent && JS_PATTERNS.has(parent.name)) parent = parent.parent
  switch (parent?.name) {
    case 'FunctionDeclaration':
      return { kind: 'function', outside: true }
    case 'ClassDeclaration':
      return { kind: 'class', outside: true }
    case 'ParamList':
    case 'CatchClause':
      return { kind: 'parameter' }
    case 'ImportDeclaration':
    case 'ImportGroup':
      return { kind: 'import', import: jsImport(node, src) }
    case 'VariableDeclaration': {
      const keyword = parent.firstChild?.name
      return { kind: keyword === 'const' ? 'constant' : 'variable' }
    }
    default:
      return { kind: 'variable' }
  }
}

// import def, { a as b, c }, * as ns from './m'
function jsImport(node: SyntaxNode, src: string): ImportOf {
  let decl: SyntaxNode | null = node.parent
  while (decl && decl.name !== 'ImportDeclaration') decl = decl.parent
  const source = stringValue(src, decl?.getChild('String'))
  const prev = node.prevSibling
  if (prev?.name === 'as') {
    // a as b: as always has a name before it
    const was = prev.prevSibling as SyntaxNode
    if (was.name === 'Star') return { original: '*', source }
    return { original: text(src, was), source }
  }
  if (node.parent?.name === 'ImportDeclaration')
    return { original: 'default', source }
  return { original: text(src, node), source }
}

function pyDecl(node: SyntaxNode, src: string): DeclInfo | null {
  const parent = node.parent as SyntaxNode
  const prev = node.prevSibling
  if (node.name === 'PropertyName') {
    // self.name = ..., in a method: a field of the class
    if (
      parent.name === 'MemberExpression' &&
      parent.parent?.name === 'AssignStatement' &&
      beforeAssign(parent) &&
      /^(?:self|cls)$/.test(text(src, parent.firstChild as SyntaxNode))
    )
      return { kind: 'field', member: true }
    return null
  }
  switch (parent.name) {
    // The only name right under def and class is the one they declare (a
    // return type and the bases are in nodes of their own)
    case 'FunctionDefinition':
      return inClass(parent)
        ? { kind: 'method', member: true, outside: true }
        : { kind: 'function', outside: true }
    case 'ClassDefinition':
      return { kind: 'class', outside: true }
    case 'ParamList':
      // Not a default value (q=X) nor an annotation (p: T)
      if (prev && (prev.name === 'AssignOp' || prev.name === ':')) return null
      return { kind: 'parameter' }
    case 'AssignStatement':
      if (!beforeAssign(node)) return null
      return inClass(parent)
        ? { kind: 'field', member: true }
        : { kind: 'variable' }
    case 'ForStatement':
      return betweenFor(node) ? { kind: 'variable' } : null
    case 'WithStatement':
    case 'TryStatement':
      return prev?.name === 'as' ? { kind: 'variable' } : null
    case 'ImportStatement':
      return pyImport(node, parent, src)
    default:
      return null
  }
}

// The name comes before the statement's first =
function beforeAssign(node: SyntaxNode) {
  for (let n = node.nextSibling; n; n = n.nextSibling)
    // name: T, a declaration without a value (a dataclass field)
    if (n.name === 'AssignOp' || n.name === 'TypeDef') return true
  return false
}

// for a, b in ...: the names before in
function betweenFor(node: SyntaxNode) {
  for (let n = node.nextSibling; n && n.name !== 'Body'; n = n.nextSibling)
    if (n.name === 'in') return true
  return false
}

// A statement right in a class's body (not in a method of it)
function inClass(node: SyntaxNode) {
  const body = node.parent
  return body?.name === 'Body' && body.parent?.name === 'ClassDefinition'
}

// import a.b, c as d; from .m import x as y, z
function pyImport(
  node: SyntaxNode,
  stmt: SyntaxNode,
  src: string,
): DeclInfo | null {
  let from = ''
  // The module (from x.y), written before import
  for (let n = stmt.firstChild; n && n.name !== 'import'; n = n.nextSibling)
    if (n.name !== 'from') from += text(src, n)
  // A name before import is the module's (from a.b), not one bound
  let at = node.prevSibling
  while (at && at.name !== 'import') at = at.prevSibling
  if (!at) return null
  // import is before it
  const prev = node.prevSibling as SyntaxNode
  // a.b: only its first part is bound (import a.b)
  if (prev.name === '.') return null
  // c as d: d is bound, c is not
  if (node.nextSibling?.name === 'as') return null
  const original =
    prev.name === 'as'
      ? text(src, prev.prevSibling as SyntaxNode)
      : text(src, node)
  return {
    kind: 'import',
    import: from
      ? { original, source: from }
      : { original: '*', source: original },
  }
}

const DECL: Record<
  DefLang,
  (node: SyntaxNode, src: string) => DeclInfo | null
> = {
  go: goDecl,
  js: jsDecl,
  python: pyDecl,
}

// The node a declaration is seen in: the nearest scope around it (around
// the function or class it names, for that name)
function scopeOf(
  node: SyntaxNode,
  outside: boolean,
  scopes: ReadonlySet<string>,
): SyntaxNode {
  // The tree's top is a scope, and a name is always under it
  let n = node.parent as SyntaxNode
  if (outside) n = n.parent as SyntaxNode
  while (!scopes.has(n.name)) n = n.parent as SyntaxNode
  return n
}

// Every declaration of the file, in the order written
export function declarations(
  tree: Tree,
  src: string,
  lang: DefLang,
): DefSite[] {
  const out: DefSite[] = []
  const names = IDENT_NODES[lang]
  const scopes = SCOPE_NODES[lang]
  const decl = DECL[lang]
  const top = tree.topNode
  tree.iterate({
    enter: (ref) => {
      // import "a/b/c" binds c, the package's usual name
      if (lang === 'go' && ref.name === 'ImportSpec') {
        const spec = ref.node
        const str = spec.getChild('String')
        if (spec.getChild('DefName') || !str) return
        const source = stringValue(src, str)
        out.push({
          name: source.slice(source.lastIndexOf('/') + 1),
          from: str.from,
          to: str.to,
          kind: 'import',
          member: false,
          scope: [top.from, top.to],
          topLevel: true,
          import: { original: '*', source },
        })
        return
      }
      if (!names.has(ref.name) || ref.from === ref.to) return
      const node = ref.node
      const info = decl(node, src)
      if (!info) return
      const scope = scopeOf(node, !!info.outside, scopes)
      out.push({
        name: text(src, node),
        from: node.from,
        to: node.to,
        kind: info.kind,
        member: !!info.member,
        scope: [scope.from, scope.to],
        topLevel:
          !info.member && scope.from === top.from && scope.to === top.to,
        ...(info.import && { import: info.import }),
      })
    },
  })
  return out
}

// What a name means in the file: the declarations found for it (a member
// may have several), none when they are in other files
export function resolveLocal(
  tree: Tree,
  src: string,
  lang: DefLang,
  ident: Ident,
  sites = declarations(tree, src, lang),
): DefSite[] {
  // On a field or a method's own name: that one
  const self = sites.find((s) => s.from === ident.from && s.member)
  if (self) return [self]
  if (ident.member) {
    // obj.name where obj is an import: a name of that module, not a member
    if (ident.qualifier !== undefined && importOf(sites, ident.qualifier))
      return []
    return sites.filter((s) => s.member && s.name === ident.name)
  }
  const scopes = SCOPE_NODES[lang]
  let sawFunction = false
  for (
    let n: SyntaxNode | null = tree.resolveInner(ident.from, 1);
    n;
    n = n.parent
  ) {
    if (!scopes.has(n.name)) continue
    const isClass = n.name === 'ClassDefinition' || n.name === 'ClassBody'
    // A class's body is not seen from its methods (Python: self.name)
    if (isClass && sawFunction) continue
    if (!isClass) sawFunction ||= n.parent !== null
    const at = [n.from, n.to]
    const found = sites.find(
      (s) =>
        !s.member &&
        s.name === ident.name &&
        s.scope[0] === at[0] &&
        s.scope[1] === at[1],
    )
    if (found) return [found]
  }
  return []
}

// The import that binds name at the file's top, if one does
export function importOf(sites: DefSite[], name: string): DefSite | undefined {
  return sites.find((s) => s.kind === 'import' && s.name === name)
}
