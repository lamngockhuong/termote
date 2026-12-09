// What a terminal receives when an input method replaces text it already
// sent: the macOS Vietnamese input methods in WebKit (Safari, the desktop
// app) type a word by replacing it whole on every key ("vie" -> "viê"),
// with no composition. Only the changed tail goes: a DEL for each character
// of the old text after the part both share, then the new characters.
export function replacementInput(replaced: string, data: string): string {
  const before = Array.from(replaced)
  const after = Array.from(data)
  let same = 0
  while (
    same < before.length &&
    same < after.length &&
    before[same] === after[same]
  )
    same++
  return '\x7f'.repeat(before.length - same) + after.slice(same).join('')
}
