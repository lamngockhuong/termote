import { useState } from 'react'
import {
  applyWorktreeSetupProposal,
  RequestError,
  type SetupField,
  type WorktreeSetupConfig,
  type WorktreeSetupProposal,
} from '../hooks/use-mux-api'
import { dismissSetupProposal } from '../hooks/use-worktree-setup-proposal'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { Trans } from '../i18n/trans'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  diffSetupList,
  SETUP_LIST_FIELDS,
  SETUP_TIMEOUT_FIELDS,
} from '../utils/worktree-setup'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

export const SETUP_FIELD_WORDS: Record<SetupField, MessageKey> = {
  copy: 'worktree.field.copy',
  symlink: 'worktree.field.symlink',
  setup: 'worktree.field.setup',
  teardown: 'worktree.field.teardown',
  setupTimeout: 'worktree.field.setupTimeout',
  teardownTimeout: 'worktree.field.teardownTimeout',
  check: 'worktree.field.check',
  checkTimeout: 'worktree.field.checkTimeout',
}

const MARK = { same: ' ', added: '+', removed: '−' } as const
const LINE_CLASSES = {
  same: 'text-fg',
  added: 'bg-success/10 text-success',
  removed: 'bg-danger/10 text-danger',
} as const

interface TableProps {
  // null: no setup
  before: WorktreeSetupConfig | null
  after: WorktreeSetupConfig | null
  beforeLabel: string
  afterLabel: string
}

