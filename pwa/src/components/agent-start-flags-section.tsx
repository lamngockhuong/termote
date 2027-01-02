import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { agentLabel } from '../chat-agents'
import {
  type AgentStartFlagsView,
  fetchAgentStartFlags,
  RequestError,
  type StartAgentKind,
  saveAgentStartFlags,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { imeComposing } from '../utils/ime-composing'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'

const KINDS: StartAgentKind[] = ['claude', 'codex', 'opencode']

// The tokens of a line of flags: they hold no space (the server refuses one)
export function splitFlags(line: string): string[] {
  return line.split(/\s+/).filter(Boolean)
}

// The extra flags each agent starts with, read from this machine's server
// while enabled (Settings is open in the desktop app). Settings shows their
// page only where they can be changed, or the read failed and says so.
export interface AgentStartFlagsRead {
  view: AgentStartFlagsView | null
  readError: string | null
  load: () => Promise<void>
}

export function agentStartFlagsShown(read: AgentStartFlagsRead): boolean {
  return read.readError !== null || read.view?.editable === true
}

export function useAgentStartFlags(enabled: boolean): AgentStartFlagsRead {
  const { t } = useT()
  const [view, setView] = useState<AgentStartFlagsView | null>(null)
  const [readError, setReadError] = useState<string | null>(null)
  // The latest read: an older one answering later is dropped, as is any
  // once it is no longer enabled
  const reads = useRef(0)
  const alive = useRef(false)
  const latest = useRef<Promise<void>>(Promise.resolve())

  // Settles once the newest read did, either way: a row waiting on an older
  // one stays busy until the value it will show is in
  const load = useCallback(() => {
    const n = ++reads.current
    const read = fetchAgentStartFlags().then(
      (v) => {
        if (n !== reads.current || !alive.current) return
        setView(v)
        setReadError(null)
      },
      (err) => {
        if (n !== reads.current || !alive.current) return
        // An older server has no such route: nothing to show
        if (err instanceof RequestError && err.status === 404) {
          setView(null)
          setReadError(null)
          return
        }
        // The rows read before stay, with what is typed in them
        setReadError(
          err instanceof RequestError && err.code
            ? serverErrorText(err, t)
            : t('settings.startFlagsReadFailed'),
        )
      },
    )
    latest.current = read
    const settled = async () => {
      let p = read
      await p
      while (latest.current !== p) {
        p = latest.current
        await p
      }
    }
    return settled()
  }, [t])
  useEffect(() => {
    if (!enabled) return
    alive.current = true
    load()
    return () => {
      alive.current = false
      // The next opening starts from nothing, not from rows read before
      setView(null)
      setReadError(null)
    }
  }, [enabled, load])
  return { view, readError, load }
}

// Settings → Starting agents: the extra flags each agent starts with, saved
// on this machine's server. Only the desktop app changes them (the server
// takes the change only over its desktop socket); a browser does not show them.
export function AgentStartFlagsSection({
  read,
}: {
  read: AgentStartFlagsRead
}) {
  const { t } = useT()
  const { view, readError, load } = read

  const alert = readError && (
    <p role="alert" className="m-0 text-sm text-danger">
      {readError}{' '}
      <button
        type="button"
        onClick={() => void load()}
        className="underline hover:text-fg"
      >
        {t('settings.startFlagsReload')}
      </button>
    </p>
  )
  if (!view?.editable) {
    return alert ? <div className="px-4 py-2.5">{alert}</div> : null
  }
  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <div>
        <p className="m-0 text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]">
          {t('settings.startFlags')}
        </p>
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.startFlagsDesc')}
        </p>
      </div>
      {alert}
      {KINDS.map((kind) => (
        <FlagsRow
          key={kind}
          kind={kind}
          flags={view.kinds[kind]?.flags ?? []}
          version={view.kinds[kind]?.version ?? 0}
          onSaved={load}
        />
      ))}
    </div>
  )
}

function FlagsRow({
  kind,
  flags,
  version,
  onSaved,
}: {
  kind: StartAgentKind
  flags: string[]
  version: number
  // Reads the flags again; the row stays busy until it did, so the read
  // never replaces what is typed after the save
  onSaved: () => Promise<void>
}) {
  const { t } = useT()
  const id = useId()
  const saved = flags.join(' ')
  const [text, setText] = useState(saved)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  // The version a save sends: the one read, or the one the last save made
  const [ver, setVer] = useState(version)
  // What the server holds, as far as this row knows: the read, or the list
  // a save sent (a read after it may fail)
  const [base, setBase] = useState(saved)
  const baseRef = useRef(saved)
  baseRef.current = base
  // Read again (saved here or elsewhere, a new version even of the same
  // list): the box and the baseline are what the server holds
  useEffect(() => {
    setText(saved)
    // Another list than the one saved here: no longer marked Saved
    if (saved !== baseRef.current) setDone(false)
    setBase(saved)
    setVer(version)
  }, [saved, version])

  const save = async () => {
    const tokens = splitFlags(text)
    setBusy(true)
    setError(null)
    setDone(false)
    try {
      const r = await saveAgentStartFlags(kind, tokens, ver)
      setVer(r.version)
      setBase(tokens.join(' '))
      setDone(true)
      await onSaved()
    } catch (err) {
      if (
        err instanceof RequestError &&
        err.code === 'invalid_flag' &&
        err.index !== undefined &&
        err.index >= 0 &&
        err.index < tokens.length
      ) {
        setError(
          t('settings.startFlagsBad', {
            n: err.index + 1,
            flag: visibleUnsafe(tokens[err.index]),
          }),
        )
      } else if (err instanceof RequestError) {
        setError(serverErrorText(err, t))
        // Changed elsewhere: shows what is saved now
        if (err.code === 'flags_conflict') await onSaved()
      } else {
        setError(t('errors.unknown'))
      }
    } finally {
      setBusy(false)
    }
  }

  const changed = splitFlags(text).join(' ') !== base
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-[13px] text-fg">
        {agentLabel(kind)}
      </label>
      <div className="flex items-center gap-2">
        <input
          id={id}
          type="text"
          value={text}
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
          autoCorrect="off"
          disabled={busy}
          onChange={(e) => {
            setText(e.target.value)
            setDone(false)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !imeComposing(e) && changed) void save()
          }}
          className="h-9 min-w-0 flex-1 rounded-control border border-border bg-bg px-2 font-mono text-[13px] text-fg pointer-coarse:h-touch"
        />
        <Button
          variant="secondary"
          size="sm"
          disabled={busy || !changed}
          onClick={() => void save()}
        >
          {t('settings.startFlagsSave')}
        </Button>
      </div>
      {error && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {error}
        </p>
      )}
      {done && !changed && (
        <p role="status" className="m-0 text-[12px] text-fg-muted">
          {t('settings.startFlagsSaved')}
        </p>
      )}
    </div>
  )
}
