import { useEffect, useState } from 'react'
import type { LanChange, LanNetworkState } from '../hooks/use-lan-network'
import { RequestError } from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { formatDate } from '../i18n/format'
import { useT } from '../i18n/i18n-context'
import {
  type LanNetworkView,
  opensOverLan,
  type TrustedLan,
} from '../utils/lan-network'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { SettingsCard } from './settings-card'
import { SettingsRow } from './settings-row'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Switch } from './ui/switch'

type Pending = { kind: 'block' } | { kind: 'forget'; network: TrustedLan }
type Notice = { tone: 'status' | 'alert'; text: string } | null

// How often the networks are read while they are on screen. Nothing else tells
// of a move between two trusted ones: the banner's network is none in both.
export const LAN_READ_MS = 30_000

const ROW = 'flex items-center gap-3 px-4 py-2.5 ui-native:bg-surface-raised'

// Settings > LAN network: whether other machines are refused on a network
// that is not trusted, the networks trusted, and the network cards on one
// that cannot be identified. A change that may cut this very page off asks
// first; the connection closing before the answer is told as that, not as an
// error.
export function LanNetworkSection({
  view,
  state,
}: {
  view: LanNetworkView
  state: Pick<LanNetworkState, 'setBlock' | 'forget' | 'refresh'>
}) {
  const { t, locale } = useT()
  const [busy, setBusy] = useState(false)
  const [pending, setPending] = useState<Pending | null>(null)
  const [notice, setNotice] = useState<Notice>(null)

  const { refresh } = state
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') refresh()
    }
    const timer = setInterval(onVisible, LAN_READ_MS)
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [refresh])

  // cuts: the change may close this page's own connection
  const run = async (cuts: boolean, change: () => Promise<LanChange>) => {
    setBusy(true)
    setNotice(null)
    try {
      const how = await change()
      if (how === 'lost')
        setNotice({
          tone: cuts ? 'status' : 'alert',
          text: t(cuts ? 'settings.lan.lost' : 'settings.lan.noAnswer'),
        })
      if (how === 'undone')
        setNotice({ tone: 'alert', text: t('settings.lan.undone') })
    } catch (err) {
      setNotice({
        tone: 'alert',
        text:
          err instanceof RequestError
            ? serverErrorText(err, t)
            : t('errors.unknown'),
      })
    } finally {
      setBusy(false)
    }
  }
  const setBlock = (on: boolean) => {
    if (on && opensOverLan()) setPending({ kind: 'block' })
    else void run(false, () => state.setBlock(on))
  }
  const forget = (network: TrustedLan) => {
    // Even with blocking off here: it may have been turned on elsewhere since
    if (opensOverLan()) setPending({ kind: 'forget', network })
    else void run(false, () => state.forget(network.id))
  }
  const confirm = () => {
    const p = pending as Pending
    setPending(null)
    void run(true, () =>
      p.kind === 'block' ? state.setBlock(true) : state.forget(p.network.id),
    )
  }

  // Blocking saved as on where Termote is not shown its networks
  const noEffect = view.state === 'unsupported'
  return (
    <div className="flex flex-col gap-4 pt-1">
      <SettingsCard title={t('settings.lan.access')}>
        <SettingsRow
          title="settings.lan.block"
          desc={t('settings.lan.blockDesc')}
        >
          <Switch
            label={t('settings.lan.block')}
            checked={view.block}
            disabled={busy}
            onChange={setBlock}
          />
          {view.served.length > 0 && (
            <p role="note" className="m-0 w-full text-[12px] text-fg">
              {t('settings.lan.served', {
                subnets: view.served.join(LANGUAGES[locale].listComma),
              })}
            </p>
          )}
          {noEffect && (
            <p role="note" className="m-0 w-full text-[12px] text-warning">
              {t('settings.lan.noEffect')}
            </p>
          )}
          {view.fileUnusable && (
            <p role="note" className="m-0 w-full text-[12px] text-danger">
              {t('settings.lan.fileUnusable')}
            </p>
          )}
        </SettingsRow>
      </SettingsCard>
      {notice && (
        <p
          role={notice.tone}
          className={`m-0 px-4 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg'}`}
        >
          {notice.text}
        </p>
      )}
      {!noEffect && (
        <SettingsCard title={t('settings.lan.trusted')}>
          {view.networks.length === 0 ? (
            <p className={`m-0 text-sm text-fg-muted ${ROW}`}>
              {t('settings.lan.none')}
            </p>
          ) : (
            view.networks.map((n) => (
              <div key={n.id} className={ROW}>
                <div className="min-w-0 flex-1">
                  <p className="m-0 flex flex-wrap items-center gap-x-2 text-[15px] text-fg">
                    <span className="font-term">{n.subnet}</span>
                    {n.inUse && (
                      <span className="rounded-full bg-accent-soft px-2 py-0.5 text-[11px] text-accent-text">
                        {t('settings.lan.inUse')}
                      </span>
                    )}
                  </p>
                  {Number.isFinite(Date.parse(n.addedAt)) && (
                    <p className="m-0 text-[12px] text-fg-muted">
                      {t('settings.lan.added', {
                        date: formatDate(Date.parse(n.addedAt), locale),
                      })}
                    </p>
                  )}
                </div>
                <Button
                  size="sm"
                  variant="danger"
                  disabled={busy}
                  aria-label={t('settings.lan.forgetNamed', {
                    subnet: n.subnet,
                  })}
                  onClick={() => forget(n)}
                >
                  {t('settings.lan.forget')}
                </Button>
              </div>
            ))
          )}
        </SettingsCard>
      )}
      {view.unidentified.length > 0 && (
        <SettingsCard
          title={t('settings.lan.unidentified')}
          desc={t('settings.lan.unidentifiedDesc')}
        >
          {view.unidentified.map((c) => (
            <div key={`${c.card} ${c.subnet}`} className={ROW}>
              <p className="m-0 min-w-0 flex-1 break-words text-[15px] text-fg">
                {visibleUnsafe(c.card)}
              </p>
              <span className="font-term text-[13px] text-fg-muted">
                {c.subnet}
              </span>
            </div>
          ))}
        </SettingsCard>
      )}
      <ConfirmDialog
        isOpen={!!pending}
        title={t('settings.lan.cutTitle')}
        confirmLabel={t(
          pending?.kind === 'forget'
            ? 'settings.lan.forget'
            : 'settings.lan.cutBlock',
        )}
        destructive
        defaultAction="cancel"
        onConfirm={confirm}
        onCancel={() => setPending(null)}
      >
        {t(
          pending?.kind === 'forget'
            ? 'settings.lan.cutForgetBody'
            : 'settings.lan.cutBlockBody',
        )}
      </ConfirmDialog>
    </div>
  )
}
