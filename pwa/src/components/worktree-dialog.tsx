import { ChevronDown, GitBranch, Settings2, Trash2 } from 'lucide-react'
import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import {
  listNestedRepos,
  listWorktrees,
  type NestedRepos,
  RequestError,
  type SetupRunRef,
  type Worktree,
  type WorktreeList,
} from '../hooks/use-mux-api'
import { useWorktreeSetupInfo } from '../hooks/use-worktree-setup'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { Trans } from '../i18n/trans'
import type { Translate } from '../i18n/translate'
import { validBranchName } from '../utils/git-ref'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { MAX_TEARDOWN_MS, teardownMs } from '../utils/worktree-setup'
import { MAX_GROUP_NAME_BYTES, nameTooLong } from './group-dialog'
import { Button, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Sheet } from './ui/sheet'
import { WorktreeSetupLogSheet } from './worktree-setup-log-sheet'
import { WorktreeSetupSheet } from './worktree-setup-sheet'
import { type SetupRunKind, WorktreeSetupRow } from './worktree-setup-status'

const INPUT_CLASSES =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent pointer-coarse:h-touch'

// Past this many branches the base list gets a filter field
const FILTER_FROM = 15

// What a worktree route's refusal means, by its code
const WORKTREE_PROBLEMS: Record<string, MessageKey> = {
  invalid_name: 'dialogs.worktree.invalidName',
  branch_exists: 'dialogs.worktree.branchExists',
  branch_clash: 'errors.branch_clash',
  create_failed: 'dialogs.worktree.createFailed',
  open_failed: 'dialogs.worktree.openFailed',
  not_git: 'errors.not_git',
  linked_source: 'dialogs.worktree.linkedSource',
  not_linked: 'errors.not_linked',
  changed: 'dialogs.worktree.changed',
  ambiguous: 'dialogs.worktree.ambiguous',
  not_found: 'dialogs.worktree.gone',
  unknown_group: 'dialogs.worktree.gone',
  busy: 'dialogs.worktree.busy',
  in_use: 'dialogs.worktree.inUse',
  worktree_occupied: 'errors.worktree_occupied',
  worktree_folder_moved: 'errors.worktree_folder_moved',
  unknown: 'dialogs.worktree.unknown',
  unsupported: 'dialogs.worktree.unsupported',
}

export function worktreeProblem(
  code: string,
  t: Translate<MessageKey>,
  // What to say of a code without a sentence of its own
  otherwise: MessageKey = 'errors.worktree_failed',
): string {
  return t(
    Object.hasOwn(WORKTREE_PROBLEMS, code)
      ? WORKTREE_PROBLEMS[code]
      : otherwise,
  )
}

const codeOf = (err: unknown) => (err instanceof RequestError ? err.code : '')

// The last component of a checkout's path, for a short label
const lastPart = (path: string) =>
  path
    .replace(/[/\\]+$/, '')
    .split(/[/\\]/)
    .pop() || path

// Reads a workspace's worktrees on open, and again when version changes: the
// list shown stays until the new one is in.
function useWorktreeList(
  groupId: string,
  load: (groupId: string) => Promise<WorktreeList>,
  version = 0,
) {
  const { t } = useT()
  const [list, setList] = useState<WorktreeList>()
  // The refusal's code, told in the language shown
  const [refused, setRefused] = useState<string>()
  // biome-ignore lint/correctness/useExhaustiveDependencies: version asks for another read
  useEffect(() => {
    let live = true
    load(groupId).then(
      (l) => {
        if (!live) return
        setList(l)
        setRefused(undefined)
      },
      (err) => live && setRefused(codeOf(err)),
    )
    return () => {
      live = false
    }
  }, [groupId, load, version])
  return {
    list,
    problem:
      refused === undefined
        ? undefined
        : worktreeProblem(refused, t, 'files.worktree.readFailed'),
  }
}

