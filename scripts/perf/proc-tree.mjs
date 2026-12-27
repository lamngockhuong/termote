// Which processes belong to a copy the run launched on macOS and Linux, and
// the kind each counts under. A process is { pid, ppid, start, responsible?,
// name, args }; its start is a number that only grows (ticks, microseconds).

// The tree under root ({ pid, start }), root included. A child counts only
// when it started after its parent (PIDs are given again), and on macOS so
// does a process root is responsible for: launchd starts WebKit's helpers, so
// their parent says nothing. With known (pid -> start, an earlier listing),
// those of them still running are in it even when root has ended.
export function treeOf(list, root, known = new Map()) {
  const children = new Map()
  for (const p of list) children.set(p.ppid, [...(children.get(p.ppid) ?? []), p])
  const tree = new Map()
  const queue = list.filter((p) => known.get(p.pid) === p.start)
  const self = list.find((p) => p.pid === root.pid && p.start === root.start)
  if (self) queue.push(self, ...list.filter((p) => p.responsible === root.pid && p.start >= self.start))
  while (queue.length) {
    const p = queue.shift()
    if (tree.has(p.pid)) continue
    tree.set(p.pid, p)
    for (const c of children.get(p.pid) ?? []) if (c.start >= p.start) queue.push(c)
  }
  return tree
}

const WEBKIT = [
  [/^(com\.apple\.WebKit\.WebContent|WebKitWebProcess)/, 'webkit web'],
  [/^(com\.apple\.WebKit\.GPU|WebKitGPUProcess)/, 'webkit gpu'],
  [/^(com\.apple\.WebKit\.Networking|WebKitNetworkProcess)/, 'webkit network'],
]
// The kind of a process of the tree under root: Chromium's by the names
// sample.ps1 gives them, WebKit's by what they do, and for the rest a file
// name, which names a program and no user or path
export function kindOf(p, root) {
  if (p.args[1] === 'desktop-link') return 'desktop-link'
  const webkit = WEBKIT.find(([re]) => re.test(p.name))
  if (webkit) return webkit[1]
  if (/^(google[ -])?chrom/i.test(p.name)) {
    if (/crashpad/i.test(p.name)) return 'chrome crashpad-handler'
    const flag = (f) => p.args.find((a) => a.startsWith(`${f}=`))?.slice(f.length + 1)
    const type = flag('--type')
    if (!type) return 'chrome browser'
    if (type === 'gpu-process') return 'chrome gpu'
    if (type !== 'utility') return `chrome ${type}`
    const sub = flag('--utility-sub-type') ?? ''
    if (sub.startsWith('network.')) return 'chrome network'
    return sub.startsWith('storage.') ? 'chrome storage' : 'chrome utility'
  }
  if (p.pid === root.pid) return 'app'
  return `other (${p.name})`
}
