import {
  ChevronDown,
  CircleCheck,
  CircleHelp,
  CirclePause,
  type LucideIcon,
  TriangleAlert,
} from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import { agentLabel } from '../chat-agents'
import { useGateSlots } from '../hooks/use-gate-slots'
import { type GateState, LOST, useGateStatus } from '../hooks/use-gate-status'
import { useMachines } from '../hooks/use-machines'
import { LANGUAGES, type Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { apiBase, currentMachine, LOCAL_API } from '../utils/api-base'
import {
  type GateCommand,
  type GateProgram,
  type GateStatus,
  type GateVerdict,
  isWaiting,
} from '../utils/gate'
import { formatBytes, formatMinutes, hostPercent } from '../utils/host-format'
import { errorKey } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { GateSlotsPanel } from './gate-slots'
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

const VERDICT_ICON: Record<GateVerdict, LucideIcon> = {
  go: CircleCheck,
  throttle: TriangleAlert,
  clean: TriangleAlert,
  hold: CirclePause,
  unknown: CircleHelp,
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
  const base = apiBase()
  // Another machine's numbers are never shown for this one
  return <OpenMachine key={base} base={base} />
}

function OpenMachine({ base }: { base: string }) {
  const { t } = useT()
  const { state, again } = useGateStatus(base)
  const gate = state.is === 'ok' ? state.gate : null
  const control = useGateSlots(base, gate)
  const [open, setOpen] = useState(false)
  // The status a save came after: it still tells the number from before
  const [before, setBefore] = useState<GateState | null>(null)
  const id = useId()
  const { slots, refresh } = control
  // Whether the user set the number may have changed while it stayed the same
  useEffect(() => {
    if (open) refresh()
  }, [open, refresh])
  // A status may come while a save goes on
  const latest = useRef(state)
  useEffect(() => {
    latest.current = state
  }, [state])
  const limit =
    slots && (!gate || before === state) ? slots.slots : gate?.slots.limit
  const text =
    limit === undefined
      ? undefined
      : slotsText({ limit, used: gate?.slots.used ?? null }, t)
  return (
    <Section
      title={t('shell.gate.title')}
      aside={
        text && slots ? (
          <button
            type="button"
            aria-expanded={open}
            aria-controls={id}
            onClick={() => setOpen((v) => !v)}
            className={`-my-1.5 -mr-1.5 inline-flex min-h-8 items-center gap-1 rounded-control px-1.5 tabular-nums hover:text-fg pointer-coarse:-my-3 pointer-coarse:min-h-touch ${FOCUS_RING}`}
          >
            {text}
            <ChevronDown
              size={14}
              aria-hidden="true"
              className={`shrink-0 ${open ? 'rotate-180' : ''}`}
            />
          </button>
        ) : (
          text
        )
      }
    >
      {slots && (
        <GateSlotsPanel
          id={id}
          slots={slots}
          control={control}
          open={open}
          onOpen={() => setOpen(true)}
          onSaved={() => {
            setBefore(latest.current)
            again()
          }}
        />
      )}
      <GateBody state={state} />
    </Section>
  )
}

const slotsText = (slots: GateStatus['slots'], t: T) =>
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
  const { state } = useGateStatus(base)
  const [open, setOpen] = useState(false)
  const id = useId()
  return (
    <li className="rounded-control border border-border">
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
          <div className="flex flex-col gap-3">
            {state.is === 'ok' && (
              <p className="m-0 text-xs tabular-nums text-fg-muted">
                {slotsText(state.gate.slots, t)}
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
  const own = state.is === 'lost' && LOST.find((w) => w === state.code)
  const text =
    state.is !== 'lost'
      ? t(`shell.gate.${state.is}`)
      : t(own ? `shell.gate.lost.${own}` : errorKey(state.code))
  return <p className="m-0 text-xs text-fg-muted">{text}</p>
}

function GateDetails({ gate }: { gate: GateStatus }) {
  const { t, locale } = useT()
  const { verdict, measuring, commands, running, waiting } = gate
  // One that would read 0 MB/s is not worth a line
  const programs = gate.programs?.filter(
    (p) => Math.max(p.readBps, p.writeBps) >= LEAST_BPS,
  )
  const all = running === null || waiting === null ? null : running + waiting
  const idle = all === 0 && gate.unread === 0
  const more = commands && all !== null ? all - commands.length : 0
  const reasons = [...new Set(gate.reasons)].map((r) =>
    t(`shell.gate.load.${r}`),
  )
  const Icon = VERDICT_ICON[verdict]
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-start gap-2">
        <Icon
          size={16}
          aria-hidden="true"
          className={`mt-0.5 shrink-0 ${VERDICT_TEXT[verdict]}`}
        />
        <div className="flex min-w-0 flex-col gap-0.5">
          <p className={`m-0 text-sm font-medium ${VERDICT_TEXT[verdict]}`}>
            {measuring && verdict === 'unknown'
              ? t('shell.gate.measuring')
              : t(`shell.gate.verdict.${verdict}`)}
          </p>
          {reasons.length > 0 && (
            <p className="m-0 text-xs text-fg-muted first-letter:uppercase">
              {reasons.join(' · ')}
            </p>
          )}
        </div>
      </div>
      <GateNumbers gate={gate} />
      {gate.missing.length > 0 && (
        <p className="m-0 text-xs text-warning">
          {t('shell.gate.missing', { what: missingText(gate, t, locale) })}
        </p>
      )}
      {idle ? (
        <p className="m-0 text-xs text-fg-muted">
          {t('shell.gate.empty')}
          {LANGUAGES[locale].sentenceGap}
          <code className="font-mono text-fg">{GATE_COMMAND}</code>
        </p>
      ) : (
        <div className="flex flex-col gap-1.5">
          <h4 className="m-0 text-xs font-medium tabular-nums text-fg-muted">
            {countsText(gate, t)}
          </h4>
          {!!all && !commands && (
            <p className="m-0 text-xs text-fg-muted">
              {t('shell.gate.viewOnly')}
            </p>
          )}
          {!!commands?.length && (
            <ul className="m-0 flex list-none flex-col divide-y divide-border border-y border-border p-0">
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
        </div>
      )}
      {!!programs?.length && (
        <ProgramTable programs={programs} diskOnly={gate.diskOnly} />
      )}
    </div>
  )
}

// What the gate goes by; the busiest disk stands for all
function GateNumbers({ gate }: { gate: GateStatus }) {
  const { t } = useT()
  const busy = gate.disks.flatMap((d) => d.busy ?? [])
  const all: [MessageKey, number | null | undefined][] = [
    ['shell.gate.cpu', gate.cpu],
    ['shell.gate.memory', gate.memory],
    ['shell.gate.disk', busy.length ? Math.max(...busy) : null],
    ['shell.gate.stalledMemory', gate.stalled?.memory],
    ['shell.gate.stalledIo', gate.stalled?.io],
  ]
  const known = all.flatMap(([key, n]) => (n == null ? [] : [{ key, n }]))
  if (known.length === 0) return null
  return (
    <dl className="m-0 grid auto-cols-fr grid-flow-col grid-rows-3 gap-x-6 gap-y-1 text-xs">
      {known.map(({ key, n }) => (
        <div key={key} className="flex items-baseline justify-between gap-2">
          <dt className="text-fg-muted">{t(key)}</dt>
          <dd className="m-0 tabular-nums text-fg">{hostPercent(n)}</dd>
        </div>
      ))}
    </dl>
  )
}

function ProgramTable({
  programs,
  diskOnly,
}: {
  programs: GateProgram[]
  diskOnly: boolean
}) {
  const { t } = useT()
  const cell = 'py-1.5 pl-3 text-right align-baseline whitespace-nowrap'
  return (
    <table className="w-full border-collapse text-xs text-fg-muted">
      <thead>
        <tr className="border-b border-border">
          <th scope="col" className="pb-1.5 text-left font-medium">
            {t(diskOnly ? 'shell.gate.programs' : 'shell.gate.programsAll')}
          </th>
          <th scope="col" className={`${cell} pt-0 font-medium`}>
            {t('shell.gate.read')}
          </th>
          <th scope="col" className={`${cell} pt-0 font-medium`}>
            {t('shell.gate.write')}
          </th>
        </tr>
      </thead>
      <tbody>
        {programs.map((p, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: two programs may share a name, and a row keeps no state
          <tr key={i} className="border-b border-border">
            <td className="py-1.5 text-left align-baseline wrap-anywhere">
              <span className="text-sm text-fg">{visibleUnsafe(p.name)}</span>{' '}
              <span className="ml-1">{whose(p)}</span>
            </td>
            <td className={`${cell} tabular-nums`}>
              {formatBytes(p.readBps)}/s
            </td>
            <td className={`${cell} tabular-nums`}>
              {formatBytes(p.writeBps)}/s
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

// The folder and the agent a command or program belongs to, when known
const whose = (x: { worktree: string; agent: string }) =>
  [x.worktree, x.agent && agentLabel(x.agent)]
    .filter(Boolean)
    .map((s) => visibleUnsafe(s))
    .join(' · ')

function CommandRow({ command: c }: { command: GateCommand }) {
  const { t } = useT()
  const place = whose(c)
  const waits = isWaiting(c)
  return (
    <li className="flex flex-col gap-0.5 py-2" data-state={c.state}>
      <span className="flex flex-wrap items-baseline justify-between gap-x-3">
        <span className="text-sm font-medium text-fg wrap-anywhere">
          {c.name ? visibleUnsafe(c.name) : t('shell.gate.unnamed')}
        </span>
        <span
          className={`text-xs tabular-nums ${waits ? 'text-warning' : 'text-fg-muted'}`}
        >
          {stateText(c, t)}
        </span>
      </span>
      {place && (
        <span className="text-xs text-fg-muted wrap-anywhere">{place}</span>
      )}
      {c.label && (
        <span className="text-xs text-fg-muted wrap-anywhere">
          {visibleUnsafe(c.label)}
        </span>
      )}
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
const missingText = (gate: GateStatus, t: T, locale: Locale) => {
  const {
    parens: [open, close],
    listComma,
  } = LANGUAGES[locale]
  return gate.missing
    .map(
      ({ what, why }) =>
        `${t(`shell.gate.missing.${what}`)}${open}${t(`shell.gate.why.${why}`)}${close}`,
    )
    .join(listComma)
}
