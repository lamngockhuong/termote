import { describe, expect, it } from 'vitest'
import { newEntryId, oneLine, onWorkspace, revision } from './settled-save'

describe('newEntryId', () => {
  it('is 16 hex digits, another each time', () => {
    const ids = Array.from({ length: 50 }, newEntryId)
    for (const id of ids) expect(id).toMatch(/^[0-9a-f]{16}$/)
    expect(new Set(ids).size).toBe(50)
  })
})

describe('comparing an entry with what was saved', () => {
  it('takes any workspace open on its repository', () => {
    const both = { workspace: '$1', workspaces: ['$1', '$2'] }
    expect(onWorkspace(both, '$2')).toBe(true)
    expect(onWorkspace(both, '$3')).toBe(false)
    expect(onWorkspace({ workspace: '$1' }, '$1')).toBe(true)
    expect(onWorkspace({ workspace: '$1' }, '$2')).toBe(false)
    expect(onWorkspace({}, '')).toBe(true)
  })

  it('reads a title as the server keeps it', () => {
    expect(oneLine(' Nightly  build\t2 ')).toBe('Nightly build 2')
  })

  it('orders revisions whatever their fraction', () => {
    expect(
      revision('2026-12-20T16:15:02Z') > revision('2026-12-20T16:15:01.9Z'),
    ).toBe(true)
    expect(
      revision('2026-12-20T16:15:01.12Z') >
        revision('2026-12-20T16:15:01.119Z'),
    ).toBe(true)
    expect(revision('u1')).toBe('')
  })
})
