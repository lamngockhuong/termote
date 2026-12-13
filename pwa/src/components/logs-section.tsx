import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import { desktopSave } from '../utils/desktop-save'
import {
  cleanLogs,
  fetchLogs,
  LOG_LINES,
  type LogLines,
  type LogsText,
  type LogWhich,
  type ToolError,
} from '../utils/desktop-tools'
import { toolProblem } from './desktop-tool-problem'
import { Button, FOCUS_RING } from './ui/button'
import { SegmentedControl } from './ui/segmented-control'

// Following the logs reads them every FOLLOW_MIN; each read that changed
// nothing doubles the wait, up to FOLLOW_MAX
export const FOLLOW_MIN = 3_000
export const FOLLOW_MAX = 15_000

const FIELD = `h-9 rounded-control border border-border bg-bg px-2 text-[13px] text-fg pointer-coarse:h-touch ${FOCUS_RING}`

type Notice = { tone: 'status' | 'alert'; text: string } | null

// Settings > Termote on this computer > Logs (the desktop app only): the end of the server logs of the
// Termote the app reaches, read with its CLI; followed, saved with the
// system's save dialog, or emptied after the app's native dialog. Nothing of
// a log leaves the app but what the user saves.
export function LogsSection() {
  const { t } = useT()
  const id = useId()
  const [which, setWhich] = useState<LogWhich>('server')
  const [lines, setLines] = useState<LogLines>(200)
  const [logs, setLogs] = useState<LogsText | null>(null)
  const [error, setError] = useState<ToolError | null>(null)
  const [follow, setFollow] = useState(false)
  const [working, setWorking] = useState(false)
  const [notice, setNotice] = useState<Notice>(null)
  const pre = useRef<HTMLPreElement>(null)
  // A reply after the section closed shows nothing
  const closed = useRef(false)
  useEffect(
    () => () => {
      closed.current = true
    },
    [],
  )
  // One read at a time; the text last read, to see whether it changed
  const reading = useRef(false)
  const last = useRef<string | null>(null)

  // Reads the logs; whether they changed (null: the read failed or another
  // one runs)
  const read = useCallback(async (): Promise<boolean | null> => {
    if (reading.current) return null
    reading.current = true
    const r = await fetchLogs(which, lines)
    reading.current = false
    if (closed.current) return null
    if (r.kind !== 'ok') {
      setError(r)
      return null
    }
    setError(null)
    const changed = r.value.text !== last.current
    last.current = r.value.text
    if (changed) setLogs(r.value)
    return changed
  }, [which, lines])

  useEffect(() => {
    last.current = null
    void read()
  }, [read])

  // The newest line in view after each read
  useEffect(() => {
    const el = pre.current
    if (el && logs) el.scrollTop = el.scrollHeight
  }, [logs])

  useEffect(() => {
    if (!follow) return
    let wait = FOLLOW_MIN
    let timer: ReturnType<typeof setTimeout> | undefined
    let stopped = false
    const tick = async () => {
      if (!document.hidden) {
        const changed = await read()
        if (stopped) return
        wait = changed ? FOLLOW_MIN : Math.min(wait * 2, FOLLOW_MAX)
      }
      timer = setTimeout(tick, wait)
    }
    const onVisibility = () => {
      if (document.hidden) return
      clearTimeout(timer)
      wait = FOLLOW_MIN
      void tick()
    }
    timer = setTimeout(tick, wait)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      stopped = true
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [follow, read])

  const save = async (body: string) => {
    setNotice(null)
    try {
      const saved = await desktopSave(
        which === 'all' ? 'termote-logs.txt' : 'termote-server.log',
        { body: new Blob([body], { type: 'text/plain' }) },
      )
      if (!closed.current && saved)
        setNotice({ tone: 'status', text: t('settings.logs.saved') })
    } catch {
      if (!closed.current)
        setNotice({ tone: 'alert', text: t('settings.logs.saveFailed') })
    }
  }

  const clean = async () => {
    setWorking(true)
    setNotice(null)
    const r = await cleanLogs()
    if (closed.current) return
    setWorking(false)
    if (r.kind === 'cancelled') return
    if (r.kind !== 'ok') {
      setNotice({
        tone: 'alert',
        text: toolProblem(r, t, 'settings.logs.old'),
      })
      return
    }
    setNotice({ tone: 'status', text: t('settings.logs.cleaned') })
    await read()
  }

  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.logs.intro')}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <SegmentedControl
          label={t('settings.logs.which')}
          options={[
            { value: 'server', content: t('settings.logs.server') },
            { value: 'all', content: t('settings.logs.all') },
          ]}
          value={which}
          onChange={setWhich}
        />
        <label htmlFor={`${id}-lines`} className="sr-only">
          {t('settings.logs.lines')}
        </label>
        <select
          id={`${id}-lines`}
          value={lines}
          onChange={(e) => setLines(Number(e.target.value) as LogLines)}
          className={FIELD}
        >
          {LOG_LINES.map((n) => (
            <option key={n} value={n}>
              {t('settings.logs.lastLines', { n })}
            </option>
          ))}
        </select>
        <label className="flex items-center gap-1.5 text-sm text-fg">
          <input
            type="checkbox"
            checked={follow}
            onChange={(e) => setFollow(e.target.checked)}
            className={FOCUS_RING}
          />
          {t('settings.logs.follow')}
        </label>
      </div>
      {error ? (
        <p role="alert" className="m-0 text-sm text-danger">
          {toolProblem(error, t, 'settings.logs.old')}
        </p>
      ) : (
        logs && (
          <>
            {logs.cut && (
              <p className="m-0 text-[12px] text-fg-muted">
                {t('settings.logs.cut')}
              </p>
            )}
            <pre
              ref={pre}
              // biome-ignore lint/a11y/noNoninteractiveTabindex: the log scrolls by keyboard too
              tabIndex={0}
              role="log"
              aria-live="off"
              aria-label={t('settings.logs.text')}
              className={`m-0 h-72 overflow-auto rounded-control border border-border bg-bg p-2 font-term text-[11px] leading-snug whitespace-pre-wrap break-all text-fg ${FOCUS_RING}`}
            >
              {logs.text || t('settings.logs.empty')}
            </pre>
          </>
        )
      )}
      <div className="flex flex-wrap gap-2">
        <Button size="sm" disabled={working} onClick={() => void read()}>
          {t('settings.logs.refresh')}
        </Button>
        {logs && (
          <Button
            size="sm"
            disabled={working || logs.text === ''}
            onClick={() => save(logs.text)}
          >
            {t('settings.logs.save')}
          </Button>
        )}
        <Button size="sm" variant="danger" disabled={working} onClick={clean}>
          {t('settings.logs.clean')}
        </Button>
      </div>
      {notice && (
        <p
          role={notice.tone}
          className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
        >
          {notice.text}
        </p>
      )}
    </div>
  )
}
