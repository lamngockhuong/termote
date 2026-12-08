import { Check, Copy, Play } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { fetchMachineHealth, type Health } from '../hooks/use-mux-api'
import {
  availableUpdate,
  compareVersions,
  type LatestRelease,
} from '../hooks/use-update-check'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { writeClipboard } from '../utils/copy-text'
import { Button, FOCUS_RING } from './ui/button'
import { UPDATE_HOW } from './update-how'

interface Props {
  // The open machine's label
  label: string
  // The newest release, from the check Settings > Updates runs
  latest: LatestRelease | null
  // This server's version: a machine past it may speak another API
  here?: string
  // Runs the machine's own update in a new tab there (a full client, a
  // backend that runs tasks); settles when the tab is open or with why it
  // was refused
  onRun?: () => Promise<string | undefined>
}

// Where to update each install kind of a machine; a machine is never a
// container (the bridge is native only), so anything but a release,
// Homebrew or a checkout reads as unknown.
function machineWhere(install: string | undefined): MessageKey {
  if (install === 'release' || install === 'homebrew')
    return 'settings.updates.machineHow'
  if (install === 'checkout') return 'settings.updates.machineCheckout'
  return 'settings.updates.machineUnknown'
}

// Settings > Updates on a machine: that machine's Termote, read from its
// health through this server each time Settings opens, against the newest
// release and this server's version, with its update run in a new tab
// there. Its install builds the line (the machine's own update task).
export function MachineUpdateBlock({ label, latest, here, onRun }: Props) {
  const { t } = useT()
  const [health, setHealth] = useState<Health | null>(null)
  const [failed, setFailed] = useState(false)
  const [copied, setCopied] = useState('')
  const [starting, setStarting] = useState(false)
  const [runError, setRunError] = useState('')
  const copiedTimer = useRef<ReturnType<typeof setTimeout>>(null)

  useEffect(() => {
    let live = true
    fetchMachineHealth().then(
      (h) => {
        if (!live) return
        if (h.version) setHealth(h)
        else setFailed(true)
      },
      () => {
        if (live) setFailed(true)
      },
    )
    return () => {
      live = false
      if (copiedTimer.current) clearTimeout(copiedTimer.current)
    }
  }, [])

  if (!health?.version)
    return (
      <p
        role="status"
        className={`m-0 text-[13px] ${failed ? 'text-danger' : 'text-fg-muted'}`}
      >
        {failed
          ? t('settings.updates.machineFailed', { label })
          : t('settings.updates.machineReading', { label })}
      </p>
    )

  const version = health.version
  const newer = availableUpdate(version, latest)
  const install = health.install
  const how =
    install && install !== 'container' && Object.hasOwn(UPDATE_HOW, install)
      ? UPDATE_HOW[install]
      : UPDATE_HOW.unknown
  // Only an install whose own update the task runs
  const run =
    install === 'release' || install === 'homebrew' ? onRun : undefined
  // The release it would take is newer than this server: that one may then
  // speak another API, and this one no longer reach it
  const passesHere =
    !!newer &&
    !!here &&
    here !== 'dev' &&
    compareVersions(newer, here) > 0 &&
    compareVersions(version, here) <= 0

  const copy = async (text: string) => {
    try {
      await writeClipboard(text)
      setCopied(text)
      if (copiedTimer.current) clearTimeout(copiedTimer.current)
      copiedTimer.current = setTimeout(() => setCopied(''), 2000)
    } catch {
      // No clipboard (an http page): the command stays selectable.
    }
  }

  const start = async (go: () => Promise<string | undefined>) => {
    setStarting(true)
    setRunError('')
    try {
      setRunError((await go()) ?? '')
    } finally {
      setStarting(false)
    }
  }

  const commandLine = (text: string) => (
    <div className="flex items-center gap-2">
      <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap rounded-control bg-surface px-2 py-1.5 font-mono text-[12px] text-fg select-all ui-native:bg-bg">
        {text}
      </code>
      <Button variant="ghost" size="sm" onClick={() => copy(text)}>
        {copied === text ? (
          <Check size={16} aria-hidden="true" />
        ) : (
          <Copy size={16} aria-hidden="true" />
        )}
        {copied === text ? t('settings.copied') : t('settings.updates.copy')}
      </Button>
    </div>
  )

  let status = ''
  if (newer) status = t('settings.updates.available', { version: newer })
  else if (latest) status = t('settings.updates.machineNewest', { label })

  return (
    <div className="flex flex-col gap-2">
      <p className="m-0 text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]">
        {t('settings.updates.machineVersion', { label, version })}
      </p>
      <p role="status" className="m-0 text-[13px] text-fg-muted empty:hidden">
        {status}
      </p>
      {passesHere && here && newer && (
        <p className="m-0 text-[13px] text-warning">
          {t('settings.updates.machinePassesHere', {
            version: newer,
            here,
            label,
          })}
        </p>
      )}
      {newer && (
        <>
          <p className="m-0 text-[12px] text-fg-muted">
            {t(machineWhere(install), { label })}
          </p>
          {how.reinstall?.map(({ label: os, text }) => (
            <div key={text} className="flex flex-col gap-1">
              <p className="m-0 text-[12px] text-fg-muted">{t(os)}</p>
              {commandLine(text)}
            </div>
          ))}
          {how.command && commandLine(how.command)}
          <span role="status" className="sr-only">
            {copied ? t('settings.updates.commandCopied') : ''}
          </span>
          {run && (
            <Button
              variant="primary"
              size="sm"
              className="self-start"
              disabled={starting}
              onClick={() => void start(run)}
            >
              <Play size={16} aria-hidden="true" />
              {starting
                ? t('settings.updates.startingRun')
                : t('settings.updates.machineRun', { label })}
            </Button>
          )}
          {runError && (
            <p role="alert" className="m-0 text-[13px] text-danger">
              {runError}
            </p>
          )}
          {latest && (
            <a
              href={latest.url}
              target="_blank"
              rel="noopener noreferrer"
              className={`self-start text-[13px] text-accent hover:underline ${FOCUS_RING}`}
            >
              {t('settings.updates.notes', { version: latest.version })}
            </a>
          )}
        </>
      )}
    </div>
  )
}
