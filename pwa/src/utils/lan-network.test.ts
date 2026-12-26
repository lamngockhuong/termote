import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  forgetCutsOff,
  type LanNetworkRef,
  type LanNetworkView,
  lanLaterKey,
  lanPutOff,
  opensOverLan,
  parseLanRef,
  parseLanView,
  readLanLater,
  sameLanRef,
  saveLanLater,
  shownLanView,
} from './lan-network'

const desktop = vi.hoisted(() => ({ on: false }))
vi.mock('./desktop', () => ({ isDesktop: () => desktop.on }))

const ref = (o: Partial<LanNetworkRef> = {}): LanNetworkRef => ({
  id: 'n1',
  trust: 'ok',
  noAuth: false,
  blocking: false,
  ...o,
})

afterEach(() => {
  desktop.on = false
  sessionStorage.clear()
  vi.restoreAllMocks()
})

describe('parseLanRef', () => {
  it('reads none from a server that says nothing', () => {
    for (const v of [undefined, null, 'x', {}, { id: 3 }])
      expect(parseLanRef(v)).toBeUndefined()
  })

  it('types every field, an unknown reason as not trustable', () => {
    expect(parseLanRef({ ...ref({ trust: 'local_only' }), mac: 'x' })).toEqual(
      ref({ trust: 'local_only' }),
    )
    expect(parseLanRef({ id: 'n1', trust: 'later' })).toEqual(
      ref({ trust: 'unidentified' }),
    )
  })

  it('compares every field', () => {
    expect(sameLanRef(undefined, undefined)).toBe(true)
    expect(sameLanRef(ref(), ref())).toBe(true)
    expect(sameLanRef(ref(), undefined)).toBe(false)
    expect(sameLanRef(ref(), ref({ blocking: true }))).toBe(false)
  })
})

describe('parseLanView', () => {
  it('fills what is missing', () => {
    expect(parseLanView({ block: true })).toEqual({
      state: 'unsupported',
      block: true,
      fileUnusable: false,
      networks: [],
      unidentified: [],
    })
  })

  it('reads the lists', () => {
    const v = parseLanView({
      state: 'unknown',
      networks: [
        { id: 'a', subnet: '192.0.2.0/24', addedAt: 'x', inUse: true },
      ],
      unidentified: [{ card: 'tun0', subnet: '198.51.100.0/24' }],
    })
    expect(v.networks[0]).toEqual({
      id: 'a',
      subnet: '192.0.2.0/24',
      addedAt: 'x',
      inUse: true,
    })
    expect(v.unidentified[0].card).toBe('tun0')
  })
})

describe('shownLanView', () => {
  it('is nothing on a system without networks, unless blocking is saved', () => {
    expect(shownLanView(parseLanView({}))).toBeNull()
    expect(shownLanView(parseLanView({ block: true }))?.block).toBe(true)
    expect(shownLanView(parseLanView({ state: 'offline' }))).not.toBeNull()
  })
})

describe('Later', () => {
  it('holds for this network only', () => {
    saveLanLater([], lanLaterKey(ref()))
    const later = readLanLater()
    expect(later).toEqual(['n1'])
    expect(lanPutOff(ref(), later)).toBe(true)
    // Refused since: less to warn about
    expect(lanPutOff(ref({ blocking: true }), later)).toBe(true)
    expect(lanPutOff(ref({ id: 'n2' }), later)).toBe(false)
  })

  it('comes back once other machines are let in again', () => {
    const later = [lanLaterKey(ref({ blocking: true }))]
    expect(lanPutOff(ref({ blocking: true }), later)).toBe(true)
    expect(lanPutOff(ref(), later)).toBe(false)
  })

  it('never holds without sign-in, unless other machines are refused', () => {
    expect(lanPutOff(ref({ noAuth: true }), ['n1'])).toBe(false)
    expect(lanPutOff(ref({ noAuth: true, blocking: true }), ['n1'])).toBe(true)
  })

  it('goes without storage', () => {
    const fail = () => {
      throw new Error('denied')
    }
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(fail)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(fail)
    expect(saveLanLater([], 'n1')).toEqual(['n1'])
    expect(readLanLater()).toEqual([])
  })

  it('holds for the latest few networks', () => {
    let later: string[] = []
    for (let i = 0; i < 10; i++) later = saveLanLater(later, `n${i}`)
    later = saveLanLater(later, 'n5')
    expect(later).toEqual(['n2', 'n3', 'n4', 'n6', 'n7', 'n8', 'n9', 'n5'])
    expect(readLanLater()).toEqual(later)
  })
})

const at = (href: string) => new URL(href)

describe('opensOverLan', () => {
  it.each([
    ['http://192.0.2.7:7680/', true],
    ['http://box.local:7680/', true],
    ['http://[2001:db8::7]:7680/', true],
    ['http://127.0.0.1:7680/', false],
    ['http://127.1.2.3:7680/', false],
    ['http://localhost:7680/', false],
    ['http://app.localhost:7680/', false],
    ['http://[::1]:7680/', false],
    // Behind a proxy on the machine itself
    ['https://box.tailnet.ts.net/', false],
  ])('%s: %s', (href, want) => {
    expect(opensOverLan(at(href))).toBe(want)
  })

  it('is never the desktop app', () => {
    desktop.on = true
    expect(opensOverLan(at('http://192.0.2.7/'))).toBe(false)
  })

  it("reads this page's address", () => {
    expect(opensOverLan()).toBe(false)
  })
})

describe('forgetCutsOff', () => {
  const net = { id: 'a', subnet: '192.0.2.0/24', addedAt: '', inUse: true }
  const view = (o: Partial<LanNetworkView> = {}): LanNetworkView => ({
    state: 'trusted',
    block: false,
    fileUnusable: false,
    networks: [net],
    unidentified: [],
    ...o,
  })
  const lan = at('http://192.0.2.7:7680/')

  it('no longer trusting the network in use, while blocking', () => {
    expect(forgetCutsOff(view({ block: true }), net, lan)).toBe(true)
    expect(forgetCutsOff(view(), net, lan)).toBe(false)
    expect(
      forgetCutsOff(view({ block: true }), { ...net, inUse: false }, lan),
    ).toBe(false)
    expect(forgetCutsOff(view({ block: true }), net)).toBe(false)
  })
})
