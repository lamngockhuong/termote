import { Check, Copy, Play } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { fetchMuxUpdate, type MuxUpdate } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { BACKEND_NAMES } from '../utils/backend-switch'
import { writeClipboard } from '../utils/copy-text'
import { BackendMoveHint } from './backend-switch-card'
import { Button, FOCUS_RING } from './ui/button'

// The install kinds and warnings this page has a sentence for; one a newer
// server adds is left out
const KINDS = new Set([
  'homebrew',
  'herdr-installer',
  'hc-installer',
  'cargo',
  'winget',
  'winget-machine',
  'scoop',
  'scoop-global',
  'choco',
  'psmux-setup',
  'nix',
  'mise',
  'snap',
  'macports',
  'apt',
  'dnf',
  'zypper',
  'pacman',
  'apk',
  'container',
  'manual',
  'not-found',
])
const WARNINGS = new Set([
  'below_minimum',
  'protocol_mismatch',
  'check_failed',
  'pinned',
  'brew_not_writable',
  'elevated',
  'ends_sessions',
  'restart_backend',
])

// The release pages the server links for a backend it has no command for
// (muxReleaseURL): a machine's own link is never followed
const RELEASE_PAGES: Record<string, string> = {
  zellij: 'https://github.com/zellij-org/zellij/releases/latest',
  psmux: 'https://github.com/psmux/psmux/releases/latest',
  tmux: 'https://github.com/tmux/tmux/releases/latest',
}

// A version, or a backend's name, as they are written: one short word
const WORD = /^[0-9A-Za-z][0-9A-Za-z.+_~-]{0,39}$/
const word = (s: string | undefined) => (s && WORD.test(s) ? s : undefined)

// What a machine says of its backend, kept to what cannot mislead: another
// computer writes it, and this page would show its command to be copied into
// a terminal here, or follow its link. So no command, only a link of the
// table above, and one-word names and versions, never a sentence.
function fromMachine(info: MuxUpdate): MuxUpdate {
  return {
    ...info,
    backend: word(info.backend) ?? '',
    version: word(info.version),
    serverVersion: word(info.serverVersion),
    latest: word(info.latest),
    command: undefined,
    url:
      info.url && Object.hasOwn(RELEASE_PAGES, info.backend)
        ? RELEASE_PAGES[info.backend]
        : undefined,
  }
}

interface Props {
  // The machine open in this page: the backend is that machine's
  machine?: string
  // Runs the backend's update in a new tab of this server (a full client, a
  // backend that runs tasks); settles when the tab is open (Settings then
  // closes) or with why it was refused
  onRun?: (name: string) => Promise<string | undefined>
}

// Settings > About's terminal backend: its version, a newer one when the
// server knows it, and Update (a task in a new tab) or the command to run.
// Read each time Settings opens, so a finished update shows its new version.
// On a machine the machine builds its command itself; by hand, it says so
// without one (fromMachine).
export function MuxUpdateBlock({ machine, onRun }: Props) {
  const { t } = useT()
  const [read, setRead] = useState<MuxUpdate | null>(null)
  const [failed, setFailed] = useState(false)
  const [copied, setCopied] = useState(false)
  const [starting, setStarting] = useState(false)
  const [runError, setRunError] = useState('')
  const copiedTimer = useRef<ReturnType<typeof setTimeout>>(null)

  useEffect(() => {
    const ac = new AbortController()
    fetchMuxUpdate(ac.signal).then(setRead, () => {
      if (!ac.signal.aborted) setFailed(true)
    })
    return () => {
      ac.abort()
      if (copiedTimer.current) clearTimeout(copiedTimer.current)
    }
  }, [])

  const info = read && machine ? fromMachine(read) : read
  // A machine's answer that names no backend is no answer
  const unread = failed || info?.backend === ''
  if (!info || unread)
    return (
      <p
        role="status"
        className={`m-0 text-[13px] ${unread ? 'text-danger' : 'text-fg-muted'}`}
      >
        {unread ? t('settings.backend.failed') : t('settings.backend.checking')}
      </p>
    )

  const name = Object.hasOwn(BACKEND_NAMES, info.backend)
    ? BACKEND_NAMES[info.backend]
    : info.backend
  const command = info.action === 'none' ? undefined : info.command
  const run = info.action === 'button' ? onRun : undefined

  const copy = async (text: string) => {
    try {
      await writeClipboard(text)
      setCopied(true)
      if (copiedTimer.current) clearTimeout(copiedTimer.current)
      copiedTimer.current = setTimeout(() => setCopied(false), 2000)
    } catch {
      // No clipboard (an http page): the command stays selectable.
    }
  }

  const start = async (go: (name: string) => Promise<string | undefined>) => {
    setStarting(true)
    setRunError('')
    try {
      setRunError((await go(name)) ?? '')
    } finally {
      setStarting(false)
    }
  }

  let status = ''
  if (info.newer && info.latest)
    status = t('settings.backend.newer', { version: info.latest })
  else if (info.latest && info.version) status = t('settings.backend.current')

  return (
    <div className="flex flex-col gap-2">
      <p className="m-0 text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]">
        {info.version
          ? t('settings.backend.version', { name, version: info.version })
          : t('settings.backend.noVersion', { name })}
      </p>
      {KINDS.has(info.kind) && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t(`settings.backend.kind.${info.kind}` as MessageKey)}
        </p>
      )}
      <p role="status" className="m-0 text-[13px] text-fg-muted empty:hidden">
        {status}
      </p>
      {info.warnings
        // Naming the running server's version needs it
        .filter(
          (w) =>
            WARNINGS.has(w) && (w !== 'restart_backend' || info.serverVersion),
        )
        .map((w) => (
          <p key={w} className="m-0 text-[13px] text-warning">
            {t(`settings.backend.warn.${w}` as MessageKey, {
              version: info.serverVersion as string,
            })}
          </p>
        ))}
      {machine && info.action !== 'none' && !run && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.backend.machineHow', { label: machine })}
        </p>
      )}
      {command && (
        <>
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.backend.how')}
          </p>
          <div className="flex items-center gap-2">
            <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap rounded-control bg-surface px-2 py-1.5 font-mono text-[12px] text-fg select-all ui-native:bg-bg">
              {command}
            </code>
            <Button variant="ghost" size="sm" onClick={() => copy(command)}>
              {copied ? (
                <Check size={16} aria-hidden="true" />
              ) : (
                <Copy size={16} aria-hidden="true" />
              )}
              {copied ? t('settings.copied') : t('settings.updates.copy')}
            </Button>
          </div>
          <span role="status" className="sr-only">
            {copied ? t('settings.updates.commandCopied') : ''}
          </span>
        </>
      )}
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
            : machine
              ? t('settings.backend.machineRun', { name, label: machine })
              : t('settings.backend.run', { name })}
        </Button>
      )}
      {runError && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {runError}
        </p>
      )}
      {info.action === 'command' && info.url && (
        <a
          href={info.url}
          target="_blank"
          rel="noopener noreferrer"
          className={`self-start text-[13px] text-accent hover:underline ${FOCUS_RING}`}
        >
          {t('settings.backend.release')}
        </a>
      )}
      {info.switchTo && (
        <BackendMoveHint from={name} to={info.switchTo} machine={machine} />
      )}
    </div>
  )
}
