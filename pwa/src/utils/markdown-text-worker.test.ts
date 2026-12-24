import { expect, it, vi } from 'vitest'
import { splitMarkdown } from './markdown-chunks'
import { handleMarkdownText } from './markdown-text-worker'

// The worker's global scope, in place of the page's before the module loads
const scope = vi.hoisted(() => {
  const posted: unknown[] = []
  const s = {
    posted,
    onmessage: null as ((e: MessageEvent) => Promise<void>) | null,
    postMessage: (msg: unknown) => posted.push(msg),
  }
  ;(globalThis as { self: unknown }).self = s
  return s
})

const opts = {
  path: 'a.md',
  images: true,
  image: '',
  imageMissing: '',
  unavailable: '',
}

it('reads the chunks asked of the last file sent', async () => {
  expect(scope.posted).toEqual([{ ready: true }])
  const doc = splitMarkdown('**one**\n\n<b>two</b>\n\nthree', 1, 1)
  expect(handleMarkdownText({ doc, opts })).toEqual([])
  expect(handleMarkdownText({ chunks: [2, 1] })).toEqual(['three', 'two'])
  await scope.onmessage?.({
    data: { id: 1, req: { chunks: [0] } },
  } as MessageEvent)
  expect(scope.posted.at(-1)).toEqual({ id: 1, reply: ['one'] })
})
