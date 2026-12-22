import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  adoptChatDrafts,
  clearChatDrafts,
  clearChatDraftsOnSignOut,
  isTextInsert,
  loadDraft,
  onDraftInsert,
  remapChatDrafts,
  requestDraftInsert,
  saveDraft,
  takeDraftInsert,
} from './chat-draft'
import {
  resetFilesPersist,
  SIGNED_OUT_KEEP_KEY,
  SIGNED_OUT_KEY,
  signedOut,
} from './files-persist'

afterEach(() => {
  sessionStorage.clear()
  localStorage.removeItem(SIGNED_OUT_KEY)
  vi.restoreAllMocks()
})

describe('chat drafts', () => {
  it('are kept per pane; an empty one is removed', () => {
    saveDraft('%1', 'hi')
    expect(loadDraft('%1')).toBe('hi')
    saveDraft('%1', '')
    expect(sessionStorage.getItem('termote-chat-draft:%1')).toBeNull()
  })

  it('follow their pane when ids shift, all at once', () => {
    saveDraft('1', 'a')
    saveDraft('2', 'b')
    saveDraft('3', 'c')
    saveDraft('9', 'z')
    // 1 → 2, 2 → 1 (traded); 3 gone; 4 (no draft) → 5
    remapChatDrafts({
      moved: new Map([
        ['1', '2'],
        ['2', '1'],
        ['4', '5'],
      ]),
      stale: new Set(['1', '2', '3', '4', '5']),
    })
    expect(loadDraft('5')).toBe('')
    expect([
      loadDraft('1'),
      loadDraft('2'),
      loadDraft('3'),
      loadDraft('9'),
    ]).toEqual(['b', 'a', '', 'z'])
  })

  it('without storage, nothing is kept and nothing throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    saveDraft('%1', 'x')
    expect(loadDraft('%1')).toBe('')
  })
})

describe('commands asked for a composer', () => {
  it('wait per pane until taken, once, and tell the listeners', () => {
    const fn = vi.fn()
    const off = onDraftInsert(fn)
    const c = { name: 'compact', source: 'builtin' as const }
    requestDraftInsert('%1', c)
    expect(fn).toHaveBeenCalledOnce()
    expect(takeDraftInsert('%2')).toBeUndefined()
    expect(takeDraftInsert('%1')).toBe(c)
    expect(takeDraftInsert('%1')).toBeUndefined()
    off()
    requestDraftInsert('%1', c)
    expect(fn).toHaveBeenCalledOnce()
    takeDraftInsert('%1')
    // Focus only: no command
    requestDraftInsert('%1')
    expect(takeDraftInsert('%1')).toBeNull()
  })
})

describe('signing out', () => {
  beforeEach(() => clearChatDraftsOnSignOut())
  afterEach(() => resetFilesPersist())

  it('keeps them when this device is not cleared, here or in another tab', () => {
    saveDraft('1', 'a')
    signedOut(false)
    window.dispatchEvent(
      new StorageEvent('storage', { key: SIGNED_OUT_KEEP_KEY, newValue: '1' }),
    )
    expect(loadDraft('1')).toBe('a')
  })

  it('clears every draft of this tab and what waits for one', () => {
    saveDraft('1', 'a')
    saveDraft('2', 'b')
    sessionStorage.setItem('other', 'kept')
    requestDraftInsert('1')
    signedOut(true)
    expect(loadDraft('1')).toBe('')
    expect(loadDraft('2')).toBe('')
    expect(sessionStorage.getItem('other')).toBe('kept')
    expect(takeDraftInsert('1')).toBeUndefined()
  })

  it('in another tab clears them too', () => {
    saveDraft('1', 'a')
    window.dispatchEvent(
      new StorageEvent('storage', { key: SIGNED_OUT_KEY, newValue: '1' }),
    )
    expect(loadDraft('1')).toBe('')
  })

  it('without storage clears what it can', () => {
    vi.spyOn(Object, 'keys').mockImplementationOnce(() => {
      throw new Error('denied')
    })
    requestDraftInsert('1')
    clearChatDrafts()
    expect(takeDraftInsert('1')).toBeUndefined()
  })
})

