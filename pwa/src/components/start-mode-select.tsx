import { ShieldAlert } from 'lucide-react'
import { useId } from 'react'
import { agentLabel } from '../chat-agents'
import type { StartAgentKind } from '../hooks/use-mux-api'
import { describedBy as joinIds, useRowHintId } from '../hooks/use-row-hint'
import { useT } from '../i18n/i18n-context'
import { type AgentModeInfo, agentModeInfo } from '../utils/agent-modes'
import { CONTROL } from './settings-row'
import { FOCUS_RING } from './ui/button'

// Settings → Permissions: the mode kind starts in. All of them are as wide,
// so they line up; under its name, across the row, on a phone. A mode that
// lets the agent act without asking has the composer chip's shield in the
// field. An option takes no icon, so the others keep a ⚠ in the list, and the
// one picked, which the closed field shows, leaves it out.
export function StartModeSelect({
  kind,
  label,
  describedBy,
  value,
  options,
  disabled,
  onChange,
}: {
  kind: StartAgentKind
  label: string
  describedBy?: string
  value: string
  options: readonly (AgentModeInfo & { disabled?: boolean })[]
  disabled?: boolean
  onChange: (mode: string) => void
}) {
  const { t } = useT()
  const hintId = useRowHintId()
  const loosens = agentModeInfo(kind, value).loosens
  const warnId = useId()
  return (
    <div className="relative w-full md:w-48">
      {loosens && (
        <>
          <ShieldAlert
            size={16}
            aria-hidden="true"
            className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-warning"
          />
          <span id={warnId} className="sr-only">
            {t('chat.mode.loosens', { agent: agentLabel(kind) })}
          </span>
        </>
      )}
      <select
        aria-label={label}
        aria-describedby={joinIds(
          loosens ? warnId : undefined,
          describedBy,
          hintId,
        )}
        title={
          loosens
            ? t('chat.mode.loosens', { agent: agentLabel(kind) })
            : undefined
        }
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
        // The room for the shield is an indent: Safari and the macOS desktop
        // app (WebKit) ignore the padding of a native select
        className={`w-full px-2 ${loosens ? 'indent-6' : ''} ${CONTROL} ${FOCUS_RING}`}
      >
        {options.map((m) => (
          <option key={m.mode} value={m.mode} disabled={m.disabled}>
            {m.loosens && m.mode !== value ? `⚠ ${t(m.label)}` : t(m.label)}
          </option>
        ))}
      </select>
    </div>
  )
}
