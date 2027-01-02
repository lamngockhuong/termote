import { describe, expect, it } from 'vitest'
import { LANGUAGES } from '.'
import { catalogStatus, LOADERS } from './catalogs'
import { en, type Messages } from './messages/en'
import type { PartialTranslation } from './messages/types'
import { vi } from './messages/vi'

const placeholders = (text: string) =>
  [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
const tags = (text: string) =>
  [...text.matchAll(/<(\w+)>/g)].map((m) => m[1]).sort()

// What is wrong in a catalog that may lack keys: a key English does not have,
// placeholders or tags other than the English ones
function catalogProblems(messages: Record<string, string>): string[] {
  const english: Record<string, string> = en
  return Object.entries(messages).flatMap(([key, text]) => {
    const source = Object.hasOwn(english, key) ? english[key] : undefined
    if (source === undefined) return [`${key}: not an English key`]
    const same = (read: (text: string) => string[]) =>
      read(text).join() === read(source).join()
    return same(placeholders) && same(tags)
      ? []
      : [`${key}: other placeholders or tags`]
  })
}

describe('messages', () => {
  const viMessages: Record<string, string> = vi

  it('every Vietnamese message has the English placeholders and tags', () => {
    for (const [key, text] of Object.entries(viMessages)) {
      const source =
        (en as Record<string, string>)[key] ??
        (en as Record<string, string>)[key.replace(/_other$/, '_one')]
      expect(placeholders(text), key).toEqual(placeholders(source))
      expect(tags(text), key).toEqual(tags(source))
    }
  })

  it('every English key is translated (but _one forms)', () => {
    const missing = Object.keys(en).filter(
      (k) => !k.endsWith('_one') && !(k in viMessages),
    )
    expect(missing).toEqual([])
  })

  it('every key is named after its area', () => {
    for (const key of Object.keys(en)) expect(key).toMatch(/^[a-z]+\.\w+/)
  })
})

describe('the catalogs fetched on demand', () => {
  it('has a catalog for every language', () => {
    for (const locale of Object.keys(LANGUAGES) as (keyof typeof LANGUAGES)[])
      expect(
        catalogStatus(locale) === 'ready' ||
          `./messages/${locale}/index.ts` in LOADERS,
        locale,
      ).toBe(true)
  })

  it('translate known keys with the English placeholders and tags', async () => {
    for (const [file, load] of Object.entries(LOADERS))
      expect(catalogProblems(await load()), file).toEqual([])
  })

  it('tells what is wrong in one', () => {
    const fine = {
      'common.next': 'x',
      'common.asksWaiting_other': '{count} x',
    } satisfies PartialTranslation<Messages>
    expect(catalogProblems(fine)).toEqual([])
    expect(
      catalogProblems({
        'common.nope': 'x',
        'common.asksWaiting_other': 'x',
        'common.next': '<b>x</b>',
      }),
    ).toEqual([
      'common.nope: not an English key',
      'common.asksWaiting_other: other placeholders or tags',
      'common.next: other placeholders or tags',
    ])
  })

  it('has a type that refuses an unknown key', () => {
    // @ts-expect-error: not an English key
    const unknown: PartialTranslation<Messages> = { 'common.nope': 'x' }
    expect(unknown).toBeDefined()
  })
})
