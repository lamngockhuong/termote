import { describe, expect, it } from 'vitest'
import prefsGo from '../../../desktop/internal/core/prefs.go?raw'
import schemaJson from '../../../server/pwa_settings_schema.json?raw'
import { LOCALES } from './languages'

// The offered languages are written down three times more than in LOCALES: the
// service worker's words (src/sw/notify-sw.test.ts) and these two.
describe('the lists of offered languages', () => {
  it('are the same in the settings schema', () => {
    const { keys } = JSON.parse(schemaJson) as {
      keys: { key: string; values?: string[] }[]
    }
    const language = keys.find((s) => s.key === 'language')
    expect(language?.values).toEqual(['auto', ...LOCALES])
  })

  it('are the same in the desktop app', () => {
    const list = prefsGo.match(/^\s*locales\s*=\s*\[\]string(\{.*\})$/m)?.[1]
    expect(list?.match(/"[^"]*"/g)?.map((s) => JSON.parse(s))).toEqual([
      ...LOCALES,
    ])
  })
})
