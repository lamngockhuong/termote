import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { en } from '../i18n/messages/en'
import { createT } from '../i18n/translate'
import type {
  Read,
  SkillAgent,
  SkillAgentName,
  SkillsState,
} from '../utils/desktop-tools'
import { SkillsSection, skillState } from './skills-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<Read<SkillsState>>>(),
  change:
    vi.fn<
      (
        a: SkillAgentName,
        action: 'install' | 'uninstall',
      ) => Promise<Read<SkillsState>>
    >(),
}))
vi.mock('../utils/desktop-tools', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-tools')>()),
  fetchSkills: () => mock.read(),
  changeSkill: (a: SkillAgentName, action: 'install' | 'uninstall') =>
    mock.change(a, action),
}))

const t = createT(en, en, 'en')

const agent = (o: Partial<SkillAgent> = {}): SkillAgent => ({
  agent: 'claude',
  configured: true,
  installed: false,
  foreign: false,
  version: '',
  current: false,
  plugin: false,
  path: '/home/u/.claude/skills/termote-orchestrator',
  ...o,
})

const state = (...agents: SkillAgent[]): Read<SkillsState> => ({
  kind: 'ok',
  value: { version: '2.40.0', agents },
})

const click = async (name: string) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
}

beforeEach(() => {
  mock.read.mockReset()
  mock.change.mockReset()
})

describe('skillState', () => {
  it('says each state', () => {
    expect(skillState(agent({ foreign: true, installed: true }), t)).toBe(
      en['settings.skills.foreign'],
    )
    expect(
      skillState(
        agent({ installed: true, current: true, version: '2.40.0' }),
        t,
      ),
    ).toBe('Installed · v2.40.0')
    expect(skillState(agent({ installed: true, version: '2.30.0' }), t)).toBe(
      'Installed, an older version · v2.30.0',
    )
    expect(skillState(agent({ installed: true }), t)).toBe(
      'Installed, an older version · v?',
    )
    expect(skillState(agent({ configured: false }), t)).toBe(
      en['settings.skills.notConfigured'],
    )
    expect(skillState(agent(), t)).toBe('Not installed')
  })
})

describe('SkillsSection', () => {
  it('installs, updates and removes per agent', async () => {
    mock.read.mockResolvedValue(
      state(
        agent(),
        agent({ agent: 'codex', installed: true, version: '2.30.0' }),
      ),
    )
    render(<SkillsSection />)
    await screen.findByText('Claude Code')
    mock.change.mockResolvedValueOnce(
      state(
        agent({
          installed: true,
          current: true,
          version: '2.40.0',
          plugin: true,
        }),
        agent({ agent: 'codex', installed: true, version: '2.30.0' }),
      ),
    )
    await click('Install for Claude Code')
    expect(mock.change).toHaveBeenLastCalledWith('claude', 'install')
    expect(screen.getByText('Installed · v2.40.0')).toBeTruthy()
    expect(screen.getByText(en['settings.skills.plugin'])).toBeTruthy()
    // Only the outdated one offers Update
    expect(screen.getAllByRole('button', { name: 'Update' })).toHaveLength(1)
    mock.change.mockResolvedValueOnce(state(agent(), agent({ agent: 'codex' })))
    await click('Update')
    expect(mock.change).toHaveBeenLastCalledWith('codex', 'install')
    mock.change.mockResolvedValueOnce(
      state(
        agent({ installed: true, current: true }),
        agent({ agent: 'codex' }),
      ),
    )
    await click('Install for Claude Code')
    mock.change.mockResolvedValueOnce(state(agent(), agent({ agent: 'codex' })))
    await click('Remove for Claude Code')
    expect(mock.change).toHaveBeenLastCalledWith('claude', 'uninstall')
    expect(screen.getAllByText('Not installed')).toHaveLength(2)
  })

  it('an agent not set up, or a skill it did not write: no install', async () => {
    mock.read.mockResolvedValue(
      state(
        agent({ configured: false }),
        agent({ agent: 'codex', foreign: true }),
      ),
    )
    render(<SkillsSection />)
    await screen.findByText('Claude Code')
    for (const name of ['Install for Claude Code', 'Install for Codex']) {
      expect(
        (screen.getByRole('button', { name }) as HTMLButtonElement).disabled,
      ).toBe(true)
    }
  })

  it('shows a refusal of the read, and of a change', async () => {
    mock.read.mockResolvedValueOnce({
      kind: 'refused',
      code: 'old',
      message: '',
    })
    const { unmount } = render(<SkillsSection />)
    expect((await screen.findByRole('alert')).textContent).toContain(
      'too old to install its skill',
    )
    unmount()
    mock.read.mockResolvedValue(state(agent()))
    render(<SkillsSection />)
    await screen.findByText('Claude Code')
    mock.change.mockResolvedValueOnce({ kind: 'failed', message: 'boom' })
    await click('Install for Claude Code')
    expect(screen.getByRole('alert').textContent).toBe('It did not work: boom')
  })

  it('shows Working while a change runs, and drops replies after it closed', async () => {
    mock.read.mockResolvedValue(
      state(agent(), agent({ agent: 'codex', installed: true, current: true })),
    )
    let done: (r: Read<SkillsState>) => void = () => {}
    mock.change.mockReturnValue(new Promise((r) => (done = r)))
    const { unmount } = render(<SkillsSection />)
    await screen.findByText('Claude Code')
    await click('Install for Claude Code')
    expect(
      screen.getByRole('button', { name: 'Install for Claude Code' })
        .textContent,
    ).toBe('Working…')
    expect(
      (
        screen.getByRole('button', {
          name: 'Remove for Codex',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true)
    unmount()
    await act(async () => done(state()))
    let read: (r: Read<SkillsState>) => void = () => {}
    mock.read.mockReturnValue(new Promise((r) => (read = r)))
    const again = render(<SkillsSection />)
    again.unmount()
    await act(async () => read(state()))
    expect(mock.read).toHaveBeenCalledTimes(2)
  })

  it('shows Working on Remove too', async () => {
    mock.read.mockResolvedValue(
      state(agent({ installed: true, current: true })),
    )
    mock.change.mockReturnValue(new Promise(() => {}))
    render(<SkillsSection />)
    await screen.findByText('Claude Code')
    await click('Remove for Claude Code')
    expect(
      screen.getByRole('button', { name: 'Remove for Claude Code' })
        .textContent,
    ).toBe('Working…')
  })
})
