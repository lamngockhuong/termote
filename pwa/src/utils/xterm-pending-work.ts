import type { Terminal } from '@xterm/xterm'

// Work xterm.js 6.0 (and @xterm/addon-webgl 0.19) leaves queued past
// dispose. A page that is hidden runs neither animation frames nor idle
// callbacks, so each terminal disposed while the window is hidden or
// covered stays in memory, its DOM, buffer and texture atlas included,
// until the page is shown again:
// - the overview ruler (on with `overviewRuler`) queues an animation frame
//   on every viewport change, and the selection one on every selection
//   change, and neither cancels it when disposed;
// - a texture atlas warms up (draws ASCII ahead) through an idle task queue
//   of its own that nothing clears.
// Both reach private fields: a field that is gone (another xterm.js
// version) leaves things as they are, and the tests read the real modules,
// so an upgrade that renames one fails there.

interface TerminalInternals {
  _core?: {
    _overviewRulerRenderer?: { _animationFrame?: number }
    _selectionService?: { _refreshAnimationFrame?: number }
  }
}

// Cancels the animation frames the overview ruler and the selection left
// queued. Called after term.dispose(), when nothing can queue another.
export function cancelLeftFrames(term: Terminal): void {
  const core = (term as unknown as TerminalInternals)._core
  const win = term.element?.ownerDocument.defaultView ?? window
  const ruler = core?._overviewRulerRenderer
  if (ruler?._animationFrame !== undefined) {
    win.cancelAnimationFrame(ruler._animationFrame)
    ruler._animationFrame = undefined
  }
  const selection = core?._selectionService
  if (selection?._refreshAnimationFrame !== undefined) {
    win.cancelAnimationFrame(selection._refreshAnimationFrame)
    selection._refreshAnimationFrame = undefined
  }
}

interface AtlasLike {
  warmUp?: () => void
  _didWarmUp?: boolean
}

interface WebglAddonInternals {
  _renderer?: { _charAtlas?: AtlasLike }
}

const patched = new WeakSet<object>()

// Makes the texture atlas class skip its warm-up: glyphs are then drawn
// into the atlas when a frame first shows them, as any glyph past ASCII
// already is. Reached through the addon's atlas, so the atlas that first
// shows the class has already queued its warm-up; every later one queues
// none.
export function skipAtlasWarmUp(addon: unknown): void {
  const atlas = (addon as WebglAddonInternals | null)?._renderer?._charAtlas
  if (!atlas) return
  const proto = Object.getPrototypeOf(atlas) as AtlasLike | null
  if (!proto || patched.has(proto) || typeof proto.warmUp !== 'function') {
    return
  }
  patched.add(proto)
  proto.warmUp = function (this: AtlasLike) {
    this._didWarmUp = true
  }
}
