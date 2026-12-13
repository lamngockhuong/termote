import { CircleAlert, CircleCheck, CircleDot, LoaderCircle } from 'lucide-react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { AgentStatus } from '../types/session'
import { IconMotion, type IconMotionKind } from './ui/icon-motion'

// Each status has its own icon as well as colour, so it reads without colour.
const STATUS_STYLE: Record<
  AgentStatus,
  {
    Icon: typeof CircleDot
    className: string
    label: MessageKey
    motion?: IconMotionKind
  }
> = {
  blocked: {
    Icon: CircleAlert,
    className: 'text-danger',
    label: 'shell.agent.blocked',
  },
  working: {
    Icon: LoaderCircle,
    className: 'text-warning',
    label: 'shell.agent.working',
    motion: 'spin',
  },
  done: {
    Icon: CircleCheck,
    className: 'text-success',
    label: 'shell.agent.done',
  },
  idle: {
    Icon: CircleDot,
    className: 'text-fg-subtle',
    label: 'shell.agent.idle',
  },
}

// The words for status, as the badge's label says it
export function agentStatusLabel(status: AgentStatus): MessageKey {
  return STATUS_STYLE[status].label
}

interface Props {
  status?: AgentStatus
  size?: number
  // The 0-100 progress the agent reported (herdr-core), shown beside it
  progress?: number
}

export function AgentStatusBadge({ status, size = 14, progress }: Props) {
  const { t } = useT()
  if (!status) return null
  const { Icon, className, motion } = STATUS_STYLE[status]
  const label =
    progress === undefined
      ? t(STATUS_STYLE[status].label)
      : t('shell.agent.progress', {
          status: t(STATUS_STYLE[status].label),
          percent: progress,
        })
  const icon = <Icon size={size} className={className} aria-hidden="true" />
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      data-status={status}
      className="shrink-0 inline-flex items-center gap-0.5"
    >
      {motion ? <IconMotion motion={motion}>{icon}</IconMotion> : icon}
      {progress !== undefined && (
        <span
          aria-hidden="true"
          className="text-[10px] leading-none tabular-nums text-fg-muted"
        >
          {progress}%
        </span>
      )}
    </span>
  )
}
