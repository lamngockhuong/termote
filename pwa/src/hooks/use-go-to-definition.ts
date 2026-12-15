import { useCallback, useEffect, useRef, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import {
  type DefDeps,
  type DefLocation,
  findDefinition,
} from '../utils/definition-find'
import type { JumpFrom, JumpOptions } from './use-files'
import { type FilesTarget, RequestError } from './use-mux-api'
import { useSettings } from './use-settings'

// A point on the screen (a click), where the list opens
export interface ScreenPoint {
  x: number
  y: number
}

// What the view shows meanwhile: the search going on, or the list of
// several declarations to pick from
export type DefinitionView =
  | { kind: 'searching'; point: ScreenPoint }
  | {
      kind: 'list'
      name: string
      locations: DefLocation[]
      point: ScreenPoint
      from: JumpFrom
      // Where the one picked opens (a new tab)
      opts?: JumpOptions
      // The search stopped early: said under the list
      partial?: boolean
    }

interface Options {
  target: FilesTarget
  root?: string
  path: string
  notify: (message: string) => void
  // Goes to a declaration, from where the user clicked (in a new tab)
  onGo: (to: DefLocation, from: JumpFrom, opts?: JumpOptions) => void
  // The network, replaced in tests
  deps?: DefDeps
}

// Go to definition for one file shown (its source or its editor): run on a
// click finds what the name there means, goes straight to one declaration,
// lists several, says when there is none. A click again, or the view going
// away, cancels the search before.
export function useGoToDefinition({
  target,
  root,
  path,
  notify,
  onGo,
  deps,
}: Options) {
  const { t } = useT()
  const { settings } = useSettings()
  const [view, setView] = useState<DefinitionView>()
  const shown = useRef(view)
  shown.current = view
  const running = useRef<AbortController>(undefined)
  const latest = useRef({ target, root, path, notify, onGo, deps, t })
  latest.current = { target, root, path, notify, onGo, deps, t }
  const excludes = useRef(settings.findExcludes)
  excludes.current = settings.findExcludes

  const cancel = useCallback(() => {
    running.current?.abort()
    running.current = undefined
    setView(undefined)
  }, [])
  useEffect(() => cancel, [cancel])

  const run = useCallback(
    async (
      text: string,
      pos: number,
      point: ScreenPoint,
      from: JumpFrom,
      opts?: JumpOptions,
    ) => {
      running.current?.abort()
      const abort = new AbortController()
      running.current = abort
      const { target, root, path, deps } = latest.current
      // Shown only when the search takes a while: a name of the file is
      // found at once. Never once it was stopped (a click again, cancel).
      const slow = setTimeout(() => setView({ kind: 'searching', point }), 150)
      abort.signal.addEventListener('abort', () => clearTimeout(slow))
      try {
        const res = await findDefinition(
          {
            target,
            root,
            path,
            text,
            pos,
            exclude: excludes.current,
            signal: abort.signal,
          },
          deps,
        )
        if (abort.signal.aborted) return
        setView(undefined)
        if (res.kind === 'none') return
        const { locations, name, partial } = res
        // One place read and checked goes straight there; one the search
        // alone found, or a search cut short, is shown first, to be picked
        if (locations.length === 1 && locations[0].verified && !partial)
          latest.current.onGo(locations[0], from, opts)
        else if (locations.length)
          setView({
            kind: 'list',
            name,
            locations,
            point,
            from,
            opts,
            partial,
          })
        else
          latest.current.notify(
            latest.current.t(
              partial
                ? 'files.definition.notFoundPartial'
                : 'files.definition.notFound',
              { name },
            ),
          )
      } catch (err) {
        if (abort.signal.aborted) return
        setView(undefined)
        const busy = err instanceof RequestError && err.code === 'busy'
        latest.current.notify(
          latest.current.t(
            busy ? 'files.definition.busy' : 'files.definition.failed',
          ),
        )
      } finally {
        clearTimeout(slow)
        if (running.current === abort) running.current = undefined
      }
    },
    [],
  )

  // One of the list picked
  const pick = useCallback((loc: DefLocation) => {
    const v = shown.current
    setView(undefined)
    if (v?.kind === 'list') latest.current.onGo(loc, v.from, v.opts)
  }, [])

  return { run, view, cancel, pick }
}
