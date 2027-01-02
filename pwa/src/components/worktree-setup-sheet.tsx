import { Check, Copy, X } from 'lucide-react'
import { useId, useState } from 'react'
import {
  deleteWorktreeSetup,
  getWorktreeSetup,
  putWorktreeSetup,
  RequestError,
  type SetupField,
  type SetupProblem,
  type WorktreeSetupConfig,
  type WorktreeSetupInfo,
  type WorktreeSetupView,
} from '../hooks/use-mux-api'
import { useWorktreeSetupInfo } from '../hooks/use-worktree-setup'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { Trans } from '../i18n/trans'
import { copyText } from '../utils/copy-text'
import { errorKey } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  checkWorktreeSetup,
  emptySetup,
  linksWrittenBySetup,
  SETUP_LIMITS,
  SETUP_TIMEOUT_FIELDS,
  type SetupCheck,
  type SetupTimeoutField,
  setupCommandCheck,
  setupConfigOf,
  setupItemCheck,
} from '../utils/worktree-setup'
import { Banner } from './ui/banner'
import { Button, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Sheet } from './ui/sheet'
import { SETUP_FIELD_WORDS, SetupDiffTable } from './worktree-setup-diff-dialog'
import {
  INPUT_CLASSES,
  SetupListField,
  SetupSuggestions,
} from './worktree-setup-fields'

interface Props {
  // A workspace of the repository
  groupId: string
  onClose: () => void
  load?: (groupId: string) => Promise<WorktreeSetupInfo>
}

// The form's own copy of a setup: the timeouts as typed
interface Draft extends Omit<WorktreeSetupConfig, SetupTimeoutField> {
  setupTimeout: string
  teardownTimeout: string
  checkTimeout?: string
}

const draftOf = (c: WorktreeSetupConfig): Draft => ({
  ...setupConfigOf(c),
  setupTimeout: String(c.setupTimeout),
  teardownTimeout: String(c.teardownTimeout),
  checkTimeout:
    c.checkTimeout === undefined ? undefined : String(c.checkTimeout),
})

const minutes = (s: string) => (/^\d+$/.test(s.trim()) ? Number(s) : Number.NaN)

const configOf = (d: Draft): WorktreeSetupConfig => ({
  ...d,
  setup: d.setup.map((s) => s.trim()),
  teardown: d.teardown.map((s) => s.trim()),
  setupTimeout: minutes(d.setupTimeout),
  teardownTimeout: minutes(d.teardownTimeout),
  check: d.check?.map((s) => s.trim()),
  checkTimeout:
    d.checkTimeout === undefined ? undefined : minutes(d.checkTimeout),
})

const sameConfig = (a: WorktreeSetupConfig, b: WorktreeSetupConfig) =>
  JSON.stringify(setupConfigOf(a)) === JSON.stringify(setupConfigOf(b))

// The client's reason for an item the server refused, when it finds one;
// the server's words are never shown (they are not translated)
function serverReason(c: WorktreeSetupConfig, p: SetupProblem) {
  if (p.index < 0) return p.field.endsWith('Timeout') ? 'range' : 'server'
  const list = c[p.field]
  if (!Array.isArray(list) || p.index >= list.length) return 'server'
  const reason =
    p.field === 'setup' || p.field === 'teardown' || p.field === 'check'
      ? setupCommandCheck(list[p.index])
      : setupItemCheck(list[p.index])
  return reason || 'server'
}

// The repository's worktree setup: what is copied and linked into each
// worktree Termote makes, the commands run there after it is made and before
// it is removed, and their timeouts. Only a browser that may give a grant
// changes it (the server says so); any other full client reads it. Every
// item is checked here as the server would, to say early what it refuses.
export function WorktreeSetupSheet({
  groupId,
  onClose,
  load = getWorktreeSetup,
}: Props) {
  const { t } = useT()
  const { info, problem, set } = useWorktreeSetupInfo(groupId, true, load)
  // What the last save did, told by the form that starts again on it
  const [notice, setNotice] = useState<string>()
  const [saves, setSaves] = useState(0)
  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={t('worktree.sheet.title')}
      className="md:max-w-2xl"
    >
      {info ? (
        <SetupForm
          key={saves}
          groupId={groupId}
          info={info}
          notice={notice}
          onSaved={(entry, said) => {
            setNotice(said)
            setSaves((n) => n + 1)
            set({ ...info, entry })
          }}
          onClose={onClose}
        />
      ) : (
        <div className="p-4">
          <p
            role={problem === undefined ? undefined : 'alert'}
            className={`m-0 text-sm ${problem === undefined ? 'text-fg-muted' : 'text-danger'}`}
          >
            {problem === undefined
              ? t('worktree.sheet.reading')
              : t(errorKey(problem || 'unknown'))}
          </p>
        </div>
      )}
    </Sheet>
  )
}

