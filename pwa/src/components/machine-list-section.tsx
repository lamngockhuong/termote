import { useEffect, useRef, useState } from 'react'
import {
  type MachineInfo,
  RequestError,
  retryMachine,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { machinesChanged } from '../utils/desktop-tools'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { knownStatus, STATUS_DOT, STATUS_LABEL } from './sidebar-machines'
import { Button } from './ui/button'

interface Props {
  // The list the sidebar reads, the disabled ones too
  machines: MachineInfo[]
  // A view-only device: no Retry, which the server would refuse
  readOnly: boolean
}

// Settings > Machines in a browser: the machines and their status, and Retry
// for one that failed. Adding, disabling and removing stay with the desktop
// app (machines-section.tsx) and the CLI, which the text names: the server
// lets no browser change which machines it reaches.
export function MachineListSection({ machines, readOnly }: Props) {
  const { t, locale } = useT()
  // The machine being tried again
  const [retrying, setRetrying] = useState('')
  const [notice, setNotice] = useState<{
    tone: 'status' | 'alert'
    text: string
  } | null>(null)
  // A reply after the section closed shows nothing
  const closed = useRef(false)
  useEffect(() => {
    closed.current = false
    return () => {
      closed.current = true
    }
  }, [])

  const retry = async (id: string, name: string) => {
    setRetrying(id)
    setNotice(null)
    let next: typeof notice
    try {
      const reached = await retryMachine(id)
      next =
        reached === 'online'
          ? {
              tone: 'status',
              text: t('settings.machines.retryOnline', { name }),
            }
          : {
              tone: 'alert',
              text: t('settings.machines.retryStill', {
                name,
                status: t(STATUS_LABEL[knownStatus(reached)]),
              }),
            }
    } catch (err) {
      // A view-only refusal already has its own message
      next =
        err instanceof RequestError && err.code === 'view_only'
          ? null
          : {
              tone: 'alert',
              text: t('settings.machines.retryFailed', { name }),
            }
    }
    machinesChanged()
    if (closed.current) return
    setRetrying('')
    setNotice(next)
  }

  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.machines.viewIntro')}
      </p>
      {machines.length === 0 ? (
        <p className="m-0 text-sm text-fg-muted">
          {t('settings.machines.none')}
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {machines.map((m) => {
            const status = knownStatus(m.status)
            const label = visibleUnsafe(m.label)
            const failed =
              status !== 'online' &&
              status !== 'connecting' &&
              status !== 'disabled'
            return (
              <li
                key={m.id}
                className="flex min-w-0 items-center justify-between gap-2"
              >
                <div className="flex min-w-0 flex-col">
                  <span className="flex min-w-0 items-center gap-2 text-sm text-fg">
                    <span
                      aria-hidden="true"
                      className={`size-2 shrink-0 rounded-full ${STATUS_DOT[status]}`}
                    />
                    <span className="truncate">{label}</span>
                    <span className="shrink-0 text-[12px] text-fg-muted">
                      {t(STATUS_LABEL[status])}
                    </span>
                  </span>
                  {(failed || status === 'disabled') && (
                    <span className="break-words pl-4 text-[12px] text-fg-muted">
                      {t(
                        failed
                          ? 'shell.machines.hint'
                          : 'shell.machines.disabledHint',
                      )}
                    </span>
                  )}
                </div>
                {failed && !readOnly && (
                  <Button
                    size="sm"
                    variant="ghost"
                    className="shrink-0"
                    disabled={retrying !== ''}
                    onClick={() => void retry(m.id, label)}
                    aria-label={t('shell.machines.retryNamed', { label })}
                  >
                    {t(
                      retrying === m.id
                        ? 'shell.machines.retrying'
                        : 'shell.machines.retry',
                    )}
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {notice && (
        <p
          role={notice.tone}
          className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
        >
          {notice.text}
        </p>
      )}
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.machines.viewManage')}
        {LANGUAGES[locale].sentenceGap}
        <code className="break-words font-mono text-fg">
          {'termote machine add <alias>'}
        </code>
      </p>
    </div>
  )
}
