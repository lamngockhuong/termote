// The keys that go Back and Forward among the places a Files tab was left
// at, as in VS Code: Alt+Left and Alt+Right (the browser's own Back and
// Forward, taken over while Files has the focus); on macOS Ctrl+- and
// Ctrl+Shift+-, Option+Left being a move by word there. No React.

export type HistoryWay = 'back' | 'forward'

interface KeyLike {
  key: string
  code: string
  altKey: boolean
  ctrlKey: boolean
  metaKey: boolean
  shiftKey: boolean
}

export function historyKeyOf(e: KeyLike, apple: boolean): HistoryWay | null {
  if (apple) {
    if (e.ctrlKey && !e.metaKey && !e.altKey && e.code === 'Minus')
      return e.shiftKey ? 'forward' : 'back'
    return null
  }
  if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return null
  if (e.key === 'ArrowLeft') return 'back'
  if (e.key === 'ArrowRight') return 'forward'
  return null
}
