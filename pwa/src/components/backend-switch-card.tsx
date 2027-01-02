import { Check, Copy } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { SwitchTarget } from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { currentMachine } from '../utils/api-base'
import {
  BACKEND_NAMES,
  type BackendOffer,
  fetchBackendOffer,
  putOffSwitch,
  type SwitchedAgent,
  switchBackend,
  switchPutOff,
} from '../utils/backend-switch'
import { writeClipboard } from '../utils/copy-text'
import { isDesktop } from '../utils/desktop'
import { SettingsCard } from './settings-card'
import { Button } from './ui/button'

// Only ids BACKEND_NAMES has come here (fetchBackendOffer, SwitchTarget)
const nameOf = (id: string) => BACKEND_NAMES[id]

function Why({ from, to }: { from: string; to: string }) {
  const { t } = useT()
  return (
    <>
      <p className="m-0 text-[13px] text-fg">
        {t('settings.backendSwitch.why', { from, to })}
      </p>
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.backendSwitch.what', { from })}
      </p>
    </>
  )
}

// What became of the agents the user took along to the backend called to
function Agents({ to, list }: { to: string; list: SwitchedAgent[] }) {
  const { t, locale } = useT()
  const { colon, parens } = LANGUAGES[locale]
  const [open, close] = parens
  const moved = list.filter((a) => a.state === 'moved').length
  const part = (state: SwitchedAgent['state'], title: string) => {
    const some = list.filter((a) => a.state === state)
    if (some.length === 0) return null
    return (
      <div className="flex flex-col gap-1">
        <p className="m-0 text-[13px] text-fg">{title}</p>
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {some.map((a, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: never reordered
            <li key={i} className="text-[12px] text-fg-muted">
              {`${a.workspace}${a.tab && ` / ${a.tab}`}${colon}${a.name}`}
              {a.reason &&
                open +
                  t(`settings.backendSwitch.agent.${a.reason}`, { to }) +
                  close}
              {a.command && (
                <>
                  <br />
                  {t('settings.backendSwitch.agents.byHand')}
                  <code className="block overflow-x-auto whitespace-nowrap rounded-control bg-surface px-2 py-1.5 font-mono text-[12px] text-fg select-all ui-native:bg-bg">
                    {a.command}
                  </code>
                </>
              )}
            </li>
          ))}
        </ul>
      </div>
    )
  }
  return (
    <>
      {moved > 0 && (
        <p className="m-0 text-[13px] text-fg-muted">
          {t('settings.backendSwitch.agents.moved', { count: moved })}
        </p>
      )}
      {part('failed', t('settings.backendSwitch.agents.failed'))}
      {part('stays', t('settings.backendSwitch.agents.left'))}
    </>
  )
}