// Reads, on open, the git repositories of their own that removing groupId's
// worktree deletes, or the one on branch closed that no workspace shows.
// 'unread' when that failed, undefined until it ends.
function useNestedRepos(
  groupId: string,
  load: (groupId: string, closed?: string) => Promise<NestedRepos>,
  closed?: string,
) {
  const [found, setFound] = useState<NestedRepos | 'unread'>()
  useEffect(() => {
    let live = true
    const read = closed ? load(groupId, closed) : load(groupId)
    read.then(
      (r) => live && setFound(r),
      () => live && setFound('unread'),
    )
    return () => {
      live = false
    }
  }, [groupId, load, closed])
  return found
}

interface Props {
  mode: 'new' | 'open'
  // The workspace whose repository is used
  groupId: string
  onClose: () => void
  // Each throws RequestError with the server's code on a refusal. isOpen
  // tells whether the box is still open once the reply is in: after a
  // Cancel nothing switches to what was made
  onCreate: (
    w: { groupId: string; branch: string; base: string; label: string },
    isOpen: () => boolean,
  ) => Promise<void>
  onOpen: (branch: string, isOpen: () => boolean) => Promise<void>
  // Shows a worktree that already has a workspace
  onShow: (groupId: string) => void
  // Asks to remove a worktree of the list, which stays open under the
  // question. Absent: nothing can be removed from here
  onRemove?: (w: { path: string; branch: string; groupId?: string }) => void
  // The worktrees whose removal is under way, each by the workspace showing
  // it, else by its folder
  removing?: ReadonlySet<string>
  // Changes when a removal ended: the list is read again
  version?: number
  // What a removal has to say: a toast would be under this sheet
  notice?: string
  load?: (groupId: string) => Promise<WorktreeList>
  // The repository's worktree setup can be read here (caps.worktreeSetup):
  // a Setup button, and each linked worktree's last setup run
  setup?: boolean
}

