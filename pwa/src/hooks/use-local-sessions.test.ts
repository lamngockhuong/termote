import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import { setFocusWindowForTest } from '../utils/focus-mode'

// vi.mock is hoisted — use vi.hoisted to declare mocks before the factory runs
const {
  mockFetchTabs,
  mockCreateTab,
  mockCloseTab,
  mockClosePane,
  mockSplitPane,
  mockRenamePane,
  mockZoomPane,
  mockSwapPane,
  mockResizePane,
  mockRenameTab,
  mockSelectTab,
  mockCreateGroup,
  mockRenameGroup,
  mockCloseGroup,
  mockCreateWorktree,
  mockOpenWorktree,
  mockRemoveWorktree,
  mockSnapshot,
  mockMoveTab,
  mockMoveGroup,
  mockFetchHealth,
  mockReportLargePacketLoss,
} = vi.hoisted(() => ({
  mockFetchHealth: vi.fn(),
  mockReportLargePacketLoss: vi.fn(),
  // Overrides merged into every snapshot (backend, caps, groups).
  mockSnapshot: { extra: {} as Record<string, unknown> },
  mockFetchTabs: vi.fn(),
  mockCreateTab: vi.fn(),
  mockCloseTab: vi.fn(),
  mockClosePane: vi.fn(),
  mockSplitPane: vi.fn(),
  mockRenamePane: vi.fn(),
  mockZoomPane: vi.fn(),
  mockSwapPane: vi.fn(),
  mockResizePane: vi.fn(),
  mockRenameTab: vi.fn(),
  mockSelectTab: vi.fn(),
  mockCreateGroup: vi.fn(),
  mockRenameGroup: vi.fn(),
  mockCloseGroup: vi.fn(),
  mockCreateWorktree: vi.fn(),
  mockOpenWorktree: vi.fn(),
  mockRemoveWorktree: vi.fn(),
  mockMoveTab: vi.fn(),
  mockMoveGroup: vi.fn(),
}))

vi.mock('./use-mux-api', async (importOriginal) => ({
  RequestError: (await importOriginal<typeof import('./use-mux-api')>())
    .RequestError,
  createWorktree: mockCreateWorktree,
  openWorktree: mockOpenWorktree,
  removeWorktree: mockRemoveWorktree,
  fetchSnapshot: async () => ({
    apiVersion: 1,
    backend: 'tmux',
    caps: { clientSideSelect: false, copyMode: true },
    groups: [{ id: 'main', name: 'main', tabs: await mockFetchTabs() }],
    ...mockSnapshot.extra,
  }),
  createTab: mockCreateTab,
  closeTab: mockCloseTab,
  closePane: mockClosePane,
  splitPane: mockSplitPane,
  renamePane: mockRenamePane,
  zoomPane: mockZoomPane,
  swapPane: mockSwapPane,
  resizePane: mockResizePane,
  renameTab: mockRenameTab,
  selectTab: mockSelectTab,
  createGroup: mockCreateGroup,
  renameGroup: mockRenameGroup,
  closeGroup: mockCloseGroup,
  moveTab: mockMoveTab,
  moveGroup: mockMoveGroup,
  fetchHealth: mockFetchHealth,
}))

vi.mock('../utils/large-packet-loss', async (orig) => ({
  ...(await orig<typeof import('../utils/large-packet-loss')>()),
  reportLargePacketLoss: mockReportLargePacketLoss,
}))

import { loadView } from '../utils/files-persist'
import { onPaneRemap, paneGroupOf, paneKeyOf } from '../utils/pane-remap'

const { mockRenamePersisted } = vi.hoisted(() => ({
  mockRenamePersisted: vi.fn(),
}))
vi.mock('../utils/files-persist', async (orig) => ({
  ...(await orig<typeof import('../utils/files-persist')>()),
  renamePersistedGroup: mockRenamePersisted,
}))

const { mockRenameActivity } = vi.hoisted(() => ({
  mockRenameActivity: vi.fn(),
}))
vi.mock('./use-activity-log', async (orig) => ({
  ...(await orig<typeof import('./use-activity-log')>()),
  renameActivityGroup: mockRenameActivity,
}))

const { mockSetTemplatesServer, mockSetUserTasksServer } = vi.hoisted(() => ({
  mockSetTemplatesServer: vi.fn(),
  mockSetUserTasksServer: vi.fn(),
}))
vi.mock('./use-prompt-templates', async (orig) => ({
  ...(await orig<typeof import('./use-prompt-templates')>()),
  setTemplatesServer: mockSetTemplatesServer,
}))
vi.mock('./use-user-tasks', async (orig) => ({
  ...(await orig<typeof import('./use-user-tasks')>()),
  setUserTasksServer: mockSetUserTasksServer,
}))

import { isDraftDirty, resetFilesStores } from './use-files'
import {
  closeNeighbour,
  nextClockOffset,
  useLocalSessions,
} from './use-local-sessions'
import { RequestError } from './use-mux-api'

const WIN_SHELL = { id: '0', name: 'shell', active: true, panes: [] }
const WIN_VIM = { id: '1', name: 'vim', active: false, panes: [] }

