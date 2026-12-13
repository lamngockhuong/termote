import type { Terminal } from '@xterm/xterm'

// Android soft keyboards (Gboard, Samsung, SwiftKey) send almost every key as
// an IME edit of xterm's hidden textarea (keydown keyCode 229), not as keys.
// xterm.js 6 then guesses the input from the textarea and gets it wrong:
// one DEL however many characters went, the whole textarea again when an
// autocorrect keeps its length, nothing while a word is being composed (it
// shows up only when the word ends), and once the textarea is empty a
// Backspace has nothing to delete, so it sends nothing at all.
//
// On Android this takes the textarea over: every edit is the difference
// between its text before (read at beforeinput, as xterm also clears it) and
// after, sent at once as that many DELs plus the new text, through
// term.input so it takes onData's path (view-only, Herdr reply filtering).
// The textarea always starts with SENTINEL, so a Backspace always has
// something to delete. The word being typed stays in it, since a keyboard
// that replaces it with a suggestion or adds a tone mark deletes as many
// characters as it changes; once it ends, it stays too, as the word before,
// or the keyboard reads the textarea as the start of a sentence and
// capitalizes the next word.
// Real keys (Enter, a hardware keyboard, toolbar keys) are still xterm's.

// One character for Backspace to delete; a space reads as the start of a word
// to the keyboard, so it does not join the next word to it.
export const SENTINEL = ' '

const DEL = '\x7f'

// Keys that change no text: they leave the word kept in the textarea alone.
const MODIFIERS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'CapsLock'])

// What to send for the textarea going from `before` to `after`: a DEL for each
// character after their common start, then the rest of `after`. The terminal's
// cursor is at the end of what was typed, so an edit in the middle is retyped
// from there. Characters are code points, so an emoji is one DEL.
export function textareaEdit(before: string, after: string): string {
  const a = Array.from(before)
  const b = Array.from(after)
  let i = 0
  while (i < a.length && i < b.length && a[i] === b[i]) i++
  return DEL.repeat(a.length - i) + b.slice(i).join('')
}

// Takes over the textarea of an opened terminal; returns the undo.
export function attachAndroidInput(term: Terminal): () => void {
  const ta = term.textarea
  const host = term.element
  if (!ta || !host) return () => {}

  let composing = false
  let last = ''
  const put = (value: string) => {
    ta.value = value
    ta.setSelectionRange(value.length, value.length)
    last = value
  }
  const reset = () => {
    if (!composing) put(SENTINEL)
  }
  // After an edit: a word not ended yet stays as it is; an ended word stays
  // with the whitespace after it, but not the words before it.
  const settle = () => {
    if (composing || /\S$/.test(ta.value)) return
    put(SENTINEL + (/\S+\s+$/.exec(ta.value)?.[0] ?? ''))
  }
  const flush = () => {
    const now = ta.value
    const data = textareaEdit(last, now)
    last = now
    if (data) term.input(data, true)
  }

  // Capture on an ancestor runs before xterm's own listeners on the
  // textarea; stopping the event there keeps xterm from sending it too.
  const own = (e: Event) => {
    if (e.target !== ta) return false
    e.stopPropagation()
    return true
  }
  const listeners: [string, (e: Event) => void][] = [
    [
      'keydown',
      (e) => {
        const k = e as KeyboardEvent
        // A key the keyboard edits the textarea for: the edit is ours. Any
        // other key goes on to xterm (not prevented: that would stop the edit).
        if (k.keyCode === 229 || k.isComposing) {
          own(e)
          return
        }
        if (e.target !== ta || composing || MODIFIERS.has(k.key)) return
        // xterm changes the line without the textarea: a Backspace takes the
        // last character of the word kept, any other key ends the word.
        const chars = Array.from(ta.value)
        if (k.key === 'Backspace' && chars.length > 1)
          put(chars.slice(0, -1).join(''))
        else reset()
      },
    ],
    [
      'keyup',
      (e) => {
        // xterm clears the textarea after Enter and Ctrl+C
        if (e.target === ta && ta.value === '') reset()
      },
    ],
    [
      'beforeinput',
      (e) => {
        if (e.target === ta) last = ta.value
      },
    ],
    [
      'input',
      (e) => {
        if (!own(e)) return
        flush()
        // Deleted past the start of the textarea: a word being composed is
        // gone with it, and the keyboard may never end its composition, so
        // put SENTINEL back now or the next Backspace has nothing to delete.
        if (ta.value === '') composing = false
        settle()
      },
    ],
    [
      'compositionstart',
      (e) => {
        if (own(e)) composing = true
      },
    ],
    ['compositionupdate', own],
    [
      'compositionend',
      (e) => {
        if (!own(e)) return
        composing = false
        flush()
        // SwiftKey adds a tone mark in a composition of the word so far and
        // ends it at once: the word goes on.
        settle()
      },
    ],
    [
      'focus',
      (e) => {
        // xterm empties the textarea on blur
        if (e.target === ta) reset()
      },
    ],
  ]
  for (const [type, fn] of listeners) host.addEventListener(type, fn, true)
  reset()
  return () => {
    for (const [type, fn] of listeners) host.removeEventListener(type, fn, true)
  }
}
