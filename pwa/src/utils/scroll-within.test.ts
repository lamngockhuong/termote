import { afterEach, describe, expect, it } from 'vitest'
import { scrollWithin } from './scroll-within'

afterEach(() => {
  document.body.innerHTML = ''
})

const byId = (id: string) => document.getElementById(id) as HTMLElement

// Boxes laid out at [left, top, width, height] on the page when nothing has
// scrolled; one inside a scrolled box moves with it
function layOut(html: string, places: Record<string, number[]>) {
  document.body.innerHTML = html
  for (const [id, [x, y, w, h]] of Object.entries(places)) {
    const el = byId(id)
    const rect = () => {
      let [left, top] = [x, y]
      for (let p = el.parentElement; p; p = p.parentElement) {
        left -= p.scrollLeft
        top -= p.scrollTop
      }
      return new DOMRect(left, top, w, h)
    }
    el.getBoundingClientRect = rect
    el.getClientRects = () => [rect()] as unknown as DOMRectList
  }
}

const HTML =
  '<div id="app"><div id="root"><div id="table"><p id="p">text</p></div></div></div>'
const offsets = (id: string) => [byId(id).scrollLeft, byId(id).scrollTop]

describe('scrollWithin', () => {
  it('brings an element to the top of the box, leaving what is around it', () => {
    layOut(HTML, {
      app: [0, 0, 300, 300],
      root: [0, 100, 300, 200],
      table: [0, 700, 300, 50],
      p: [0, 700, 100, 50],
    })
    scrollWithin(byId('root'), byId('p'), 'start')
    expect(offsets('table')).toEqual([0, 0])
    expect(offsets('root')).toEqual([0, 600])
    expect(offsets('app')).toEqual([0, 0])
  })

  it('brings a range to the middle, through a box of its own that cuts it', () => {
    layOut(HTML, {
      root: [0, 100, 300, 200],
      table: [0, 700, 300, 50],
      p: [0, 900, 100, 20],
    })
    const range = document.createRange()
    range.selectNodeContents(byId('p').firstChild as Text)
    range.getBoundingClientRect = () => byId('p').getBoundingClientRect()
    range.getClientRects = () => byId('p').getClientRects()
    scrollWithin(byId('root'), range, 'center')
    expect(offsets('table')).toEqual([0, 185])
    expect(offsets('root')).toEqual([0, 525])
  })

  it.each([
    ['past the right edge', [500, 100, 100, 200], 300],
    ['past the left edge', [-80, 100, 50, 200], -80],
    ['already in sight', [20, 100, 50, 200], 0],
    ['wider than the box and across it', [-10, 100, 500, 200], 0],
  ])('goes sideways only as far as it takes: %s', (_, place, left) => {
    layOut(HTML, { root: [0, 100, 300, 200], p: place })
    byId('root').replaceChildren(byId('p'))
    scrollWithin(byId('root'), byId('p'), 'start')
    expect(offsets('root')).toEqual([left, 0])
  })

  it('stays where it is for what is not laid out', () => {
    layOut(HTML, { root: [0, 100, 300, 200] })
    scrollWithin(byId('root'), byId('p'), 'start')
    expect(offsets('root')).toEqual([0, 0])
  })
})
