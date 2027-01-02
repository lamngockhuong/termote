import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import {
  type AppLogText,
  fetchAppLog,
  openAppLogFolder,
  writeAppLogDump,
} from '../utils/desktop-app-log'
import { desktopSave } from '../utils/desktop-save'
import { FOLLOW_MAX, FOLLOW_MIN } from './logs-section'
import { Button, FOCUS_RING } from './ui/button'

type Notice = { tone: 'status' | 'alert'; text: string } | null

// Settings > Desktop app > Desktop app log: the app's own log, read from the
// app itself (no Termote needed); followed, saved with the system's save
// dialog, or its folder opened. Nothing of it leaves the computer but what
// the user saves.
export function DesktopAppLog() {
  const { t, locale } = useT()
  const titleId = useId()
  const [log, setLog] = useState<AppLogText | null>(null)
  const [error, setError] = useState(false)
  const [follow, setFollow] = useState(false)
  const [notice, setNotice] = useState<Notice>(null)
  const [dumping, setDumping] = useState(false)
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

  // Reads the log; whether it changed (null: the read failed or another
  // one runs)
  const read = useCallback(async (): Promise<boolean | null> => {
    if (reading.current) return null
    reading.current = true
    const r = await fetchAppLog()
    reading.current = false
    if (closed.current) return null
    if (r.kind !== 'ok') {
      setError(true)
      return null
    }
    setError(false)
    // Whether the text changed sets the follow's pace; any field shown
    // (the crash note too) is taken when it changed
    const v = r.value
    const changed = v.text !== last.current
    last.current = v.text
    setLog((prev) =>
      prev &&
      prev.text === v.text &&
      prev.cut === v.cut &&
      prev.crash === v.crash &&
      prev.dir === v.dir
        ? prev
        : v,
    )
    return changed
  }, [])

  useEffect(() => {
    void read()
  }, [read])

  // The newest line in view after each read
  useEffect(() => {
    const el = pre.current
    if (el && log) el.scrollTop = el.scrollHeight
  }, [log])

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
    timer = setTimeout(tick, wait)
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [follow, read])

  const save = async (body: string) => {
    setNotice(null)
    try {
      const saved = await desktopSave('termote-desktop.log', {
        body: new Blob([body], { type: 'text/plain' }),
      })
      if (!closed.current && saved)
        setNotice({ tone: 'status', text: t('settings.logs.saved') })
    } catch {
      if (!closed.current)
        setNotice({ tone: 'alert', text: t('settings.logs.saveFailed') })
    }
  }

  const openFolder = async () => {
    setNotice(null)
    const e = await openAppLogFolder()
    if (closed.current || !e) return
    // Opened just now: the folder is already on its way
    if (e.kind === 'refused' && e.code === 'too_fast') return
    setNotice({
      tone: 'alert',
      text: t(
        e.kind === 'refused' && e.code === 'unavailable'
          ? 'settings.desktopApp.log.openUnavailable'
          : 'settings.desktopApp.log.openFailed',
      ),
    })
  }

  // A goroutine dump, written by the app into its logs folder
  const dump = async () => {
    setNotice(null)
    setDumping(true)
    const r = await writeAppLogDump()
    if (closed.current) return
    setDumping(false)
    if (r.kind === 'ok') {
      setNotice({
        tone: 'status',
        text: t('settings.desktopApp.log.dumped', { file: r.value }),
      })
      return
    }
    const code = r.kind === 'refused' ? r.code : ''
    setNotice({
      tone: 'alert',
      text: t(
        code === 'busy'
          ? 'settings.desktopApp.log.dumpBusy'
          : code === 'too_fast'
            ? 'settings.desktopApp.log.dumpTooFast'
            : 'settings.desktopApp.log.dumpFailed',
      ),
    })
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h3
        id={titleId}
        className="m-0 pt-2 text-[12px] font-semibold uppercase tracking-wide text-fg-muted"
      >
        {t('settings.desktopApp.log.title')}
      </h3>
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.desktopApp.log.intro')}
      </p>
      {log?.dir && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.desktopApp.log.folder')}
          {LANGUAGES[locale].sentenceGap}
          <code className="break-all font-term">{log.dir}</code>
        </p>
      )}
      {log?.crash && (
        <p role="note" className="m-0 text-[12px] text-fg-muted">
          {t('settings.desktopApp.log.crash', { file: log.crash })}
        </p>
      )}
      <label className="flex items-center gap-1.5 text-sm text-fg">
        <input
          type="checkbox"
          checked={follow}
          onChange={(e) => setFollow(e.target.checked)}
          className={FOCUS_RING}
        />
        {t('settings.logs.follow')}
      </label>
      {error ? (
        <p role="alert" className="m-0 text-sm text-danger">
          {t('settings.desktopApp.log.readFailed')}
        </p>
      ) : (
        log && (
          <>
            {log.cut && (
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
              aria-label={t('settings.desktopApp.log.title')}
              className={`m-0 h-72 overflow-auto rounded-control border border-border bg-bg p-2 font-term text-[11px] leading-snug whitespace-pre-wrap break-all text-fg ${FOCUS_RING}`}
            >
              {log.text || t('settings.logs.empty')}
            </pre>
          </>
        )
      )}
      <div className="flex flex-wrap gap-2">
        <Button size="sm" onClick={() => void read()}>
          {t('settings.logs.refresh')}
        </Button>
        {log && (
          <Button
            size="sm"
            disabled={log.text === ''}
            onClick={() => save(log.text)}
          >
            {t('settings.logs.save')}
          </Button>
        )}
        <Button size="sm" onClick={() => void openFolder()}>
          {t('settings.desktopApp.log.openFolder')}
        </Button>
        <Button size="sm" disabled={dumping} onClick={() => void dump()}>
          {t('settings.desktopApp.log.dump')}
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
    </section>
  )
}