describe('useLocalSessions', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = {}
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    mockCreateTab.mockResolvedValue(true)
    mockCloseTab.mockResolvedValue(true)
    mockRenameTab.mockResolvedValue(true)
    mockSelectTab.mockResolvedValue(true)
  })

  it('loads sessions from tmux API on mount', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.sessions).toHaveLength(1)
    expect(result.current.sessions[0].name).toBe('shell')
    expect(result.current.capsLoaded).toBe(true)
  })

  it("copies each pane agent's since and keeps the server clock offset", async () => {
    vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-10-13T09:00:00Z'))
    mockSnapshot.extra = { serverNow: '2026-10-13T09:00:30.000Z' }
    mockFetchTabs.mockResolvedValue([
      {
        ...WIN_SHELL,
        panes: [
          {
            id: '0',
            active: true,
            agent: {
              name: 'claude',
              status: 'working',
              since: '2026-10-13T08:59:00.000Z',
              sinceFirstSeen: true,
            },
          },
        ],
      },
    ])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.sessions[0].panes?.[0]).toMatchObject({
      agentSince: '2026-10-13T08:59:00.000Z',
      agentSinceFirstSeen: true,
    })
    expect(result.current.clockOffset).toBe(30_000)
    vi.restoreAllMocks()
  })

  it("passes on the proposals, but never a machine's settings", async () => {
    const ref = { id: 'p1', expiresAt: '2026-11-09T12:15:00Z' }
    const setupRef = { id: 's1', expiresAt: '2026-11-09T12:15:00Z' }
    mockSnapshot.extra = {
      settingsProposal: ref,
      worktreeSetupProposal: setupRef,
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.settingsProposal).toEqual(ref)
    expect(result.current.worktreeSetupProposal).toEqual(setupRef)
    const first = result.current.settingsProposal
    const firstSetup = result.current.worktreeSetupProposal
    // The same proposal read again keeps its object
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.settingsProposal).toBe(first)
    expect(result.current.worktreeSetupProposal).toBe(firstSetup)
    setCurrentMachineForTest('0123456789abcdef')
    try {
      await act(async () => {
        await result.current.refreshSessions()
      })
      expect(result.current.settingsProposal).toBeUndefined()
      expect(result.current.worktreeSetupProposal).toBe(firstSetup)
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it("tells this server's untrusted network, never the open machine's", async () => {
    const lanNetwork = { id: 'n1', trust: 'ok', noAuth: false, blocking: false }
    mockSnapshot.extra = { lanNetwork }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.lanNetwork).toEqual(lanNetwork)
    const first = result.current.lanNetwork
    const read = () =>
      act(async () => {
        await result.current.refreshSessions()
      })
    await read()
    expect(result.current.lanNetwork).toBe(first)
    mockSnapshot.extra = { lanNetwork: { ...lanNetwork, blocking: true } }
    await read()
    expect(result.current.lanNetwork?.blocking).toBe(true)
    setCurrentMachineForTest('0123456789abcdef')
    try {
      await read()
      expect(result.current.lanNetwork).toBeUndefined()
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('sets isReady=true after first fetch', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.isReady).toBe(true)
  })

  it('sets isServerReachable=true on success', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.isServerReachable).toBe(true)
  })

  it("maps each pane's process and the tab's processes", async () => {
    mockFetchTabs.mockResolvedValue([
      {
        ...WIN_SHELL,
        panes: [
          { id: '0', active: true, process: { name: 'vim', cwd: '/src' } },
        ],
        // tmux lists every pane of the window here, the split ones too
        processes: [{ name: 'bash' }, { name: 'vim' }, { name: 'bash' }],
      },
      {
        ...WIN_VIM,
        panes: [{ id: '1', active: true, process: { name: 'top' } }],
      },
      { id: '2', name: 'idle', active: false, panes: [{ id: '2' }] },
    ])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const [shell, vim, idle] = result.current.sessions
    expect(shell.panes?.[0].command).toBe('vim')
    expect(shell.commands).toEqual(['bash', 'vim'])
    expect(vim.commands).toEqual(['top'])
    expect(idle.panes?.[0].command).toBeUndefined()
    expect(idle.commands).toBeUndefined()
  })

  it("passes a Herdr tab's layout on, and none when the tab has none", async () => {
    const layout = {
      cols: 120,
      rows: 40,
      zoomed: true,
      zoomedPaneId: '1',
      panes: [
        { id: '0', x: 0, y: 0, cols: 60, rows: 40 },
        { id: '1', x: 60, y: 0, cols: 60, rows: 40 },
      ],
    }
    mockFetchTabs.mockResolvedValue([{ ...WIN_SHELL, layout }, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const [shell, vim] = result.current.sessions
    expect(shell.layout).toEqual(layout)
    expect(vim).not.toHaveProperty('layout')
  })

  it('sets activeSession to the active window', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.name).toBe('shell')
  })

  it('falls back to first session when none is active', async () => {
    mockFetchTabs.mockResolvedValue([
      { id: '0', name: 'vim', active: false, panes: [] },
      { id: '1', name: 'bash', active: false, panes: [] },
    ])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.name).toBe('vim')
  })

  it('creates default window when fetchWindows returns empty', async () => {
    mockFetchTabs.mockResolvedValueOnce([]).mockResolvedValueOnce([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockCreateTab).toHaveBeenCalledWith('shell')
    expect(result.current.sessions[0].name).toBe('shell')
  })

  it('waits without a first tab when the server refuses one (Zellij: no client)', async () => {
    mockFetchTabs.mockResolvedValue([])
    mockCreateTab.mockRejectedValueOnce(
      new RequestError(409, 'no_client', 'open it first'),
    )
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockCreateTab).toHaveBeenCalledWith('shell')
    expect(result.current.isServerReachable).toBe(true)
    expect(result.current.isReady).toBe(true)
  })

  it('treats a first tab failing for another reason as the API being down', async () => {
    mockFetchTabs.mockResolvedValue([])
    mockCreateTab.mockRejectedValueOnce(new Error('network'))
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.isServerReachable).toBe(false)
  })

  it('uses fallback session when API throws on first load', async () => {
    mockFetchTabs.mockRejectedValue(new Error('API down'))
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.isServerReachable).toBe(false)
    expect(result.current.isReady).toBe(true)
    // The fallback has no caps from the server
    expect(result.current.capsLoaded).toBe(false)
    expect(result.current.sessions[0].name).toBe('shell')
    expect(result.current.activeSession.name).toBe('shell')
  })

  it('asks for health when the snapshot times out, and reports lost replies if it answers', async () => {
    mockFetchTabs.mockRejectedValue(
      new DOMException('signal timed out', 'TimeoutError'),
    )
    mockFetchHealth.mockResolvedValue({ apiVersion: 1 })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.isServerReachable).toBe(false)
    expect(mockFetchHealth).toHaveBeenCalledTimes(1)
    expect(mockReportLargePacketLoss).toHaveBeenCalledTimes(1)
  })

  it('reports nothing when health times out too', async () => {
    mockFetchTabs.mockRejectedValue(
      new DOMException('signal timed out', 'TimeoutError'),
    )
    mockFetchHealth.mockRejectedValue(
      new DOMException('signal timed out', 'TimeoutError'),
    )
    renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockFetchHealth).toHaveBeenCalledTimes(1)
    expect(mockReportLargePacketLoss).not.toHaveBeenCalled()
  })

  it('does not ask for health when the snapshot fails outright', async () => {
    mockFetchTabs.mockRejectedValue(new Error('API down'))
    renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockFetchHealth).not.toHaveBeenCalled()
  })

  it('skips a poll while the previous read is still waiting', async () => {
    vi.useFakeTimers()
    try {
      let release: (tabs: unknown[]) => void = () => {}
      mockFetchTabs.mockReturnValueOnce(
        new Promise((resolve) => {
          release = resolve
        }),
      )
      renderHook(() => useLocalSessions(1))
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3000)
      })
      expect(mockFetchTabs).toHaveBeenCalledTimes(1)
      await act(async () => {
        release([WIN_SHELL])
        await vi.advanceTimersByTimeAsync(1000)
      })
      expect(mockFetchTabs).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('does not reset sessions on subsequent API errors after ready', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockRejectedValue(new Error('API down'))
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.sessions).toHaveLength(1)
    expect(result.current.isServerReachable).toBe(false)
  })

  it('returns Loading placeholder when activeSession is null initially', () => {
    mockFetchTabs.mockReturnValue(new Promise(() => {})) // never resolves
    const { result } = renderHook(() => useLocalSessions(1))
    expect(result.current.activeSession.name).toBe('Loading...')
  })

  it('switchSession selects a different session', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.switchSession('1')
    })
    expect(mockSelectTab).toHaveBeenCalledWith('1')
    expect(result.current.activeSession.name).toBe('vim')
  })

  it('switchSession on tmux only selects: the one write a deep link may cause', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.switchSession('1', 'ignored-pane')
    })
    expect(mockSelectTab).toHaveBeenCalledOnce()
    expect(mockSelectTab).toHaveBeenCalledWith('1')
    expect(mockCreateTab).not.toHaveBeenCalled()
    expect(mockCloseTab).not.toHaveBeenCalled()
    expect(mockRenameTab).not.toHaveBeenCalled()
  })

  it('switchSession does nothing when session not found', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.switchSession('999')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
  })

  it('switchSession does nothing when already active', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.switchSession('0')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
  })

  it('addSession creates window and refreshes', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('vim', '🖥️', 'Editor')
    })
    expect(mockCreateTab).toHaveBeenCalledWith('vim', 'main')
    expect(result.current.sessions).toHaveLength(2)
  })

  it('a focus window keeps neither the selection nor metadata', async () => {
    setFocusWindowForTest(true)
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('vim', '🖥️', 'My editor')
    })
    expect(result.current.sessions).toHaveLength(2)
    expect(localStorage.getItem('termote-sessions')).toBeNull()
    expect(localStorage.getItem('termote-selection-tmux')).toBeNull()
  })

  it('addSession stores metadata in localStorage', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('vim', '🖥️', 'My editor')
    })
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:vim']).toEqual({
      icon: '🖥️',
      description: 'My editor',
      picked: true,
    })
  })

  it('addSession numbers a tmux tab asked for without a name', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('', '🧪')
    })
    expect(mockCreateTab).toHaveBeenCalledWith('1', 'main')
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:1'].icon).toBe('🧪')
  })

  it('addSession uses default icon when not specified', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('vim')
    })
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:vim'].icon).toBe('📺')
  })

  it('removeSession kills window and refreshes', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
      .mockResolvedValueOnce([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.removeSession('1')
    })
    expect(mockCloseTab).toHaveBeenCalledWith('1', '1')
    expect(result.current.sessions).toHaveLength(1)
  })

  it('removePane does nothing before the first snapshot', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {
      await result.current.removePane('0')
    })
    expect(mockClosePane).not.toHaveBeenCalled()
  })

  it('removeSession does nothing when only one session', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.removeSession('0')
    })
    expect(mockCloseTab).not.toHaveBeenCalled()
  })

  it('removeSession does nothing when session not found', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.removeSession('999')
    })
    expect(mockCloseTab).not.toHaveBeenCalled()
  })

  it('updateSession updates name and renames tmux window', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.updateSession('0', { name: 'renamed' })
    })
    expect(mockRenameTab).toHaveBeenCalledWith('0', 'renamed', '0')
    expect(result.current.sessions[0].name).toBe('renamed')
  })

  it('updateSession keeps name and metadata when rename is rejected', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.updateSession('0', { icon: '⭐' })
    })
    mockRenameTab.mockResolvedValueOnce(false)
    await act(async () => {
      await result.current.updateSession('0', { name: '-bad' })
    })
    mockRenameTab.mockRejectedValueOnce(new Error('network'))
    await act(async () => {
      await result.current.updateSession('0', { name: 'offline' })
    })
    expect(result.current.sessions[0].name).toBe('shell')
    expect(result.current.sessions[0].icon).toBe('⭐')
  })

  it('updateSession updates icon and description without renaming', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.updateSession('0', {
        icon: '🔥',
        description: 'Hot session',
      })
    })
    expect(mockRenameTab).not.toHaveBeenCalled()
    expect(result.current.sessions[0].icon).toBe('🔥')
    expect(result.current.sessions[0].description).toBe('Hot session')
  })

  it('updateSession does nothing when session not found', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.updateSession('999', { name: 'ghost' })
    })
    expect(mockRenameTab).not.toHaveBeenCalled()
  })

  it('updateSession also updates activeSession when it matches', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.updateSession('0', { icon: '⭐' })
    })
    expect(result.current.activeSession.icon).toBe('⭐')
  })

  it('loads metadata from localStorage for sessions', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        shell: { icon: '🐚', description: 'My shell' },
      }),
    )
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.sessions[0].icon).toBe('🐚')
    expect(result.current.sessions[0].description).toBe('My shell')
  })

  it('counts an icon as picked once chosen, not a default saved before', async () => {
    const shown = async (saved: object) => {
      localStorage.setItem(
        'termote-sessions',
        JSON.stringify({ 'tmux:name:shell': saved }),
      )
      mockFetchTabs.mockResolvedValue([WIN_SHELL])
      const { result, unmount } = renderHook(() => useLocalSessions(1))
      await act(async () => {})
      const { icon, customIcon } = result.current.sessions[0]
      unmount()
      return [icon, customIcon]
    }
    // The form saved 💻 (or 📺) whether or not the user chose it
    expect(await shown({ icon: '💻', description: '' })).toEqual([
      '💻',
      undefined,
    ])
    expect(await shown({ icon: '📺', description: '' })).toEqual([
      '📺',
      undefined,
    ])
    expect(await shown({ icon: '🔨', description: '' })).toEqual(['🔨', true])
    expect(await shown({ icon: '💻', description: '', picked: true })).toEqual([
      '💻',
      true,
    ])
  })

  it('a new tab without an icon keeps none picked; one picked later is', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL])
      .mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('vim')
    })
    const meta = () => JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta()['tmux:name:vim']).toEqual({ icon: '📺', description: '' })
    const vim = () => result.current.sessions.find((s) => s.name === 'vim')!
    expect(vim().customIcon).toBeUndefined()
    // A rename keeps it unpicked
    mockRenameTab.mockResolvedValue(true)
    mockFetchTabs.mockResolvedValue([WIN_SHELL, { ...WIN_VIM, name: 'edit' }])
    await act(async () => {
      await result.current.updateSession(vim().id, { name: 'edit' })
    })
    expect(meta()['tmux:name:edit']).toEqual({ icon: '📺', description: '' })
    const edit = () => result.current.sessions.find((s) => s.name === 'edit')!
    expect(edit().customIcon).toBeUndefined()
    await act(async () => {
      await result.current.updateSession(edit().id, { icon: '📺' })
    })
    expect(meta()['tmux:name:edit']).toEqual({
      icon: '📺',
      description: '',
      picked: true,
    })
    expect(edit().customIcon).toBe(true)
    // Automatic again: no icon picked, the default saved
    await act(async () => {
      await result.current.updateSession(edit().id, { customIcon: false })
    })
    expect(meta()['tmux:name:edit']).toEqual({ icon: '📺', description: '' })
    expect(edit().customIcon).toBe(false)
    expect(edit().icon).toBe('📺')
  })

  it('Automatic drops a picked icon for the default', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({ 'tmux:name:shell': { icon: '🔨', description: 'x' } }),
    )
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.sessions[0].customIcon).toBe(true)
    await act(async () => {
      await result.current.updateSession(result.current.sessions[0].id, {
        customIcon: false,
      })
    })
    expect(JSON.parse(localStorage.getItem('termote-sessions')!)).toEqual({
      'tmux:name:shell': { icon: '📺', description: 'x' },
    })
    expect(result.current.sessions[0]).toMatchObject({
      icon: '📺',
      customIcon: false,
    })
  })

  it('moves 0.x metadata keyed by window name under the tmux prefix', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        shell: { icon: '🐚', description: '' },
        'tmux:name:vim': { icon: '📝', description: '' },
        'herdr:w1:t1': { icon: '🤖', description: '' },
      }),
    )
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(JSON.parse(localStorage.getItem('termote-sessions')!)).toEqual({
      'tmux:name:shell': { icon: '🐚', description: '' },
      'tmux:name:vim': { icon: '📝', description: '' },
      'herdr:w1:t1': { icon: '🤖', description: '' },
    })
    expect(result.current.sessions[0].icon).toBe('🐚')
  })

  it('leaves already migrated metadata untouched', async () => {
    const stored = JSON.stringify({
      'tmux:name:shell': { icon: '🐚', description: '' },
    })
    localStorage.setItem('termote-sessions', stored)
    const setItem = vi.spyOn(Storage.prototype, 'setItem')
    renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(setItem).not.toHaveBeenCalledWith('termote-sessions', stored)
    setItem.mockRestore()
  })

  it('uses default icon when no metadata exists for a window', async () => {
    mockFetchTabs.mockResolvedValue([WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.sessions[0].icon).toBe('📺')
  })

  it('handles corrupt localStorage metadata gracefully', async () => {
    localStorage.setItem('termote-sessions', 'not-json')
    mockFetchTabs.mockResolvedValue([WIN_SHELL])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.sessions[0].name).toBe('shell')
  })

  it('activeSession falls back to null (Loading placeholder) when applyWindows receives empty array', async () => {
    // applyWindows with empty array: mapped=[], active=undefined, mapped[0]=undefined → ?? null → null
    // This hits the `?? null` branch in: active ? ... : (mapped[0] ?? null)
    mockFetchTabs.mockResolvedValueOnce([]).mockResolvedValueOnce([]) // both fetches return empty
    mockCreateTab.mockResolvedValue(true)
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    // activeSession is null internally → returns the Loading placeholder from the return statement
    expect(result.current.activeSession.name).toBe('Loading...')
  })

  it('updateSession updates only the matching session in sessions array (non-active session)', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    // active session is WIN_SHELL (id='0'), update WIN_VIM (id='1') which is NOT active
    await act(async () => {
      await result.current.updateSession('1', { icon: '🎯' })
    })
    const updatedVim = result.current.sessions.find((s) => s.id === '1')
    expect(updatedVim?.icon).toBe('🎯')
    // Active session (shell) should not be updated
    expect(result.current.activeSession.name).toBe('shell')
  })

  it('exposes backend and caps, keeping the object while they are unchanged', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const first = result.current.mux
    expect(first).toEqual({
      backend: 'tmux',
      caps: { clientSideSelect: false, copyMode: true },
    })
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.mux).toBe(first)

    mockSnapshot.extra = {
      backend: 'herdr',
      caps: { clientSideSelect: true, copyMode: false },
    }
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.mux).toEqual({
      backend: 'herdr',
      caps: { clientSideSelect: true, copyMode: false },
    })
  })

  it('a cap the default does not have reaches the state (agentChat on tmux)', async () => {
    mockSnapshot.extra = {
      caps: { clientSideSelect: false, copyMode: true, agentChat: true },
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.mux.caps.agentChat).toBe(true)
  })

  it('names the server and its user tasks cap to the user tasks copy, as the templates', async () => {
    mockSnapshot.extra = {
      instanceId: 'i1',
      caps: {
        clientSideSelect: false,
        copyMode: true,
        templates: true,
        userTasks: true,
      },
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockSetUserTasksServer).toHaveBeenLastCalledWith('i1', true)
    expect(mockSetTemplatesServer).toHaveBeenLastCalledWith('i1', true)
    expect(mockSetTemplatesServer.mock.invocationCallOrder[0]).toBeLessThan(
      mockSetUserTasksServer.mock.invocationCallOrder[0],
    )

    // A server without the cap, or without an instance id
    mockSnapshot.extra = {}
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(mockSetUserTasksServer).toHaveBeenLastCalledWith(null, false)
    expect(mockSetTemplatesServer).toHaveBeenLastCalledWith(null, false)
  })

  it('the active pane carries the agent name', async () => {
    mockSnapshot.extra = {
      groups: [
        {
          id: 'main',
          name: 'main',
          tabs: [
            {
              id: '0',
              name: 'claude',
              active: true,
              panes: [
                {
                  id: '0',
                  active: true,
                  agent: { name: 'claude', status: 'idle' },
                },
              ],
            },
          ],
        },
      ],
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession).toMatchObject({
      hasAgent: true,
      agentName: 'claude',
      agentStatus: 'idle',
    })
  })

  it('treats a snapshot without groups as empty', async () => {
    mockSnapshot.extra = { groups: undefined }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    // No tabs: the hook asks for a first one
    expect(mockCreateTab).toHaveBeenCalledWith('shell')
    expect(result.current.sessions).toEqual([])
  })

  it('streams the active pane of each tab and flags agents', async () => {
    mockSnapshot.extra = {
      backend: 'herdr',
      groups: [
        {
          id: 'w1',
          name: 'w1',
          tabs: [
            {
              id: 'w1:t1',
              name: 'agent',
              active: true,
              panes: [
                { id: 'w1:p1', active: false },
                {
                  id: 'w1:p2',
                  active: true,
                  agent: { name: 'claude', status: 'working' },
                },
              ],
            },
          ],
        },
        {
          id: 'w2',
          name: 'w2',
          tabs: [
            {
              id: 'w2:t1',
              name: 'shell',
              active: false,
              panes: [{ id: 'w2:p1', active: false }],
            },
          ],
        },
      ],
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(
      result.current.sessions.map((s) => [s.id, s.paneId, s.hasAgent]),
    ).toEqual([
      ['w1:t1', 'w1:p2', true],
      ['w2:t1', 'w2:p1', false],
    ])
  })

  it('exposes one group for tmux, tagging every tab with it', async () => {
    mockFetchTabs.mockResolvedValue([WIN_SHELL, WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.groups).toEqual([
      { id: 'main', name: 'main', agentStatus: undefined },
    ])
    expect(result.current.sessions.map((s) => s.groupId)).toEqual([
      'main',
      'main',
    ])
  })

  // tmux streams the whole window: picking a pane gives it tmux's focus,
  // shared by every client, and the pane shown follows that focus.
  const SPLIT = (active: string) => ({
    ...WIN_SHELL,
    key: '@12',
    panes: [
      { id: '%3', active: active === '%3' },
      { id: '%4', active: active === '%4' },
    ],
  })

  it('tmux selectPane focuses the pane on the server and shows it at once', async () => {
    mockFetchTabs.mockResolvedValue([SPLIT('%4')])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.paneId).toBe('%4')
    await act(async () => {
      await result.current.selectPane('%3')
    })
    expect(mockSelectTab).toHaveBeenCalledWith('%3')
    expect(result.current.activeSession.paneId).toBe('%3')
    // Only the session is kept: the pane is tmux's to tell
    expect(JSON.parse(localStorage.getItem('termote-selection-tmux')!)).toEqual(
      { tabId: '0', groupId: 'main' },
    )
    // A refused pick shows the pane until the next snapshot says otherwise
    mockSelectTab.mockRejectedValueOnce(new Error('gone'))
    await act(async () => {
      result.current.selectPane('%4')
    })
    expect(result.current.activeSession.paneId).toBe('%4')
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.paneId).toBe('%4')
    // The pane on screen, or one of another tab, asks for nothing
    mockSelectTab.mockClear()
    await act(async () => {
      await result.current.selectPane('%4')
      await result.current.selectPane('%9')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
  })

  it('tmux switchSession to a pane gives that pane the focus', async () => {
    mockFetchTabs.mockResolvedValue([
      { ...WIN_VIM, active: true },
      { ...SPLIT('%4'), active: false },
    ])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.id).toBe('1')
    // A pane of another tab: its %N is selected, window and focus at once
    await act(async () => {
      await result.current.switchSession('0', '%3')
    })
    expect(mockSelectTab).toHaveBeenLastCalledWith('%3')
    expect(result.current.activeSession.id).toBe('0')
    expect(result.current.activeSession.paneId).toBe('%3')
    // A pane of the tab on screen
    await act(async () => {
      await result.current.switchSession('0', '%4')
    })
    expect(mockSelectTab).toHaveBeenLastCalledWith('%4')
    expect(result.current.activeSession.paneId).toBe('%4')
    // The pane on screen, or one the tab lacks, asks for nothing more
    mockSelectTab.mockClear()
    await act(async () => {
      await result.current.switchSession('0', '%4')
      await result.current.switchSession('0', '%9')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
    // Another tab with an unknown pane: the tab alone
    await act(async () => {
      await result.current.switchSession('1', '%9')
    })
    expect(mockSelectTab).toHaveBeenLastCalledWith('1')
  })

  it('a view-only device cannot open a pane by moving the tmux focus', async () => {
    mockSnapshot.extra = {
      caps: { clientSideSelect: false, copyMode: true, role: 'view' },
    }
    mockFetchTabs.mockResolvedValue([SPLIT('%4')])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    let res: string | undefined
    await act(async () => {
      res = await result.current.switchSession('0', '%3')
    })
    expect(res).toBe('view-only')
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.paneId).toBe('%4')
  })

  it('tmux shows the pane the server reports as focused', async () => {
    mockFetchTabs.mockResolvedValueOnce([SPLIT('%4')])
    mockFetchTabs.mockResolvedValue([SPLIT('%3')])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.paneId).toBe('%4')
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.paneId).toBe('%3')
    expect(result.current.activeSession.panes?.map((p) => p.id)).toEqual([
      '%3',
      '%4',
    ])
  })

  it('a view-only device never moves the tmux focus', async () => {
    mockSnapshot.extra = {
      caps: { clientSideSelect: false, copyMode: true, role: 'view' },
    }
    mockFetchTabs.mockResolvedValue([SPLIT('%4')])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.selectPane('%3')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.paneId).toBe('%4')
  })

  it("keeps what was stored for a tmux tab's one pane, now its active pane", async () => {
    mockSnapshot.extra = { instanceId: 'inst' }
    mockFetchTabs.mockResolvedValue([SPLIT('%4')])
    const view = (pane: string, v: string) =>
      JSON.stringify({
        v: 1,
        pane,
        group: 'main',
        savedAt: Date.now(),
        view: v,
      })
    localStorage.setItem('termote-pane-view:inst:@12', view('@12', 'chat'))
    localStorage.setItem('termote-pane-view:other:@12', view('@12', 'files'))
    sessionStorage.setItem('termote-chat-draft:0', 'unsent')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.paneId).toBe('%4')
    expect(loadView('%4')).toBe('chat')
    expect(localStorage.getItem('termote-pane-view:inst:@12')).toBeNull()
    // Another server's records are not this one's
    expect(localStorage.getItem('termote-pane-view:other:@12')).not.toBeNull()
    expect(sessionStorage.getItem('termote-chat-draft:%4')).toBe('unsent')
    expect(sessionStorage.getItem('termote-chat-draft:0')).toBeNull()
    sessionStorage.clear()
  })

  it('tmux follows the window the server reports as current', async () => {
    mockFetchTabs
      .mockResolvedValueOnce([WIN_SHELL, WIN_VIM])
      .mockResolvedValue([
        { ...WIN_SHELL, active: false },
        { ...WIN_VIM, active: true },
      ])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.id).toBe('0')
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('1')
  })
})

