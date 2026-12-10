import { afterEach, describe, expect, it, vi } from 'vitest'
import { handleTextFind, resetTextFindWorker } from './text-find-worker'

const opts = { query: 'b', matchCase: false, regex: false }

describe('handleTextFind', () => {
  afterEach(() => resetTextFindWorker())

  it('keeps the text sent, and moves the matches with the reply', () => {
    const [reply, transfer] = handleTextFind({ id: 1, load: 'abcb', opts })
    expect(reply).toEqual({ id: 1, ranges: Int32Array.from([1, 2, 3, 4]) })
    expect(transfer).toEqual([reply.ranges.buffer])
    // Only what to find: the last text
    const [again] = handleTextFind({
      id: 2,
      opts: { ...opts, query: 'c' },
    })
    expect([...again.ranges]).toEqual([2, 3])
  })

  it('finds nothing for no query or an invalid regex', () => {
    expect(
      handleTextFind({ id: 1, load: 'a', opts: { ...opts, query: '' } })[0]
        .ranges,
    ).toHaveLength(0)
    expect(
      handleTextFind({
        id: 2,
        opts: { ...opts, query: '(', regex: true },
      })[0].ranges,
    ).toHaveLength(0)
  })

  it('tells a search that threw', () => {
    const exec = vi.spyOn(RegExp.prototype, 'exec').mockImplementation(() => {
      throw new RangeError('too deep')
    })
    // A regex: a plain query is escaped with a replace, which runs exec too
    const [reply, transfer] = handleTextFind({
      id: 3,
      load: 'a',
      opts: { ...opts, regex: true },
    })
    exec.mockRestore()
    expect(reply.failed).toBe(true)
    expect(transfer).toEqual([])
  })

  it('answers a message with the reply, moving the matches', () => {
    const post = vi.spyOn(self, 'postMessage').mockImplementation(() => {})
    self.onmessage?.(
      new MessageEvent('message', { data: { id: 4, load: 'b', opts } }),
    )
    expect(post).toHaveBeenCalledWith(
      { id: 4, ranges: Int32Array.from([0, 1]) },
      { transfer: [expect.any(ArrayBuffer)] },
    )
    post.mockRestore()
  })
})
