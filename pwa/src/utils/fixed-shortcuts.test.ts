import { describe, expect, it } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import { docsUrl, FIXED_SHORTCUTS } from './fixed-shortcuts'

// The pages the groups link to, in both languages
const DOCS = import.meta.glob<string>(
  [
    '../../../website/src/content/docs/usage/*.mdx',
    '../../../website/src/content/docs/vi/usage/*.mdx',
  ],
  { query: '?raw', import: 'default', eager: true },
)

function pageOf(url: string): string | undefined {
  const { pathname } = new URL(url)
  return DOCS[
    `../../../website/src/content/docs${pathname.replace(/\/$/, '')}.mdx`
  ]
}

// The id Starlight gives a heading of the English pages
function slug(heading: string): string {
  return heading
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .trim()
    .replace(/\s+/g, '-')
}

function headingIds(page: string): string[] {
  return [...page.matchAll(/^#{2,4} (.+)$/gm)].map((m) => slug(m[1]))
}

describe('FIXED_SHORTCUTS', () => {
  it.each(FIXED_SHORTCUTS.map((g) => [g.id, g] as const))(
    '%s links to a section of the English docs',
    (_, group) => {
      const page = pageOf(docsUrl(group.docs, 'en'))
      expect(page).toBeDefined()
      expect(headingIds(page as string)).toContain(group.docs.id)
    },
  )

  it.each(FIXED_SHORTCUTS.map((g) => [g.id, g] as const))(
    '%s links to a section of the Vietnamese docs',
    (_, group) => {
      const url = docsUrl(group.docs, 'vi')
      expect(url.startsWith('https://termote.ohnice.app/vi/usage/')).toBe(true)
      expect(pageOf(url)).toContain(`<a id="${group.docs.id}"></a>`)
    },
  )

  it('has every text in English and Vietnamese', () => {
    const en = tFor('en')
    const vi = tFor('vi')
    const keys = FIXED_SHORTCUTS.flatMap((g) => [
      g.title,
      ...(g.note ? [g.note] : []),
      ...g.items.flatMap((item) => [
        item.desc,
        ...[...item.keys, ...(item.apple ?? [])].flatMap((k) =>
          typeof k === 'string' ? [] : [k.pointer],
        ),
      ]),
    ])
    for (const key of keys) {
      expect(en(key)).not.toBe(key)
      expect(vi(key)).not.toBe(key)
    }
  })

  it('names each group and each row of a group once', () => {
    const ids = FIXED_SHORTCUTS.map((g) => g.id)
    expect(new Set(ids).size).toBe(ids.length)
    for (const g of FIXED_SHORTCUTS) {
      const descs = g.items.map((i) => i.desc)
      expect(new Set(descs).size).toBe(descs.length)
    }
  })
})

describe('docsUrl', () => {
  it('links to the page in the language of the app', () => {
    const docs = { page: '/usage/keyboard/', id: 'copy-text' }
    expect(docsUrl(docs, 'en')).toBe(
      'https://termote.ohnice.app/usage/keyboard/#copy-text',
    )
    expect(docsUrl(docs, 'vi')).toBe(
      'https://termote.ohnice.app/vi/usage/keyboard/#copy-text',
    )
  })
})