describe('useLocalSessions with several tmux sessions', () => {
  const tab = (id: string, name: string, active: boolean) => ({
    id,
    name,
    active,
    panes: [{ id, active: true }],
  })
  // The default session (id = its name, bare tab ids) and "$3".
  const groups = (mainActive = '0', workActive = '$3:1', withWork = true) => [
    {
      id: 'main',
      name: 'main',
      tabs: [
        tab('0', 'shell', mainActive === '0'),
        tab('1', 'logs', mainActive === '1'),
      ],
    },
    ...(withWork
      ? [
          {
            id: '$3',
            name: 'work',
            tabs: [
              tab('$3:0', 'shell', workActive === '$3:0'),
              tab('$3:1', 'build', workActive === '$3:1'),
            ],
          },
        ]
      : []),
  ]
  const saved = () =>
    JSON.parse(localStorage.getItem('termote-selection-tmux') ?? 'null')

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockFetchTabs.mockResolvedValue([])
    mockSnapshot.extra = { groups: groups() }
    mockSelectTab.mockResolvedValue(true)
    mockCreateTab.mockResolvedValue('$3:2')
    mockRenameTab.mockResolvedValue(true)
    mockCloseTab.mockResolvedValue(true)
  })

  it('without a saved session, shows the default session and keeps it', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.id).toBe('0')
    expect(result.current.groups.map((g) => g.id)).toEqual(['main', '$3'])
    expect(saved()).toEqual({ tabId: '0', groupId: 'main' })
  })

  it("reports each group's current tab, the first where none is", async () => {
    mockSnapshot.extra = {
      groups: groups('1', 'none').map((g) => ({
        ...g,
        tabs: g.tabs.map((t) => ({ ...t, active: t.id === '1' })),
      })),
    }
    const { result } = renderHook(() => useLocalSessions(1))
    expect(result.current.activeTabByGroup.size).toBe(0)
    await act(async () => {})
    expect([...result.current.activeTabByGroup]).toEqual([
      ['main', '1'],
      ['$3', '$3:0'],
    ])
    mockSnapshot.extra = { groups: groups('0', '$3:1') }
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeTabByGroup.get('$3')).toBe('$3:1')
  })

  it('shows the current window of the saved session', async () => {
    localStorage.setItem(
      'termote-selection-tmux',
      JSON.stringify({ tabId: '$3:0', groupId: '$3' }),
    )
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    // The session's current window, not the one saved with it.
    expect(result.current.activeSession.id).toBe('$3:1')
    expect(saved()).toEqual({ tabId: '$3:0', groupId: '$3' })
  })

  it('follows the current window of its session only', async () => {
    localStorage.setItem('termote-selection-tmux', '{"groupId":"$3"}')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    // Another device moves the default session: this one stays on $3.
    mockSnapshot.extra = { groups: groups('1', '$3:0') }
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('$3:0')
  })

  it('a session that is gone gives way to the default one', async () => {
    localStorage.setItem('termote-selection-tmux', '{"groupId":"$3"}')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    mockSnapshot.extra = { groups: groups('1', '', false) }
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('1')
    expect(saved()).toEqual({ tabId: '1', groupId: 'main' })
  })

  it('a session with no current window shows its first one', async () => {
    localStorage.setItem('termote-selection-tmux', '{"groupId":"$3"}')
    mockSnapshot.extra = { groups: groups('0', 'none') }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.id).toBe('$3:0')
  })

  it('falls back to the server pick when no group has a tab', async () => {
    mockSnapshot.extra = { groups: [{ id: 'main', name: 'main', tabs: [] }] }
    mockFetchTabs.mockResolvedValue([])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.name).toBe('Loading...')
  })

  it('switching to another session shows the tab at once and keeps it', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    let release!: (v: unknown[]) => void
    mockFetchTabs.mockReturnValueOnce(
      new Promise((r) => {
        release = r
      }),
    )
    // A poll sent before the pick, answered after it.
    let poll!: Promise<void>
    act(() => {
      poll = result.current.refreshSessions()
    })
    await act(async () => {
      await result.current.switchSession('$3:0')
    })
    expect(mockSelectTab).toHaveBeenCalledWith('$3:0')
    expect(result.current.activeSession.id).toBe('$3:0')
    expect(saved()).toEqual({ tabId: '$3:0', groupId: '$3' })
    await act(async () => {
      release([])
      await poll
    })
    expect(result.current.activeSession.id).toBe('$3:0')
  })

  it('keeps metadata per session, the default one under its old key', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        'tmux:name:shell': { icon: '🏠', description: 'home' },
        'tmux:name:$3\u0000shell': { icon: '🛠', description: 'work' },
      }),
    )
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const icon = (id: string) =>
      result.current.sessions.find((s) => s.id === id)?.icon
    expect(icon('0')).toBe('🏠')
    expect(icon('$3:0')).toBe('🛠')
    expect(icon('$3:1')).toBe('📺')
  })

  it('a new tab of another session keeps its metadata there', async () => {
    localStorage.setItem('termote-selection-tmux', '{"groupId":"$3"}')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.addSession('shell', '🧪', 'tests')
    })
    expect(mockCreateTab).toHaveBeenCalledWith('shell', '$3')
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:$3\u0000shell']).toEqual({
      icon: '🧪',
      description: 'tests',
      picked: true,
    })
    expect(meta['tmux:name:shell']).toBeUndefined()
  })

  it('renaming and closing a tab of another session use its key', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        'tmux:name:$3\u0000build': { icon: '🔨', description: '' },
      }),
    )
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.updateSession('$3:1', { name: 'make' })
    })
    let meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:$3\u0000make']).toEqual({
      icon: '🔨',
      description: '',
    })
    expect(meta['tmux:name:$3\u0000build']).toBeUndefined()
    await act(async () => {
      await result.current.removeSession('$3:1')
    })
    meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:$3\u0000make']).toBeUndefined()
  })
})