// Two setups field by field: each list as one column of lines, those only
// before marked − and those only after marked +, every command whole: a long
// one wraps, so nothing is ever past the edge of the view (a phone hides the
// sideways scrollbar), its mark in a column of its own and a rule between
// two lines; the timeouts before and after.
export function SetupDiffTable({
  before,
  after,
  beforeLabel,
  afterLabel,
}: TableProps) {
  const { t } = useT()
  const minutes = (c: WorktreeSetupConfig | null, f: SetupField) =>
    c?.[f] === undefined
      ? '–'
      : t('worktree.diff.minutes', { n: c[f] as number })
  // The check is left out when neither side has one: the server knows none
  const known = (f: SetupField) =>
    !f.startsWith('check') ||
    before?.[f] !== undefined ||
    after?.[f] !== undefined
  return (
    <div className="flex flex-col gap-3 text-[13px]">
      <p className="m-0 flex flex-wrap gap-x-3 font-term text-[12px]">
        <span className="text-danger">
          {MARK.removed} {beforeLabel}
        </span>
        <span className="text-success">
          {MARK.added} {afterLabel}
        </span>
      </p>
      {SETUP_LIST_FIELDS.filter(known).map((field) => {
        const lines = diffSetupList(before?.[field] ?? [], after?.[field] ?? [])
        return (
          <section key={field} className="flex min-w-0 flex-col gap-1">
            <h4 className="m-0 text-[12px] font-semibold text-fg-muted">
              {t(SETUP_FIELD_WORDS[field])}
            </h4>
            {lines.length === 0 ? (
              <p className="m-0 text-[12px] text-fg-subtle">
                {t('worktree.field.none')}
              </p>
            ) : (
              <ul
                data-testid={`setup-diff-${field}`}
                className="m-0 list-none divide-y divide-border rounded-control border border-border p-0 font-term text-[12px]"
              >
                {lines.map((line, i) => (
                  <li
                    // biome-ignore lint/suspicious/noArrayIndexKey: a diff's lines never move
                    key={i}
                    data-change={line.change}
                    className={`flex gap-2 px-2 py-0.5 ${LINE_CLASSES[line.change]}`}
                  >
                    <span
                      aria-hidden="true"
                      className="shrink-0 whitespace-pre"
                    >
                      {MARK[line.change]}
                    </span>
                    {line.change !== 'same' && (
                      <span className="sr-only">
                        {t(
                          line.change === 'added'
                            ? 'worktree.diff.added'
                            : 'worktree.diff.removed',
                        )}
                      </span>
                    )}
                    <span className="min-w-0 flex-1 whitespace-break-spaces break-all">
                      {visibleUnsafe(line.text)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )
      })}
      <dl className="m-0 grid grid-cols-[minmax(0,1fr)_auto_auto] items-baseline gap-x-3 gap-y-1 text-[12px]">
        {SETUP_TIMEOUT_FIELDS.filter(known).map((field) => {
          const was = minutes(before, field)
          const now = minutes(after, field)
          return (
            <div key={field} className="contents">
              <dt className="text-fg-muted">{t(SETUP_FIELD_WORDS[field])}</dt>
              <dd className={`m-0 ${was === now ? 'text-fg' : 'text-danger'}`}>
                {was}
              </dd>
              <dd className={`m-0 ${was === now ? 'text-fg' : 'text-success'}`}>
                {now}
              </dd>
            </div>
          )
        })}
      </dl>
    </div>
  )
}

interface Props {
  proposal: WorktreeSetupProposal
  // Applying is off: a newer proposal arrived since this one was opened, or
  // it is gone (expired, applied or dismissed elsewhere)
  replaced?: 'newer' | 'gone'
  // The machine open in this page: the setup is that machine's
  machine?: string
  onClose: () => void
  // It was applied; dismissed: the user chose not to apply it
  onApplied: () => void
  onDismissed: (id: string) => void
}

// The agent's proposed worktree setup beside the setup now. Apply only from
// a browser that may change it (canGrant), and only while the setup is the
// one the agent proposed against: otherwise the agent proposes again.
export function WorktreeSetupDiffDialog({
  proposal,
  replaced,
  machine,
  onClose,
  onApplied,
  onDismissed,
}: Props) {
  const { t } = useT()
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string>()
  // The setup changed since the agent proposed, as the server said
  const [stale, setStale] = useState(proposal.stale)
  const [gone, setGone] = useState(false)
  const refused = (err: unknown) => {
    if (err instanceof RequestError && err.code === 'proposal_gone') {
      setGone(true)
      return
    }
    if (err instanceof RequestError && err.code === 'worktree_setup_conflict') {
      setStale(true)
      return
    }
    setProblem(
      err instanceof RequestError && err.code
        ? serverErrorText(err, t)
        : // No answer over the way to a machine: it may have taken it
          t(machine ? 'errors.machine_maybe_sent' : 'worktree.proposal.failed'),
    )
  }
  const apply = async () => {
    setBusy(true)
    setProblem(undefined)
    try {
      await applyWorktreeSetupProposal(proposal)
      onApplied()
    } catch (err) {
      refused(err)
    } finally {
      setBusy(false)
    }
  }
  // Dropped on the server when this browser may; hidden here either way
  const dismiss = async () => {
    if (!gone) {
      setBusy(true)
      try {
        await dismissSetupProposal(proposal)
      } catch (err) {
        refused(err)
        return
      } finally {
        setBusy(false)
      }
    }
    onDismissed(proposal.id)
  }
  const off = gone || !!replaced
  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={t('worktree.proposal.title')}
      className="md:max-w-2xl"
    >
      <div className="flex min-h-0 flex-col gap-3 overflow-y-auto p-4">
        <p className="m-0 text-sm text-fg">
          <Trans
            k="worktree.sheet.repo"
            tags={{
              name: () => (
                <span className="break-all font-term">
                  {visibleUnsafe(proposal.repoName)}
                </span>
              ),
            }}
          />
        </p>
        {machine && (
          <p className="m-0 text-sm text-fg">
            {t('worktree.proposal.onMachine', {
              machine: visibleUnsafe(machine),
            })}
          </p>
        )}
        <p className="m-0 text-sm text-fg-muted">
          {t('worktree.proposal.intro')}
        </p>
        {off && (
          <p role="alert" className="m-0 text-sm text-warning">
            {t('worktree.proposal.gone')}
          </p>
        )}
        {!off && stale && (
          <p role="alert" className="m-0 text-sm text-warning">
            {t('worktree.proposal.stale')}
          </p>
        )}
        {!proposal.canGrant && (
          <p className="m-0 text-sm text-fg-muted">
            {t('worktree.proposal.noGrant')}
          </p>
        )}
        <SetupDiffTable
          before={proposal.current}
          after={proposal.entry}
          beforeLabel={t('worktree.diff.before')}
          afterLabel={t('worktree.diff.after')}
        />
        {problem && (
          <p role="alert" className="m-0 text-sm text-danger">
            {problem}
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button disabled={busy} onClick={() => void dismiss()}>
            {t('worktree.proposal.dismiss')}
          </Button>
          <Button onClick={onClose}>{t('common.close')}</Button>
          <Button
            variant="primary"
            disabled={busy || off || stale || !proposal.canGrant}
            onClick={() => void apply()}
          >
            {t('worktree.proposal.apply')}
          </Button>
        </div>
      </div>
    </Sheet>
  )
}
