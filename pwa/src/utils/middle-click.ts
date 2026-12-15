// A middle click the page acted on (a definition opened in a new tab): what
// the button does by itself after its mousedown is swallowed, the paste of
// the primary selection into an editor on Linux (on mouseup) and the click
// that follows. Called from that mousedown, whose own default (autoscroll on
// Windows) the caller prevents. The listeners go once the click is over, or
// after a second when it never ends here (the button let go elsewhere).

const GIVE_UP_MS = 1000

export function swallowMiddleClick(target: Window = window) {
  const stop = (e: Event) => {
    if (e.type !== 'paste' && (e as MouseEvent).button !== 1) return
    e.preventDefault()
    e.stopImmediatePropagation()
    // The click ends the gesture: a paste it triggers comes before it
    if (e.type === 'auxclick') setTimeout(done, 0)
  }
  const types = ['mouseup', 'auxclick', 'paste']
  for (const t of types) target.addEventListener(t, stop, true)
  const timer = setTimeout(done, GIVE_UP_MS)
  function done() {
    clearTimeout(timer)
    for (const t of types) target.removeEventListener(t, stop, true)
  }
}