describe('useLocalSessions group actions on tmux', () => {
  const tab = (id: string, name: string, active: boolean) => ({
    id,
    name,
    active,
    panes: [{ id, active: true }],
  })
  const main = { id: 'main', name: 'main', tabs: [tab('0', 'shell', true)] }
  const work = { id: '$3', name: 'work', tabs: [tab('$3:0', 'build', true)] }

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockFetchTabs.mockResolvedValue([])
    mockSnapshot.extra = { groups: [main] }
    mockSelectTab.mockResolvedValue(true)
  })

  it('a new session shows its first tab', async () => {
    mockCreateGroup.mockImplementation(async () => {
      mockSnapshot.extra = { groups: [main, work] }
      return '$3'
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      expect(await result.current.createGroup('work', '/srv')).toBe('$3')
    })
    expect(mockCreateGroup).toHaveBeenCalledWith('work', '/srv')
    expect(result.current.activeSession.id).toBe('$3:0')
  })

  it('a create the dialog gave up on shows nothing new', async () => {
    mockCreateGroup.mockImplementation(async () => {
      mockSnapshot.extra = { groups: [main, work] }
      return '$3'
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.createGroup('work', '', () => false)
    })
    expect(result.current.groups.map((g) => g.id)).toEqual(['main', '$3'])
    expect(result.current.activeSession.id).toBe('0')
  })

  it('a refused create reaches the caller and changes nothing', async () => {
    mockCreateGroup.mockRejectedValue(new Error('exists'))
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await expect(result.current.createGroup('main')).rejects.toThrow('exists')
    expect(result.current.activeSession.id).toBe('0')
  })

  it('renames a session and reads the list again', async () => {
    mockSnapshot.extra = { groups: [main, work] }
    mockRenameGroup.mockImplementation(async () => {
      mockSnapshot.extra = { groups: [main, { ...work, name: 'web' }] }
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.renameGroup('$3', 'web')
    })
    expect(mockRenameGroup).toHaveBeenCalledWith('$3', 'web')
    expect(result.current.groups[1].name).toBe('web')
  })

  it('closing the session on screen shows the default one and drops its metadata', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        'tmux:name:$3\u0000build': { icon: '🔨', description: '' },
        'tmux:name:shell': { icon: '🏠', description: '' },
      }),
    )
    localStorage.setItem('termote-selection-tmux', '{"groupId":"$3"}')
    mockSnapshot.extra = { groups: [main, work] }
    mockCloseGroup.mockImplementation(async () => {
      mockSnapshot.extra = { groups: [main] }
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.id).toBe('$3:0')
    await act(async () => {
      await result.current.closeGroup('$3')
    })
    expect(result.current.activeSession.id).toBe('0')
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta['tmux:name:$3\u0000build']).toBeUndefined()
    expect(meta['tmux:name:shell']).toBeDefined()
  })

  // herdr-core's other terminals: named here, their tabs flagged, closed tab
  // by tab (only those shown), and a new tab from there goes to a workspace
  const other = {
    id: '~other',
    name: 'Other terminals',
    other: true,
    tabs: [
      { ...tab('to-t5', 't5', true), key: 'to-t5', unlabeled: true },
      { ...tab('to-t6', 't6', false), key: 'to-t6', unlabeled: true },
    ],
  }

  it("herdr-core's other terminals", async () => {
    mockSnapshot.extra = { groups: [main, other] }
    mockCloseTab.mockImplementation(async (id: string) => {
      if (id === 'to-t6') throw new Error('gone')
      return true
    })
    mockCreateTab.mockResolvedValue('1')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const g = result.current.groups[1]
    expect(g).toMatchObject({
      id: '~other',
      name: 'Other terminals',
      other: true,
    })
    expect(
      result.current.sessions.find((s) => s.id === 'to-t5')?.unlabeled,
    ).toBe(true)
    expect(
      result.current.sessions.find((s) => s.id === '0')?.unlabeled,
    ).toBeUndefined()

    await act(async () => {
      await result.current.switchSession('to-t5')
    })
    await act(async () => {
      await result.current.addSession('')
    })
    expect(mockCreateTab).toHaveBeenLastCalledWith(expect.anything(), 'main')

    let failed: unknown
    await act(async () => {
      await result.current.closeGroup('~other').catch((err) => {
        failed = err
      })
    })
    expect(mockCloseGroup).not.toHaveBeenCalled()
    expect(mockCloseTab.mock.calls.map((c) => c.slice(0, 2))).toEqual([
      ['to-t5', 'to-t5'],
      ['to-t6', 'to-t6'],
    ])
    expect(failed).toBeInstanceOf(Error)

    // Every tab closes: nothing to report
    mockCloseTab.mockResolvedValue(true)
    await act(async () => {
      await expect(result.current.closeGroup('~other')).resolves.toBeUndefined()
    })
  })
})

