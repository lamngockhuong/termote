import { ChevronDown } from 'lucide-react'
import { useId, useState } from 'react'
import { agentLabel } from '../chat-agents'
import { type GateState, useGateStatus } from '../hooks/use-gate-status'
import { useMachines } from '../hooks/use-machines'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { apiBase, currentMachine, LOCAL_API } from '../utils/api-base'
import {
  type GateCommand,
  type GateStatus,
  type GateVerdict,
  isWaiting,
} from '../utils/gate'
import { formatBytes, formatMinutes, hostPercent } from '../utils/host-format'
import { errorKey } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Section } from './host-section'
import { FOCUS_RING } from './ui/button'

type T = Translate<MessageKey>

const VERDICT_TEXT: Record<GateVerdict, string> = {
  go: 'text-success',
  throttle: 'text-warning',
  clean: 'text-warning',
  hold: 'text-danger',
  unknown: 'text-fg-muted',
}

// i18n-ignore: what the user types
const GATE_COMMAND = 'termote gate -- pnpm build'

const LEAST_BPS = 512 * 1024

const elapsed = (seconds: number, t: T) =>
  seconds < 60
    ? t('shell.gate.seconds', { s: String(Math.floor(seconds)) })
    : formatMinutes(Math.floor(seconds / 60), t)

// The heavy commands of the open machine: what `termote gate` runs and keeps
// waiting there, and the load it goes by. Mounted only while the Host sheet
// is open, so nothing is asked otherwise.
export function GateSection() {
  const { t } = useT()
  const state = useGateStatus(apiBase())
  return (
    <Section
      title={t('shell.gate.title')}
      aside={state.is === 'ok' ? slotsText(state.gate, t) : undefined}
    >
      <GateBody state={state} />
    </Section>
  )
}

const slotsText = ({ slots }: GateStatus, t: T) =>
  slots.used === null
    ? t('shell.gate.slotsUnknown', { limit: slots.limit })
    : t('shell.gate.slots', { used: slots.used, limit: slots.limit })

// How every other machine does, this server too while one is open. A machine
// the user disabled is not connected to, so it is left out.
export function OtherMachines() {
  const { t } = useT()
  const open = currentMachine()
  const others = useMachines().filter(
    (m) => m.id !== open && m.status !== 'disabled',
  )
  if (!open && others.length === 0) return null
  return (
    <Section title={t('shell.gate.others')}>
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {open && <MachineRow base={LOCAL_API} label={t('shell.gate.local')} />}
        {others.map((m) => (
          <MachineRow
            key={m.id}
            base={`/api/machines/${m.id}/mux`}
            label={visibleUnsafe(m.label)}
          />
        ))}
      </ul>
    </Section>
  )
}

// One machine's verdict and counts; a tap shows the rest. Each asks on its
// own, so one that does not answer keeps no other waiting.
function MachineRow({ base, label }: { base: string; label: string }) {
  const { t } = useT()
  const state = useGateStatus(base)
  const [open, setOpen] = useState(false)
  const id = useId()
  return (
    <li className="rounded-control border border-line">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen((v) => !v)}
        className={`flex min-h-11 w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm ${FOCUS_RING}`}
      >
        <span className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2">
          <span className="min-w-0 truncate font-medium text-fg">{label}</span>
          <RowState state={state} />
        </span>
        <ChevronDown
          size={14}
          aria-hidden="true"
          className={`shrink-0 text-fg-muted ${open ? 'rotate-180' : ''}`}
        />
      </button>
      <div id={id} hidden={!open} className="px-3 pb-3">
        {open && (
          <div className="flex flex-col gap-1.5">
            {state.is === 'ok' && (
              <p className="m-0 text-xs tabular-nums text-fg-muted">
                {slotsText(state.gate, t)}
              </p>
            )}
            <GateBody state={state} />
            {state.is === 'ok' && !!state.gate.commands?.length && (
              <p className="m-0 text-xs text-fg-muted">{t('shell.gate.own')}</p>
            )}
          </div>
        )}
      </div>
    </li>
  )
}

function RowState({ state }: { state: GateState }) {
  const { t } = useT()
  if (state.is !== 'ok') {
    return (
      <span className="text-xs text-fg-muted">
        {t(`shell.gate.short.${state.is}`)}
      </span>
    )
  }
  const { verdict, measuring } = state.gate
  return (
    <span className="text-xs tabular-nums text-fg-muted">
      <span className={VERDICT_TEXT[verdict]}>
        {measuring && verdict === 'unknown'
          ? t('shell.gate.measuring')
          : t(`shell.gate.short.${verdict}`)}
      </span>
      {` · ${countsText(state.gate, t)}`}
    </span>
  )
}

const countsText = ({ running, waiting }: GateStatus, t: T) =>
  running === null || waiting === null
    ? t('shell.gate.queueUnknown')
    : `${t('shell.gate.running', { count: running })} · ${t('shell.gate.waiting', { count: waiting })}`

function GateBody({ state }: { state: GateState }) {
  const { t } = useT()
  if (state.is === 'ok') return <GateDetails gate={state.gate} />
  const text =
    state.is === 'loading'
      ? t('shell.gate.loading')
      : state.is === 'old'
        ? t('shell.gate.old')
        : state.code === 'late'
          ? t('shell.gate.noAnswer')
          : state.code
            ? t(errorKey(state.code))
            : t('shell.gate.unreadable')
  return <p className="m-0 text-xs text-fg-muted">{text}</p>
}

