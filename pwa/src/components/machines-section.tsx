import { useCallback, useEffect, useId, useRef, useState } from 'react'
import {
  type MachineStatus,
  RequestError,
  retryMachine,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import {
  addMachine,
  type Change,
  checkMachine,
  fetchMachineHosts,
  fetchMachineListing,
  fetchUserKey,
  MACHINE_ALIAS_RE,
  MACHINE_LABEL_MAX,
  type MachineCheck,
  type MachineListing,
  machinesChanged,
  removeMachine,
  scanMachine,
  setMachineEnabled,
  type ToolError,
  type UserKey,
} from '../utils/desktop-tools'
import { imeComposing } from '../utils/ime-composing'
import { toolProblem } from './desktop-tool-problem'
import { CopyButton } from './phone-section'
import { STATUS_DOT, STATUS_LABEL } from './sidebar-machines'
import { Button, FOCUS_RING } from './ui/button'

const FIELD = `h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle pointer-coarse:h-touch ${FOCUS_RING}`

type Notice = { tone: 'status' | 'alert'; text: string } | null

// The command that adds key to ~/.ssh/authorized_keys on a Linux or macOS
// machine, for the user to paste there; null for a key with a character a
// shell would read (its comment is free text)
export function authorizeCommand(key: string): string | null {
  if (!/^[A-Za-z0-9+/=@._:, -]+$/.test(key)) return null
  return `mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo '${key}' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys`
}

function knownStatus(s: string): s is MachineStatus {
  return Object.hasOwn(STATUS_LABEL, s)
}

// Settings > Machines (the desktop app only): the machines this Termote
// reaches, added step by step. The app asks in a native dialog before it
// connects to the alias, shows the host key it read for a yes, then the add
// asks each of its questions (install Termote there, put Termote's key there)
// in a dialog of its own. A machine that takes only a password gets the
// user's own public key with the steps to put it there themselves: the app
// never types an SSH password.
export function MachinesSection() {
  const { t } = useT()
  const id = useId()
  const [listing, setListing] = useState<MachineListing | null>(null)
  const [error, setError] = useState<ToolError | null>(null)
  const [notice, setNotice] = useState<Notice>(null)
  const [working, setWorking] = useState(false)
  // The add: its form, then the check of the machine
  const [adding, setAdding] = useState(false)
  const [alias, setAlias] = useState('')
  const [label, setLabel] = useState('')
  const [check, setCheck] = useState<MachineCheck | null>(null)
  const [userKey, setUserKey] = useState<UserKey | null>(null)
  // The Host names of ~/.ssh/config there, offered while adding
  const [hosts, setHosts] = useState<string[]>([])
  // A reply after the section closed shows nothing
  const closed = useRef(false)
  useEffect(
    () => () => {
      closed.current = true
    },
    [],
  )

  // Only the newest read shows: an older one may end after it
  const reads = useRef(0)
  const load = useCallback(async () => {
    const n = ++reads.current
    const r = await fetchMachineListing()
    if (closed.current || n !== reads.current) return
    if (r.kind === 'ok') {
      setListing(r.value)
      setError(null)
    } else {
      setError(r)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  // Read each time the form opens, so a Host added since shows; a failure
  // only leaves the suggestions out, and a reply after the form closed is
  // dropped
  useEffect(() => {
    if (!adding) return
    let gone = false
    void fetchMachineHosts().then((r) => {
      if (!gone) setHosts(r.kind === 'ok' ? r.value : [])
    })
    return () => {
      gone = true
    }
  }, [adding])

  const problem = (e: ToolError, old: MessageKey) =>
    setNotice({ tone: 'alert', text: toolProblem(e, t, old) })

  // Runs one request; a reply after the section closed is dropped
  const run = async <T,>(
    call: () => Promise<Change<T>>,
    then: (v: T) => void | Promise<void>,
    old: MessageKey = 'settings.machines.error.old',
  ) => {
    setWorking(true)
    setNotice(null)
    const r = await call()
    if (closed.current) return
    setWorking(false)
    if (r.kind === 'ok') await then(r.value)
    else if (r.kind !== 'cancelled') problem(r, old)
  }

  const reset = () => {
    setAdding(false)
    setCheck(null)
    setUserKey(null)
    setHosts([])
    setAlias('')
    setLabel('')
  }

  const connect = () => {
    const a = alias.trim()
    if (!MACHINE_ALIAS_RE.test(a)) {
      setNotice({ tone: 'alert', text: t('settings.machines.error.bad_alias') })
      return
    }
    void run(
      () => scanMachine(a),
      (c) => {
        setCheck(c)
        void load()
      },
    )
  }

  const checkAgain = () =>
    void run(
      () => checkMachine(),
      (c) => {
        setCheck(c)
        if (c.login) setUserKey(null)
      },
    )

  const cancelAdd = async () => {
    setWorking(true)
    setNotice(null)
    // Nothing to report: the add is forgotten either way
    await checkMachine(true)
    if (closed.current) return
    setWorking(false)
    reset()
    await load()
  }

  const add = () => {
    const l = label.trim()
    if (new TextEncoder().encode(l).length > MACHINE_LABEL_MAX) {
      setNotice({ tone: 'alert', text: t('settings.machines.error.bad_label') })
      return
    }
    void run(
      () => addMachine(l),
      async (name) => {
        reset()
        machinesChanged()
        setNotice({
          tone: 'status',
          text: t('settings.machines.added', { name }),
        })
        await load()
      },
    )
  }

  const remove = (machine: string, name: string) =>
    void run(
      () => removeMachine(machine),
      async (keyKept) => {
        machinesChanged()
        setNotice({
          tone: 'status',
          text: t(
            keyKept
              ? 'settings.machines.removedKeyKept'
              : 'settings.machines.removed',
            { name },
          ),
        })
        await load()
      },
    )

  // A machine not online is tried again at once; its new status shows
  const retry = async (machine: string, name: string) => {
    if (!closed.current) {
      setWorking(true)
      setNotice(null)
    }
    let status = ''
    try {
      status = await retryMachine(machine)
    } catch (err) {
      if (closed.current) return
      setWorking(false)
      if (!(err instanceof RequestError && err.code === 'view_only'))
        setNotice({
          tone: 'alert',
          text: t('settings.machines.retryFailed', { name }),
        })
      return
    }
    machinesChanged()
    if (closed.current) return
    setWorking(false)
    setNotice({
      tone: status === 'online' ? 'status' : 'alert',
      text:
        status === 'online'
          ? t('settings.machines.retryOnline', { name })
          : t('settings.machines.retryStill', {
              name,
              status: knownStatus(status) ? t(STATUS_LABEL[status]) : status,
            }),
    })
    await load()
  }

  // Termote stops connecting to the machine, or connects again and tries it
  // at once
  const setEnabled = (machine: string, name: string, enabled: boolean) =>
    void run(
      async () => {
        const r = await setMachineEnabled(machine, enabled)
        if (r.kind !== 'ok') return r
        // Also once the section closed: the sidebar lists it, and an
        // enabled machine is still tried
        machinesChanged()
        if (enabled && closed.current) void retry(machine, name)
        return r
      },
      async () => {
        if (!enabled)
          setNotice({
            tone: 'status',
            text: t('settings.machines.disabled', { name }),
          })
        await load()
        if (enabled) await retry(machine, name)
      },
      'settings.machines.error.oldDisable',
    )

  const showKey = (create: boolean) =>
    void run(
      () => fetchUserKey(create),
      (k) => setUserKey(k),
    )

  const noticeView = notice && (
    <p
      role={notice.tone}
      className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
    >
      {notice.text}
    </p>
  )

  if (error) {
    return (
      <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
        <p role="alert" className="m-0 text-sm text-danger">
          {toolProblem(error, t, 'settings.machines.error.old')}
        </p>
      </div>
    )
  }
  if (!listing) return null

  const command = userKey?.found ? authorizeCommand(userKey.key) : null
  // An add left halfway (the section closed during it) goes on from its check
  const pending = !check && !adding && listing.adding !== ''

  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.machines.intro')}
      </p>

      {listing.machines.length === 0 ? (
        <p className="m-0 text-sm text-fg-muted">
          {t('settings.machines.none')}
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-1 p-0">
          {listing.machines.map((m) => (
            <li
              key={m.id}
              className="flex min-w-0 items-center justify-between gap-2"
            >
              <span className="flex min-w-0 items-center gap-2 text-sm text-fg">
                <span
                  aria-hidden="true"
                  className={`size-2 shrink-0 rounded-full ${knownStatus(m.status) ? STATUS_DOT[m.status] : 'bg-fg-subtle'}`}
                />
                <span className="truncate">{m.label}</span>
                <span className="shrink-0 text-[12px] text-fg-muted">
                  {knownStatus(m.status) ? t(STATUS_LABEL[m.status]) : m.status}
                </span>
              </span>
              <span className="flex shrink-0 items-center gap-1">
                {m.status !== 'online' && m.status !== 'disabled' && (
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={working}
                    onClick={() => void retry(m.id, m.label)}
                    aria-label={t('shell.machines.retryNamed', {
                      label: m.label,
                    })}
                  >
                    {t('shell.machines.retry')}
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={working}
                  onClick={() =>
                    setEnabled(m.id, m.label, m.status === 'disabled')
                  }
                  aria-label={t(
                    m.status === 'disabled'
                      ? 'settings.machines.enableNamed'
                      : 'settings.machines.disableNamed',
                    { name: m.label },
                  )}
                >
                  {t(
                    m.status === 'disabled'
                      ? 'settings.machines.enable'
                      : 'settings.machines.disable',
                  )}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={working}
                  onClick={() => remove(m.id, m.label)}
                  aria-label={t('settings.machines.removeNamed', {
                    name: m.label,
                  })}
                >
                  {t('settings.machines.remove')}
                </Button>
              </span>
            </li>
          ))}
        </ul>
      )}

      {pending && (
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <p className="m-0 text-sm text-fg">
            {t('settings.machines.pending', { alias: listing.adding })}
          </p>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="primary"
              disabled={working}
              onClick={checkAgain}
            >
              {t('settings.machines.continue')}
            </Button>
            <Button size="sm" disabled={working} onClick={cancelAdd}>
              {t('common.cancel')}
            </Button>
          </div>
        </div>
      )}

      {!check && !pending && !adding && (
        <div>
          <Button
            size="sm"
            variant="primary"
            disabled={working}
            onClick={() => {
              setNotice(null)
              setAdding(true)
            }}
          >
            {t('settings.machines.add')}
          </Button>
        </div>
      )}

      {adding && !check && (
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <label htmlFor={`${id}-alias`} className="text-sm text-fg">
            {t('settings.machines.alias')}
          </label>
          <input
            id={`${id}-alias`}
            type="text"
            value={alias}
            placeholder={t('settings.machines.aliasPlaceholder')}
            maxLength={64}
            autoComplete="off"
            spellCheck={false}
            disabled={working}
            onChange={(e) => setAlias(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !imeComposing(e) && !working) connect()
            }}
            className={FIELD}
          />
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.machines.aliasHint')}
          </p>
          {hosts.length > 0 && (
            <div className="flex flex-col gap-1">
              <p id={`${id}-hosts`} className="m-0 text-[12px] text-fg-muted">
                {t('settings.machines.sshHosts')}
              </p>
              <ul
                aria-labelledby={`${id}-hosts`}
                className="m-0 flex max-h-28 list-none flex-wrap gap-1.5 overflow-y-auto p-0"
              >
                {hosts.map((h) => (
                  <li key={h}>
                    <Button
                      size="sm"
                      variant={h === alias.trim() ? 'primary' : 'secondary'}
                      aria-pressed={h === alias.trim()}
                      disabled={working}
                      onClick={() => setAlias(h)}
                    >
                      {h}
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="primary"
              disabled={working || alias.trim() === ''}
              onClick={connect}
            >
              {working
                ? t('settings.server.working')
                : t('settings.machines.connect')}
            </Button>
            <Button size="sm" disabled={working} onClick={reset}>
              {t('common.cancel')}
            </Button>
          </div>
        </div>
      )}

      {check && (
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <p className="m-0 text-sm text-fg">
            {t('settings.machines.checked', { alias: check.alias })}
          </p>
          {check.login ? (
            <>
              <p className="m-0 text-[12px] text-fg-muted">
                {check.version
                  ? t('settings.machines.found', { version: check.version })
                  : t('settings.machines.notFound')}
              </p>
              {check.questions.length > 0 && (
                <div className="flex flex-col gap-1">
                  <p className="m-0 text-[12px] text-fg-muted">
                    {t('settings.machines.questions')}
                  </p>
                  <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[12px] text-fg">
                    {check.questions.map((q) => (
                      <li key={`${q.flag}=${q.value}`}>{q.text}</li>
                    ))}
                  </ul>
                </div>
              )}
              <label htmlFor={`${id}-label`} className="text-sm text-fg">
                {t('settings.machines.label')}
              </label>
              <input
                id={`${id}-label`}
                type="text"
                value={label}
                placeholder={check.alias}
                maxLength={MACHINE_LABEL_MAX}
                autoComplete="off"
                disabled={working}
                onChange={(e) => setLabel(e.target.value)}
                className={FIELD}
              />
              <div className="flex flex-wrap gap-2">
                <Button
                  size="sm"
                  variant="primary"
                  disabled={working}
                  onClick={add}
                >
                  {working
                    ? t('settings.server.working')
                    : t('settings.machines.addIt')}
                </Button>
                <Button size="sm" disabled={working} onClick={cancelAdd}>
                  {t('common.cancel')}
                </Button>
              </div>
            </>
          ) : (
            <>
              <p className="m-0 text-sm text-fg">
                {t('settings.machines.noLogin')}
              </p>
              {check.message && (
                <p className="m-0 break-words text-[12px] text-fg-muted">
                  {check.message}
                </p>
              )}
              {userKey === null ? (
                <div>
                  <Button
                    size="sm"
                    disabled={working}
                    onClick={() => showKey(false)}
                  >
                    {t('settings.machines.showKey')}
                  </Button>
                </div>
              ) : userKey.found ? (
                <div className="flex flex-col gap-2">
                  {userKey.created && (
                    <p role="status" className="m-0 text-[12px] text-fg-muted">
                      {t('settings.machines.keyCreated', {
                        path: userKey.path,
                      })}
                    </p>
                  )}
                  <p className="m-0 text-[12px] text-fg-muted">
                    {t('settings.machines.keyIs', {
                      path: userKey.path,
                      fingerprint: userKey.fingerprint,
                    })}
                  </p>
                  <pre className="m-0 max-h-24 overflow-auto rounded-control border border-border bg-bg p-2 font-term text-[11px] break-all whitespace-pre-wrap text-fg select-all">
                    {userKey.key}
                  </pre>
                  <div>
                    <CopyButton
                      text={userKey.key}
                      label={t('settings.machines.copyKey')}
                    />
                  </div>
                  <ol className="m-0 flex list-decimal flex-col gap-1 pl-5 text-[12px] text-fg">
                    <li>{t('settings.machines.step.login')}</li>
                    <li>
                      {command
                        ? t('settings.machines.step.unix')
                        : t('settings.machines.step.unixByHand')}
                      {command && (
                        <code className="mt-1 block break-all text-fg-muted select-all">
                          {command}
                        </code>
                      )}
                    </li>
                    <li>{t('settings.machines.step.windows')}</li>
                    <li>{t('settings.machines.step.again')}</li>
                  </ol>
                </div>
              ) : (
                <div className="flex flex-col gap-2">
                  <p className="m-0 text-[12px] text-fg-muted">
                    {t('settings.machines.noKey')}
                  </p>
                  <div>
                    <Button
                      size="sm"
                      disabled={working}
                      onClick={() => showKey(true)}
                    >
                      {t('settings.machines.makeKey')}
                    </Button>
                  </div>
                </div>
              )}
              <div className="flex flex-wrap gap-2">
                <Button
                  size="sm"
                  variant="primary"
                  disabled={working}
                  onClick={checkAgain}
                >
                  {working
                    ? t('settings.server.working')
                    : t('settings.machines.tryAgain')}
                </Button>
                <Button size="sm" disabled={working} onClick={cancelAdd}>
                  {t('common.cancel')}
                </Button>
              </div>
            </>
          )}
        </div>
      )}

      {noticeView}
    </div>
  )
}