describe('useLocalSessions — worktrees', () => {
  const tab = (id: string) => ({
    id,
    name: 'shell',
    active: true,
    panes: [{ id, active: true }],
  })
  const repo = {
    id: 'w1',
    name: 'repo',
    tabs: [tab('w1:t1')],
    worktree: { linked: false, branch: 'main' },
  }
  const wt = {
    id: 'w2',
    name: 'feat',
    tabs: [tab('w2:t1')],
    worktree: { linked: true, branch: 'feat/x' },
  }

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockFetchTabs.mockResolvedValue([])
    mockSnapshot.extra = { backend: 'herdr', groups: [repo] }
    mockSelectTab.mockResolvedValue(true)
  })

  it("carries each group's worktree and branch", async () => {
    mockSnapshot.extra = {
      backend: 'herdr',
      groups: [repo, wt, { ...wt, id: 'w3', worktree: undefined }],
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.groups.map((g) => g.worktree)).toEqual([
      { linked: false, branch: 'main' },
      { linked: true, branch: 'feat/x' },
      undefined,
    ])
  })

  it('a new worktree shows its workspace, and answers its setup run', async () => {
    const setup = {
      runId: 'r1',
      state: 'running',
      hasCommands: true,
      warnings: 0,
    }
    mockCreateWorktree.mockImplementation(async () => {
      mockSnapshot.extra = { backend: 'herdr', groups: [repo, wt] }
      return { id: 'w2', setup }
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const w = { groupId: 'w1', branch: 'feat/x', base: '', label: '' }
    let made: unknown
    await act(async () => {
      made = await result.current.createWorktree(w)
    })
    expect(mockCreateWorktree).toHaveBeenCalledWith(w)
    expect(made).toEqual({ id: 'w2', setup })
    expect(result.current.activeSession.id).toBe('w2:t1')
  })

  it('an open the dialog gave up on shows nothing new', async () => {
    mockOpenWorktree.mockImplementation(async () => {
      mockSnapshot.extra = { backend: 'herdr', groups: [repo, wt] }
      return 'w2'
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.openWorktree('w1', 'feat/x', () => false)
    })
    expect(mockOpenWorktree).toHaveBeenCalledWith('w1', 'feat/x')
    expect(result.current.groups.map((g) => g.id)).toEqual(['w1', 'w2'])
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('opens with the dialog open by default, and shows an open group', async () => {
    mockOpenWorktree.mockImplementation(async () => {
      mockSnapshot.extra = { backend: 'herdr', groups: [repo, wt] }
      return 'w2'
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      expect(await result.current.openWorktree('w1', 'feat/x')).toBe('w2')
    })
    expect(result.current.activeSession.id).toBe('w2:t1')
    await act(async () => {
      await result.current.showGroup('w1')
    })
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('removes a worktree workspace and reads the list again', async () => {
    mockSnapshot.extra = { backend: 'herdr', groups: [repo, wt] }
    const teardown = { runId: 't1', state: 'failed', exit: 1 }
    mockRemoveWorktree.mockImplementation(async () => {
      mockSnapshot.extra = { backend: 'herdr', groups: [repo] }
      return { teardown }
    })
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const w = { force: true, path: '/wt/feat-x', branch: 'feat/x' }
    let ran: unknown
    await act(async () => {
      ran = await result.current.removeWorktree('w2', w, 60_000)
    })
    expect(mockRemoveWorktree).toHaveBeenCalledWith('w2', w, 60_000)
    expect(ran).toEqual(teardown)
    expect(result.current.groups.map((g) => g.id)).toEqual(['w1'])
  })

  it('keeps the group a closed worktree was removed through', async () => {
    mockSnapshot.extra = { backend: 'herdr', groups: [repo] }
    mockRemoveWorktree.mockResolvedValue({})
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const w = { force: false, path: '/wt/old', branch: 'old', closed: true }
    // Dropped before the next snapshot, it would be missing from it here
    let during: string[] = []
    mockFetchTabs.mockImplementationOnce(async () => {
      during = result.current.groups.map((g) => g.id)
      return []
    })
    await act(async () => {
      await result.current.removeWorktree('w1', w)
    })
    expect(mockRemoveWorktree).toHaveBeenCalledWith('w1', w, 0)
    expect(during).toEqual(['w1'])
    expect(result.current.groups.map((g) => g.id)).toEqual(['w1'])
  })

  it('a refusal other than unknown reaches the caller without a read', async () => {
    const { RequestError } = await import('./use-mux-api')
    mockCreateWorktree.mockRejectedValue(new RequestError(409, 'dirty', 'x'))
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    mockFetchTabs.mockClear()
    await expect(
      result.current.createWorktree({
        groupId: 'w1',
        branch: 'a',
        base: '',
        label: '',
      }),
    ).rejects.toMatchObject({ code: 'dirty' })
    mockCreateWorktree.mockRejectedValue(new Error('lost'))
    await expect(
      result.current.createWorktree({
        groupId: 'w1',
        branch: 'a',
        base: '',
        label: '',
      }),
    ).rejects.toThrow('lost')
    expect(mockFetchTabs).not.toHaveBeenCalled()
  })

  it('reads the list again after an unknown, and still reports it', async () => {
    const { RequestError } = await import('./use-mux-api')
    mockRemoveWorktree.mockImplementation(async () => {
      mockSnapshot.extra = { backend: 'herdr', groups: [repo] }
      throw new RequestError(504, 'unknown', 'late')
    })
    mockSnapshot.extra = { backend: 'herdr', groups: [repo, wt] }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    const w = { force: false, path: '/wt/feat-x', branch: 'feat/x' }
    await act(async () => {
      await expect(result.current.removeWorktree('w2', w)).rejects.toThrow(
        'late',
      )
    })
    expect(mockRemoveWorktree).toHaveBeenCalledWith('w2', w, 0)
    expect(result.current.groups.map((g) => g.id)).toEqual(['w1'])
  })
})

describe('useLocalSessions with herdr', () => {
  const pane = (
    id: string,
    active: boolean,
    agent?: { name: string; status: string },
    title?: string,
  ) => ({ id, active, agent, title })

  // Two workspaces; the desktop is on w1:t1 and w2:t1.
  const herdr = (w1Active = 'w1:t1') => ({
    backend: 'herdr',
    caps: { clientSideSelect: true, copyMode: false },
    groups: [
      {
        id: 'w1',
        name: 'api',
        tabs: [
          {
            id: 'w1:t1',
            name: 'agents',
            active: w1Active === 'w1:t1',
            panes: [
              pane('w1:p1', true, { name: 'claude', status: 'working' }),
              pane('w1:p2', false, { name: 'codex', status: 'blocked' }),
              pane('w1:p3', false, undefined, 'logs'),
              pane('w1:p4', false),
            ],
          },
          {
            id: 'w1:t2',
            name: 'shell',
            active: w1Active === 'w1:t2',
            panes: [pane('w1:p5', true, { name: 'pi', status: 'weird' })],
          },
        ],
      },
      {
        id: 'w2',
        name: 'web',
        tabs: [
          {
            id: 'w2:t1',
            name: 'dev',
            active: true,
            panes: [pane('w2:p1', true, { name: 'claude', status: 'done' })],
          },
        ],
      },
    ],
  })

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = herdr()
    mockCreateTab.mockResolvedValue('w2:t9')
    mockCloseTab.mockResolvedValue(true)
    mockRenameTab.mockResolvedValue(true)
  })

  const render = async () => {
    const hook = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    return hook
  }

  it('builds groups with the heaviest agent status of their panes', async () => {
    const { result } = await render()
    expect(result.current.groups).toEqual([
      { id: 'w1', name: 'api', agentStatus: 'blocked' },
      { id: 'w2', name: 'web', agentStatus: 'done' },
    ])
    expect(
      result.current.sessions.map((s) => [s.id, s.groupId, s.agentStatus]),
    ).toEqual([
      ['w1:t1', 'w1', 'blocked'],
      ['w1:t2', 'w1', undefined],
      ['w2:t1', 'w2', 'done'],
    ])
  })

  it('labels panes by agent, then title, then position, and carries the title', async () => {
    const { result } = await render()
    expect(result.current.sessions[0].panes).toEqual([
      {
        id: 'w1:p1',
        label: 'claude',
        hasAgent: true,
        agentName: 'claude',
        agentStatus: 'working',
      },
      {
        id: 'w1:p2',
        label: 'codex',
        hasAgent: true,
        agentName: 'codex',
        agentStatus: 'blocked',
      },
      {
        id: 'w1:p3',
        label: 'logs',
        title: 'logs',
        hasAgent: false,
        agentStatus: undefined,
      },
      { id: 'w1:p4', label: 'Pane 4', hasAgent: false, agentStatus: undefined },
    ])
  })

  it('labels a named pane by its name first, and carries metadata', async () => {
    const snap = herdr()
    const meta = [{ key: 'env', value: '<b>dev</b>' }]
    const tabs = snap.groups[0].tabs
    Object.assign(tabs[0].panes[0], { name: 'api', meta })
    // An empty name and no metadata fall back to the agent, as before
    Object.assign(tabs[0].panes[1], { name: '', meta: [] })
    Object.assign(snap.groups[0], { meta })
    mockSnapshot.extra = snap
    const { result } = await render()
    const [p1, p2] = result.current.sessions[0].panes ?? []
    expect(p1).toMatchObject({
      label: 'api',
      name: 'api',
      meta,
      agentName: 'claude',
    })
    expect(p2).toEqual({
      id: 'w1:p2',
      label: 'codex',
      hasAgent: true,
      agentName: 'codex',
      agentStatus: 'blocked',
    })
    expect(result.current.groups[0].meta).toEqual(meta)
    expect(result.current.groups[1]).not.toHaveProperty('meta')
  })

  it('names a pane, then reads the list again, a refusal reaching the caller', async () => {
    const { result } = await render()
    mockRenamePane.mockResolvedValueOnce(undefined)
    const fetches = mockFetchTabs.mock.calls.length
    await act(async () => {
      await result.current.renamePane('w1:p2', 'tests')
    })
    expect(mockRenamePane).toHaveBeenCalledWith('w1:p2', 'tests')
    mockRenamePane.mockRejectedValueOnce(
      new RequestError(404, 'unknown_pane', 'gone'),
    )
    let caught: unknown
    await act(async () => {
      await result.current.renamePane('w1:p9', '').catch((e) => {
        caught = e
      })
    })
    expect((caught as RequestError).code).toBe('unknown_pane')
    expect(mockFetchTabs.mock.calls.length).toBeGreaterThan(fetches)
  })

  it('switching tab stays on this device and is not undone by the poll', async () => {
    const { result } = await render()
    expect(result.current.activeSession.id).toBe('w1:t1')
    await act(async () => {
      await result.current.switchSession('w2:t1')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.paneId).toBe('w2:p1')
    // The desktop moves to w1:t2; this device keeps its own tab
    mockSnapshot.extra = herdr('w1:t2')
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('w2:t1')
  })

  it('switchSession opens a given pane of another tab', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('w1:t2', 'w1:p5')
    })
    expect(result.current.activeSession.id).toBe('w1:t2')
    expect(result.current.activeSession.paneId).toBe('w1:p5')
  })

  it('switchSession opens a given pane of the tab on screen', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('w1:t1', 'w1:p3')
    })
    expect(result.current.activeSession.paneId).toBe('w1:p3')
  })

  it('switchSession keeps the pane on screen when the tab is picked again', async () => {
    const { result } = await render()
    act(() => result.current.selectPane('w1:p3'))
    await act(async () => {
      await result.current.switchSession('w1:t1')
    })
    await act(async () => {
      await result.current.switchSession('w1:t1', 'w1:gone')
    })
    expect(result.current.activeSession.paneId).toBe('w1:p3')
  })

  it('switchSession falls back to the tab pane for an unknown pane', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('w2:t1', 'w1:p2')
    })
    expect(result.current.activeSession.paneId).toBe('w2:p1')
  })

  it('selectPane streams another pane of the tab and keeps it on poll', async () => {
    const { result } = await render()
    act(() => result.current.selectPane('w1:p3'))
    expect(result.current.activeSession.paneId).toBe('w1:p3')
    expect(result.current.activeSession.hasAgent).toBe(false)
    act(() => result.current.selectPane('w1:p2'))
    expect(result.current.activeSession.hasAgent).toBe(true)
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.paneId).toBe('w1:p2')
  })

  it('removePane closes a pane of the tab and falls back to the tab pane', async () => {
    mockClosePane.mockResolvedValue(true)
    const { result } = await render()
    act(() => result.current.selectPane('w1:p3'))
    // The server no longer lists the closed pane
    const snap = herdr()
    snap.groups[0].tabs[0].panes.splice(2, 1)
    mockSnapshot.extra = snap
    await act(async () => {
      await result.current.removePane('w1:p3')
    })
    expect(mockClosePane).toHaveBeenCalledWith('w1:p3')
    expect(result.current.activeSession.paneId).toBe('w1:p1')
    expect(result.current.activeSession.panes).toHaveLength(3)
  })

  it('removePane ignores a pane outside the tab or its last pane', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.removePane('w2:p1')
    })
    await act(async () => {
      await result.current.switchSession('w1:t2')
    })
    await act(async () => {
      await result.current.removePane('w1:p5')
    })
    expect(mockClosePane).not.toHaveBeenCalled()
  })

  it('selectPane ignores a pane outside the tab', async () => {
    const { result } = await render()
    act(() => result.current.selectPane('w2:p1'))
    expect(result.current.activeSession.paneId).toBe('w1:p1')
  })

  it('restores the pick from localStorage on next load', async () => {
    localStorage.setItem(
      'termote-selection-herdr',
      JSON.stringify({ tabId: 'w1:t1', paneId: 'w1:p4' }),
    )
    const { result } = await render()
    expect(result.current.activeSession.paneId).toBe('w1:p4')
  })

  it('keeps the pick of each machine apart', async () => {
    localStorage.setItem(
      'termote-selection-herdr',
      JSON.stringify({ tabId: 'w1:t1', paneId: 'w1:p4' }),
    )
    localStorage.setItem(
      'termote-selection-0123456789abcdef-herdr',
      JSON.stringify({ tabId: 'w1:t2' }),
    )
    setCurrentMachineForTest('0123456789abcdef')
    try {
      const { result } = await render()
      expect(result.current.activeSession.id).toBe('w1:t2')
      await act(async () => {
        await result.current.switchSession('w2:t1')
      })
      expect(
        JSON.parse(
          localStorage.getItem('termote-selection-0123456789abcdef-herdr')!,
        ).tabId,
      ).toBe('w2:t1')
      // This server's pick is left as it was
      expect(
        JSON.parse(localStorage.getItem('termote-selection-herdr')!),
      ).toEqual({ tabId: 'w1:t1', paneId: 'w1:p4' })
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('falls back to the tab active pane when the saved pane is gone', async () => {
    localStorage.setItem(
      'termote-selection-herdr',
      JSON.stringify({ tabId: 'w1:t1', paneId: 'w1:gone' }),
    )
    const { result } = await render()
    expect(result.current.activeSession.paneId).toBe('w1:p1')
  })

  it('falls back to the server tab when the saved tab is gone', async () => {
    localStorage.setItem(
      'termote-selection-herdr',
      JSON.stringify({ tabId: 'w9:t1' }),
    )
    const { result } = await render()
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('ignores a corrupt saved pick', async () => {
    localStorage.setItem('termote-selection-herdr', 'not-json')
    const { result } = await render()
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('addSession creates the tab in the current group and shows it', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('w2:t1')
    })
    const withNew = herdr()
    withNew.groups[1].tabs.push({
      id: 'w2:t9',
      name: 'new',
      active: false,
      panes: [pane('w2:p9', true)],
    })
    mockSnapshot.extra = withNew
    let made: boolean | undefined
    await act(async () => {
      made = await result.current.addSession('new', '🚀', 'Fresh')
    })
    expect(made).toBe(true)
    expect(mockCreateTab).toHaveBeenCalledWith('new', 'w2')
    expect(result.current.activeSession.id).toBe('w2:t9')
    expect(result.current.activeSession.icon).toBe('🚀')
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta).toEqual({
      'herdr:w2:t9': { icon: '🚀', description: 'Fresh', picked: true },
    })
  })

  it('addSession leaves an unnamed tab to Herdr, numbering one in a tab group', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.addSession('')
    })
    expect(mockCreateTab).toHaveBeenLastCalledWith('', 'w1')
    await act(async () => {
      await result.current.addSession('review/')
    })
    expect(mockCreateTab).toHaveBeenLastCalledWith('review/1', 'w1')
  })

  it('addSession keeps the current tab when the server refuses', async () => {
    mockCreateTab.mockResolvedValue(null)
    const { result } = await render()
    let made: boolean | undefined
    await act(async () => {
      made = await result.current.addSession('bad name')
    })
    expect(made).toBe(false)
    expect(result.current.activeSession.id).toBe('w1:t1')
    expect(localStorage.getItem('termote-sessions')).toBeNull()
  })

  it('addSession survives a failed request', async () => {
    mockCreateTab.mockRejectedValue(new Error('down'))
    const { result } = await render()
    let made: boolean | undefined
    await act(async () => {
      made = await result.current.addSession('new')
    })
    expect(made).toBe(false)
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('renaming keeps metadata keyed by tab id', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.updateSession('w1:t2', { icon: '⭐' })
    })
    await act(async () => {
      await result.current.updateSession('w1:t2', { name: 'renamed' })
    })
    expect(mockRenameTab).toHaveBeenCalledWith('w1:t2', 'renamed', 'w1:t2')
    const meta = JSON.parse(localStorage.getItem('termote-sessions')!)
    expect(meta).toEqual({
      'herdr:w1:t2': { icon: '⭐', description: '', picked: true },
    })
  })

  it('removeSession drops metadata keyed by tab id', async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({ 'herdr:w1:t2': { icon: '⭐', description: '' } }),
    )
    const { result } = await render()
    await act(async () => {
      await result.current.removeSession('w1:t2')
    })
    expect(mockCloseTab).toHaveBeenCalledWith('w1:t2', 'w1:t2')
    expect(JSON.parse(localStorage.getItem('termote-sessions')!)).toEqual({})
  })

  const saved = () =>
    JSON.parse(localStorage.getItem('termote-selection-herdr') || 'null')

  // herdr() with an extra tab w2:t9 in the web workspace
  const withNewTab = () => {
    const snap = herdr()
    snap.groups[1].tabs.push({
      id: 'w2:t9',
      name: 'new',
      active: false,
      panes: [pane('w2:p9', true)],
    })
    return snap
  }

  it('without a saved pick, keeps the first tab shown when the desktop moves', async () => {
    const { result } = await render()
    expect(saved()).toEqual({ tabId: 'w1:t1', groupId: 'w1', paneId: 'w1:p1' })
    // Desktop switches tab and focuses another pane in the shown tab
    const moved = herdr('w1:t2')
    moved.groups[0].tabs[0].panes[0].active = false
    moved.groups[0].tabs[0].panes[1].active = true
    mockSnapshot.extra = moved
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('w1:t1')
    expect(result.current.activeSession.paneId).toBe('w1:p1')
  })

  it('a closed tab gives way to another tab of the same group', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('w2:t1')
    })
    mockSnapshot.extra = withNewTab()
    await act(async () => {
      await result.current.refreshSessions()
    })
    await act(async () => {
      await result.current.switchSession('w2:t9')
    })
    // w2:t9 is closed; the server's first active tab is in w1
    mockSnapshot.extra = herdr()
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('w2:t1')
    expect(saved().tabId).toBe('w2:t1')
  })

  it('a tab gone with its whole group falls back to the server pick', async () => {
    localStorage.setItem(
      'termote-selection-herdr',
      JSON.stringify({ tabId: 'w9:t1', groupId: 'w9' }),
    )
    const { result } = await render()
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('shows nothing when herdr has no tab at all', async () => {
    mockSnapshot.extra = {
      ...herdr(),
      groups: [{ id: 'w1', name: 'api', tabs: [] }],
    }
    const { result } = await render()
    expect(result.current.activeSession.name).toBe('Loading...')
  })

  it('a poll sent before a new tab was picked does not undo the pick', async () => {
    const { result } = await render()
    // A poll is in flight with a snapshot taken before the tab existed
    let release = () => {}
    mockFetchTabs.mockImplementationOnce(
      () =>
        new Promise((r) => {
          release = () => r([])
        }),
    )
    let poll: Promise<void> = Promise.resolve()
    act(() => {
      poll = result.current.refreshSessions()
    })
    mockSnapshot.extra = withNewTab()
    await act(async () => {
      await result.current.addSession('new')
    })
    expect(result.current.activeSession.id).toBe('w2:t9')
    mockSnapshot.extra = herdr()
    await act(async () => {
      release()
      await poll
    })
    expect(result.current.activeSession.id).toBe('w2:t9')
    expect(saved().tabId).toBe('w2:t9')
  })

  it('a new tab remembers the pane it first shows', async () => {
    const { result } = await render()
    mockSnapshot.extra = withNewTab()
    await act(async () => {
      await result.current.addSession('new')
    })
    // The stored group follows where the tab really is
    expect(saved()).toEqual({ tabId: 'w2:t9', groupId: 'w2', paneId: 'w2:p9' })
  })
})

