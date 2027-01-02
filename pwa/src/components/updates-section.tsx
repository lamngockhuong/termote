import { Check, Copy, Download, Play, RefreshCw } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import {
  availableUpdate,
  compareVersions,
  isReleaseVersion,
  useUpdateCheck,
} from '../hooks/use-update-check'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { APP_INFO } from '../utils/app-info'
import type { ServerInfo } from '../utils/app-update'
import { writeClipboard } from '../utils/copy-text'
import { isDesktop, STORE_PAGE_URL } from '../utils/desktop'
import { formatAgo } from '../utils/format-ago'
import { MachineUpdateBlock } from './machine-update-block'
import { MuxUpdateBlock } from './mux-update-block'
import { StarPromptCard } from './star-prompt-card'
import { Button, FOCUS_RING } from './ui/button'
import { UPDATE_HOW } from './update-how'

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
  // The machine open in this page: its own Termote, shown first, apart
  // from this server's; onRun runs its update in a new tab there. backend
  // is that machine's terminal backend, as the one above is this server's
  machine?: {
    label: string
    onRun?: () => Promise<string | undefined>
    backend?: { onRun?: (name: string) => Promise<string | undefined> }
  }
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
  machine,
}: Props) {
  const { t, locale } = useT()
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
  const desktopApp = isDesktop() ? app : null
  const withApp = runInApp && !!desktopApp?.canUpdate
  // The version the desktop app's "Update the app" takes: what the app
  // says (the newest release, past the server or not); from an app too old
  // to tell, the server's version when it is newer and on the newest
  // release. Hidden while the server's button already offers the app too.
  const appRelease = !!desktopApp && desktopApp.version !== 'dev'
  const appTo =
    !desktopApp || !server || !appRelease
      ? ''
      : desktopApp.updateTo !== undefined
        ? desktopApp.updateTo
        : compareVersions(desktopApp.version, server.version) < 0 && !showHow
          ? server.version
          : ''
  const appUpdate = !!appTo && !(showHow && !!command && withApp)
  // The app is a release newer than its server, any install kind (for a
  // checkout: pull it)
  const appAhead =
    appRelease &&
    !!server &&
    isReleaseVersion(server.version) &&
    compareVersions(desktopApp.version, server.version) > 0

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
      {machine && (
        <section
          aria-labelledby="updates-machine-title"
          className="flex flex-col gap-2 border-b border-border pb-3"
        >
          <h3
            id="updates-machine-title"
            className="m-0 text-[12px] font-medium text-fg-muted uppercase tracking-wide"
          >
            {t('settings.updates.machineTitle', { label: machine.label })}
          </h3>
          <MachineUpdateBlock
            label={machine.label}
            latest={latest}
            here={server?.version}
            onRun={machine.onRun}
          />
          {machine.backend && (
            <section
              aria-labelledby="updates-machine-backend-title"
              className="flex flex-col gap-2 pt-1"
            >
              <h4
                id="updates-machine-backend-title"
                className="m-0 text-[12px] font-medium text-fg-muted"
              >
                {t('settings.backend.machineTitle', { label: machine.label })}
              </h4>
              <MuxUpdateBlock
                machine={machine.label}
                onRun={machine.backend.onRun}
              />
            </section>
          )}
        </section>
      )}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1 basis-40">
          <p className="m-0 text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]">
            {desktopApp
              ? t('settings.updates.versions', {
                  app: desktopApp.version,
                  server: running,
                })
              : machine
                ? t('settings.updates.runningHere', { version: running })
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
          {desktopApp?.store && (
            <p className="m-0 text-[12px] text-fg-muted">
              {t('settings.updates.appStore')}
            </p>
          )}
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

      {appAhead && desktopApp && server && (
        <p className="m-0 text-[13px] text-fg">
          {t('settings.updates.appAhead', {
            app: desktopApp.version,
            server: server.version,
          })}
        </p>
      )}

      {appUpdate && desktopApp && server && (
        <div className="flex flex-col gap-2">
          <p className="m-0 text-[13px] text-fg">
            {desktopApp.updateTo === undefined
              ? t('settings.updates.appOlder', {
                  app: desktopApp.version,
                  server: server.version,
                })
              : t('settings.updates.appAvailable', { version: appTo })}
          </p>
          {desktopApp.aheadOfServer &&
            !appAhead &&
            isReleaseVersion(server.version) && (
              <p className="m-0 text-[12px] text-fg-muted">
                {t('settings.updates.appPastServer', {
                  server: server.version,
                })}
              </p>
            )}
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
                : t('settings.updates.updateApp', { version: appTo })}
            </Button>
          ) : (
            <>
              {desktopApp.store ? (
                <a
                  href={STORE_PAGE_URL}
                  className={`self-start text-[13px] text-accent hover:underline ${FOCUS_RING}`}
                >
                  {t('settings.updates.openStore')}
                </a>
              ) : (
                <p className="m-0 text-[12px] text-fg-muted">
                  {t('settings.updates.appManual')}
                  {desktopApp.reason
                    ? LANGUAGES[locale].sentenceGap + desktopApp.reason
                    : ''}
                </p>
              )}
              <a
                href={RELEASES + appTo}
                target="_blank"
                rel="noopener noreferrer"
                className={`self-start text-[13px] text-accent hover:underline ${FOCUS_RING}`}
              >
                {t('settings.updates.notes', { version: appTo })}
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