describe('text for the draft', () => {
  it('waits for its pane, for the agent it was asked for only', () => {
    requestDraftInsert('1', { text: 'a' }, 'claude')
    expect(isTextInsert({ text: 'a' })).toBe(true)
    expect(isTextInsert(null)).toBe(false)
    expect(isTextInsert({ name: 'x', source: 'user' })).toBe(false)
    expect(takeDraftInsert('1', 'codex')).toBeUndefined()
    expect(takeDraftInsert('1', 'claude')).toBeUndefined()
    requestDraftInsert('1', { text: 'a' }, 'claude')
    expect(takeDraftInsert('1', 'claude')).toEqual({ text: 'a' })
    // Asked without an agent: any takes it
    requestDraftInsert('1', { text: 'b' })
    expect(takeDraftInsert('1', 'codex')).toEqual({ text: 'b' })
  })

  it('follows its pane when ids shift; one whose pane is gone is dropped', () => {
    requestDraftInsert('1', { text: 'a' })
    requestDraftInsert('3', { text: 'c' })
    remapChatDrafts({
      moved: new Map([['1', '2']]),
      stale: new Set(['1', '2', '3']),
    })
    expect(takeDraftInsert('1')).toBeUndefined()
    expect(takeDraftInsert('2')).toEqual({ text: 'a' })
    expect(takeDraftInsert('3')).toBeUndefined()
  })
})

describe('adoptChatDrafts', () => {
  it('moves a draft to its new key unless one is kept there', () => {
    saveDraft('0', 'tab draft')
    saveDraft('1', 'old')
    saveDraft('%5', 'pane draft')
    adoptChatDrafts(
      new Map([
        ['0', '%3'],
        ['1', '%5'],
        ['2', '%6'],
      ]),
    )
    expect(loadDraft('%3')).toBe('tab draft')
    expect(loadDraft('0')).toBe('')
    expect(loadDraft('%5')).toBe('pane draft')
    expect(loadDraft('1')).toBe('')
    expect(loadDraft('%6')).toBe('')
  })
})

