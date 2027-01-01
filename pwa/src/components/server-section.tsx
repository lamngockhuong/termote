import { useCallback, useEffect, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import {
  type DesktopServerStatus,
  fetchServerStatus,
  runServerAction,
  type ServerAction,
} from '../utils/desktop-server'
import { Button } from './ui/button'

const DONE: Record<ServerAction, MessageKey> = {
  start: 'settings.server.done.start',
  stop: 'settings.server.done.stop',
  restart: 'settings.server.done.restart',
}

type Notice =
  { tone: 'status'; text: string } | { tone: 'alert'; text: string } | null

// Settings > Termote on this computer (the desktop app only): the state of
// the Termote the app reaches, and Start, Stop and Restart, which the app
// runs with that Termote's own CLI. The app asks in a native dialog before a
// stop or a restart, since every device connected loses its terminals.
// Another number in reread: Termote was restarted elsewhere in Settings, read
// its state again.
export function ServerSection({ reread = 0 }: { reread?: number }) {
  const { t } = useT()
  const [status, setStatus] = useState<DesktopServerStatus | null>(null)
  const [loaded, setLoaded] = useState(false)
  const [working, setWorking] = useState<ServerAction | null>(null)
  const [notice, setNotice] = useState<Notice>(null)

  const refresh = useCallback(async () => {
    setStatus(await fetchServerStatus())
    setLoaded(true)
  }, [])

  // biome-ignore lint/correctness/useExhaustiveDependencies: reread asks for it
  useEffect(() => {
    void refresh()
  }, [refresh, reread])

  const act = async (action: ServerAction) => {
    setWorking(action)
    setNotice(null)
    const res = await runServerAction(action)
    setWorking(null)
    switch (res.kind) {
      case 'done':
        setNotice(
          res.warning
            ? { tone: 'alert', text: res.warning }
            : { tone: 'status', text: t(DONE[action]) },
        )
        break
      case 'busy':
        setNotice({ tone: 'alert', text: t('settings.server.busy') })
        break
      case 'failed':
        setNotice({
          tone: 'alert',
          text: res.message
            ? t('settings.server.failed', { message: res.message })
            : t('settings.server.failedPlain'),
        })
        break
      case 'cancelled':
        break
    }
    await refresh()
  }

  const running = status?.running === true
  const busy = working !== null || (status?.busy ?? '') !== ''
  return (
    <div className="flex flex-col gap-2 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.server.intro')}
      </p>
      {loaded && (
        <div className="min-w-0">
          {status ? (
            <>
              <p className="m-0 text-[15px] text-fg">
                {running
                  ? t('settings.server.running', {
                      version: status.version || '?',
                      backend: status.backend || '?',
                    })
                  : t('settings.server.notRunning')}
              </p>
              {running && (
                <p className="m-0 text-[12px] text-fg-muted">
                  {status.web
                    ? t('settings.server.webOn', { port: status.port })
                    : t('settings.server.webOff')}
                </p>
              )}
              {status.busy && (
                <p className="m-0 text-[12px] text-fg-muted">
                  {t('settings.server.busy')}
                </p>
              )}
            </>
          ) : (
            <p className="m-0 text-sm text-fg-muted">
              {t('settings.server.unknown')}
            </p>
          )}
        </div>
      )}
      {notice && (
        <p
          role={notice.tone}
          className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
        >
          {notice.text}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="secondary"
          disabled={busy || running}
          onClick={() => void act('start')}
        >
          {working === 'start'
            ? t('settings.server.working')
            : t('settings.server.start')}
        </Button>
        <Button
          size="sm"
          variant="secondary"
          disabled={busy || !running}
          onClick={() => void act('restart')}
        >
          {working === 'restart'
            ? t('settings.server.working')
            : t('settings.server.restart')}
        </Button>
        <Button
          size="sm"
          variant="danger"
          disabled={busy || !running}
          onClick={() => void act('stop')}
        >
          {working === 'stop'
            ? t('settings.server.working')
            : t('settings.server.stop')}
        </Button>
      </div>
    </div>
  )
}
