import { useOpenMachine } from '../contexts/open-machine-context'
import { useT } from '../i18n/i18n-context'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'

interface Props {
  // Opens Settings > About, where the machine's Termote is updated; none:
  // the one App gives
  onOpenUpdates?: () => void
}

// In place of a feature the open machine's Termote is too old for
export function MachineTooOld({ onOpenUpdates }: Props) {
  const { t } = useT()
  const machine = useOpenMachine()
  const open = onOpenUpdates ?? machine.openUpdates
  return (
    <div className="flex flex-wrap items-center gap-2 text-[12px]">
      <p className="m-0 min-w-0 flex-1 text-warning">
        {t('settings.machineTooOld', { machine: visibleUnsafe(machine.label) })}
      </p>
      {open && (
        <Button size="sm" onClick={open}>
          {t('settings.machineTooOld.open')}
        </Button>
      )}
    </div>
  )
}
