import { useState } from 'react'
import { RequestError, trustLanNetwork } from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { isDesktop } from '../utils/desktop'
import {
  applyStartOptions,
  previewStartOptions,
} from '../utils/desktop-start-options'
import {
  type LanNetworkRef,
  lanDanger,
  lanLaterKey,
  lanPutOff,
  opensOverLan,
  readLanLater,
  saveLanLater,
} from '../utils/lan-network'
import { serverErrorText } from '../utils/server-error'
import { startOptionsErrorText } from '../utils/start-options-error'
import { CopyButton } from './chat-copy-button'
import { Banner, type BannerVariant } from './ui/banner'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

const LAN_OFF_COMMAND = 'termote restart --lan=false'

interface Props {
  // The untrusted network this server is on; undefined for none
  lan: LanNetworkRef | undefined
  // The machine open in this page, which the banner is not about
  machine?: string
  // Reads lan again
  onRefresh: () => Promise<void> | void
  onNotice: (message: string, variant: 'success' | 'danger') => void
}

function bannerOf(n: LanNetworkRef): { variant: BannerVariant; k: MessageKey } {
  if (n.blocking) return { variant: 'info', k: 'shell.lan.blocking' }
  if (n.trust === 'unidentified')
    return n.noAuth
      ? { variant: 'danger', k: 'shell.lan.unidentifiedNoAuth' }
      : { variant: 'warning', k: 'shell.lan.unidentified' }
  return n.noAuth
    ? { variant: 'danger', k: 'shell.lan.unknownNoAuth' }
    : { variant: 'warning', k: 'shell.lan.unknown' }
}

// Warns that LAN access is on in a network the user has not trusted, with
// what to do about it: trust the network, turn LAN access off, or put the
// banner off for this tab.
export function LanNetworkBanner({ lan, machine, onRefresh, onNotice }: Props) {
  const { t, locale } = useT()
  const { listComma, sentenceGap } = LANGUAGES[locale]
  const [later, setLater] = useState(readLanLater)
  const [busy, setBusy] = useState(false)
  const [offOpen, setOffOpen] = useState(false)

  const trust = async (id: string) => {
    setBusy(true)
    try {
      const { served } = await trustLanNetwork(id)
      // Blocking stays on: a device on another subnet of the same place is
      // still refused, and is told nothing
      if (served.length > 0)
        onNotice(
          t('shell.lan.trusted', { subnets: served.join(listComma) }),
          'success',
        )
    } catch (err) {
      onNotice(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('shell.lan.trustFailed'),
        'danger',
      )
    }
    // Refused too: the machine may be on another network, whose banner takes
    // this one's place. Never sent again for that one by itself.
    await onRefresh()
    setBusy(false)
  }

  // The desktop app: its native dialog asks first, then Termote restarts,
  // as from Settings
  const turnOff = async () => {
    setBusy(true)
    const change = { lan: false }
    const checked = await previewStartOptions(change)
    const res =
      checked.kind === 'ok' ? await applyStartOptions(change) : checked
    if (res.kind === 'done') {
      onNotice(t('settings.options.applied'), 'success')
      await onRefresh()
    } else if (res.kind !== 'cancelled') {
      onNotice(startOptionsErrorText(res, t), 'danger')
    }
    setBusy(false)
  }

  const shown = lan && !lanPutOff(lan, later) ? lan : undefined
  const look = shown && bannerOf(shown)
  return (
    <>
      {shown && look && (
        <Banner
          variant={look.variant}
          wrap
          action={
            <>
              {!lanDanger(shown) && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setLater(saveLanLater(later, lanLaterKey(shown)))
                  }}
                >
                  {t('shell.lan.later')}
                </Button>
              )}
              {!shown.blocking && (
                <Button
                  size="sm"
                  disabled={busy}
                  onClick={() =>
                    isDesktop() ? void turnOff() : setOffOpen(true)
                  }
                >
                  {t('shell.lan.turnOff')}
                </Button>
              )}
              {shown.trust === 'ok' && (
                <Button
                  variant="primary"
                  size="sm"
                  disabled={busy}
                  onClick={() => void trust(shown.id)}
                >
                  {t('shell.lan.trust')}
                </Button>
              )}
            </>
          }
        >
          {t(look.k)}
          {shown.trust === 'local_only' &&
            `${sentenceGap}${t('shell.lan.localOnly')}`}
          {machine && `${sentenceGap}${t('shell.lan.notMachine', { machine })}`}
        </Banner>
      )}
      <Sheet
        isOpen={offOpen}
        onClose={() => setOffOpen(false)}
        title={t('shell.lan.offTitle')}
      >
        <div className="flex flex-col gap-3 p-4 text-sm text-fg-muted">
          <p className="m-0">{t('shell.lan.offBody')}</p>
          <div className="flex items-center gap-2 rounded-control border border-border bg-bg px-2.5 py-1.5">
            <code className="min-w-0 flex-1 break-words font-term text-fg select-all">
              {LAN_OFF_COMMAND}
            </code>
            <CopyButton
              text={() => LAN_OFF_COMMAND}
              label={t('shell.lan.copy')}
            />
          </div>
          {opensOverLan() && (
            <p role="note" className="m-0 text-fg">
              {t('shell.lan.offCut')}
            </p>
          )}
        </div>
      </Sheet>
    </>
  )
}
