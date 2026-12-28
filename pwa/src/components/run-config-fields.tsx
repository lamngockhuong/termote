import { ShieldAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { agentLabel } from '../chat-agents'
import type { ScheduleList, StartAgentKind } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import {
  AGENT_MODES,
  type AgentModeInfo,
  agentModeInfo,
} from '../utils/agent-modes'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { PreambleNote, schedulePreambleVia } from './preamble-note'

export const RUN_KINDS: readonly StartAgentKind[] = [
  'claude',
  'codex',
  'opencode',
]

export const isRunKind = (k: string): k is StartAgentKind =>
  (RUN_KINDS as readonly string[]).includes(k)

const FIELD =
  'w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60'
const LINE = `${FIELD} h-9 pointer-coarse:h-touch`
const LABEL = 'text-sm text-fg-muted'
const HINT = 'm-0 text-[12px] text-fg-muted'

interface Props {
  // The prefix of the fields' ids (useId of the form)
  ids: string
  kind: StartAgentKind
  // The kind picked: the form keeps a mode that kind has
  onKind: (kind: StartAgentKind) => void
  mode: string
  onMode: (mode: string) => void
  // The modes offered for kind; all of them when absent
  modes?: (kind: StartAgentKind) => readonly AgentModeInfo[]
  branch: string
  onBranch: (branch: string) => void
  // The worktree's base, typed here; absent: the form sets it elsewhere
  base?: { value: string; onChange: (base: string) => void }
  branchHint: ReactNode
  // The repository's main checkout, where a run without a branch works, when
  // the server tells
  folder?: string
  setup: boolean
  onSetup: (setup: boolean) => void
  // What the form says under the setup box, while a branch is named
  setupNote?: ReactNode
  // Termote's preamble for the jobs, read only, and the prompt it goes with
  preamble?: ScheduleList['preamble']
  prompt: string
}

// The run a schedule or a pull request trigger starts for each job: the
// agent and its permission mode, the preamble it is given, the worktree
// branch (and base) and whether the workspace's setup runs in it.
export function RunConfigFields({
  ids,
  kind,
  onKind,
  mode,
  onMode,
  modes,
  branch,
  onBranch,
  base,
  branchHint,
  folder,
  setup,
  onSetup,
  setupNote,
  preamble,
  prompt,
}: Props) {
  const { t } = useT()
  const modeInfo = agentModeInfo(kind, mode)
  const options = modes ? modes(kind) : AGENT_MODES[kind]
  return (
    <>
      <div className="grid grid-cols-2 gap-2">
        <div className="flex flex-col gap-1">
          <label htmlFor={`${ids}-kind`} className={LABEL}>
            {t('jobs.schedules.form.kindLabel')}
          </label>
          <select
            id={`${ids}-kind`}
            value={kind}
            onChange={(e) => onKind(e.target.value as StartAgentKind)}
            className={LINE}
          >
            {RUN_KINDS.map((k) => (
              <option key={k} value={k}>
                {agentLabel(k)}
              </option>
            ))}
          </select>
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor={`${ids}-mode`} className={LABEL}>
            {t('jobs.schedules.form.modeLabel')}
          </label>
          <select
            id={`${ids}-mode`}
            value={modeInfo.mode}
            onChange={(e) => onMode(e.target.value)}
            className={LINE}
          >
            {options.map((m) => (
              <option key={m.mode} value={m.mode}>
                {t(m.label)}
              </option>
            ))}
          </select>
        </div>
      </div>
      {modeInfo.loosens && (
        <p
          role="status"
          className="m-0 flex items-start gap-1.5 text-[12px] text-warning"
        >
          <ShieldAlert
            size={14}
            aria-hidden="true"
            className="mt-px shrink-0"
          />
          <span>{t('jobs.run.loosens')}</span>
        </p>
      )}
      {preamble && (
        <div className="text-[12px]">
          <PreambleNote
            text={preamble.text}
            v={preamble.v}
            via={schedulePreambleVia(preamble.system, kind, prompt)}
          />
        </div>
      )}
      <div className={base ? 'grid grid-cols-2 gap-2' : 'flex flex-col gap-1'}>
        <div className="flex flex-col gap-1">
          <label htmlFor={`${ids}-branch`} className={LABEL}>
            {t('jobs.schedules.form.branchLabel')}
          </label>
          <input
            id={`${ids}-branch`}
            type="text"
            value={branch}
            autoComplete="off"
            spellCheck={false}
            aria-describedby={`${ids}-branch-hint`}
            onChange={(e) => onBranch(e.target.value)}
            className={`${LINE} font-term`}
          />
        </div>
        {base && (
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-base`} className={LABEL}>
              {t('jobs.schedules.form.baseLabel')}
            </label>
            <input
              id={`${ids}-base`}
              type="text"
              value={base.value}
              autoComplete="off"
              spellCheck={false}
              disabled={!branch.trim()}
              onChange={(e) => base.onChange(e.target.value)}
              className={`${LINE} font-term`}
            />
          </div>
        )}
      </div>
      <p id={`${ids}-branch-hint`} className={HINT}>
        {branchHint}
      </p>
      {!branch.trim() && folder && (
        <p className="m-0 break-all text-[12px]">
          {t('jobs.run.folder', { path: visibleUnsafe(folder) })}
        </p>
      )}
      {branch.trim() && (
        <>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={setup}
              onChange={(e) => onSetup(e.target.checked)}
            />
            {t('jobs.schedules.form.setupLabel')}
          </label>
          {setupNote}
        </>
      )}
    </>
  )
}
