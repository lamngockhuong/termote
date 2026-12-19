import { describe, expect, it } from 'vitest'
import { FIVE_FIELDS, nextRuns, parseCron, zoneFormat } from './cron'

// Thursday 2026-12-17, 08:00 UTC
const NOW = Date.parse('2026-12-17T08:00:00Z')

const next = (expr: string, count = 2, zone = 'UTC', from = NOW) => {
  const cron = parseCron(expr)
  if (typeof cron === 'string') throw new Error(cron)
  const fmt = zoneFormat(zone)
  if (!fmt) throw new Error(zone)
  return nextRuns(cron, fmt, from, count)
}

describe('the demo cron', () => {
  it('reads lists, ranges, steps and Sunday as 7', () => {
    expect(next('5,10 8 * * *')).toEqual([
      '2026-12-17T08:05:00.000Z',
      '2026-12-17T08:10:00.000Z',
    ])
    expect(next('0 0 * * 7', 1)).toEqual(['2026-12-20T00:00:00.000Z'])
    expect(next('0 12 1/10 * *')).toEqual([
      '2026-12-21T12:00:00.000Z',
      '2026-12-31T12:00:00.000Z',
    ])
    // Either day fits when both are restricted
    expect(next('0 0 1 * 1', 2)).toEqual([
      '2026-12-21T00:00:00.000Z',
      '2026-12-28T00:00:00.000Z',
    ])
    expect(next('0 0 * 2 *', 1)).toEqual(['2027-02-01T00:00:00.000Z'])
  })

  it('reads names and macros as the server does', () => {
    expect(next('@daily', 1)).toEqual(['2026-12-18T00:00:00.000Z'])
    expect(next('@HOURLY', 1)).toEqual(['2026-12-17T09:00:00.000Z'])
    expect(next('@weekly', 1)).toEqual(['2026-12-20T00:00:00.000Z'])
    expect(next('@monthly', 1)).toEqual(['2027-01-01T00:00:00.000Z'])
    expect(next('@yearly', 1)).toEqual(next('@annually', 1))
    expect(next('@midnight', 1)).toEqual(next('@daily', 1))
    expect(next('0 9 * * MON', 1)).toEqual(['2026-12-21T09:00:00.000Z'])
    expect(next('0 9 1 jan-feb *', 1)).toEqual(['2027-01-01T09:00:00.000Z'])
  })

  it('takes a day matching both when either day starts with *', () => {
    // */2: an odd day of the month that is a Monday too, never Dec 28
    expect(next('0 9 */2 * 1', 2)).toEqual([
      '2026-12-21T09:00:00.000Z',
      '2027-01-11T09:00:00.000Z',
    ])
    // 1/2 stops at Saturday; 7/2 starts from Sunday
    expect(next('0 9 * * 1/2', 3)).toEqual([
      '2026-12-18T09:00:00.000Z',
      '2026-12-21T09:00:00.000Z',
      '2026-12-23T09:00:00.000Z',
    ])
    expect(next('0 9 * * 7/2', 2)).toEqual([
      '2026-12-17T09:00:00.000Z',
      '2026-12-19T09:00:00.000Z',
    ])
    expect(next('0 9 * * 5-7', 3)).toEqual([
      '2026-12-18T09:00:00.000Z',
      '2026-12-19T09:00:00.000Z',
      '2026-12-20T09:00:00.000Z',
    ])
  })

  it('finds a sparse day years ahead, five times', () => {
    const leap = next(
      '0 0 29 2 *',
      5,
      'UTC',
      Date.parse('2028-03-01T00:00:00Z'),
    )
    expect(leap).toEqual([
      '2032-02-29T00:00:00.000Z',
      '2036-02-29T00:00:00.000Z',
      '2040-02-29T00:00:00.000Z',
      '2044-02-29T00:00:00.000Z',
      '2048-02-29T00:00:00.000Z',
    ])
    expect(next('0 0 30 2 *', 1)).toEqual([])
  })

  it('runs a skipped time at the jump, and a repeated one once', () => {
    const ny = 'America/New_York'
    // 2026-03-08: 02:00 EST jumps to 03:00 EDT (07:00Z)
    expect(
      next('30 2 * * *', 2, ny, Date.parse('2026-03-08T05:00:00Z')),
    ).toEqual(['2026-03-08T07:00:00.000Z', '2026-03-09T06:30:00.000Z'])
    expect(
      next('*/15 2 * * *', 2, ny, Date.parse('2026-03-08T05:00:00Z')),
    ).toEqual(['2026-03-08T07:00:00.000Z', '2026-03-09T06:00:00.000Z'])
    // Berlin, 2026-03-29: 02:00 CET jumps to 03:00 CEST (01:00Z)
    expect(
      next(
        '30 2 * * *',
        1,
        'Europe/Berlin',
        Date.parse('2026-03-28T12:00:00Z'),
      ),
    ).toEqual(['2026-03-29T01:00:00.000Z'])
    // 2026-11-01: 01:30 comes twice in New York, runs once
    expect(
      next('30 1 * * *', 2, ny, Date.parse('2026-11-01T04:00:00Z')),
    ).toEqual(['2026-11-01T05:30:00.000Z', '2026-11-02T06:30:00.000Z'])
  })

  it.each([
    '* * * *',
    '',
    'x * * * *',
    '60 * * * *',
    '* 24 * * *',
    '* * 0 * *',
    '* * * 13 *',
    '* * * * 8',
    '5-1 * * * *',
    '1-x * * * *',
    '*/0 * * * *',
    '*/60 * * * *',
    '*/x * * * *',
    '0 0 * * MOO',
    `${'1,'.repeat(100)}1 * * * *`,
  ])('refuses %s', (expr) => {
    expect(typeof parseCron(expr)).toBe('string')
  })

  it('says why', () => {
    expect(parseCron('1 2')).toBe(FIVE_FIELDS)
    expect(zoneFormat('')).toBeNull()
    expect(zoneFormat('Mars/Base')).toBeNull()
  })
})
