import { useT } from '../i18n/i18n-context'
import { markHidden } from '../utils/unsafe-chars'

// The lines of a prompt being written that have characters its field does not
// show, each marked: the agent would get them too
export function HiddenCharsNote({ text }: { text: string }) {
  const { t } = useT()
  const hidden = text
    .split('\n')
    .map(markHidden)
    .filter((l) => l.count > 0)
  if (hidden.length === 0) return null
  return (
    <div className="flex flex-col gap-1 text-[12px]">
      <span className="text-danger">
        {t('jobs.schedules.form.hiddenChars', {
          count: hidden.reduce((n, l) => n + l.count, 0),
        })}
      </span>
      <pre className="m-0 max-h-24 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-1.5 font-term text-[11px] text-danger ui-terminal:bg-bg">
        {hidden.map((l) => `${l.text}\n`).join('')}
      </pre>
    </div>
  )
}