// New worktree (a branch, its base, a label) and Open worktree (a linked
// worktree of the repository) in one sheet. A refusal is shown under the
// fields, which keep what was typed.
export function WorktreeDialog({
  mode: initialMode,
  groupId,
  onClose,
  onCreate,
  onOpen,
  onShow,
  onRemove,
  removing,
  version,
  notice,
  load = listWorktrees,
  setup = false,
}: Props) {
  const { t } = useT()
  const [mode, setMode] = useState(initialMode)
  const { list, problem: listProblem } = useWorktreeList(groupId, load, version)
  // The setup form, and the log of one run, over this sheet
  const [setupOpen, setSetupOpen] = useState(false)
  const [log, setLog] = useState<{
    run: SetupRunRef
    kind: SetupRunKind
    name: string
  }>()
  // Whether this browser may run a setup again, and there is one to run
  const { info: setupInfo } = useWorktreeSetupInfo(
    groupId,
    setup && mode === 'open',
  )
  const canRerun = !!setupInfo?.canGrant && !!setupInfo.entry
  const [branch, setBranch] = useState('')
  const [base, setBase] = useState('')
  const [label, setLabel] = useState('')
  const [filter, setFilter] = useState('')
  // The base list is shown in the box, not as a popover the box would clip
  const [pickBase, setPickBase] = useState(false)
  const baseListId = useId()
  const [sending, setSending] = useState(false)
  const [problem, setProblem] = useState<string>()
  // The server said the branch exists: its base was reset
  const [baseReset, setBaseReset] = useState(false)
  // Offered after create_failed when the branch already has a worktree
  const [openInstead, setOpenInstead] = useState<Worktree>()
  const branchId = useId()
  const labelId = useId()
  const errorId = useId()
  const branchInput = useRef<HTMLInputElement>(null)
  // The user closed the box: a reply arriving later shows nothing
  const closed = useRef(false)
  useEffect(() => {
    closed.current = false
    return () => {
      closed.current = true
    }
  }, [])
  const close = () => {
    closed.current = true
    onClose()
  }

  // After the sheet focuses itself on open
  useEffect(() => {
    if (mode !== 'new') return
    const id = requestAnimationFrame(() => branchInput.current?.focus())
    return () => cancelAnimationFrame(id)
  }, [mode])

  const branches = list?.branches ?? []
  const trimmed = branch.trim()
  const existing = baseReset || branches.includes(trimmed)
  const openable = (list?.worktrees ?? []).filter((w) => w.openable)

  // Runs one request; a refusal stays in the box unless it was closed
  const run = async (send: () => Promise<void>, onRefusal?: () => void) => {
    setSending(true)
    setProblem(undefined)
    try {
      await send()
      if (!closed.current) onClose()
    } catch (err) {
      if (closed.current) return
      setProblem(worktreeProblem(codeOf(err), t))
      onRefusal?.()
      if (err instanceof RequestError && err.code === 'branch_exists') {
        setBase('')
        setBaseReset(true)
      }
      if (err instanceof RequestError && err.code === 'create_failed') {
        setOpenInstead(openable.find((w) => w.branch === trimmed))
      }
    } finally {
      if (!closed.current) setSending(false)
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (sending) return
    if (!validBranchName(trimmed)) {
      setProblem(
        trimmed
          ? worktreeProblem('invalid_name', t)
          : t('files.worktree.enterBranch'),
      )
      return
    }
    if (nameTooLong(label.trim())) {
      setProblem(
        t('files.worktree.labelTooLong', { max: MAX_GROUP_NAME_BYTES }),
      )
      return
    }
    // The server's label rule (validateTmuxTarget)
    if (/\p{Cc}/u.test(label) || label.trim().endsWith(';')) {
      setProblem(t('files.worktree.badLabel'))
      return
    }
    run(() =>
      onCreate(
        {
          groupId,
          branch: trimmed,
          base: existing ? '' : base,
          label: label.trim(),
        },
        () => !closed.current,
      ),
    )
  }

  const open = (w: Worktree) => {
    if (!w.branch) return
    if (w.groupId) {
      onShow(w.groupId)
      close()
      return
    }
    const name = w.branch
    run(() => onOpen(name, () => !closed.current))
  }

  const describedBy = problem ? errorId : undefined
  const problemLine = problem && (
    <div id={errorId} role="alert" className="text-sm text-danger">
      {problem}
    </div>
  )
  const noticeLine = notice && (
    <p role="alert" className="m-0 text-sm text-warning">
      {notice}
    </p>
  )
  const shown = filter
    ? branches.filter((b) => b.toLowerCase().includes(filter.toLowerCase()))
    : branches
  const setupButton = setup && (
    <Button onClick={() => setSetupOpen(true)} className="mr-auto">
      <Settings2 size={14} aria-hidden="true" />
      {t('worktree.open')}
    </Button>
  )
  const overlays = (
    <>
      {setupOpen && (
        <WorktreeSetupSheet
          groupId={groupId}
          onClose={() => setSetupOpen(false)}
        />
      )}
      {log && (
        <WorktreeSetupLogSheet
          run={log.run}
          kind={log.kind}
          name={log.name}
          onClose={() => setLog(undefined)}
        />
      )}
    </>
  )

  if (mode === 'open') {
    return (
      <Sheet isOpen onClose={close} title={t('files.worktree.openTitle')}>
        <div className="flex flex-col gap-3 p-4">
          {!list && !listProblem && (
            <p className="m-0 text-sm text-fg-muted">
              {t('files.worktree.reading')}
            </p>
          )}
          {listProblem && (
            <p role="alert" className="m-0 text-sm text-danger">
              {listProblem}
            </p>
          )}
          {list && openable.length === 0 && (
            <p className="m-0 text-sm text-fg-muted">
              {t('files.worktree.noneOther')}
            </p>
          )}
          {openable.length > 0 && (
            <ul className="m-0 flex list-none flex-col gap-2 p-0">
              {openable.map((w) => {
                const { path, branch: name, groupId: shownIn } = w
                const key = shownIn ?? path
                const going = !!key && !!removing?.has(key)
                return (
                  <li
                    key={w.path ?? w.branch}
                    className="flex min-w-0 flex-col rounded-control border border-border bg-surface"
                  >
                    <div className="flex items-center gap-1 p-1">
                      <div className="min-w-0 flex-1">
                        <Button
                          size="grow"
                          variant="onSurface"
                          disabled={sending || going}
                          onClick={() => open(w)}
                          className="w-full justify-start text-left"
                        >
                          <GitBranch size={14} aria-hidden="true" />
                          <span className="min-w-0 flex-1 truncate text-fg">
                            {visibleUnsafe(w.branch ?? '')}
                            {w.path && (
                              <span className="ml-2 text-fg-subtle">
                                {visibleUnsafe(lastPart(w.path))}
                              </span>
                            )}
                          </span>
                          {(going || w.groupId) && (
                            <span className="text-[12px] text-fg-subtle">
                              {going
                                ? t('shell.sidebar.removingWorktree')
                                : t('files.worktree.isOpen')}
                            </span>
                          )}
                        </Button>
                      </div>
                      {/* A remove names the folder; a closed worktree is
                          removed only by a server that says it can */}
                      {onRemove && path && name && (shownIn || w.removable) && (
                        <IconButton
                          size="sm"
                          variant="onSurface"
                          disabled={sending || going}
                          onClick={() =>
                            onRemove({ path, branch: name, groupId: shownIn })
                          }
                          aria-label={t('files.worktree.removeNamed', {
                            name: visibleUnsafe(name),
                          })}
                          title={t('files.worktree.remove')}
                          className="hover:text-danger"
                        >
                          <Trash2 size={14} aria-hidden="true" />
                        </IconButton>
                      )}
                    </div>
                    {setup && !going && (
                      <WorktreeSetupRow
                        groupId={groupId}
                        worktree={w}
                        canRerun={canRerun}
                        onLog={(run, kind, name) => setLog({ run, kind, name })}
                      />
                    )}
                  </li>
                )
              })}
            </ul>
          )}
          {setup && canRerun && openable.some((w) => w.branch) && (
            <p className="m-0 text-[11px] text-fg-subtle">
              {t('worktree.run.rerunNote')}
            </p>
          )}
          {/* Stays in view under a long list, with what went wrong */}
          <div className="sticky bottom-0 z-10 -mx-4 -mb-4 flex flex-col gap-2 border-t border-border bg-bg px-4 py-3 ui-native:bg-surface">
            {problemLine}
            {noticeLine}
            <div className="flex justify-end gap-2">
              {setupButton}
              <Button onClick={close}>{t('common.cancel')}</Button>
            </div>
          </div>
        </div>
        {overlays}
      </Sheet>
    )
  }

  return (
    <Sheet isOpen onClose={close} title={t('files.worktree.newTitle')}>
      <form onSubmit={submit} className="flex flex-col gap-3 p-4">
        <label htmlFor={branchId} className="text-sm text-fg-muted">
          {t('files.worktree.branch')}
        </label>
        <input
          ref={branchInput}
          id={branchId}
          type="text"
          value={branch}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          autoComplete="off"
          enterKeyHint="next"
          aria-invalid={problem ? true : undefined}
          aria-describedby={describedBy}
          onChange={(e) => {
            setBranch(e.target.value)
            setProblem(undefined)
            setBaseReset(false)
            setOpenInstead(undefined)
          }}
          className={`${INPUT_CLASSES} font-term`}
        />
        <span className="text-sm text-fg-muted">
          {t('files.worktree.base')}
        </span>
        {existing ? (
          <p className="m-0 text-sm text-fg-subtle">
            {t('files.worktree.existingNote')}
          </p>
        ) : (
          <>
            <Button
              aria-label={t('files.worktree.baseButton', {
                base: base || t('files.worktree.currentHead'),
              })}
              aria-expanded={pickBase}
              aria-controls={baseListId}
              onClick={() => setPickBase(!pickBase)}
              className="self-start"
            >
              <GitBranch size={14} aria-hidden="true" />
              <span className="max-w-56 truncate">
                {base ? visibleUnsafe(base) : t('files.worktree.currentHead')}
              </span>
              <ChevronDown size={14} aria-hidden="true" />
            </Button>
            {pickBase && (
              <fieldset
                id={baseListId}
                className="m-0 flex min-w-0 flex-col gap-1 rounded-control border border-border p-1"
              >
                <legend className="sr-only">{t('files.worktree.base')}</legend>
                {branches.length > FILTER_FROM && (
                  <input
                    type="search"
                    value={filter}
                    placeholder={t('files.worktree.filter')}
                    aria-label={t('files.worktree.filter')}
                    spellCheck={false}
                    autoCapitalize="off"
                    onChange={(e) => setFilter(e.target.value)}
                    className={INPUT_CLASSES}
                  />
                )}
                <div className="max-h-48 overflow-y-auto">
                  {['', ...shown].map((b) => (
                    <label
                      key={b || ' HEAD'}
                      className="flex h-9 items-center gap-2 rounded-control px-2 text-sm text-fg hover:bg-surface pointer-coarse:h-touch"
                    >
                      <input
                        type="radio"
                        name={baseListId}
                        checked={base === b}
                        onChange={() => setBase(b)}
                        className="accent-accent"
                      />
                      <span className="min-w-0 truncate">
                        {b ? visibleUnsafe(b) : t('files.worktree.currentHead')}
                      </span>
                    </label>
                  ))}
                </div>
              </fieldset>
            )}
          </>
        )}
        <label htmlFor={labelId} className="text-sm text-fg-muted">
          {t('files.worktree.label')}
        </label>
        <input
          id={labelId}
          type="text"
          value={label}
          autoComplete="off"
          enterKeyHint="done"
          aria-describedby={describedBy}
          onChange={(e) => {
            setLabel(e.target.value)
            setProblem(undefined)
          }}
          className={INPUT_CLASSES}
        />
        {listProblem && (
          <p className="m-0 text-sm text-fg-subtle">{listProblem}</p>
        )}
        {problemLine}
        {noticeLine}
        {openInstead && (
          <Button
            disabled={sending}
            onClick={() => {
              setMode('open')
              setProblem(undefined)
              open(openInstead)
            }}
            className="self-start"
          >
            {t('files.worktree.openIt')}
          </Button>
        )}
        <div className="flex justify-end gap-2">
          {setupButton}
          <Button onClick={close}>{t('common.cancel')}</Button>
          <Button type="submit" variant="primary" disabled={sending}>
            {t('files.worktree.create')}
          </Button>
        </div>
      </form>
      {overlays}
    </Sheet>
  )
}

// What a remove confirmed: the checkout, and how long its repository's
// teardown, which runs first, may take (ms)
export interface WorktreeRemoval {
  force: boolean
  path: string
  branch: string
  teardownMs?: number
  // No workspace shows it: the one the request names is only one of its
  // repository
  closed?: boolean
}

interface RemoveProps {
  // The workspace showing the worktree, or, with closed, one of its
  // repository
  groupId: string
  // The worktree asked about when no workspace shows it
  closed?: { path: string; branch: string }
  // Set for the second confirmation (the worktree has changes): the checkout
  // the first one named
  force?: Omit<WorktreeRemoval, 'force'>
  onConfirm: (w: WorktreeRemoval) => void
  onCancel: () => void
  // What runs in the workspace, as the last snapshot named it
  children?: ReactNode
  load?: (groupId: string) => Promise<WorktreeList>
  loadRepos?: (groupId: string, closed?: string) => Promise<NestedRepos>
  // The repository's worktree setup can be read (caps.worktreeSetup): its
  // teardown, which runs first, is named
  setup?: boolean
}

// The repositories named one by one; the rest are counted
const MAX_REPOS_SHOWN = 10

// How long the worktree may take to read before the dialog says it is reading
const READING_DELAY_MS = 150

// True once ms have passed since the first render
function useAfter(ms: number) {
  const [passed, setPassed] = useState(false)
  useEffect(() => {
    const id = setTimeout(() => setPassed(true), ms)
    return () => clearTimeout(id)
  }, [ms])
  return passed
}

// Asks before removing a worktree workspace, naming the checkout Herdr
// reports for it (with unsafe characters shown), which the request then
// carries: the server removes nothing else. With force, asks the second time.
// Both name the git repositories in its ignored folders, which git's status
// does not show, and offer Remove only once they were looked for. The key
// starts each worktree afresh: nothing read for one answers for another.
export function WorktreeRemoveDialog({ force, ...props }: RemoveProps) {
  return force ? (
    <ForceConfirm
      key={`${props.groupId}\n${force.path}`}
      force={force}
      {...props}
    />
  ) : (
    <RemoveConfirm
      key={`${props.groupId}\n${props.closed?.path ?? ''}`}
      {...props}
    />
  )
}

// Read again here: the teardown may have run since the first question.
function ForceConfirm({
  groupId,
  force,
  onConfirm,
  onCancel,
  loadRepos = listNestedRepos,
}: RemoveProps & { force: Omit<WorktreeRemoval, 'force'> }) {
  const { t } = useT()
  const found = useNestedRepos(
    groupId,
    loadRepos,
    force.closed ? force.branch : undefined,
  )
  return (
    <ConfirmDialog
      isOpen
      title={t('files.worktree.askForce', {
        name: visibleUnsafe(force.branch),
      })}
      confirmLabel={t('files.worktree.removeAnyway')}
      destructive
      // A second ask never defaults to the destructive button
      defaultAction="cancel"
      onConfirm={found && (() => onConfirm({ force: true, ...force }))}
      onCancel={onCancel}
    >
      <p className="m-0">
        {t(
          force.closed
            ? 'files.worktree.forceBodyClosed'
            : 'files.worktree.forceBody',
        )}
      </p>
      <NestedReposNote found={found} />
    </ConfirmDialog>
  )
}

// The git repositories a remove deletes: named, being looked for, or not
// known. Nothing when the server found none.
function NestedReposNote({ found }: { found?: NestedRepos | 'unread' }) {
  const { t } = useT()
  const slow = useAfter(READING_DELAY_MS)
  if (!found) {
    return (
      <p role="status" className={`m-0 mt-2 ${slow ? '' : 'invisible'}`}>
        {t('files.worktree.reposReading')}
      </p>
    )
  }
  if (found === 'unread' || (found.cut && found.total === 0)) {
    return (
      <p role="alert" className="m-0 mt-2 text-warning">
        {t('files.worktree.reposUnread')}
      </p>
    )
  }
  if (found.total === 0) return null
  const shown = found.repos.slice(0, MAX_REPOS_SHOWN)
  const more = found.total - shown.length
  return (
    <div role="alert" className="mt-2 text-warning">
      <p className="m-0">{t('files.worktree.repos', { count: found.total })}</p>
      <ul className="m-0 mt-1 flex list-none flex-col gap-1 p-0 font-term text-[12px] text-fg">
        {shown.map((r) => (
          <li key={r} className="break-all">
            {visibleUnsafe(r)}
          </li>
        ))}
      </ul>
      {more > 0 && (
        <p className="m-0 mt-1">
          {t('files.worktree.reposMore', { count: more })}
        </p>
      )}
      {found.cut && <p className="m-0 mt-1">{t('files.worktree.reposCut')}</p>}
    </div>
  )
}

function RemoveConfirm({
  groupId,
  closed,
  onConfirm,
  onCancel,
  children,
  load = listWorktrees,
  loadRepos = listNestedRepos,
  setup = false,
}: Omit<RemoveProps, 'force'>) {
  const { t } = useT()
  const { list, problem } = useWorktreeList(groupId, load)
  const found = useNestedRepos(groupId, loadRepos, closed?.branch)
  const { info, problem: setupProblem } = useWorktreeSetupInfo(groupId, setup)
  const teardown = teardownMs(info?.entry ?? null)
  // Confirmed before the setup was read: allow the longest teardown
  const allowance = info
    ? teardown
    : setup && setupProblem === undefined
      ? MAX_TEARDOWN_MS
      : 0
  // A remove names the worktree's folder, which a list without paths (a
  // view-only device's) does not give
  const entry = list?.worktrees.find(
    (w): w is Worktree & { path: string } =>
      w.linked &&
      !!w.path &&
      (closed
        ? !!w.removable && w.path === closed.path && w.branch === closed.branch
        : w.groupId === groupId),
  )
  // Shown only when the read is slow, so a quick one goes straight to the
  // question rather than through a line that flashes by
  const slow = useAfter(READING_DELAY_MS)
  const branch = entry?.branch ?? ''
  // One dialog from the click to the answer: swapping a reading box for the
  // question would close one dialog and open another, which flashes
  return (
    <ConfirmDialog
      isOpen
      title={
        entry
          ? t('files.worktree.ask', {
              name: visibleUnsafe(branch || lastPart(entry.path)),
            })
          : t('files.worktree.removeTitle')
      }
      confirmLabel={t('files.worktree.remove')}
      destructive
      // Enter deletes no repository, nor what nobody could look for
      defaultAction={
        found && (found === 'unread' || found.cut || found.total > 0)
          ? 'cancel'
          : 'confirm'
      }
      // Nothing to remove until the worktree is read, and its repositories
      // looked for: Remove stays disabled
      onConfirm={
        entry && found
          ? () =>
              onConfirm({
                force: false,
                path: entry.path,
                branch,
                ...(allowance ? { teardownMs: allowance } : {}),
                ...(closed ? { closed: true } : {}),
              })
          : undefined
      }
      onCancel={onCancel}
    >
      {entry ? (
        <RemoveDetails
          path={entry.path}
          branch={branch}
          teardown={teardown}
          closed={!!closed}
          t={t}
        >
          <NestedReposNote found={found} />
        </RemoveDetails>
      ) : problem || list ? (
        <p role="alert" className="m-0">
          {problem ?? worktreeProblem(closed ? 'changed' : 'not_linked', t)}
        </p>
      ) : (
        <p className={`m-0 ${slow ? '' : 'invisible'}`}>
          {t('files.worktree.readingOne')}
        </p>
      )}
      {entry && children}
    </ConfirmDialog>
  )
}

function RemoveDetails({
  path,
  branch,
  teardown,
  closed,
  children,
  t,
}: {
  path: string
  branch: string
  teardown: number
  closed: boolean
  children: ReactNode
  t: Translate<MessageKey>
}) {
  return (
    <>
      {branch && (
        <p className="m-0 mb-2">
          <Trans
            k="files.worktree.branchLine"
            tags={{
              name: () => (
                <span className="break-all font-term text-fg">
                  {visibleUnsafe(branch)}
                </span>
              ),
            }}
          />
        </p>
      )}
      <p className="m-0">
        <Trans
          k={closed ? 'files.worktree.deletesClosed' : 'files.worktree.deletes'}
          tags={{
            name: () => (
              <span className="break-all font-term text-fg">
                {visibleUnsafe(path)}
              </span>
            ),
          }}
        />
      </p>
      {children}
      {teardown > 0 && (
        <p className="m-0 mt-2 text-warning">
          {t('worktree.remove.teardown', { count: teardown / 60_000 })}
        </p>
      )}
    </>
  )
}