describe('useLocalSessions group create on herdr', () => {
  const ws = (id: string, tab: string) => ({
    id,
    name: id,
    tabs: [
      {
        id: tab,
        name: 'shell',
        active: true,
        panes: [{ id: `${tab}:p`, active: true }],
      },
    ],
  })
  const caps = { clientSideSelect: true, copyMode: false }

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = { backend: 'herdr', caps, groups: [ws('w1', 'w1:t1')] }
  })

  it('keeps the pick until the new workspace is reported, then shows it', async () => {
    mockCreateGroup.mockResolvedValue('w9')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.createGroup('api')
    })
    // Not reported yet: nothing moves.
    expect(result.current.activeSession.id).toBe('w1:t1')
    mockSnapshot.extra = {
      backend: 'herdr',
      caps,
      groups: [ws('w1', 'w1:t1'), ws('w9', 'w9:t1')],
    }
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('w9:t1')
  })

  it('stops waiting for a workspace that never shows', async () => {
    mockCreateGroup.mockResolvedValue('w9')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.createGroup('api')
    })
    for (let i = 0; i < 3; i++) {
      await act(async () => {
        await result.current.refreshSessions()
      })
    }
    expect(result.current.activeSession.id).toBe('w1:t1')
    expect(
      JSON.parse(localStorage.getItem('termote-selection-herdr')!).groupId,
    ).toBe('w1')
  })
})

describe('useLocalSessions — keys and moves', () => {
  const win = (id: string, key: string, name = key, active = false) => ({
    id,
    key,
    name,
    active,
    panes: [{ id, active: true }],
  })

  beforeEach(() => {
    localStorage.clear()
    sessionStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = {}
    mockCloseTab.mockResolvedValue(true)
    mockMoveTab.mockResolvedValue('1')
    mockMoveGroup.mockResolvedValue(undefined)
  })

  it('a tab carries its key, its id without one', async () => {
    mockFetchTabs.mockResolvedValue([win('1', '@a'), WIN_VIM])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    expect(result.current.sessions.map((s) => s.key)).toEqual(['@a', '1'])
  })

  it('state follows a tab whose id a move shifted', async () => {
    const shifts: unknown[] = []
    const off = onPaneRemap((s) => shifts.push(s))
    mockSnapshot.extra = {
      caps: { clientSideSelect: true, copyMode: false },
    }
    mockFetchTabs.mockResolvedValue([win('1', '@a', 'a', true), win('2', '@b')])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    await act(async () => {
      await result.current.switchSession('2')
    })
    sessionStorage.setItem('termote-chat-draft:2', 'hello b')
    sessionStorage.setItem('termote-chat-draft:1', 'hello a')
    // b moved to the top: b is 1 now, a is 2
    mockFetchTabs.mockResolvedValue([win('1', '@b'), win('2', '@a', 'a', true)])
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(shifts).toHaveLength(1)
    expect(result.current.activeSession.name).toBe('@b')
    expect(result.current.activeSession.id).toBe('1')
    expect(sessionStorage.getItem('termote-chat-draft:1')).toBe('hello b')
    expect(sessionStorage.getItem('termote-chat-draft:2')).toBe('hello a')
    // Nothing shifted: nothing told
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(shifts).toHaveLength(1)
    off()
  })

  it('a reply older than the one applied is dropped', async () => {
    mockFetchTabs.mockResolvedValue([win('1', '@a')])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    let late: (v: unknown) => void = () => {}
    mockFetchTabs.mockImplementationOnce(() => new Promise((r) => (late = r)))
    let first: Promise<void> = Promise.resolve()
    act(() => {
      first = result.current.refreshSessions()
    })
    mockFetchTabs.mockResolvedValueOnce([win('1', '@a', 'new')])
    await act(async () => {
      await result.current.refreshSessions()
    })
    await act(async () => {
      late([win('1', '@a', 'old')])
      await first
    })
    expect(result.current.sessions[0].name).toBe('new')
  })

  describe('refreshAfterOutage', () => {
    // A read left waiting, ended by the returned function
    function holdRead() {
      let fail: (err: Error) => void = () => {}
      mockFetchTabs.mockImplementationOnce(
        () => new Promise((_, reject) => (fail = reject)),
      )
      return () => fail(new Error('gone'))
    }

    it('reads nothing more when the last read worked', async () => {
      const { result } = renderHook(() => useLocalSessions(1000))
      await act(async () => {})
      const reads = mockFetchTabs.mock.calls.length
      await act(() => result.current.refreshAfterOutage())
      expect(mockFetchTabs).toHaveBeenCalledTimes(reads)
    })

    it('reads once after a failed read, also when that fails too', async () => {
      const { result } = renderHook(() => useLocalSessions(1000))
      await act(async () => {})
      mockFetchTabs.mockRejectedValue(new Error('down'))
      await act(() => result.current.refreshSessions())
      expect(result.current.isServerReachable).toBe(false)
      const reads = mockFetchTabs.mock.calls.length
      await act(() => result.current.refreshAfterOutage())
      expect(mockFetchTabs).toHaveBeenCalledTimes(reads + 1)
      expect(result.current.isServerReachable).toBe(false)
      mockFetchTabs.mockResolvedValue([WIN_SHELL])
      await act(() => result.current.refreshAfterOutage())
      expect(result.current.isServerReachable).toBe(true)
    })

    it('reads past one still waiting, whose failure then changes nothing', async () => {
      const { result } = renderHook(() => useLocalSessions(1000))
      await act(async () => {})
      const fail = holdRead()
      let old: Promise<void> = Promise.resolve()
      act(() => {
        old = result.current.refreshSessions()
      })
      const reads = mockFetchTabs.mock.calls.length
      await act(() => result.current.refreshAfterOutage())
      expect(mockFetchTabs).toHaveBeenCalledTimes(reads + 1)
      await act(async () => {
        fail()
        await old
      })
      expect(result.current.isServerReachable).toBe(true)
      expect(mockFetchTabs).toHaveBeenCalledTimes(reads + 1)
    })
  })

  it('moves a tab or a group, then reads the order; one move at a time', async () => {
    mockFetchTabs.mockResolvedValue([win('1', '@a'), win('2', '@b')])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    let finish: (v: string) => void = () => {}
    mockMoveTab.mockImplementationOnce(() => new Promise((r) => (finish = r)))
    let moving: Promise<void> = Promise.resolve()
    act(() => {
      moving = result.current.moveTab('2', 0)
    })
    expect(result.current.moving).toBe(true)
    // A second move meanwhile is ignored
    await act(async () => {
      await result.current.moveGroup('main', 1)
    })
    expect(mockMoveGroup).not.toHaveBeenCalled()
    const reads = mockFetchTabs.mock.calls.length
    await act(async () => {
      finish('1')
      await moving
    })
    expect(mockMoveTab).toHaveBeenCalledWith('2', 0)
    expect(mockFetchTabs.mock.calls.length).toBe(reads + 1)
    expect(result.current.moving).toBe(false)
    await act(async () => {
      await result.current.moveGroup('main', 1)
    })
    expect(mockMoveGroup).toHaveBeenCalledWith('main', 1)
  })

  it('a refused move reaches the caller, after a refresh', async () => {
    mockFetchTabs.mockResolvedValue([win('1', '@a'), win('2', '@b')])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    mockMoveTab.mockRejectedValueOnce(
      new RequestError(400, 'invalid_index', 'x'),
    )
    const reads = mockFetchTabs.mock.calls.length
    let caught: unknown
    await act(async () => {
      await result.current.moveTab('2', 5).catch((e) => (caught = e))
    })
    expect((caught as RequestError).code).toBe('invalid_index')
    expect(mockFetchTabs.mock.calls.length).toBe(reads + 1)
    expect(result.current.moving).toBe(false)
  })

  it('closes a tab by its key; a changed tab is refused and told', async () => {
    mockFetchTabs.mockResolvedValue([win('1', '@a'), win('2', '@b')])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    mockCloseTab.mockRejectedValueOnce(new RequestError(409, 'changed', 'x'))
    let caught: unknown
    await act(async () => {
      await result.current.removeSession('2').catch((e) => (caught = e))
    })
    expect(mockCloseTab).toHaveBeenCalledWith('2', '@b')
    expect((caught as RequestError).code).toBe('changed')
    // Any other failure shows on the next snapshot only
    mockCloseTab.mockRejectedValueOnce(new Error('network'))
    await act(async () => {
      await result.current.removeSession('2')
    })
  })
})

describe('useLocalSessions for a view-only device on tmux', () => {
  // Each group's current window is the one the server would show
  const viewOnly = () => ({
    backend: 'tmux',
    caps: { clientSideSelect: false, copyMode: true, role: 'view' },
    groups: [
      {
        id: 'main',
        name: 'main',
        tabs: [
          { ...WIN_SHELL, active: true },
          { ...WIN_VIM, active: false },
        ],
      },
      {
        id: 'w2',
        name: 'web',
        tabs: [
          { id: 'w2:t1', name: 'dev', active: true, panes: [] },
          { id: 'w2:t2', name: 'logs', active: false, panes: [] },
        ],
      },
    ],
  })

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = viewOnly()
    mockSelectTab.mockResolvedValue(true)
  })

  it('refuses a window the server would not show, and switches nothing', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    let outcome: unknown
    await act(async () => {
      outcome = await result.current.switchSession('1')
    })
    expect(outcome).toBe('view-only')
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.id).toBe('0')
  })

  it("shows another group's current window on this device only", async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    let outcome: unknown = 'unset'
    await act(async () => {
      outcome = await result.current.switchSession('w2:t1')
    })
    expect(outcome).toBeUndefined()
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.id).toBe('w2:t1')
    expect(result.current.activeSession.groupId).toBe('w2')
  })

  it("refuses another group's window that is not its current one", async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      expect(await result.current.switchSession('w2:t2')).toBe('view-only')
    })
    expect(result.current.activeSession.id).toBe('0')
  })
})

describe('useLocalSessions for a termote:// link on tmux', () => {
  // A full device: the link shows only what needs no tmux focus moved
  const full = () => {
    const snap = viewOnly()
    return { ...snap, caps: { ...snap.caps, role: 'full' } }
  }
  // The groups of the view-only suite, main's first window split
  const viewOnly = () => ({
    backend: 'tmux',
    caps: { clientSideSelect: false, copyMode: true, role: 'view' },
    groups: [
      {
        id: 'main',
        name: 'main',
        tabs: [
          {
            ...WIN_SHELL,
            panes: [
              { id: '%3', active: false },
              { id: '%4', active: true },
            ],
          },
          { ...WIN_VIM, active: false },
        ],
      },
      {
        id: 'w2',
        name: 'web',
        tabs: [
          { id: 'w2:t1', name: 'dev', active: true, panes: [] },
          { id: 'w2:t2', name: 'logs', active: false, panes: [] },
        ],
      },
    ],
  })

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = full()
    mockSelectTab.mockResolvedValue(true)
  })

  it("shows another group's current window without selecting it", async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    let outcome: unknown = 'unset'
    await act(async () => {
      outcome = await result.current.switchSession('w2:t1', undefined, true)
    })
    expect(outcome).toBeUndefined()
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.id).toBe('w2:t1')
  })

  it('asks for a window that is not current, or a pane without focus', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      expect(await result.current.switchSession('w2:t2', undefined, true)).toBe(
        'focus',
      )
      expect(await result.current.switchSession('0', '%3', true)).toBe('focus')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.id).toBe('0')
    expect(result.current.activeSession.paneId).toBe('%4')
    // Without the flag, the same pick selects it on the server
    await act(async () => {
      expect(await result.current.switchSession('w2:t2')).toBeUndefined()
    })
    expect(mockSelectTab).toHaveBeenLastCalledWith('w2:t2')
  })

  it('a view-only device is told so, as without the flag', async () => {
    mockSnapshot.extra = viewOnly()
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      expect(await result.current.switchSession('w2:t2', undefined, true)).toBe(
        'view-only',
      )
    })
  })
})

