import { afterEach, describe, expect, it, vi } from 'vitest'
import { localTimezone, timeZoneChoices } from './time-zones'

function deviceIn(timeZone: string) {
  vi.spyOn(Intl, 'DateTimeFormat').mockImplementation(
    () =>
      ({
        resolvedOptions: () => ({ timeZone }),
      }) as unknown as Intl.DateTimeFormat,
  )
}

afterEach(() => vi.restoreAllMocks())

describe('localTimezone', () => {
  it("is the device's zone, UTC when it cannot be read", () => {
    const real = Intl.DateTimeFormat
    deviceIn('')
    expect(localTimezone()).toBe('UTC')
    vi.spyOn(Intl, 'DateTimeFormat').mockImplementation(() => {
      throw new RangeError('x')
    })
    expect(localTimezone()).toBe('UTC')
    vi.restoreAllMocks()
    expect(Intl.DateTimeFormat).toBe(real)
    expect(localTimezone()).toBe(
      new Intl.DateTimeFormat().resolvedOptions().timeZone,
    )
  })
})

describe('timeZoneChoices', () => {
  it("offers the device's zone, UTC, then every other zone by region", () => {
    deviceIn('Asia/Saigon')
    vi.spyOn(Intl, 'supportedValuesOf').mockReturnValue([
      'America/New_York',
      'Asia/Saigon',
      'Asia/Tokyo',
      'America/Argentina/Salta',
    ])
    expect(timeZoneChoices('Asia/Ho_Chi_Minh')).toEqual({
      device: 'Asia/Saigon',
      plain: ['UTC'],
      regions: [
        {
          region: 'America',
          zones: ['America/Argentina/Salta', 'America/New_York'],
        },
        { region: 'Asia', zones: ['Asia/Ho_Chi_Minh', 'Asia/Tokyo'] },
      ],
    })
  })

  it('offers no zone twice', () => {
    deviceIn('UTC')
    vi.spyOn(Intl, 'supportedValuesOf').mockReturnValue(['UTC', 'Asia/Tokyo'])
    expect(timeZoneChoices('Asia/Tokyo')).toEqual({
      device: 'UTC',
      plain: [],
      regions: [{ region: 'Asia', zones: ['Asia/Tokyo'] }],
    })
  })

  it("keeps the device's, UTC and the one held without the browser's list", () => {
    deviceIn('Asia/Tokyo')
    vi.spyOn(Intl, 'supportedValuesOf').mockImplementation(() => {
      throw new TypeError('x')
    })
    expect(timeZoneChoices('Europe/Berlin')).toEqual({
      device: 'Asia/Tokyo',
      plain: ['UTC'],
      regions: [{ region: 'Europe', zones: ['Europe/Berlin'] }],
    })
  })
})
