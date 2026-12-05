import { useCallback, useEffect, useRef, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import {
  changeSkill,
  fetchSkills,
  type SkillAgent,
  type SkillAgentName,
  type SkillsState,
  type ToolError,
} from '../utils/desktop-tools'
import { toolProblem } from './desktop-tool-problem'
import { Button } from './ui/button'

const AGENT_NAME: Record<SkillAgentName, string> = {
  claude: 'Claude Code',
  codex: 'Codex',
}

// What one agent's line says: the skill's state there
export function skillState(a: SkillAgent, t: Translate<MessageKey>): string {
  if (a.foreign) return t('settings.skills.foreign')
  if (a.installed) {
    return a.current
      ? t('settings.skills.installed', { version: a.version })
      : t('settings.skills.outdated', { version: a.version || '?' })
  }
  if (!a.configured) return t('settings.skills.notConfigured')
  return t('settings.skills.notInstalled')
}

// Settings > Skills (the desktop app only): the orchestrator skill Termote
// carries, for Claude Code and Codex on the computer Termote runs on,
// installed or removed with its CLI. It goes only into a directory Termote
// writes; removing it removes nothing else.
export function SkillsSection() {
  const { t } = useT()
  const [state, setState] = useState<SkillsState | null>(null)
  const [error, setError] = useState<ToolError | null>(null)
  const [working, setWorking] = useState<SkillAgentName | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  // A reply after the section closed shows nothing
  const closed = useRef(false)
  useEffect(
    () => () => {
      closed.current = true
    },
    [],
  )

  const load = useCallback(async () => {
    const r = await fetchSkills()
    if (closed.current) return
    if (r.kind === 'ok') {
      setState(r.value)
      setError(null)
    } else {
      setError(r)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const change = async (
    agent: SkillAgentName,
    action: 'install' | 'uninstall',
  ) => {
    setWorking(agent)
    setNotice(null)
    const r = await changeSkill(agent, action)
    if (closed.current) return
    setWorking(null)
    if (r.kind === 'ok') setState(r.value)
    else setNotice(toolProblem(r, t, 'settings.skills.old'))
  }

  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.skills.intro')}
      </p>
      {error && (
        <p role="alert" className="m-0 text-sm text-danger">
          {toolProblem(error, t, 'settings.skills.old')}
        </p>
      )}
      {state && (
        <ul className="m-0 flex list-none flex-col gap-3 p-0">
          {state.agents.map((a) => {
            const name = AGENT_NAME[a.agent]
            const busy = working !== null
            return (
              <li key={a.agent} className="flex flex-col gap-1">
                <div className="flex min-w-0 items-center justify-between gap-2">
                  <span className="min-w-0 text-sm text-fg">
                    {name}
                    <span className="block text-[12px] text-fg-muted">
                      {skillState(a, t)}
                    </span>
                  </span>
                  <span className="flex shrink-0 gap-2">
                    {a.installed ? (
                      <>
                        {!a.current && (
                          <Button
                            size="sm"
                            variant="primary"
                            disabled={busy}
                            onClick={() => change(a.agent, 'install')}
                          >
                            {t('settings.skills.update')}
                          </Button>
                        )}
                        <Button
                          size="sm"
                          disabled={busy}
                          onClick={() => change(a.agent, 'uninstall')}
                          aria-label={t('settings.skills.uninstallFor', {
                            name,
                          })}
                        >
                          {working === a.agent
                            ? t('settings.server.working')
                            : t('settings.skills.uninstall')}
                        </Button>
                      </>
                    ) : (
                      <Button
                        size="sm"
                        variant="primary"
                        disabled={busy || a.foreign || !a.configured}
                        onClick={() => change(a.agent, 'install')}
                        aria-label={t('settings.skills.installFor', { name })}
                      >
                        {working === a.agent
                          ? t('settings.server.working')
                          : t('settings.skills.install')}
                      </Button>
                    )}
                  </span>
                </div>
                {a.plugin && (
                  <p className="m-0 text-[12px] text-fg-muted">
                    {t('settings.skills.plugin')}
                  </p>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {notice && (
        <p role="alert" className="m-0 text-sm text-danger">
          {notice}
        </p>
      )}
    </div>
  )
}
