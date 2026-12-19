import { describe, expect, it } from 'vitest'
import { formatDateTime } from '../i18n/format'
import { scheduleTime } from './schedules'

describe('scheduleTime', () => {
  it("writes a time in the schedule's own zone", () => {
    const at = '2026-12-19T02:00:00Z'
    expect(scheduleTime(at, 'Asia/Ho_Chi_Minh', 'en')).toBe(
      new Intl.DateTimeFormat('en', {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: 'Asia/Ho_Chi_Minh',
      }).format(Date.parse(at)),
    )
    expect(scheduleTime(at, 'Asia/Ho_Chi_Minh', 'en')).toContain('9:00')
  })

  it("falls back to the device's zone for one it does not know", () => {
    const at = '2026-12-19T02:00:00Z'
    expect(scheduleTime(at, 'Nowhere/Land', 'vi')).toBe(
      formatDateTime(Date.parse(at), 'vi'),
    )
  })

  it('is empty without a time', () => {
    expect(scheduleTime(undefined, 'UTC', 'en')).toBe('')
    expect(scheduleTime('soon', 'UTC', 'en')).toBe('')
  })
})
