import { Copy } from 'lucide-react'
import { useState } from 'react'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { writeClipboard } from '../utils/copy-text'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { cellText } from './table-grid'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { Sheet } from './ui/sheet'

interface Props {
  // The cell being edited, or none
  cell?: { row: number; name: string; value: string }
  // Sets the cell to value, the same one included (nothing to change)
  onApply: (value: string) => void
  // The header row: its name is set, no row added or deleted around it
  headerRow?: boolean
  onInsertAbove: () => void
  onInsertBelow: () => void
  onDelete: () => void
  onClose: () => void
  notify: (message: string) => void
}

// One cell of a table being edited: its whole value in a textarea (a value
// may hold line breaks), and the row's own actions.
export function CellEditSheet({ cell, onClose, ...rest }: Props) {
  const { t } = useT()
  return (
    <Sheet
      isOpen={!!cell}
      onClose={onClose}
      title={
        cell && (
          <>
            {t('files.grid.rowN', { row: cell.row + 1 })} ·{' '}
            <bdi>{cellText(cell.name)}</bdi>
          </>
        )
      }
    >
      {cell && (
        <CellForm
          // A new cell starts from its own value
          key={`${cell.row}\u0000${cell.name}\u0000${cell.value}`}
          value={cell.value}
          onClose={onClose}
          {...rest}
        />
      )}
    </Sheet>
  )
}

function CellForm({
  value: initial,
  onApply,
  headerRow = false,
  onInsertAbove,
  onInsertBelow,
  onDelete,
  onClose,
  notify,
}: Omit<Props, 'cell'> & { value: string }) {
  const { t, locale } = useT()
  const [input, setInput] = useState(initial)
  // A value can hold characters that make it read as something else: they
  // are shown, since the textarea draws them as nothing (or reorders text)
  const shown = visibleUnsafe(input, true)
  const copy = async () => {
    try {
      await writeClipboard(input)
      notify(t('files.cell.copied'))
    } catch {
      notify(t('files.cell.copyFailed'))
    }
  }
  return (
    <div className="flex flex-col gap-3 p-4">
      <div className="flex items-start gap-1">
        <textarea
          aria-label={t('files.cell.value')}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          rows={4}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          autoComplete="off"
          className={`min-h-24 w-full flex-1 resize-y rounded-control border border-border bg-bg p-2 font-term text-[13px] text-fg pointer-coarse:text-[16px] ${FOCUS_RING}`}
        />
        <IconButton aria-label={t('files.skipped.copyValue')} onClick={copy}>
          <Copy size={16} aria-hidden="true" />
        </IconButton>
      </div>
      {shown !== input.replace(/\r\n/g, '\n') && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('files.cell.hidden')}
          {LANGUAGES[locale].sentenceGap}
          <bdi className="whitespace-pre-wrap break-all font-term">{shown}</bdi>
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        {!headerRow && (
          <>
            <Button variant="danger" onClick={onDelete} className="mr-auto">
              {t('files.table.deleteRow')}
            </Button>
            <Button onClick={onInsertAbove}>
              {t('files.columnMenu.rowAbove')}
            </Button>
            <Button onClick={onInsertBelow}>{t('files.cell.addBelow')}</Button>
          </>
        )}
        <Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="primary" onClick={() => onApply(input)}>
          {t('files.cell.apply')}
        </Button>
      </div>
    </div>
  )
}
