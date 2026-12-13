import addonSource from '@xterm/addon-webgl/lib/addon-webgl.mjs?raw'
import { Terminal } from '@xterm/xterm'
import xtermSource from '@xterm/xterm/lib/xterm.mjs?raw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cancelLeftFrames, skipAtlasWarmUp } from './xterm-pending-work'

afterEach(() => {
  vi.restoreAllMocks()
  document.body.replaceChildren()
})

type Internals = {
  _core: {
    _overviewRulerRenderer?: { _animationFrame?: number }
    _selectionService?: { _refreshAnimationFrame?: number }
  }
}

function openTerminal(options: ConstructorParameters<typeof Terminal>[0]) {
  const term = new Terminal(options)
  const host = document.createElement('div')
  document.body.append(host)
  term.open(host)
  return term
}

describe('cancelLeftFrames', () => {
  it('reaches the selection of the installed xterm.js', () => {
    // A rename in another xterm.js version fails here, not in a user's memory
    for (const name of ['_selectionService', '_refreshAnimationFrame']) {
      expect(xtermSource).toContain(name)
    }
    const term = openTerminal({})
    expect((term as unknown as Internals)._core._selectionService).toBeDefined()
    term.dispose()
  })

  it('cancels the frame the selection left queued past dispose', () => {
    const term = openTerminal({})
    term.dispose()
    const selection = (term as unknown as Internals)._core._selectionService!
    selection._refreshAnimationFrame = 7
    const cancel = vi.spyOn(window, 'cancelAnimationFrame')
    cancelLeftFrames(term)
    expect(cancel).toHaveBeenCalledWith(7)
    expect(selection._refreshAnimationFrame).toBeUndefined()
  })

  it('reaches the ruler of the installed xterm.js', () => {
    const term = openTerminal({ overviewRuler: { width: 8 } })
    // A rename in another xterm.js version fails here, not in a user's memory
    const ruler = (term as unknown as Internals)._core._overviewRulerRenderer
    expect(ruler).toBeDefined()
    expect(ruler).toHaveProperty('_animationFrame')
    term.dispose()
  })

  it('cancels the frame the ruler left queued past dispose', () => {
    // open() queues a refresh; dispose() leaves it queued
    const term = openTerminal({ overviewRuler: { width: 8 } })
    term.dispose()
    const ruler = (term as unknown as Internals)._core._overviewRulerRenderer!
    const frame = ruler._animationFrame
    expect(frame).toBeDefined()
    const cancel = vi.spyOn(window, 'cancelAnimationFrame')
    cancelLeftFrames(term)
    expect(cancel).toHaveBeenCalledWith(frame)
    expect(ruler._animationFrame).toBeUndefined()
  })

  it('does nothing without a queued frame or a ruler', () => {
    const withRuler = openTerminal({ overviewRuler: { width: 8 } })
    withRuler.dispose()
    cancelLeftFrames(withRuler)
    const plain = new Terminal()
    plain.dispose()
    // dispose() cancels frames of its own
    const cancel = vi.spyOn(window, 'cancelAnimationFrame')
    cancelLeftFrames(withRuler)
    cancelLeftFrames(plain)
    cancelLeftFrames({} as Terminal)
    expect(cancel).not.toHaveBeenCalled()
  })
})

describe('skipAtlasWarmUp', () => {
  it('reaches warmUp on the atlas class of the installed addon', () => {
    // The bundle is minified: the names the patch relies on are kept
    const src = addonSource
    for (const name of ['_renderer', '_charAtlas', 'warmUp', '_didWarmUp']) {
      expect(src).toContain(name)
    }
  })

  it('turns warm-up off for every atlas of the class, once', () => {
    const queued: number[] = []
    class Atlas {
      _didWarmUp = false
      warmUp() {
        queued.push(1)
      }
    }
    const original = Atlas.prototype.warmUp
    const first = new Atlas()
    skipAtlasWarmUp({ _renderer: { _charAtlas: first } })
    const patchedWarmUp = Atlas.prototype.warmUp
    expect(patchedWarmUp).not.toBe(original)
    skipAtlasWarmUp({ _renderer: { _charAtlas: new Atlas() } })
    expect(Atlas.prototype.warmUp).toBe(patchedWarmUp)
    const later = new Atlas()
    later.warmUp()
    expect(queued).toEqual([])
    expect(later._didWarmUp).toBe(true)
  })

  it('leaves an addon without an atlas or warmUp as it is', () => {
    expect(() => skipAtlasWarmUp(null)).not.toThrow()
    expect(() => skipAtlasWarmUp({})).not.toThrow()
    expect(() => skipAtlasWarmUp({ _renderer: {} })).not.toThrow()
    const bare = { _renderer: { _charAtlas: Object.create(null) } }
    expect(() => skipAtlasWarmUp(bare)).not.toThrow()
    class NoWarmUp {}
    skipAtlasWarmUp({ _renderer: { _charAtlas: new NoWarmUp() } })
    expect('warmUp' in NoWarmUp.prototype).toBe(false)
  })
})