// A tab a plain sign-out sent to /login (no script there) hears nothing of
// the clear in another tab: the PWA loads there again with its drafts
describe('drafts of before the last clear, once the PWA loads again', () => {
  const reload = async () => {
    vi.resetModules()
    return import('./chat-draft')
  }
  const clearedElsewhere = (at: number) =>
    localStorage.setItem(SIGNED_OUT_KEY, String(at))

  it('are dropped, from storage too, before any is read', async () => {
    saveDraft('1', 'old', 1000)
    saveDraft('2', 'same moment', 2000)
    saveDraft('3', 'new', 3000)
    sessionStorage.setItem('other', 'kept')
    clearedElsewhere(2000)
    const { loadDraft } = await reload()
    expect(JSON.stringify({ ...sessionStorage })).not.toMatch(
      /old|same moment|draft(-at)?:[12]/,
    )
    expect([loadDraft('1'), loadDraft('2'), loadDraft('3')]).toEqual([
      '',
      '',
      'new',
    ])
    expect(sessionStorage.getItem('other')).toBe('kept')
  })

  it('stay after a plain sign-out, whenever they were written', async () => {
    saveDraft('1', 'a', 1000)
    localStorage.setItem(SIGNED_OUT_KEEP_KEY, '2000')
    const { loadDraft } = await reload()
    expect(loadDraft('1')).toBe('a')
    localStorage.removeItem(SIGNED_OUT_KEEP_KEY)
  })

  it('kept by a version without times: stay until this device was cleared', async () => {
    sessionStorage.setItem('termote-chat-draft:1', 'from before')
    expect((await reload()).loadDraft('1')).toBe('from before')
    // Their age is unknown: once a clear is known, none is taken for newer
    clearedElsewhere(2000)
    expect((await reload()).loadDraft('1')).toBe('')
    expect(sessionStorage.getItem('termote-chat-draft:1')).toBeNull()
    // Nor one whose time does not read
    saveDraft('1', 'b', 3000)
    sessionStorage.setItem('termote-chat-draft-at:1', 'x')
    expect(loadDraft('1')).toBe('')
  })

  it('keep their time when they follow a pane', async () => {
    saveDraft('1', 'moved', 1000)
    saveDraft('0', 'adopted', 1000)
    saveDraft('5', 'moved new', 3000)
    remapChatDrafts({
      moved: new Map([
        ['1', '2'],
        ['5', '6'],
      ]),
      stale: new Set(['1', '2', '5', '6']),
    })
    adoptChatDrafts(new Map([['0', '%3']]))
    expect(loadDraft('2')).toBe('moved')
    expect(loadDraft('%3')).toBe('adopted')
    clearedElsewhere(2000)
    const again = await reload()
    expect(again.loadDraft('2')).toBe('')
    expect(again.loadDraft('%3')).toBe('')
    expect(again.loadDraft('6')).toBe('moved new')
  })

  it('leave nothing of a dropped one to move or adopt', () => {
    saveDraft('1', 'old', 1000)
    saveDraft('0', 'old too', 1000)
    saveDraft('%3', 'mine', 3000)
    clearedElsewhere(2000)
    remapChatDrafts({ moved: new Map([['1', '2']]), stale: new Set(['1']) })
    adoptChatDrafts(new Map([['0', '%3']]))
    expect(loadDraft('2')).toBe('')
    expect(loadDraft('%3')).toBe('mine')
  })

  it('are cleared with their times; an emptied one leaves none', () => {
    saveDraft('1', 'a')
    saveDraft('2', 'b')
    saveDraft('2', '')
    expect(sessionStorage.getItem('termote-chat-draft-at:2')).toBeNull()
    clearChatDrafts()
    expect(sessionStorage).toHaveLength(0)
  })
})

describe('a draft storage has no room for', () => {
  const TEXT = 'termote-chat-draft:'
  const AT = 'termote-chat-draft-at:'
  // Refuses to set the keys refuse picks, as a full storage does
  const full = (refuse: (key: string, value: string) => boolean) => {
    const set = Storage.prototype.setItem
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
      this: Storage,
      key: string,
      value: string,
    ) {
      if (refuse(key, value)) throw new DOMException('full')
      set.call(this, key, value)
    })
  }
  beforeEach(() => sessionStorage.clear())
  afterEach(() => vi.restoreAllMocks())

  it('is never kept without its time', () => {
    full((key) => key.startsWith(AT))
    saveDraft('1', 'new', 3000)
    expect({ ...sessionStorage }).toEqual({})
  })

  it('leaves the one kept before with its own time', () => {
    saveDraft('1', 'old', 1000)
    full((key) => key.startsWith(TEXT))
    saveDraft('1', 'longer', 3000)
    saveDraft('2', 'other', 3000)
    expect({ ...sessionStorage }).toEqual({
      [`${TEXT}1`]: 'old',
      [`${AT}1`]: '1000',
    })
  })

  it('stays under its old key when the new one cannot take it', () => {
    saveDraft('1', 'mine', 1000)
    full((key) => key === `${TEXT}2`)
    adoptChatDrafts(new Map([['1', '2']]))
    expect({ ...sessionStorage }).toEqual({
      [`${TEXT}1`]: 'mine',
      [`${AT}1`]: '1000',
    })
  })

  it('never leaves a pane the draft of another', () => {
    saveDraft('1', 'a', 1000)
    saveDraft('2', 'b', 2000)
    full((key, value) => key === `${TEXT}2` && value === 'a')
    remapChatDrafts({
      moved: new Map([
        ['1', '2'],
        ['2', '3'],
      ]),
      stale: new Set(['1']),
    })
    expect({ ...sessionStorage }).toEqual({
      [`${TEXT}3`]: 'b',
      [`${AT}3`]: '2000',
    })
  })
})