interface Message {
  text: string
  tone: 'status' | 'alert'
}

interface FormProps {
  groupId: string
  info: WorktreeSetupInfo
  notice?: string
  // The setup as saved now; said: what to tell of it
  onSaved: (entry: WorktreeSetupView | null, said?: string) => void
  onClose: () => void
}

function SetupForm({ groupId, info, notice, onSaved, onClose }: FormProps) {
  const { t, locale } = useT()
  const { listComma, sentenceGap } = LANGUAGES[locale]
  const editable = info.canGrant && !info.readOnly
  const entry = info.entry
  const base = entry ?? emptySetup(info.defaults)
  const [draft, setDraft] = useState(() => draftOf(base))
  const [serverProblems, setServerProblems] = useState<SetupProblem[]>([])
  const [busy, setBusy] = useState(false)
  const said: Message | undefined = notice
    ? { text: notice, tone: 'status' }
    : undefined
  const [message, setMessage] = useState(said)
  // A 409: the setup as saved now, and what was being done
  const [conflict, setConflict] = useState<{
    current: WorktreeSetupView | null
    op: 'put' | 'delete'
  }>()
  const [asking, setAsking] = useState(false)
  const [copied, setCopied] = useState<boolean>()
  const timeoutId = useId()

  const config = configOf(draft)
  const checks = checkWorktreeSetup(config)
  const installedLinks = linksWrittenBySetup(config)
  const problems = new Map<SetupField, Map<number, SetupCheck | 'server'>>()
  const addProblem = (f: SetupField, i: number, r: SetupCheck | 'server') => {
    const m = problems.get(f) ?? new Map<number, SetupCheck | 'server'>()
    if (!m.has(i)) m.set(i, r)
    problems.set(f, m)
  }
  for (const p of checks) addProblem(p.field, p.index, p.reason)
  for (const p of serverProblems)
    addProblem(p.field, p.index, serverReason(config, p))
  const none = new Map<number, SetupCheck | 'server'>()
  const dirty = !sameConfig(config, base)

  const change = (next: Partial<Draft>) => {
    setDraft((d) => ({ ...d, ...next }))
    setServerProblems([])
    setMessage(undefined)
  }

  const refused = (err: unknown, op: 'put' | 'delete') => {
    if (err instanceof RequestError && err.code === 'worktree_setup_conflict') {
      setConflict({ current: err.current ?? null, op })
      return
    }
    if (err instanceof RequestError && err.code === 'invalid_worktree_setup') {
      setServerProblems(err.problems ?? [])
      setMessage({ text: t('worktree.sheet.problems'), tone: 'alert' })
      return
    }
    setMessage({
      text:
        err instanceof RequestError && err.code
          ? t(errorKey(err.code))
          : t('worktree.sheet.failed'),
      tone: 'alert',
    })
  }

  // updated: the setup the change replaces, as last read
  const save = async (updated: string) => {
    if (checks.length > 0) {
      setMessage({ text: t('worktree.sheet.fixFirst'), tone: 'alert' })
      return
    }
    setBusy(true)
    setMessage(undefined)
    try {
      const saved = await putWorktreeSetup(
        groupId,
        setupConfigOf(config),
        updated,
      )
      setConflict(undefined)
      onSaved(
        saved,
        t(saved ? 'worktree.sheet.saved' : 'worktree.sheet.removed'),
      )
    } catch (err) {
      refused(err, 'put')
    } finally {
      setBusy(false)
    }
  }
  const remove = async (updated: string) => {
    setAsking(false)
    setBusy(true)
    setMessage(undefined)
    try {
      await deleteWorktreeSetup(groupId, updated)
      setConflict(undefined)
      onSaved(null, t('worktree.sheet.removed'))
    } catch (err) {
      refused(err, 'delete')
    } finally {
      setBusy(false)
    }
  }
  type Conflict = NonNullable<typeof conflict>
  const keepMine = (c: Conflict) => {
    const updated = c.current?.updated ?? ''
    if (c.op === 'delete') void remove(updated)
    else void save(updated)
  }
  const copyPath = async () =>
    setCopied((await copyText(info.serverPath)) === 'ok')
  const CopyIcon = copied === undefined ? Copy : copied ? Check : X

  return (
    <div className="flex min-h-0 flex-col gap-4 overflow-y-auto p-4">
      <p className="m-0 text-sm text-fg">
        <Trans
          k="worktree.sheet.repo"
          tags={{
            name: () => (
              <span className="break-all font-term">
                {visibleUnsafe(info.repoName)}
              </span>
            ),
          }}
        />
      </p>
      <p className="m-0 text-[12px] text-fg-muted">
        {t('worktree.sheet.intro')}
      </p>
      {info.readOnly && (
        <Banner variant="warning">{t('worktree.sheet.readOnly')}</Banner>
      )}
      {!info.canGrant && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('worktree.sheet.noGrant')}
        </p>
      )}
      {info.herdrPlugin?.enabled && (
        <Banner variant="warning">
          {t('worktree.sheet.herdrPlugin')}
          {info.herdrPlugin.repoConfig &&
            `${sentenceGap}${t('worktree.sheet.herdrRepoConfig')}`}
        </Banner>
      )}
      {conflict && (
        <div
          role="alert"
          className="flex flex-col gap-2 rounded-panel border border-warning/40 bg-warning/5 p-3"
        >
          <p className="m-0 text-sm text-warning">
            {t(
              conflict.current
                ? 'worktree.sheet.conflict'
                : 'worktree.sheet.conflictGone',
            )}
          </p>
          <SetupDiffTable
            before={conflict.current}
            after={conflict.op === 'delete' ? null : config}
            beforeLabel={t('worktree.sheet.theirs')}
            afterLabel={t('worktree.sheet.mine')}
          />
          <div className="flex flex-wrap gap-2">
            {/* The form starts again on the saved setup */}
            <Button disabled={busy} onClick={() => onSaved(conflict.current)}>
              {t('worktree.sheet.useTheirs')}
            </Button>
            <Button
              variant="primary"
              disabled={busy}
              onClick={() => keepMine(conflict)}
            >
              {t('worktree.sheet.keepMine')}
            </Button>
          </div>
        </div>
      )}
      <SetupListField
        label={t('worktree.field.copy')}
        help={t('worktree.field.copyHelp')}
        items={draft.copy}
        kind="path"
        most={SETUP_LIMITS.copy}
        editable={editable}
        onChange={(copy) => change({ copy })}
        problems={problems.get('copy') ?? none}
      >
        <SetupSuggestions
          groupId={groupId}
          selected={draft.copy}
          editable={editable}
          onToggle={(file, on) =>
            change({
              // A box is ticked only for a file not copied yet
              copy: on
                ? [...draft.copy, file]
                : draft.copy.filter((f) => f !== file),
            })
          }
        />
      </SetupListField>
      <SetupListField
        label={t('worktree.field.symlink')}
        help={t('worktree.field.symlinkHelp')}
        items={draft.symlink}
        kind="path"
        most={SETUP_LIMITS.symlink}
        editable={editable}
        onChange={(symlink) => change({ symlink })}
        problems={problems.get('symlink') ?? none}
      >
        <p className="m-0 text-[12px] text-warning">
          {t('worktree.field.symlinkWarning')}
        </p>
        {installedLinks.length > 0 && (
          <p className="m-0 text-[12px] text-warning">
            {t('worktree.field.symlinkInstalled', {
              items: installedLinks.join(listComma),
            })}
          </p>
        )}
      </SetupListField>
      <p className="m-0 rounded-control border border-warning/40 bg-warning/5 px-3 py-2 text-[12px] text-warning">
        {t('worktree.field.commandsWarning')}
      </p>
      <SetupListField
        label={t('worktree.field.setup')}
        help={t('worktree.field.setupHelp')}
        items={draft.setup}
        kind="command"
        most={SETUP_LIMITS.commands}
        editable={editable}
        onChange={(setup) => change({ setup })}
        problems={problems.get('setup') ?? none}
      />
      <SetupListField
        label={t('worktree.field.teardown')}
        help={t('worktree.field.teardownHelp')}
        items={draft.teardown}
        kind="command"
        most={SETUP_LIMITS.commands}
        editable={editable}
        onChange={(teardown) => change({ teardown })}
        problems={problems.get('teardown') ?? none}
      />
      {draft.check && (
        <SetupListField
          label={t('worktree.field.check')}
          help={t('worktree.field.checkHelp')}
          items={draft.check}
          kind="command"
          most={SETUP_LIMITS.commands}
          editable={editable}
          onChange={(check) => change({ check })}
          problems={problems.get('check') ?? none}
        >
          <p className="m-0 text-[12px] text-warning">
            {t('worktree.field.checkWarning')}
          </p>
        </SetupListField>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {SETUP_TIMEOUT_FIELDS.filter((f) => draft[f] !== undefined).map(
          (field) => {
            const id = `${timeoutId}-${field}`
            const bad = problems.get(field)?.get(-1)
            return (
              <div key={field} className="flex flex-col gap-1">
                <label htmlFor={id} className="text-[12px] text-fg-muted">
                  {t(SETUP_FIELD_WORDS[field])}
                </label>
                <input
                  id={id}
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={SETUP_LIMITS[field]}
                  step={1}
                  value={draft[field]}
                  disabled={!editable}
                  aria-invalid={bad ? true : undefined}
                  onChange={(e) => change({ [field]: e.target.value })}
                  className={INPUT_CLASSES}
                />
                {bad && (
                  <span role="alert" className="text-[11px] text-danger">
                    {t('worktree.check.range')}
                  </span>
                )}
              </div>
            )
          },
        )}
      </div>
      {info.serverPath && (
        <section className="flex flex-col gap-1">
          <h3 className="m-0 text-[12px] font-semibold text-fg-muted">
            {t('worktree.field.path')}
          </h3>
          <div className="flex items-start gap-1">
            <code className="min-w-0 flex-1 break-all rounded-control bg-surface-raised px-2 py-1.5 font-term text-[11px] ui-terminal:bg-bg">
              {visibleUnsafe(info.serverPath)}
            </code>
            <IconButton
              size="sm"
              onClick={() => void copyPath()}
              aria-label={t('worktree.field.copyPath')}
              title={t('worktree.field.copyPath')}
              className={
                copied === undefined
                  ? 'text-fg-subtle'
                  : copied
                    ? 'text-success'
                    : 'text-danger'
              }
            >
              <CopyIcon size={14} aria-hidden="true" />
            </IconButton>
          </div>
          {copied !== undefined && (
            <span
              role={copied ? 'status' : 'alert'}
              className={`text-[11px] ${copied ? 'text-fg-muted' : 'text-danger'}`}
            >
              {t(
                copied
                  ? 'worktree.field.pathCopied'
                  : 'worktree.field.pathCopyFailed',
              )}
            </span>
          )}
        </section>
      )}
      {message && (
        <p
          role={message.tone}
          className={`m-0 text-sm ${message.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
        >
          {message.text}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-end gap-2">
        {editable && info.entry && (
          <Button
            variant="danger"
            disabled={busy}
            onClick={() => setAsking(true)}
            className="mr-auto"
          >
            {t('worktree.sheet.removeSetup')}
          </Button>
        )}
        <Button onClick={onClose}>{t('common.close')}</Button>
        {editable && (
          <Button
            variant="primary"
            disabled={busy || !dirty || !!conflict}
            onClick={() => void save(info.entry?.updated ?? '')}
          >
            {t('worktree.sheet.save')}
          </Button>
        )}
      </div>
      {entry && (
        <ConfirmDialog
          isOpen={asking}
          title={t('worktree.sheet.removeTitle', {
            repo: visibleUnsafe(info.repoName),
          })}
          confirmLabel={t('worktree.sheet.removeSetup')}
          destructive
          defaultAction="cancel"
          onConfirm={() => void remove(entry.updated)}
          onCancel={() => setAsking(false)}
        >
          <p className="m-0">{t('worktree.sheet.removeBody')}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