// Settings > Termote on this computer (the desktop app only): moving the
// Termote the app reaches to herdr-core or Herdr, going on with a move that
// was cut short, and going back. The app runs that Termote's own CLI, which
// says what moves, and asks in a native dialog first. Nothing for a Termote
// without the command, nor while a machine is open: its command is in About.
export function BackendSwitchCard({
  reread = 0,
  onMoved,
}: {
  // Another number: what Termote runs with changed, read the offer again
  reread?: number
  // A move ended, or failed on its way: Termote may have restarted
  onMoved?: () => void
}) {
  const { t, locale } = useT()
  const [offer, setOffer] = useState<BackendOffer | null>(null)
  const [working, setWorking] = useState(false)
  const [notice, setNotice] = useState<{ alert: boolean; text: string }>()
  const [agents, setAgents] = useState({ to: '', list: [] as SwitchedAgent[] })
  const [, setPutOff] = useState(0)

  const refresh = useCallback(async () => {
    setOffer(currentMachine() ? null : await fetchBackendOffer())
  }, [])
  // biome-ignore lint/correctness/useExhaustiveDependencies: reread asks for it
  useEffect(() => {
    void refresh()
  }, [refresh, reread])

  if (!offer) return null
  const from = offer.savedName
  const to = offer.to[0]
  const suggested = !!to && !switchPutOff(to)
  if (!to && !offer.back && !offer.resume && !notice) return null

  const move = async (id: string, name: string) => {
    setWorking(true)
    setNotice(undefined)
    setAgents({ to: name, list: [] })
    const res = await switchBackend(id)
    setWorking(false)
    if (res.kind === 'done' || res.kind === 'unfinished')
      setAgents({ to: name, list: res.agents })
    switch (res.kind) {
      case 'done':
        setNotice({
          alert: false,
          text: t('settings.backendSwitch.done', { name }),
        })
        break
      case 'rolledBack':
      case 'unfinished': {
        const said =
          res.kind === 'rolledBack'
            ? t('settings.backendSwitch.rolledBack', { from, to: name })
            : t('settings.backendSwitch.unfinished', { name })
        setNotice({
          alert: true,
          text: res.message
            ? `${said}${LANGUAGES[locale].sentenceGap}${t('settings.backendSwitch.cause', { cause: res.message })}`
            : said,
        })
        break
      }
      case 'busy':
        setNotice({ alert: true, text: t('settings.server.busy') })
        break
      case 'failed':
        setNotice({
          alert: true,
          text: res.message
            ? t('settings.server.failed', { message: res.message })
            : t('settings.server.failedPlain'),
        })
        break
    }
    if (res.kind !== 'cancelled' && res.kind !== 'busy') onMoved?.()
    await refresh()
  }

  return (
    <div className="pt-4">
      <SettingsCard title={t('settings.backend.title')}>
        <div className="flex flex-col gap-2 px-4 py-2.5 ui-native:bg-surface-raised">
          {suggested && <Why from={from} to={nameOf(to)} />}
          {offer.resume && (
            <p className="m-0 text-[13px] text-fg">
              {t('settings.backendSwitch.resumeHint')}
            </p>
          )}
          {working && (
            <p role="status" className="m-0 text-[13px] text-fg-muted">
              {t('settings.backendSwitch.working')}
            </p>
          )}
          {notice && (
            <p
              role={notice.alert ? 'alert' : 'status'}
              className={`m-0 text-[13px] ${notice.alert ? 'text-danger' : 'text-fg-muted'}`}
            >
              {notice.text}
            </p>
          )}
          <Agents {...agents} />
          <div className="flex flex-wrap gap-2">
            {offer.resume && (
              <Button
                variant="primary"
                size="sm"
                disabled={working}
                onClick={() => void move(offer.saved, from)}
              >
                {t('settings.backendSwitch.resume', { name: from })}
              </Button>
            )}
            {offer.to.map((id, i) => (
              <Button
                key={id}
                variant={suggested && i === 0 ? 'primary' : 'secondary'}
                size="sm"
                disabled={working}
                onClick={() => void move(id, nameOf(id))}
              >
                {t('settings.backendSwitch.move', { name: nameOf(id) })}
              </Button>
            ))}
            {suggested && (
              <Button
                variant="ghost"
                size="sm"
                disabled={working}
                onClick={() => {
                  putOffSwitch(to)
                  setPutOff((n) => n + 1)
                }}
              >
                {t('settings.backendSwitch.later')}
              </Button>
            )}
            {offer.back && (
              <Button
                variant="ghost"
                size="sm"
                disabled={working}
                onClick={() => void move(offer.back, offer.backName)}
              >
                {t('settings.backendSwitch.back', { name: offer.backName })}
              </Button>
            )}
          </div>
          {offer.back && (
            <p className="m-0 text-[12px] text-fg-muted">
              {t('settings.backendSwitch.backHint', { name: offer.backName })}
            </p>
          )}
        </div>
      </SettingsCard>
    </div>
  )
}

interface HintProps {
  // The backend in use, as it is called there
  from: string
  to: SwitchTarget
  // The machine open in this page: the command is for a terminal there
  machine?: string
}

// Settings > About, under the terminal backend: why to move and the command
// to copy. A browser, a phone and a machine's view never change a backend;
// the desktop app has the button for its own Termote (BackendSwitchCard).
// The command is written here, never taken from a server's answer.
export function BackendMoveHint({ from, to, machine }: HintProps) {
  const { t } = useT()
  const [putOff, setPutOff] = useState(() => switchPutOff(to))
  const [copied, setCopied] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(null)
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current)
    },
    [],
  )
  if (putOff || (isDesktop() && !machine)) return null
  const command = `termote backend switch ${to}`

  const copy = async () => {
    try {
      await writeClipboard(command)
      setCopied(true)
      if (timer.current) clearTimeout(timer.current)
      timer.current = setTimeout(() => setCopied(false), 2000)
    } catch {
      // No clipboard (an http page): the command stays selectable.
    }
  }

  return (
    <section
      aria-label={t('settings.backendSwitch.title', { name: nameOf(to) })}
      className="flex flex-col gap-2 rounded-control border border-border p-3"
    >
      <p className="m-0 text-[13px] font-medium text-fg">
        {t('settings.backendSwitch.title', { name: nameOf(to) })}
      </p>
      <Why from={from} to={nameOf(to)} />
      <p className="m-0 text-[12px] text-fg-muted">
        {machine
          ? t('settings.backendSwitch.howMachine', { label: machine })
          : t('settings.backendSwitch.how')}
      </p>
      <code className="overflow-x-auto whitespace-nowrap rounded-control bg-surface px-2 py-1.5 font-mono text-[12px] text-fg select-all ui-native:bg-bg">
        {command}
      </code>
      <div className="flex flex-wrap gap-2">
        <Button variant="ghost" size="sm" onClick={() => void copy()}>
          {copied ? (
            <Check size={16} aria-hidden="true" />
          ) : (
            <Copy size={16} aria-hidden="true" />
          )}
          {copied ? t('settings.copied') : t('settings.updates.copy')}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            putOffSwitch(to)
            setPutOff(true)
          }}
        >
          {t('settings.backendSwitch.later')}
        </Button>
      </div>
      <span role="status" className="sr-only">
        {copied ? t('settings.updates.commandCopied') : ''}
      </span>
    </section>
  )
}
