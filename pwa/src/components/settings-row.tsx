import { type ReactNode, useContext, useId } from 'react'
import { RowHintId, useRowHint } from '../hooks/use-row-hint'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { describeFields, RowHint } from './row-hint'
import {
  matchesSettings,
  SettingsGroupTexts,
  useMessageTexts,
  useSettingsWords,
} from './settings-search'

// The look of a text field or a select in a settings row.
export const CONTROL =
  'h-9 rounded-control border border-border bg-bg text-[13px] text-fg pointer-coarse:h-touch'

// One line of a settings group: the title on the left, the control on the
// right; `stack` puts the control under the title instead, for a choice of
// three or more. `htmlFor` makes the title the label of a text field.
// Its hint stays out of sight (RowHint): a card over the row while the mouse
// rests on it or Tab moved focus into it, a line under the title after a tap
// on the title; its control names it in aria-describedby either way.
// During a search it matches on its title (in English too), its hint as shown
// and its keywords; one that does not is hidden, not unmounted, so what was
// typed in it stays. One found only by its hint shows the hint.
export function SettingsRow({
  title,
  shortTitle,
  desc,
  keywords,
  names = [],
  htmlFor,
  layout = 'inline',
  children,
}: {
  title: MessageKey
  // Shown for the title under a card that says the rest; a search, which
  // drops the card's title, shows the whole one
  shortTitle?: string
  desc?: string
  // Other words people look for it by
  keywords?: MessageKey
  // What it offers that is called the same in every language
  names?: readonly string[]
  htmlFor?: string
  layout?: 'inline' | 'stack'
  // A function is given the hint's id, for a field it holds deeper down
  children: ReactNode | ((hintId: string | undefined) => ReactNode)
}) {
  const { t } = useT()
  const words = useSettingsWords()
  const texts = useMessageTexts()
  const groupTexts = useContext(SettingsGroupTexts)
  const named = [...texts(title, keywords), ...names, ...groupTexts]
  const found = words.length === 0 || matchesSettings(words, [...named, desc])
  const byHint =
    !!desc && found && words.length > 0 && !matchesSettings(words, named)
  const hint = useRowHint({ hasHint: !!desc, forceInline: byHint })
  const shown = shortTitle && words.length === 0 ? shortTitle : t(title)
  const id = useId()
  const hintId = desc ? `${id}-hint` : undefined
  const titleClass =
    'block text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]'
  return (
    <div
      ref={hint.rowRef}
      // The key: where a search result lands
      data-setting={title}
      hidden={!found}
      className={`flex px-4 py-2.5 ui-native:bg-surface-raised data-landed:ring-2 data-landed:ring-inset data-landed:ring-accent motion-safe:transition-shadow ${
        layout === 'stack'
          ? 'flex-col gap-2'
          : 'min-h-14 flex-wrap items-center gap-x-3 gap-y-2'
      }`}
      {...hint.rowEvents}
    >
      <div
        data-row-text=""
        className={layout === 'stack' ? '' : 'min-w-0 flex-1 basis-40'}
      >
        {htmlFor ? (
          <label htmlFor={htmlFor} className={titleClass}>
            {shown}
          </label>
        ) : (
          <p className={`m-0 ${titleClass}`}>{shown}</p>
        )}
        {desc && hintId && (
          <RowHint
            id={hintId}
            mode={hint.mode}
            rowRef={hint.rowRef}
            onLeaveView={hint.close}
          >
            {desc}
          </RowHint>
        )}
      </div>
      <RowHintId.Provider value={hintId}>
        {typeof children === 'function'
          ? children(hintId)
          : describeFields(children, hintId)}
      </RowHintId.Provider>
    </div>
  )
}
