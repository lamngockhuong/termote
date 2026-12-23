import { useEffect, useRef, useState } from 'react'
import {
  fetchCliStartMode,
  RequestError,
  saveCliStartMode,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import {
  AGENT_MODES,
  type AgentModes,
  agentModeInfo,
} from '../utils/agent-modes'
import { serverErrorText } from '../utils/server-error'
import { CONTROL, SettingsRow } from './settings-row'
import { FOCUS_RING } from './ui/button'

// The modes the server keeps for CLI starts (server/cli_start_mode_store.go,
// cliStartModeChoices): never bypass
const CHOICES = AGENT_MODES.claude.filter((m) =>
  ['default', 'acceptEdits', 'auto'].includes(m.mode),
)

// Settings → Permissions: the mode Claude Code takes when `termote agents
// start` names none, kept by the server of the machine open, for every
// device. A client that may not loosen an agent's permissions (modes 'safe')
// can only turn it back to the mode that asks. Nothing on a server too old
// for it.
export function CliStartModeRow({ modes }: { modes: AgentModes }) {
  const { t } = useT()
  const [mode, setMode] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Saves so far: a read begun before one may hold the mode it replaced
  const saves = useRef(0)

  useEffect(() => {
    let alive = true
    const before = saves.current
    const current = () => alive && before === saves.current
    fetchCliStartMode().then(
      (m) => current() && setMode(m),
      (err) => {
        if (!current() || !(err instanceof RequestError)) return
        // A file the user has to fix is said; an older server has no route
        if (err.code === 'start_mode_unreadable')
          setError(serverErrorText(err, t))
      },
    )
    return () => {
      alive = false
    }
  }, [t])

  const save = async (next: string) => {
    saves.current++
    setBusy(true)
    setError(null)
    try {
      setMode(await saveCliStartMode(next))
    } catch (err) {
      setError(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('errors.unknown'),
      )
    } finally {
      setBusy(false)
    }
  }

  if (mode === null && !error) return null
  return (
    <SettingsRow
      title="settings.cliStartMode"
      desc={t('settings.cliStartModeDesc')}
    >
      <div className="flex flex-col items-end gap-1">
        {mode !== null && (
          <select
            aria-label={t('settings.cliStartMode')}
            value={agentModeInfo('claude', mode).mode}
            disabled={busy}
            onChange={(e) => void save(e.target.value)}
            className={`px-2 ${CONTROL} ${FOCUS_RING}`}
          >
            {CHOICES.map((m) => (
              <option
                key={m.mode}
                value={m.mode}
                disabled={m.loosens && modes !== 'all'}
              >
                {m.loosens ? `⚠ ${t(m.label)}` : t(m.label)}
              </option>
            ))}
          </select>
        )}
        {error && (
          <p role="alert" className="m-0 text-[12px] text-danger">
            {error}
          </p>
        )}
      </div>
    </SettingsRow>
  )
}
