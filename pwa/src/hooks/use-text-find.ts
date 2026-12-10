import { useEffect, useMemo, useRef, useState } from 'react'
import { CSV_WORKER_MIN } from '../utils/csv-parse-client'
import {
  compileTextFind,
  findRanges,
  type TextFindOptions,
} from '../utils/text-find'
import { TextFindClient, type TextFindResult } from '../utils/text-find-client'
import type { FindStatus } from './use-csv-find'
import { useDebouncedValue } from './use-debounced-value'

export interface TextFindState {
  // Pairs [start, end), as findRanges gives them
  ranges: Int32Array
  status: FindStatus
}

// How long the query stays the same before it is searched: not once per key
export const TEXT_FIND_DEBOUNCE = 150

const NONE = new Int32Array()

// The matches of opts in text: here for a small text and no regex, in a
// search worker of its own (living as long as the component) for any
// other. A query '' finds nothing.
export function useTextFind(
  text: string,
  opts: TextFindOptions,
): TextFindState {
  const client = useRef<TextFindClient>(undefined)
  const settled = useDebouncedValue(opts, TEXT_FIND_DEBOUNCE)
  const re = useMemo(() => compileTextFind(settled), [settled])
  // A regex may run for ever: never here
  const away = settled.regex || text.length > CSV_WORKER_MIN
  const here = useMemo(
    () => (re instanceof RegExp && !away ? findRanges(text, re) : undefined),
    [re, away, text],
  )
  const wanted = re instanceof RegExp && away
  const [async, setAsync] = useState<{
    text: string
    opts: TextFindOptions
    result: TextFindResult
  }>()

  useEffect(() => {
    if (!wanted) return
    client.current ??= new TextFindClient()
    const ac = new AbortController()
    client.current
      .find(text, settled, ac.signal)
      .then((result) => result && setAsync({ text, opts: settled, result }))
    return () => ac.abort()
  }, [wanted, text, settled])

  useEffect(
    () => () => {
      client.current?.terminate()
      client.current = undefined
    },
    [],
  )

  if (!opts.query) return { ranges: NONE, status: 'ready' }
  // Typed, not searched yet
  if (settled !== opts) return { ranges: NONE, status: 'busy' }
  if (re === null) return { ranges: NONE, status: 'ready' }
  if (re === 'invalid') return { ranges: NONE, status: 'invalid' }
  if (here) return { ranges: here, status: 'ready' }
  const result =
    async?.text === text && async.opts === settled ? async.result : undefined
  if (!result) return { ranges: NONE, status: 'busy' }
  return typeof result === 'string'
    ? { ranges: NONE, status: result }
    : { ranges: result, status: 'ready' }
}
