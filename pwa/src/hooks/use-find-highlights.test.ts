import { renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  FIND_CURRENT,
  FIND_CURRENT_ATTR,
  FIND_HIGHLIGHT,
  highlightsSupported,
  MAX_PAINTED,
  paintedWindow,
  useFindHighlights,
} from './use-find-highlights'

// jsdom has no Highlight API: a registry of sets stands in for it
class FakeHighlight extends Set<Range> {}

function stubHighlights() {
  const registry = new Map<string, FakeHighlight>()
  vi.stubGlobal('Highlight', FakeHighlight)
  vi.stubGlobal('CSS', { highlights: registry })
  return registry
}

function rangeIn(text: string) {
  const p = document.createElement('p')
  p.textContent = text
  document.body.append(p)
  const r = document.createRange()
  r.selectNodeContents(p.firstChild as Text)
  return r
}

describe('paintedWindow', () => {
  it('paints around the current match, within the matches', () => {
    expect(paintedWindow(10, 3)).toEqual([0, 10])
    const half = MAX_PAINTED / 2
    expect(paintedWindow(10_000, 5000)).toEqual([5000 - half, 5000 + half])
    expect(paintedWindow(10_000, 9999)).toEqual([10_000 - MAX_PAINTED, 10_000])
  })
})

describe('useFindHighlights', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('paints the matches and the current one, replaces them, and clears them on unmount', () => {
    const registry = stubHighlights()
    expect(highlightsSupported()).toBe(true)
    const a = rangeIn('a')
    const b = rangeIn('b')
    const h = renderHook(() => useFindHighlights())
    h.result.current([a, b], b)
    expect([...(registry.get(FIND_HIGHLIGHT) ?? [])]).toEqual([a, b])
    expect([...(registry.get(FIND_CURRENT) ?? [])]).toEqual([b])
    h.result.current([a], a)
    expect([...(registry.get(FIND_HIGHLIGHT) ?? [])]).toEqual([a])
    expect([...(registry.get(FIND_CURRENT) ?? [])]).toEqual([a])
    h.unmount()
    expect(registry.has(FIND_HIGHLIGHT)).toBe(false)
    expect(registry.has(FIND_CURRENT)).toBe(false)
  })

  it("never clears another view's matches", () => {
    const registry = stubHighlights()
    const a = rangeIn('a')
    const b = rangeIn('b')
    const one = renderHook(() => useFindHighlights())
    const two = renderHook(() => useFindHighlights())
    one.result.current([a], null)
    two.result.current([b], null)
    one.unmount()
    expect([...(registry.get(FIND_HIGHLIGHT) ?? [])]).toEqual([b])
    two.unmount()
  })

  it('without the API, boxes the element of the current match only', () => {
    expect(highlightsSupported()).toBe(false)
    const a = rangeIn('a')
    const b = rangeIn('b')
    const h = renderHook(() => useFindHighlights())
    h.result.current([a, b], a)
    const pa = a.startContainer.parentElement as Element
    const pb = b.startContainer.parentElement as Element
    expect(pa).toHaveAttribute(FIND_CURRENT_ATTR)
    h.result.current([a, b], b)
    expect(pa).not.toHaveAttribute(FIND_CURRENT_ATTR)
    expect(pb).toHaveAttribute(FIND_CURRENT_ATTR)
    // The same one again changes nothing
    h.result.current([a, b], b)
    expect(pb).toHaveAttribute(FIND_CURRENT_ATTR)
    h.unmount()
    expect(pb).not.toHaveAttribute(FIND_CURRENT_ATTR)
  })
})
