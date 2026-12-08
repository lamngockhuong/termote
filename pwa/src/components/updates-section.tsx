import { Check, Copy, Download, Play, RefreshCw } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { InstallKind } from '../hooks/use-mux-api'
import {
  availableUpdate,
  compareVersions,
  useUpdateCheck,
} from '../hooks/use-update-check'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { APP_INFO } from '../utils/app-info'
import type { ServerInfo } from '../utils/app-update'
import { writeClipboard } from '../utils/copy-text'
import { isDesktop } from '../utils/desktop'
import { formatAgo } from '../utils/format-ago'
import { MuxUpdateBlock } from './mux-update-block'
import { StarPromptCard } from './star-prompt-card'
import { Button, FOCUS_RING } from './ui/button'

// How to update each kind of install. The container's image comes from the
// host's Termote, so it is updated there and the container made again. A
// checkout's commands differ by OS (make, termote.sh or termote.ps1): it
// gets a hint and the release notes only. An unknown install (a binary copied
// by hand) cannot update itself: it gets the installer's lines, which lay out
// an install `termote update` takes from then on; the page does not know the
// host's OS, so both are named, and neither runs from here.
// A kind this page does not know (a newer server) reads as unknown.
const UPDATE_HOW: Record<
  InstallKind,
  {
    where: MessageKey
    command?: string
    reinstall?: { label: MessageKey; text: string }[]
  }
> = {
  release: {
    where: 'settings.updates.howRelease',
    command: 'termote update',
  },
  homebrew: {
    where: 'settings.updates.howRelease',
    command: 'brew upgrade termote && termote restart',
  },
  container: {
    where: 'settings.updates.howContainer',
    command: 'termote update && termote container up',
  },
  checkout: {
    where: 'settings.updates.howCheckout',
  },
  unknown: {
    where: 'settings.updates.howUnknown',
    reinstall: [
      {
        label: 'settings.updates.reinstallUnix',
        text: 'curl -fsSL https://termote.ohnice.app/install.sh | sh',
      },
      {
        label: 'settings.updates.reinstallWindows',
        text: 'irm https://termote.ohnice.app/install.ps1 | iex',
      },
    ],
  },
}

// A release's page, for the desktop app that cannot update itself
const RELEASES = 'https://github.com/lamngockhuong/termote/releases/tag/v'

interface Props {
  // What the server reported; null until its health was read
  server: ServerInfo | null
  // This page is older than the server (or a new worker waits)
  stale: boolean
  // The reload waits for the new service worker
  reloading?: boolean
  onReload: () => void
  // Runs the update command in a new tab of this server (a full client, an
  // install that updates itself, a backend that runs tasks); settles when
  // the tab is open (Settings then closes) or with why it was refused
  onRunUpdate?: () => Promise<string | undefined>
  // onRunUpdate asks the desktop app to update its Termote (its native
  // dialog first) rather than opening a tab
  runInApp?: boolean
  // Asks the desktop app to update itself to the server's version (its
  // native dialog first); settles with why it was refused
  onUpdateApp?: () => Promise<string | undefined>
  // The terminal backend's block (a full client of a server that reads its
  // backend's install); onRun runs its update in a new tab, where a tab can
  // run tasks
  backend?: { onRun?: (name: string) => Promise<string | undefined> }
}

