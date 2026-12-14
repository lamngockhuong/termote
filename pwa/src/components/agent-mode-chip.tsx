import { ChevronDown, ShieldAlert, ShieldCheck } from 'lucide-react'
import { agentLabel } from '../chat-agents'
import type { StartAgentKind } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { AGENT_MODES, agentModeInfo } from '../utils/agent-modes'
import { Menu, MenuItemRadio } from './ui/menu'

interface AgentModeChipProps {
  kind: StartAgentKind
  mode: string
  onChange: (mode: string) => void
  disabled?: boolean
  // The extra flags the desktop app set for kind (shown as +n)
  extraFlags?: number
}

// The start composer's mode for this one start: the agent's modes, the
// ones that let it act without asking marked with a shield.
export function AgentModeChip({
  kind,
  mode,
  onChange,
  disabled,
  extraFlags = 0,
}: AgentModeChipProps) {
  const { t } = useT()
  const info = agentModeInfo(kind, mode)
  const label = t(info.label)
  const Icon = info.loosens ? ShieldAlert : ShieldCheck
  return (
    <Menu
      label={t('chat.mode.choice', { mode: label })}
      menuLabel={t('chat.mode.menu')}
      align="start"
      side="above"
      disabled={disabled}
      textTrigger={`inline-flex h-7 max-w-full items-center gap-1.5 rounded-full px-2.5 text-[12px] font-medium hover:bg-surface aria-expanded:bg-surface disabled:opacity-50 disabled:hover:bg-transparent pointer-coarse:h-9 ${info.loosens ? 'text-warning' : 'text-fg-muted hover:text-fg aria-expanded:text-fg'}`}
      trigger={
        <>
          <Icon size={14} aria-hidden="true" className="shrink-0" />
          <span className="truncate">{label}</span>
          {extraFlags > 0 && (
            <span
              title={t('chat.mode.extraFlagsTitle', { count: extraFlags })}
              className="shrink-0 text-fg-subtle"
            >
              {t('chat.mode.extraFlags', { count: extraFlags })}
            </span>
          )}
          <ChevronDown
            size={14}
            aria-hidden="true"
            className="shrink-0 text-fg-subtle"
          />
        </>
      }
    >
      {AGENT_MODES[kind].map((m) => (
        <MenuItemRadio
          key={m.mode}
          checked={m.mode === info.mode}
          icon={
            m.loosens ? (
              <ShieldAlert size={16} className="text-warning" />
            ) : (
              <ShieldCheck size={16} />
            )
          }
          onSelect={() => onChange(m.mode)}
        >
          <span className="block">{t(m.label)}</span>
          {m.loosens && (
            <span className="block text-[12px] text-fg-subtle">
              {t('chat.mode.loosens', { agent: agentLabel(kind) })}
            </span>
          )}
        </MenuItemRadio>
      ))}
    </Menu>
  )
}
