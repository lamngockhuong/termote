import { Minus, Plus } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { GateSaveState, GateSlotsControl } from '../hooks/use-gate-slots'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { GateAdvice, GateSlots } from '../utils/gate'
import { errorKey } from '../utils/server-error'
import { Button, IconButton } from './ui/button'

type T = Translate<MessageKey>

// i18n-ignore: what the user types
const command = (slots: number) => `termote gate config set slots ${slots}`

// The advice, when it is for another number, and below it the number itself
// once the user opens it. In the sheet, not in a popover: one outside the
// sheet's dialog takes no tap.
export function GateSlotsPanel({
  id,
  slots,
  control,
  open,
  onOpen,
  onSaved,
}: {
  id: string
  slots: GateSlots
  control: GateSlotsControl
  open: boolean
  onOpen: () => void
  // The machine answered, or may have taken the number all the same
  onSaved: () => void
}) {
  const { t, locale } = useT()
  const { save, set } = control
  // What the user picked and did not save yet; null follows the machine
  const [draft, setDraft] = useState<number | 'default' | null>(null)
  const [told, setTold] = useState(false)
  const note = useRef<HTMLParagraphElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const byDefault = draft === 'default'
  const value = Math.min(
    byDefault ? slots.default : (draft ?? slots.slots),
    slots.max,
  )
  const saving = save.is === 'saving'
  const suggested = slots.canChange ? slots.advice?.suggested : undefined

  const pick = (n: typeof draft) => {
    setDraft(n)
    setTold(false)
  }
  const send = async () => {
    setTold(true)
    if (await set(byDefault ? null : value)) setDraft(null)
    onSaved()
  }
  // The button pressed is disabled now, so the focus goes to how it ended,
  // unless the user has moved on
  const ended = told && !saving && save.is !== 'idle'
  useEffect(() => {
    const at = document.activeElement
    if (ended && (at === document.body || panel.current?.contains(at)))
      note.current?.focus()
  }, [ended])

  return (
    <>
      {slots.advice?.suggested != null && (
        <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
          <p className="m-0 min-w-0 flex-1 basis-48 text-xs text-fg">
            {adviceText(slots.advice, t)}
          </p>
          {suggested != null && (
            <Button
              size="sm"
              disabled={saving}
              onClick={() => {
                pick(suggested)
                onOpen()
              }}
            >
              {t('shell.gate.set.fill', { count: suggested })}
            </Button>
          )}
        </div>
      )}
      <div
        ref={panel}
        id={id}
        hidden={!open}
        className="rounded-control border border-border p-3"
      >
        {open && (
          <div className="flex flex-col gap-3">
            {slots.canChange ? (
              <>
                <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                  <div className="flex items-center gap-1">
                    <IconButton
                      aria-label={t('shell.gate.set.fewer')}
                      variant="secondary"
                      disabled={saving}
                      // Not disabled at the end, where it would lose the focus
                      aria-disabled={value <= 1}
                      className="aria-disabled:opacity-50"
                      onClick={() => value > 1 && pick(value - 1)}
                    >
                      <Minus size={16} aria-hidden="true" />
                    </IconButton>
                    <output className="min-w-10 text-center text-base font-medium tabular-nums text-fg">
                      {value}
                    </output>
                    <IconButton
                      aria-label={t('shell.gate.set.more')}
                      variant="secondary"
                      disabled={saving}
                      aria-disabled={value >= slots.max}
                      className="aria-disabled:opacity-50"
                      onClick={() => value < slots.max && pick(value + 1)}
                    >
                      <Plus size={16} aria-hidden="true" />
                    </IconButton>
                  </div>
                  <Button
                    variant="primary"
                    disabled={
                      saving ||
                      (byDefault ? !slots.custom : value === slots.slots)
                    }
                    onClick={() => void send()}
                  >
                    {t(
                      saving ? 'shell.gate.set.saving' : 'shell.gate.set.save',
                    )}
                  </Button>
                  {slots.custom && (
                    <Button
                      disabled={saving}
                      aria-pressed={byDefault}
                      className="aria-pressed:border-accent aria-pressed:text-accent"
                      onClick={() => pick(byDefault ? null : 'default')}
                    >
                      {t('shell.gate.set.reset')}
                    </Button>
                  )}
                </div>
                {ended && (
                  <p
                    ref={note}
                    tabIndex={-1}
                    className={`m-0 text-xs outline-none ${save.is === 'saved' ? 'text-success' : 'text-danger'}`}
                  >
                    {saveText(save, t)}
                  </p>
                )}
                <div className="flex flex-col gap-1 text-xs text-fg-muted">
                  <p className="m-0">
                    {t('shell.gate.set.default', { count: slots.default })}
                  </p>
                  <p className="m-0">{t('shell.gate.set.cost')}</p>
                  {value < slots.slots && (
                    <p className="m-0">{t('shell.gate.set.lowering')}</p>
                  )}
                </div>
              </>
            ) : (
              <p className="m-0 text-xs text-fg-muted">
                {t('shell.gate.set.cli')}
                {LANGUAGES[locale].sentenceGap}
                <code className="font-mono text-fg wrap-anywhere">
                  {command(slots.advice?.suggested ?? slots.default)}
                </code>
              </p>
            )}
            {slots.advice && slots.advice.suggested === null && (
              <p className="m-0 text-xs text-fg-muted">
                {adviceText(slots.advice, t)}
              </p>
            )}
          </div>
        )}
      </div>
    </>
  )
}

function saveText(save: GateSaveState, t: T): string {
  switch (save.is) {
    case 'refused':
      return t(errorKey(save.code))
    case 'saved':
      return t('shell.gate.set.saved')
    case 'failed':
      return t('shell.gate.set.failed')
    default:
      return t('shell.gate.set.unsure')
  }
}

function adviceText(a: GateAdvice, t: T): string {
  const { commands, days, waitedPercent } = a.basis
  // raise and lower always name a number (parseGateSlots)
  const count = a.suggested as number
  switch (a.action) {
    case 'raise':
      return t('shell.gate.advice.raise', {
        count,
        percent: waitedPercent,
      })
    case 'lower':
      return t('shell.gate.advice.lower', { count })
    case 'keep':
      return t('shell.gate.advice.keep', { count: commands })
    case 'not_enough':
      return t('shell.gate.advice.notEnough', { commands, days })
    case 'not_measured':
      return t('shell.gate.advice.notMeasured')
  }
}
