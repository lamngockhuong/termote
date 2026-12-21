import { ChevronRight } from 'lucide-react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { visibleUnsafe } from '../utils/unsafe-chars'

// How Termote hands its preamble to an agent it starts on its own: as the
// agent's system instructions, before the prompt, or not at all (a prompt
// that is a "/" command must come first)
export type PreambleVia = 'system' | 'prefix' | 'skipped_slash'

const VIA: Record<PreambleVia, MessageKey> = {
  system: 'jobs.preamble.system',
  prefix: 'jobs.preamble.prefix',
  skipped_slash: 'jobs.preamble.skippedSlash',
}

// How a schedule's run would hand the preamble to kind's agent here, for
// prompt (expectedPreambleVia on the server): system names the agents that
// take it as their instructions
export function schedulePreambleVia(
  system: readonly string[],
  kind: string,
  prompt: string,
): PreambleVia {
  if (system.includes(kind)) return 'system'
  return prompt.startsWith('/') ? 'skipped_slash' : 'prefix'
}

interface Props {
  text: string
  v: number
  via?: string
}

// Termote's own fixed text given to an agent it starts with no one at the
// screen, read only and folded: it is no part of what the user approves, so
// it never changes an approval, but the user can read what the agent gets.
export function PreambleNote({ text, v, via }: Props) {
  const { t } = useT()
  const how = VIA[via as PreambleVia]
  return (
    <details className="group rounded-control border border-border">
      <summary className="flex min-h-touch cursor-pointer list-none items-center gap-1.5 px-2.5 text-fg-muted [&::-webkit-details-marker]:hidden">
        <ChevronRight
          size={14}
          aria-hidden="true"
          className="shrink-0 transition-transform group-open:rotate-90"
        />
        {t('jobs.preamble.title', { v })}
      </summary>
      <div className="flex flex-col gap-1.5 border-t border-border px-2.5 py-2">
        <p className="m-0 text-fg-muted">{t('jobs.preamble.why')}</p>
        {how && <p className="m-0 text-fg-muted">{t(how)}</p>}
        <pre className="m-0 max-h-40 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-2 font-term text-[11px] ui-terminal:bg-bg">
          {text
            .split('\n')
            .map((l) => `${visibleUnsafe(l)}\n`)
            .join('')}
        </pre>
      </div>
    </details>
  )
}