describe('useLocalSessions with no tab yet', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockCreateTab.mockResolvedValue(true)
  })

  it('a view-only device waits for a tab and makes none', async () => {
    mockSnapshot.extra = {
      caps: { clientSideSelect: false, copyMode: true, role: 'view' },
      groups: [],
    }
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockCreateTab).not.toHaveBeenCalled()
    expect(result.current.sessions).toEqual([])
    expect(result.current.isReady).toBe(true)
  })

  it('a full device gets a shell tab when there is none', async () => {
    mockSnapshot.extra = {
      caps: { clientSideSelect: false, copyMode: true, role: 'full' },
      groups: [],
    }
    renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(mockCreateTab).toHaveBeenCalledWith('shell')
  })
})

describe('useLocalSessions with zellij', () => {
  // Session "dev" (zZGV2) and "ops" (zb3Bz): Zellij numbers each session's
  // tabs and panes from 0, so both first tabs are terminal_0.
  const tab = (gid: string, n: number, pane: number, name = `t${n}`) => ({
    id: `${gid}:t${n}`,
    key: `${gid}/terminal_${pane}`,
    name,
    active: n === 0,
    panes: [{ id: `${gid}:p${pane}`, active: true }],
  })
  const zellij = (devId = 'zZGV2', devTabs = [tab(devId, 0, 0)]) => ({
    backend: 'zellij',
    caps: { clientSideSelect: true, copyMode: false, groups: true },
    groups: [
      { id: 'zbWFpbg', name: 'main', tabs: [tab('zbWFpbg', 0, 0)] },
      { id: devId, name: devId === 'zZGV2' ? 'dev' : 'ops', tabs: devTabs },
    ],
  })
  const meta = () =>
    JSON.parse(localStorage.getItem('termote-sessions') || '{}')

  beforeEach(() => {
    localStorage.clear()
    sessionStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = zellij()
    mockRenameGroup.mockResolvedValue(undefined)
  })

  const render = async () => {
    const hook = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    return hook
  }

  it('two sessions both starting at terminal_0 keep their own ids and metadata', async () => {
    const { result } = await render()
    expect(result.current.sessions.map((s) => [s.id, s.key])).toEqual([
      ['zbWFpbg:t0', 'zbWFpbg/terminal_0'],
      ['zZGV2:t0', 'zZGV2/terminal_0'],
    ])
    await act(async () => {
      await result.current.updateSession('zZGV2:t0', { icon: '⭐' })
    })
    expect(meta()).toEqual({
      'zellij:zZGV2/terminal_0': { icon: '⭐', description: '', picked: true },
    })
    expect(result.current.sessions.map((s) => s.icon)).toEqual(['📺', '⭐'])
    // Saved metadata survives a reload under its prefix (no 0.x migration)
    const again = await render()
    expect(again.result.current.sessions.map((s) => s.icon)).toEqual([
      '📺',
      '⭐',
    ])
  })

  it("a new tab that took a closed tab's id does not take its metadata", async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        'zellij:zZGV2/terminal_0': { icon: '⭐', description: '' },
      }),
    )
    // Tab 0 closed; Zellij gave id 0 to a new tab whose first pane is 4
    mockSnapshot.extra = zellij('zZGV2', [tab('zZGV2', 0, 4)])
    const { result } = await render()
    expect(result.current.sessions[1].icon).toBe('📺')
  })

  it("addSession saves metadata under the new tab's key", async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('zZGV2:t0')
    })
    mockCreateTab.mockResolvedValue('zZGV2:t1')
    mockSnapshot.extra = zellij('zZGV2', [
      tab('zZGV2', 0, 0),
      tab('zZGV2', 1, 3, 'new'),
    ])
    await act(async () => {
      await result.current.addSession('new', '🚀', 'Fresh')
    })
    expect(mockCreateTab).toHaveBeenCalledWith('new', 'zZGV2')
    expect(meta()).toEqual({
      'zellij:zZGV2/terminal_3': {
        icon: '🚀',
        description: 'Fresh',
        picked: true,
      },
    })
    expect(result.current.activeSession.id).toBe('zZGV2:t1')
    expect(result.current.activeSession.icon).toBe('🚀')
  })

  it('a tab refused for want of a client reaches the caller, after a refresh', async () => {
    const { result } = await render()
    const refusal = new RequestError(409, 'no_client', 'open it first')
    mockCreateTab.mockRejectedValue(refusal)
    const before = mockSnapshot.extra
    let caught: unknown
    await act(async () => {
      caught = await result.current.addSession('new').catch((e) => e)
    })
    expect(caught).toBe(refusal)
    expect(mockSnapshot.extra).toBe(before)
    expect(result.current.isServerReachable).toBe(true)
  })

  it('a snapshot names each pane for what is kept on the device', async () => {
    mockSnapshot.extra = { ...zellij(), instanceId: 'i1' }
    await render()
    expect(paneKeyOf('zZGV2:p0')).toBe('zZGV2:p0')
    expect(paneGroupOf('zZGV2:p0')).toBe('dev')
  })

  it('a snapshot brings back the drafts kept for its panes; view-only, none', async () => {
    const kept = JSON.stringify({
      v: 1,
      pane: 'zZGV2:p0',
      group: 'dev',
      editedAt: Date.now(),
      role: 'full',
      draft: {
        root: '/r',
        path: 'a.md',
        baseHash: 'h',
        base: 'x',
        crlf: false,
        text: 'y',
      },
    })
    const key = 'termote-file-drafts:i1:zZGV2:p0:a.md'
    localStorage.setItem(key, kept)
    // As if the app had just opened
    resetFilesStores()
    mockSnapshot.extra = { ...zellij(), instanceId: 'i1' }
    const first = await render()
    expect(isDraftDirty('zZGV2:p0', '/r', 'a.md')).toBe(true)
    first.unmount()
    resetFilesStores()
    mockSnapshot.extra = {
      ...zellij(),
      instanceId: 'i1',
      caps: { ...zellij().caps, role: 'view' },
    }
    await render()
    expect(isDraftDirty('zZGV2:p0', '/r', 'a.md')).toBe(false)
    expect(localStorage.getItem(key)).toBeNull()
  })

  it('a session renamed and gone at once keeps its records without a name', async () => {
    const { result } = await render()
    mockSnapshot.extra = { ...zellij(), groups: [zellij().groups[0]] }
    await act(async () => {
      await result.current.renameGroup('zZGV2', 'ops')
    })
    expect(mockRenamePersisted).toHaveBeenCalledWith('zZGV2', 'zb3Bz', null)
  })

  it('a group renamed elsewhere, its keys kept, takes its records along', async () => {
    resetFilesStores()
    mockSnapshot.extra = { ...zellij(), instanceId: 'i1' }
    const { result } = await render()
    const key = 'termote-pane-view:i1:zZGV2:p0'
    localStorage.setItem(
      key,
      JSON.stringify({ v: 1, pane: 'zZGV2:p0', group: 'dev', savedAt: 1 }),
    )
    const renamed = zellij()
    renamed.groups[1] = { ...renamed.groups[1], name: 'ops' }
    mockSnapshot.extra = { ...renamed, instanceId: 'i1' }
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(JSON.parse(localStorage.getItem(key)!).group).toBe('ops')
  })

  it('renaming a session moves its ids, selection, drafts and metadata', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('zZGV2:t0')
    })
    await act(async () => {
      await result.current.updateSession('zZGV2:t0', { icon: '⭐' })
    })
    sessionStorage.setItem('termote-chat-draft:zZGV2:p0', 'hello dev')
    sessionStorage.setItem('termote-chat-draft:zbWFpbg:p0', 'hello main')
    // "dev" → "ops": the server answers with the new id from then on
    mockSnapshot.extra = zellij('zb3Bz', [tab('zb3Bz', 0, 0)])
    await act(async () => {
      await result.current.renameGroup('zZGV2', 'ops')
    })
    expect(mockRenameGroup).toHaveBeenCalledWith('zZGV2', 'ops')
    // The activity log's events follow the session to its new id.
    expect(mockRenameActivity).toHaveBeenCalledWith('zZGV2', 'zb3Bz')
    // So do the tabs, drafts and views kept on the device
    expect(mockRenamePersisted).toHaveBeenCalledWith('zZGV2', 'zb3Bz', 'ops')
    expect(result.current.activeSession.id).toBe('zb3Bz:t0')
    expect(result.current.activeSession.paneId).toBe('zb3Bz:p0')
    expect(result.current.activeSession.groupId).toBe('zb3Bz')
    expect(result.current.activeSession.icon).toBe('⭐')
    expect(
      JSON.parse(localStorage.getItem('termote-selection-zellij')!),
    ).toEqual({ tabId: 'zb3Bz:t0', groupId: 'zb3Bz', paneId: 'zb3Bz:p0' })
    expect(sessionStorage.getItem('termote-chat-draft:zb3Bz:p0')).toBe(
      'hello dev',
    )
    expect(sessionStorage.getItem('termote-chat-draft:zZGV2:p0')).toBeNull()
    // The other session is left alone
    expect(sessionStorage.getItem('termote-chat-draft:zbWFpbg:p0')).toBe(
      'hello main',
    )
    expect(meta()).toEqual({
      'zellij:zb3Bz/terminal_0': { icon: '⭐', description: '', picked: true },
    })
  })

  it('a snapshot read before the rename leaves the remap for the next one', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('zZGV2:t0')
    })
    sessionStorage.setItem('termote-chat-draft:zZGV2:p0', 'hello dev')
    // The refresh after the rename still sees the old session
    await act(async () => {
      await result.current.renameGroup('zZGV2', 'ops')
    })
    expect(result.current.activeSession.id).toBe('zZGV2:t0')
    expect(sessionStorage.getItem('termote-chat-draft:zZGV2:p0')).toBe(
      'hello dev',
    )
    mockSnapshot.extra = zellij('zb3Bz', [tab('zb3Bz', 0, 0)])
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('zb3Bz:t0')
    expect(sessionStorage.getItem('termote-chat-draft:zb3Bz:p0')).toBe(
      'hello dev',
    )
  })

  it('a refused rename forgets the remap', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('zZGV2:t0')
    })
    sessionStorage.setItem('termote-chat-draft:zZGV2:p0', 'hello dev')
    mockRenameGroup.mockRejectedValueOnce(new RequestError(409, 'exists', ''))
    await act(async () => {
      await expect(result.current.renameGroup('zZGV2', 'ops')).rejects.toThrow()
    })
    // The session is closed elsewhere and another one takes the name
    mockSnapshot.extra = zellij('zb3Bz', [tab('zb3Bz', 0, 0)])
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(sessionStorage.getItem('termote-chat-draft:zb3Bz:p0')).toBeNull()
  })

  it('a tab without a key keeps its metadata under its id', async () => {
    const { key: _, ...keyless } = tab('zZGV2', 0, 0)
    mockSnapshot.extra = zellij('zZGV2', [keyless as ReturnType<typeof tab>])
    const { result } = await render()
    await act(async () => {
      await result.current.updateSession('zZGV2:t0', { icon: '⭐' })
    })
    expect(meta()).toEqual({
      'zellij:zZGV2:t0': { icon: '⭐', description: '', picked: true },
    })
  })

  it("renaming a session leaves the other sessions' metadata alone", async () => {
    localStorage.setItem(
      'termote-sessions',
      JSON.stringify({
        'zellij:zbWFpbg/terminal_0': { icon: '📺', description: 'main' },
        'zellij:zZGV2/terminal_0': { icon: '⭐', description: 'dev' },
      }),
    )
    const { result } = await render()
    mockSnapshot.extra = zellij('zb3Bz', [tab('zb3Bz', 0, 0)])
    await act(async () => {
      await result.current.renameGroup('zZGV2', 'ops')
    })
    expect(meta()).toEqual({
      'zellij:zbWFpbg/terminal_0': { icon: '📺', description: 'main' },
      'zellij:zb3Bz/terminal_0': { icon: '⭐', description: 'dev' },
    })
  })

  it('a rename refused after a later one started keeps the later remap', async () => {
    const { result } = await render()
    await act(async () => {
      await result.current.switchSession('zZGV2:t0')
    })
    sessionStorage.setItem('termote-chat-draft:zZGV2:p0', 'hello dev')
    let refuse: (err: unknown) => void = () => {}
    mockRenameGroup.mockImplementationOnce(
      () => new Promise((_, reject) => (refuse = reject)),
    )
    let first: Promise<unknown> = Promise.resolve()
    await act(async () => {
      first = result.current.renameGroup('zZGV2', 'ops').catch((e) => e)
      await result.current.renameGroup('zZGV2', 'web')
    })
    await act(async () => {
      refuse(new RequestError(409, 'exists', ''))
      await first
    })
    // "web" is zd2Vi: the snapshot shows it, and the draft follows
    mockSnapshot.extra = zellij('zd2Vi', [tab('zd2Vi', 0, 0)])
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(sessionStorage.getItem('termote-chat-draft:zd2Vi:p0')).toBe(
      'hello dev',
    )
  })

  it('renaming a session to its own name remaps nothing', async () => {
    const { result } = await render()
    const shifts: unknown[] = []
    const off = onPaneRemap((s) => shifts.push(s))
    await act(async () => {
      await result.current.renameGroup('zZGV2', 'dev')
    })
    expect(shifts).toHaveLength(0)
    off()
  })
})