export function UpdatesSection({
  server,
  stale,
  reloading = false,
  onReload,
  onRunUpdate,
  runInApp = false,
  onUpdateApp,
  backend,
}: Props) {
  const { t } = useT()
  const { latest, checking, failed, tooOld, app, check } = useUpdateCheck()
  // The command last copied, for its button's check mark
  const [copied, setCopied] = useState<string | null>(null)
  const [starting, setStarting] = useState(false)
  const [runError, setRunError] = useState('')
  const copiedTimer = useRef<ReturnType<typeof setTimeout>>(null)

  // The app checks when it opens or is shown again; a page left open past
  // the hour asks again here.
  useEffect(() => {
    check()
  }, [check])
  useEffect(
    () => () => {
      if (copiedTimer.current) clearTimeout(copiedTimer.current)
    },
    [],
  )

  // The server is what an update replaces; this page may be older.
  const running = server?.version ?? APP_INFO.version
  const hasUpdate = availableUpdate(running, latest) !== null
  const install = server?.install
  const how =
    install && Object.hasOwn(UPDATE_HOW, install)
      ? UPDATE_HOW[install]
      : UPDATE_HOW.unknown
  const command = how.command

  const copy = async (text: string) => {
    try {
      await writeClipboard(text)
      setCopied(text)
      if (copiedTimer.current) clearTimeout(copiedTimer.current)
      copiedTimer.current = setTimeout(() => setCopied(null), 2000)
    } catch {
      // No clipboard (an http page): the command stays selectable.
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

  const runUpdate = async (run: () => Promise<string | undefined>) => {
    setStarting(true)
    setRunError('')
    try {
      setRunError((await run()) ?? '')
    } finally {
      setStarting(false)
    }
  }

  // A Termote too old for the desktop app's check is still updated: the
  // update itself says when it is already on the newest release
  const showHow = hasUpdate || tooOld
  // The desktop app is a release older than its server, which is on the
  // newest release: the app alone follows (with an update of the server,
  // the server's button updates both)
  const desktopApp = isDesktop() ? app : null
  const appOlder =
    !!desktopApp &&
    !!server &&
    desktopApp.version !== 'dev' &&
    compareVersions(desktopApp.version, server.version) < 0 &&
    !showHow
  const withApp = runInApp && !!desktopApp?.canUpdate

  let status: string
  if (failed)
    status = isDesktop()
      ? t('settings.updates.failedDesktop')
      : t('settings.updates.failed')
  else if (tooOld) status = t('settings.updates.tooOld')
  else if (!latest) status = checking ? t('settings.updates.checkingFor') : ''
  else if (hasUpdate)
    status = t('settings.updates.available', { version: latest.version })
  else status = t('settings.updates.newest')

  return (
    <div className="flex flex-col gap-3 px-4 py-3 ui-native:bg-surface-raised">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1 basis-40">
          <p className="m-0 text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]">
            {desktopApp
              ? t('settings.updates.versions', {
                  app: desktopApp.version,
                  server: running,
                })
              : t('settings.updates.running', { version: running })}
          </p>
          <p className="m-0 text-[12px] text-fg-muted">
            {latest
              ? t('settings.updates.checked', {
                  version: latest.version,
                  ago: formatAgo(Date.now() - latest.checkedAt, t),
                })
              : t('settings.updates.notChecked')}
          </p>
        </div>
        <Button
          variant="secondary"
          disabled={checking}
          onClick={() => check(true)}
        >
          <RefreshCw
            size={16}
            aria-hidden="true"
            className={checking ? 'motion-safe:animate-spin' : ''}
          />
          {checking
            ? t('settings.updates.checking')
            : t('settings.updates.check')}
        </Button>
      </div>

      <StarPromptCard version={APP_INFO.version} />

      {stale && server && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-control bg-info/12 px-3 py-2">
          <p className="m-0 min-w-0 flex-1 basis-40 text-[13px] text-fg">
            {t('settings.updates.stale', {
              page: APP_INFO.version,
              server: server.version,
            })}
          </p>
          <Button
            variant="primary"
            size="sm"
            disabled={reloading}
            onClick={onReload}
          >
            {reloading
              ? t('settings.updates.reloading')
              : t('settings.updates.reload')}
          </Button>
        </div>
      )}

      {/* Stays mounted so a screen reader announces the result */}
      <p
        role="status"
        className={`m-0 text-[13px] empty:hidden ${failed ? 'text-danger' : 'text-fg-muted'}`}
      >
        {status}
      </p>

      {showHow && (
        <div className="flex flex-col gap-2">
          <p className="m-0 text-[12px] text-fg-muted">{t(how.where)}</p>
          {how.reinstall?.map(({ label, text }) => (
            <div key={text} className="flex flex-col gap-1">
              <p className="m-0 text-[12px] text-fg-muted">{t(label)}</p>
              {commandLine(text)}
            </div>
          ))}
          {(command || how.reinstall) && (
            <span role="status" className="sr-only">
              {copied ? t('settings.updates.commandCopied') : ''}
            </span>
          )}
          {command && (
            <>
              {commandLine(command)}
              {onRunUpdate && (
                <Button
                  variant="primary"
                  size="sm"
                  className="self-start"
                  disabled={starting}
                  onClick={() => void runUpdate(onRunUpdate)}
                >
                  <Play size={16} aria-hidden="true" />
                  {starting
                    ? t(
                        runInApp
                          ? 'settings.updates.startingApp'
                          : 'settings.updates.startingRun',
                      )
                    : t(
                        withApp
                          ? 'settings.updates.runWithApp'
                          : runInApp
                            ? 'settings.updates.runInApp'
                            : 'settings.updates.runInTab',
                      )}
                </Button>
              )}
              {runError && (
                <p role="alert" className="m-0 text-[13px] text-danger">
                  {runError}
                </p>
              )}
            </>
          )}
          {hasUpdate && latest && (
            <a
              href={latest.url}
              target="_blank"
              rel="noopener noreferrer"
              className={`self-start text-[13px] text-accent hover:underline ${FOCUS_RING}`}
            >
              {t('settings.updates.notes', { version: latest.version })}
            </a>
          )}
        </div>
      )}

      {appOlder && desktopApp && server && (
        <div className="flex flex-col gap-2">
          <p className="m-0 text-[13px] text-fg">
            {t('settings.updates.appOlder', {
              app: desktopApp.version,
              server: server.version,
            })}
          </p>
          {desktopApp.canUpdate && onUpdateApp ? (
            <Button
              variant="primary"
              size="sm"
              className="self-start"
              disabled={starting}
              onClick={() => void runUpdate(onUpdateApp)}
            >
              <Download size={16} aria-hidden="true" />
              {starting
                ? t('settings.updates.startingApp')
                : t('settings.updates.updateApp', { version: server.version })}
            </Button>
          ) : (
            <>
              <p className="m-0 text-[12px] text-fg-muted">
                {t('settings.updates.appManual')}
                {desktopApp.reason ? ` ${desktopApp.reason}` : ''}
              </p>
              <a
                href={RELEASES + server.version}
                target="_blank"
                rel="noopener noreferrer"
                className={`self-start text-[13px] text-accent hover:underline ${FOCUS_RING}`}
              >
                {t('settings.updates.notes', { version: server.version })}
              </a>
            </>
          )}
          {runError && (
            <p role="alert" className="m-0 text-[13px] text-danger">
              {runError}
            </p>
          )}
        </div>
      )}

      {backend && (
        <section
          aria-labelledby="updates-backend-title"
          className="flex flex-col gap-2 border-t border-border pt-3"
        >
          <h3
            id="updates-backend-title"
            className="m-0 text-[12px] font-medium text-fg-muted uppercase tracking-wide"
          >
            {t('settings.backend.title')}
          </h3>
          <MuxUpdateBlock onRun={backend.onRun} />
        </section>
      )}
    </div>
  )
}