function GateDetails({ gate }: { gate: GateStatus }) {
  const { t } = useT()
  const { verdict, measuring, commands, running, waiting } = gate
  // One that would read 0 MB/s is not worth a line
  const programs = gate.programs?.filter(
    (p) => Math.max(p.readBps, p.writeBps) >= LEAST_BPS,
  )
  const numbers = numbersText(gate, t)
  const all = running === null || waiting === null ? null : running + waiting
  const idle = all === 0 && gate.unread === 0
  const more = commands && all !== null ? all - commands.length : 0
  return (
    <>
      <p className={`m-0 text-sm ${VERDICT_TEXT[verdict]}`}>
        {measuring && verdict === 'unknown'
          ? t('shell.gate.measuring')
          : [
              t(`shell.gate.verdict.${verdict}`),
              ...new Set(gate.reasons.map((r) => t(`shell.gate.load.${r}`))),
            ].join(' · ')}
      </p>
      {numbers && (
        <p className="m-0 text-xs tabular-nums text-fg-muted">{numbers}</p>
      )}
      {gate.missing.length > 0 && (
        <p className="m-0 text-xs text-warning">
          {t('shell.gate.missing', { what: missingText(gate, t) })}
        </p>
      )}
      {idle && (
        <p className="m-0 text-xs text-fg-muted">
          {t('shell.gate.empty')}{' '}
          <code className="font-mono text-fg">{GATE_COMMAND}</code>
        </p>
      )}
      {!idle && (
        <p className="m-0 text-xs tabular-nums text-fg-muted">
          {countsText(gate, t)}
        </p>
      )}
      {!!all && !commands && (
        <p className="m-0 text-xs text-fg-muted">{t('shell.gate.viewOnly')}</p>
      )}
      {!!commands?.length && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {commands.map((c, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: a command has no id here, and a row keeps no state
            <CommandRow key={i} command={c} />
          ))}
        </ul>
      )}
      {more > 0 && (
        <p className="m-0 text-xs text-fg-muted">
          {t('shell.gate.more', { count: more })}
        </p>
      )}
      {gate.unread > 0 && (
        <p className="m-0 text-xs text-warning">
          {t('shell.gate.unread', { count: gate.unread })}
        </p>
      )}
      {!!programs?.length && (
        <div className="flex flex-col gap-1">
          <h4 className="m-0 text-xs font-medium text-fg-muted">
            {t(
              gate.diskOnly ? 'shell.gate.programs' : 'shell.gate.programsAll',
            )}
          </h4>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-xs text-fg-muted">
            {programs.map((p, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: two programs may share a name, and a row keeps no state
              <li key={i} className="break-words tabular-nums">
                <span className="text-fg">{whose(p)}</span>
                {' · '}
                {t('shell.gate.rates', {
                  read: formatBytes(p.readBps),
                  write: formatBytes(p.writeBps),
                })}
              </li>
            ))}
          </ul>
        </div>
      )}
    </>
  )
}

// A name with the folder and the agent it belongs to, when known
const whose = (x: { name: string; worktree: string; agent: string }) =>
  [x.name, x.worktree, x.agent && agentLabel(x.agent)]
    .filter(Boolean)
    .map((s) => visibleUnsafe(s))
    .join(' · ')

function CommandRow({ command: c }: { command: GateCommand }) {
  const { t } = useT()
  return (
    <li className="flex flex-col gap-0.5" data-state={c.state}>
      <span className="break-words text-sm text-fg">
        {whose({ ...c, name: c.name || t('shell.gate.unnamed') })}
      </span>
      {c.label && (
        <span className="break-words text-xs text-fg-muted">
          {visibleUnsafe(c.label)}
        </span>
      )}
      <span
        className={`text-xs tabular-nums ${isWaiting(c) ? 'text-warning' : 'text-fg-muted'}`}
      >
        {stateText(c, t)}
      </span>
    </li>
  )
}

function stateText(c: GateCommand, t: T): string {
  const time = elapsed(c.seconds, t)
  switch (c.state) {
    case 'waiting-slot':
      return t('shell.gate.state.slot', { time })
    case 'waiting-load':
      return c.reason
        ? t('shell.gate.state.loadFor', {
            time,
            reason: t(`shell.gate.load.${c.reason}`),
          })
        : t('shell.gate.state.load', { time })
    default:
      return t(`shell.gate.state.${c.state}`, { time })
  }
}

// What is not known, with why
const missingText = (gate: GateStatus, t: T) =>
  gate.missing
    .map(
      ({ what, why }) =>
        `${t(`shell.gate.missing.${what}`)} (${t(`shell.gate.why.${why}`)})`,
    )
    .join(', ')

// CPU and memory are what the gate goes by; the busiest disk stands for all
function numbersText(gate: GateStatus, t: T): string {
  const busy = gate.disks.flatMap((d) => d.busy ?? [])
  const parts: [MessageKey, number | null | undefined][] = [
    ['shell.gate.cpu', gate.cpu],
    ['shell.gate.memory', gate.memory],
    ['shell.gate.disk', busy.length ? Math.max(...busy) : null],
    ['shell.gate.stalledMemory', gate.stalled?.memory],
    ['shell.gate.stalledIo', gate.stalled?.io],
  ]
  return parts
    .flatMap(([key, n]) =>
      n == null ? [] : t(key, { percent: hostPercent(n) }),
    )
    .join(' · ')
}