describe('nextClockOffset', () => {
  const at = Date.parse('2026-10-13T09:00:00Z')
  it('measures the server clock against this one', () => {
    expect(nextClockOffset(0, '2026-10-13T08:59:55Z', at)).toBe(-5000)
  })
  it('keeps the offset through network jitter', () => {
    expect(nextClockOffset(-5000, '2026-10-13T08:59:55.400Z', at)).toBe(-5000)
  })
  it('keeps it without a usable server time', () => {
    expect(nextClockOffset(7, undefined, at)).toBe(7)
    expect(nextClockOffset(7, 'not a time', at)).toBe(7)
  })
})

describe('useLocalSessions pane layout', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockSnapshot.extra = {}
    mockFetchTabs.mockResolvedValue([
      {
        id: '0',
        name: 'shell',
        active: true,
        key: '@1',
        panes: [{ id: '%3', active: true }],
      },
    ])
  })

  const herdr = (panes: { id: string; active: boolean }[]) => ({
    backend: 'herdr',
    caps: { clientSideSelect: true },
    groups: [
      {
        id: 'w1',
        name: 'w1',
        tabs: [{ id: 'w1:t1', name: 'a', active: true, panes }],
      },
    ],
  })

  it('zooms, swaps and resizes the pane shown, then reads the list again', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    mockFetchTabs.mockClear()
    await act(async () => {
      await result.current.zoomPane()
      await result.current.swapPane('next')
      await result.current.resizePane('up', 5)
    })
    expect(mockZoomPane).toHaveBeenCalledWith('%3', 'toggle')
    // A zoomed tab: its zoom ends, on whichever pane is shown
    await act(async () => {
      await result.current.zoomPane('%9')
    })
    expect(mockZoomPane).toHaveBeenLastCalledWith('%9', 'off')
    expect(mockSwapPane).toHaveBeenCalledWith('%3', 'next')
    expect(mockResizePane).toHaveBeenCalledWith('%3', 'up', 5)
    expect(mockFetchTabs).toHaveBeenCalledTimes(4)
  })

  it('reads the list again before a refusal reaches the caller', async () => {
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    mockFetchTabs.mockClear()
    mockSwapPane.mockRejectedValueOnce(
      new RequestError(409, 'no_neighbor', 'no pane'),
    )
    let caught: unknown
    await act(async () => {
      await result.current.swapPane('next').catch((e) => {
        caught = e
      })
    })
    expect((caught as RequestError).code).toBe('no_neighbor')
    expect(mockFetchTabs).toHaveBeenCalledTimes(1)
  })

  it("on tmux a split leaves the pane shown, which follows tmux's focus", async () => {
    mockSplitPane.mockResolvedValue('%4')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    mockFetchTabs.mockResolvedValue([
      {
        id: '0',
        name: 'shell',
        active: true,
        key: '@1',
        panes: [
          { id: '%3', active: true },
          { id: '%4', active: false },
        ],
      },
    ])
    await act(async () => {
      await result.current.splitPane('right')
    })
    expect(mockSplitPane).toHaveBeenCalledWith('%3', 'right')
    expect(result.current.activeSession.paneId).toBe('%3')
    expect(result.current.activeSession.panes?.map((p) => p.id)).toEqual([
      '%3',
      '%4',
    ])
  })

  it('where the device picks the pane, a split shows the new pane once listed', async () => {
    mockSnapshot.extra = herdr([{ id: 'w1:p1', active: true }])
    mockSplitPane.mockResolvedValue('w1:p2')
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    expect(result.current.activeSession.paneId).toBe('w1:p1')
    mockSnapshot.extra = herdr([
      { id: 'w1:p1', active: true },
      { id: 'w1:p2', active: false },
    ])
    await act(async () => {
      await result.current.splitPane('down')
    })
    expect(mockSplitPane).toHaveBeenCalledWith('w1:p1', 'down')
    expect(result.current.activeSession.paneId).toBe('w1:p2')
  })

  it('a refused split shows nothing new and reaches the caller', async () => {
    mockSnapshot.extra = herdr([{ id: 'w1:p1', active: true }])
    mockSplitPane.mockRejectedValueOnce(new RequestError(503, 'busy', 'busy'))
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    let caught: unknown
    await act(async () => {
      await result.current.splitPane('right').catch((e) => {
        caught = e
      })
    })
    expect((caught as RequestError).code).toBe('busy')
    expect(result.current.activeSession.paneId).toBe('w1:p1')
  })

  it('does nothing without a pane on screen', async () => {
    mockFetchTabs.mockResolvedValue([
      { id: '0', name: 'shell', active: true, panes: [] },
    ])
    const { result } = renderHook(() => useLocalSessions(1))
    await act(async () => {})
    await act(async () => {
      await result.current.splitPane('right')
      await result.current.zoomPane()
    })
    expect(mockSplitPane).not.toHaveBeenCalled()
    expect(mockZoomPane).not.toHaveBeenCalled()
  })
})

describe('closing the tab on screen shows its neighbour', () => {
  const tab = (id: string, name: string, active = false) => ({
    id,
    name,
    active,
    panes: [{ id: id.replace(':t', ':p'), active: true }],
  })
  // One workspace of three tabs and one of a single tab; the desktop is on
  // w1:t1 and w2:t1.
  const herdr = (w1: ReturnType<typeof tab>[]) => ({
    backend: 'herdr',
    caps: { clientSideSelect: true, copyMode: false },
    groups: [
      { id: 'w1', name: 'api', tabs: w1 },
      { id: 'w2', name: 'web', tabs: [tab('w2:t1', 'dev', true)] },
    ],
  })
  const three = () => [
    tab('w1:t1', 'one', true),
    tab('w1:t2', 'two'),
    tab('w1:t3', 'three'),
  ]

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    mockCloseTab.mockResolvedValue(true)
    mockSelectTab.mockResolvedValue(true)
  })

  // Opens the hook on w1's tabs with shown on screen
  const open = async (shown: string, w1 = three()) => {
    mockSnapshot.extra = herdr(w1)
    const hook = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    await act(async () => {
      await hook.result.current.switchSession(shown)
    })
    expect(hook.result.current.activeSession.id).toBe(shown)
    return hook
  }
  // Closes id, the next snapshot without it
  const close = async (
    result: { current: ReturnType<typeof useLocalSessions> },
    id: string,
  ) => {
    mockSnapshot.extra = herdr(three().filter((t) => t.id !== id))
    await act(async () => {
      await result.current.removeSession(id)
    })
  }

  it('picks the tab after it', async () => {
    const { result } = await open('w1:t2')
    await close(result, 'w1:t2')
    expect(result.current.activeSession.id).toBe('w1:t3')
    expect(result.current.activeSession.paneId).toBe('w1:p3')
  })

  it('picks the tab before the last one of its group', async () => {
    const { result } = await open('w1:t3')
    await close(result, 'w1:t3')
    expect(result.current.activeSession.id).toBe('w1:t2')
  })

  it('keeps the tab on screen when another one is closed', async () => {
    const { result } = await open('w1:t3')
    await close(result, 'w1:t1')
    expect(result.current.activeSession.id).toBe('w1:t3')
  })

  it("a group's only tab gives way as before", async () => {
    const { result } = await open('w2:t1')
    mockSnapshot.extra = {
      ...herdr(three()),
      groups: [herdr(three()).groups[0]],
    }
    await act(async () => {
      await result.current.removeSession('w2:t1')
    })
    expect(result.current.activeSession.id).toBe('w1:t1')
  })

  it('a close refused or failed leaves the tab on screen', async () => {
    const { result } = await open('w1:t2')
    mockCloseTab.mockResolvedValueOnce(false)
    await act(async () => {
      await result.current.removeSession('w1:t2')
    })
    expect(result.current.activeSession.id).toBe('w1:t2')
    mockCloseTab.mockRejectedValueOnce(new Error('network'))
    await act(async () => {
      await result.current.removeSession('w1:t2')
    })
    expect(result.current.activeSession.id).toBe('w1:t2')
    mockCloseTab.mockRejectedValueOnce(new RequestError(409, 'changed', 'x'))
    await act(async () => {
      await result.current.removeSession('w1:t2').catch(() => {})
    })
    expect(result.current.activeSession.id).toBe('w1:t2')
  })

  it('a tab closed on another device leaves this one where it is', async () => {
    const { result } = await open('w1:t2')
    mockSnapshot.extra = herdr(three().filter((t) => t.id !== 'w1:t3'))
    await act(async () => {
      await result.current.refreshSessions()
    })
    expect(result.current.activeSession.id).toBe('w1:t2')
  })

  it('tmux: picks the neighbour by its pane when the windows renumber', async () => {
    mockSnapshot.extra = {}
    const win = (id: string, key: string, pane: string, active = false) => ({
      id,
      key,
      name: key,
      active,
      panes: [{ id: pane, active: true }],
    })
    mockFetchTabs.mockResolvedValue([
      win('0', '@0', '%0'),
      win('1', '@1', '%1', true),
      win('2', '@2', '%2'),
    ])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    expect(result.current.activeSession.id).toBe('1')
    // renumber-windows: the window after the closed one takes its index
    mockFetchTabs.mockResolvedValue([
      win('0', '@0', '%0'),
      win('1', '@2', '%2', true),
    ])
    await act(async () => {
      await result.current.removeSession('1')
    })
    expect(mockCloseTab).toHaveBeenCalledWith('1', '@1')
    expect(mockSelectTab).toHaveBeenCalledWith('%2')
    expect(result.current.activeSession.key).toBe('@2')
    expect(result.current.activeSession.id).toBe('1')
  })

  it('tmux: a refused close selects nothing', async () => {
    mockSnapshot.extra = {}
    mockFetchTabs.mockResolvedValue([
      { ...WIN_SHELL, active: false },
      { ...WIN_VIM, active: true },
    ])
    const { result } = renderHook(() => useLocalSessions(1000))
    await act(async () => {})
    mockCloseTab.mockResolvedValueOnce(false)
    await act(async () => {
      await result.current.removeSession('1')
    })
    expect(mockSelectTab).not.toHaveBeenCalled()
    expect(result.current.activeSession.id).toBe('1')
  })
})

describe('closeNeighbour', () => {
  const s = (id: string, name: string, groupId = 'g') => ({
    id,
    name,
    icon: '',
    description: '',
    groupId,
  })

  it('follows the tab bar, tab groups gathered', () => {
    // The bar shows a/x, a/y, b: the group where its first tab is
    const tabs = [s('1', 'a/x'), s('2', 'b'), s('3', 'a/y'), s('4', 'c', 'h')]
    expect(closeNeighbour(tabs, tabs[0])?.id).toBe('3')
    // a/y, its group's last tab: a/x before it, not b after the group
    expect(closeNeighbour(tabs, tabs[2])?.id).toBe('1')
    expect(closeNeighbour(tabs, tabs[1])?.id).toBe('3')
    expect(closeNeighbour(tabs, tabs[3])).toBeUndefined()
  })

  it('leaves a tab group only once it has no other tab', () => {
    // The bar shows p, a/x, b/y, b/z
    const tabs = [s('1', 'p'), s('2', 'a/x'), s('3', 'b/y'), s('4', 'b/z')]
    // a's only tab: the tab after it, in the next group
    expect(closeNeighbour(tabs, tabs[1])?.id).toBe('3')
    // b's last tab, the bar's last: b/y before it
    expect(closeNeighbour(tabs, tabs[3])?.id).toBe('3')
    // A tab in no group: the tab after it, a group's or not
    expect(closeNeighbour(tabs, tabs[0])?.id).toBe('2')
    const mixed = [s('1', 'a/x'), s('2', 'a/y'), s('3', 'p'), s('4', 'q')]
    expect(closeNeighbour(mixed, mixed[1])?.id).toBe('1')
    expect(closeNeighbour(mixed, mixed[3])?.id).toBe('3')
  })
})
