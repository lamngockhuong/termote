import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import { viewerClosing } from '../hooks/use-history-close'
import { FIND_EXCLUDES_DEFAULT, type Settings } from '../hooks/use-settings'
import { writeCustomThemes } from '../themes/custom-themes'
import { SettingsModal } from './settings-modal'

const notify = vi.hoisted(() => ({
  needsHomeScreenApp: vi.fn(() => false),
  notificationSupport: vi.fn(() => 'unsupported'),
  notifyWorkerReady: vi.fn(() => Promise.resolve(true)),
  requestNotify: vi.fn(() => Promise.resolve('granted')),
}))
vi.mock('../utils/notify-permission', () => notify)
const desktop = vi.hoisted(() => ({ isDesktop: vi.fn(() => false) }))
vi.mock('../utils/desktop', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop')>()),
  isDesktop: desktop.isDesktop,
}))
// The Server group's own behaviour is tested in server-section.test.tsx.
vi.mock('./server-section', () => ({
  ServerSection: (p: { reread?: number }) => (
    <div data-testid="server-section" data-reread={p.reread} />
  ),
}))
// And the card that moves to another backend, in backend-switch-card.test.tsx.
vi.mock('./backend-switch-card', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./backend-switch-card')>()),
  BackendSwitchCard: (p: { reread?: number; onMoved?: () => void }) => (
    <button
      type="button"
      data-testid="backend-card"
      data-reread={p.reread}
      onClick={p.onMoved}
    >
      Backend moved
    </button>
  ),
}))
// So is its options form, in start-options-section.test.tsx.
vi.mock('./start-options-section', () => ({
  StartOptionsSection: (p: {
    onOpenUpdates?: () => void
    onApplied?: () => void
    reread?: number
  }) => (
    <div data-testid="start-options-section" data-reread={p.reread}>
      <button type="button" onClick={p.onApplied}>
        Options applied
      </button>
      {p.onOpenUpdates && (
        <button type="button" onClick={p.onOpenUpdates}>
          Go to About
        </button>
      )}
    </div>
  ),
}))

// The updates' own behaviour is tested in updates-section.test.tsx.
vi.mock('./updates-section', () => ({
  UpdatesSection: (p: {
    server: { version: string } | null
    stale: boolean
    onReload: () => void
  }) => (
    <div data-testid="updates-section">
      {p.server?.version} {p.stale ? 'stale' : ''}
      <button type="button" onClick={p.onReload}>
        Reload
      </button>
    </div>
  ),
}))

// The Devices group's own behaviour is tested in devices-section.test.tsx.
vi.mock('./devices-section', () => ({
  DevicesSection: (p: { onOpenOptions?: () => void; reload?: number }) => (
    <div data-testid="devices-section" data-reload={p.reload ?? 0}>
      {p.onOpenOptions && (
        <button type="button" onClick={p.onOpenOptions}>
          Go to the options
        </button>
      )}
    </div>
  ),
}))
// The Also send to rows' own behaviour is tested in alert-webhook-section.test.tsx.
vi.mock('./alert-webhook-section', () => ({
  AlertWebhookSection: () => <div data-testid="alert-webhook-section" />,
}))
// And Machines', Logs' and Skills' in their own tests.
vi.mock('./machines-section', () => ({
  MachinesSection: () => <div data-testid="machines-section" />,
}))
vi.mock('./machine-list-section', () => ({
  MachineListSection: (p: { machines: unknown[]; readOnly: boolean }) => (
    <div
      data-testid="machine-list-section"
      data-count={p.machines.length}
      data-read-only={p.readOnly}
    />
  ),
}))
// The LAN network group's own behaviour is tested in
// lan-network-section.test.tsx, its reads in use-lan-network.test.ts.
const lan = vi.hoisted(() => ({
  view: null as unknown,
  calls: [] as unknown[][],
}))
vi.mock('../hooks/use-lan-network', () => ({
  useLanNetwork: (...args: unknown[]) => {
    lan.calls.push(args)
    return { view: args[0] ? lan.view : null }
  },
}))
vi.mock('./lan-network-section', () => ({
  LanNetworkSection: () => <div data-testid="lan-network-section" />,
}))
vi.mock('./logs-section', () => ({
  LogsSection: () => <div data-testid="logs-section" />,
}))
vi.mock('./skills-section', () => ({
  SkillsSection: () => <div data-testid="skills-section" />,
}))
// The Automation group's own tests: dispatch-settings-section.test.tsx
vi.mock('./dispatch-settings-section', () => ({
  DispatchSettingsSection: (p: {
    machine?: string
    onOpenUpdates?: () => void
  }) => (
    <button
      type="button"
      data-testid="dispatch-section"
      data-machine={p.machine ?? ''}
      onClick={p.onOpenUpdates}
    />
  ),
}))
vi.mock('./desktop-app-section', () => ({
  DesktopAppSection: () => <div data-testid="desktop-app-section" />,
}))
// The read the Starting agents page waits on: what the desktop app's server
// answered (agent-start-flags-section.test.tsx tests the read itself)
const startFlags = vi.hoisted(() => ({ shown: true }))
vi.mock('./agent-start-flags-section', () => ({
  AgentStartFlagsSection: () => <div data-testid="agent-start-flags-section" />,
  useAgentStartFlags: (enabled: boolean) => ({ enabled }),
  agentStartFlagsShown: (read: { enabled: boolean }) =>
    read.enabled && startFlags.shown,
}))
// And the CLI starts' mode in cli-start-mode-row.test.tsx.
vi.mock('./cli-start-mode-row', () => ({
  CliStartModeRow: ({ modes }: { modes: string }) => (
    <div data-testid="cli-start-mode" data-modes={modes} />
  ),
}))
// And Prompt templates' in prompt-templates-section.test.tsx.
vi.mock('./prompt-templates-section', () => ({
  PromptTemplatesSection: ({ readOnly }: { readOnly?: boolean }) => (
    <div data-testid="templates-section" data-read-only={String(readOnly)} />
  ),
}))
// And the Tasks group's in user-tasks-section.test.tsx.
vi.mock('./user-tasks-section', () => ({
  UserTasksSection: () => <div data-testid="user-tasks-section" />,
}))
// And the Signed-in browsers group's in signins-section.test.tsx.
vi.mock('./signins-section', () => ({
  SigninsSection: ({
    logOut,
    onRevoked,
  }: {
    logOut?: () => void
    onRevoked?: () => void
  }) => (
    <>
      <button type="button" data-testid="signins-section" onClick={logOut}>
        SignOutThisBrowser
      </button>
      <button type="button" onClick={onRevoked}>
        SignOutAnotherBrowser
      </button>
    </>
  ),
}))

const DEFAULT_SETTINGS: Settings = {
  herdrLayoutView: true,
  markdownEditLayout: 'split',
  imeSendBehavior: 'send-only',
  chatSendKey: 'ctrl-enter',
  chatLayout: 'classic',
  agentStartModeClaude: 'default',
  agentStartModeCodex: 'default',
  agentStartModeOpencode: 'default',
  pasteSource: 'clipboard',
  toolbarDefaultExpanded: false,
  disableContextMenu: true,
  copyOnSelect: false,
  chatWritingPreview: false,
  showSessionTabs: false,
  tabGroups: true,
  tabGroupsLayout: 'inline',
  tabGroupsSort: false,
  toolbarPosition: 'header',
  showKeyToolbar: true,
  pollInterval: 5,
  welcomeSeenVersion: 0,
  language: 'auto',
  languageNoticeSeen: false,
  hasSeenLocalhostNotice: false,
  terminalFont: '',
  uiAccent: 'auto',
  lightTheme: 'auto',
  darkTheme: 'auto',
  uiStyle: 'neutral',
  markdownStyle: 'plain',
  chatWidth: 'wide',
  newTabView: 'terminal',
  chatRunningChip: true,
  shellChat: false,
  fitPaneToDevice: false,
  sidebarFilter: 'all',
  sidebarLayout: 'detailed',
  sortBlockedFirst: false,
  markdownPreview: true,
  markdownOutline: true,
  tablePreview: true,
  svgPreview: false,
  drawingPreview: true,
  sidePanelWidth: 440,
  filesTree: true,
  filesTreeWidth: 260,
  sidebarWidth: 256,
  findIncludeIgnored: false,
  findExcludes: FIND_EXCLUDES_DEFAULT,
  searchCase: false,
  searchWord: false,
  searchRegex: false,
  notifyAgents: false,
  notifyDone: 'always',
  inAppAlerts: true,
  appBadge: true,
  pageTitle: true,
  gpuRenderer: true,
  stuckMinutes: 10,
  showUsageChip: true,
  showCost: true,
  planLimitsMode: 'used',
  planLimitsWindow: 'weekly',
  showHostChip: true,
  editorFontSize: 13,
  editorTabSize: 4,
  editorWrap: false,
  editorVim: false,
  taskHistoryLines: 400,
  showTasksView: true,
}

describe('SettingsModal', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi
      .fn()
      .mockImplementation(function (this: HTMLDialogElement) {
        this.removeAttribute('hidden')
        this.style.display = 'block'
      })
    HTMLDialogElement.prototype.close = vi.fn().mockImplementation(function (
      this: HTMLDialogElement,
    ) {
      this.style.display = 'none'
    })
  })

  function renderModal(
    overrides: Partial<Parameters<typeof SettingsModal>[0]> = {},
  ) {
    const onClose = vi.fn()
    const onUpdateSetting = vi.fn()
    const props = {
      isOpen: true,
      onClose,
      settings: DEFAULT_SETTINGS,
      onUpdateSetting,
      ...overrides,
    }
    const result = render(<SettingsModal {...props} />, {
      wrapper: ThemeProvider,
    })
    return { ...result, onClose, onUpdateSetting }
  }

  it('offers Also send to only when the server has it and the client may change it', () => {
    const { unmount } = renderModal({
      initialGroup: 'notifications',
      alertWebhook: true,
    })
    expect(screen.getByTestId('alert-webhook-section')).toBeInTheDocument()
    unmount()
    const viewOnly = renderModal({
      initialGroup: 'notifications',
      alertWebhook: true,
      readOnly: true,
    })
    expect(screen.queryByTestId('alert-webhook-section')).toBeNull()
    viewOnly.unmount()
    renderModal({ initialGroup: 'notifications' })
    expect(screen.queryByTestId('alert-webhook-section')).toBeNull()
  })

  it('renders nothing when isOpen is false', () => {
    const { container } = renderModal({ isOpen: false })
    expect(container.querySelector('dialog')).toBeNull()
  })

  it('renders settings dialog when isOpen is true', () => {
    renderModal()
    const dialog = document.querySelector('dialog')
    expect(dialog).toBeInTheDocument()
  })

  it('keeps the full-screen phone sheet below the status bar', () => {
    const { container } = renderModal()
    expect(container.querySelector('dialog')).toHaveClass(
      'max-md:h-(--app-height)',
      'max-md:pt-[env(safe-area-inset-top)]',
    )
  })

  it('puts a hidden icon before every group name in the list', () => {
    renderModal()
    const buttons = document.querySelectorAll('[data-group-button]')
    expect(buttons.length).toBeGreaterThan(1)
    for (const b of buttons) {
      const icon = b.querySelector('svg')
      expect(icon).toHaveAttribute('aria-hidden', 'true')
      expect(b.firstElementChild).toBe(icon)
    }
    expect(
      screen.getByRole('button', { name: 'Appearance' }),
    ).toBeInTheDocument()
  })

  it('calls showModal on open', () => {
    renderModal()
    expect(HTMLDialogElement.prototype.showModal).toHaveBeenCalled()
  })

  it('removes dialog from DOM when isOpen becomes false', () => {
    const { rerender, onClose } = renderModal()
    expect(document.querySelector('dialog')).toBeInTheDocument()
    rerender(
      <SettingsModal
        isOpen={false}
        onClose={onClose}
        settings={DEFAULT_SETTINGS}
        onUpdateSetting={vi.fn()}
      />,
    )
    // When isOpen=false the component returns null, removing the dialog
    expect(document.querySelector('dialog')).not.toBeInTheDocument()
  })

  it('calls onClose when close button clicked', () => {
    const { onClose } = renderModal()
    const closeBtn = document.querySelector(
      'button[aria-label="Close"]',
    ) as HTMLElement
    expect(closeBtn).toBeTruthy()
    fireEvent.click(closeBtn)
    expect(onClose).toHaveBeenCalled()
  })

  it('calls onClose when dialog backdrop clicked (target === currentTarget)', () => {
    const { onClose } = renderModal()
    const dialog = document.querySelector('dialog')!
    // A press that starts and ends on the scrim closes the sheet
    fireEvent.pointerDown(dialog)
    fireEvent.click(dialog)
    expect(onClose).toHaveBeenCalled()
  })

  it('does not call onClose when clicking inside dialog content', () => {
    const { onClose } = renderModal()
    const dialog = document.querySelector('dialog')!
    const inner = dialog.querySelector('h2')!
    fireEvent.click(inner)
    expect(onClose).not.toHaveBeenCalled()
  })

  it('calls onClose when cancel event fires on dialog', () => {
    const { onClose } = renderModal()
    const dialog = document.querySelector('dialog')!
    const event = new Event('cancel', { cancelable: true, bubbles: true })
    dialog.dispatchEvent(event)
    expect(onClose).toHaveBeenCalled()
  })

  it('prevents default on cancel event', () => {
    renderModal()
    const dialog = document.querySelector('dialog')!
    const event = new Event('cancel', { cancelable: true, bubbles: true })
    const preventDefaultSpy = vi.spyOn(event, 'preventDefault')
    dialog.dispatchEvent(event)
    expect(preventDefaultSpy).toHaveBeenCalled()
  })

  it('removes cancel event listener when isOpen changes', () => {
    const { onClose, rerender } = renderModal()
    const dialog = document.querySelector('dialog')!
    rerender(
      <SettingsModal
        isOpen={false}
        onClose={onClose}
        settings={DEFAULT_SETTINGS}
        onUpdateSetting={vi.fn()}
      />,
    )
    const prevCalls = onClose.mock.calls.length
    const event = new Event('cancel', { cancelable: true })
    dialog.dispatchEvent(event)
    expect(onClose.mock.calls.length).toBe(prevCalls)
  })

  it('updates imeSendBehavior when send-enter radio selected', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(screen.getByRole('radio', { name: 'Send + Enter' }))
    expect(onUpdateSetting).toHaveBeenCalledWith(
      'imeSendBehavior',
      'send-enter',
    )
  })

  it('updates imeSendBehavior when send-only radio selected', () => {
    const { onUpdateSetting } = renderModal({
      settings: { ...DEFAULT_SETTINGS, imeSendBehavior: 'send-enter' },
    })
    fireEvent.click(screen.getByRole('radio', { name: 'Send text only' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('imeSendBehavior', 'send-only')
  })

  it('picks the key that sends a chat message, Ctrl+Enter by default', () => {
    const { onUpdateSetting } = renderModal()
    expect(screen.getByRole('radio', { name: 'Ctrl+Enter' })).toBeChecked()
    expect(
      screen.getByText(
        'Enter starts a new line; Ctrl+Enter (Cmd+Enter on a Mac) sends',
      ),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('radio', { name: 'Enter' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('chatSendKey', 'enter')
  })

  it('shows what Enter does once it sends', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, chatSendKey: 'enter' } })
    expect(screen.getByRole('radio', { name: 'Enter' })).toBeChecked()
    expect(
      screen.getByText('Enter sends; Shift+Enter starts a new line'),
    ).toBeInTheDocument()
  })

  it('shows the hint of the selected send behavior', () => {
    renderModal({
      settings: { ...DEFAULT_SETTINGS, imeSendBehavior: 'send-enter' },
    })
    expect(
      screen.getByText('Send text then press Enter automatically'),
    ).toBeInTheDocument()
  })

  it('updates pasteSource when the buffer radio selected', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(screen.getByRole('radio', { name: 'Session buffer' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('pasteSource', 'tmux')
  })

  it('updates pasteSource when clipboard radio selected', () => {
    const { onUpdateSetting } = renderModal({
      settings: { ...DEFAULT_SETTINGS, pasteSource: 'tmux' },
    })
    fireEvent.click(screen.getByRole('radio', { name: 'System clipboard' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('pasteSource', 'clipboard')
  })

  it('names the paste buffer after the pasteBufferLabel prop, not a backend', () => {
    renderModal({ pasteBufferLabel: 'zellij buffer' })
    const radio = screen.getByRole('radio', { name: 'zellij buffer' })
    // The paste row (Run commands from Chat names tmux, which it needs)
    expect(
      radio.closest('[role="radiogroup"]')?.parentElement,
    ).not.toHaveTextContent(/tmux/i)
  })

  it('hides the key toolbar on a desktop', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', { name: 'Show key toolbar' })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('showKeyToolbar', false)
  })

  it('toggles toolbarDefaultExpanded', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(
      screen.getByRole('switch', { name: 'Toolbar default expanded' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('toolbarDefaultExpanded', true)
  })

  it('toggles disableContextMenu', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(
      screen.getByRole('switch', { name: 'Disable right-click menu' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('disableContextMenu', false)
  })

  it('toggles the reply being written in Chat, off by default', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', {
      name: 'Show the reply being written',
    })
    expect(sw).not.toBeChecked()
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('chatWritingPreview', true)
  })

  it('sets the mode each agent starts in, only where the server takes one', () => {
    const off = renderModal()
    expect(
      screen.queryByRole('combobox', { name: 'Claude Code starts in' }),
    ).toBeNull()
    off.unmount()
    const { onUpdateSetting } = renderModal({ agentStartModes: 'all' })
    const claude = screen.getByRole('combobox', {
      name: 'Claude Code starts in',
    })
    // A page of the Agents run of its own, not a row of Chat
    expect(claude.closest('[data-group]')).toHaveAttribute(
      'data-group',
      'permissions',
    )
    const cli = screen.getByTestId('cli-start-mode')
    expect(cli.closest('[data-group]')).toHaveAttribute(
      'data-group',
      'permissions',
    )
    expect(cli).toHaveAttribute('data-modes', 'all')
    expect(claude).toHaveValue('default')
    fireEvent.change(claude, { target: { value: 'plan' } })
    expect(onUpdateSetting).toHaveBeenCalledWith('agentStartModeClaude', 'plan')
    fireEvent.change(
      screen.getByRole('combobox', { name: 'Codex starts in' }),
      { target: { value: 'read-only' } },
    )
    expect(onUpdateSetting).toHaveBeenCalledWith(
      'agentStartModeCodex',
      'read-only',
    )
    expect(
      screen.getByRole('combobox', { name: 'OpenCode starts in' }),
    ).toBeInTheDocument()
    // Under the card's title and line, a row says just the agent
    const card = screen.getByRole('region', { name: 'Started from the Chat' })
    expect(card).toContainElement(claude)
    expect(within(card).getByText('Claude Code')).toBeInTheDocument()
    expect(claude).toHaveAccessibleDescription(/^Only on this device/)
  })

  it('finds a start mode row by its whole title, without the card around it', () => {
    renderModal({ agentStartModes: 'all' })
    const card = screen.getByRole('region', { name: 'Started from the Chat' })
    const heading = within(card).getByText('Started from the Chat')
    fireEvent.change(
      screen.getByRole('searchbox', { name: 'Search settings' }),
      { target: { value: 'codex starts' } },
    )
    expect(heading).not.toBeVisible()
    expect(within(card).getByText('Codex starts in')).toBeVisible()
    expect(within(card).getByText('Claude Code starts in')).not.toBeVisible()
  })

  it('toggles copyOnSelect', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(screen.getByRole('switch', { name: 'Copy on select' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('copyOnSelect', true)
  })

  it('offers running commands from Chat, off by default', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', { name: 'Run commands from Chat' })
    expect(sw).not.toBeChecked()
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('shellChat', true)
  })

  it('toggles the GPU renderer', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', {
      name: 'Draw the terminal with the GPU',
    })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('gpuRenderer', false)
  })

  it('offers the herdr drive switch only when the backend supports it', () => {
    renderModal()
    expect(
      screen.queryByRole('switch', { name: 'Fit herdr pane to this device' }),
    ).toBeNull()
  })

  it('toggles fitPaneToDevice', () => {
    const { onUpdateSetting } = renderModal({ driveSizeSupported: true })
    fireEvent.click(
      screen.getByRole('switch', { name: 'Fit herdr pane to this device' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('fitPaneToDevice', true)
  })

  it('toggles herdrLayoutView where the panes can show side by side', () => {
    const { onUpdateSetting } = renderModal({ layoutViewSupported: true })
    fireEvent.click(
      screen.getByRole('switch', { name: 'Show herdr panes side by side' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('herdrLayoutView', false)
  })

  it('hides herdrLayoutView elsewhere', () => {
    renderModal()
    expect(
      screen.queryByRole('switch', { name: 'Show herdr panes side by side' }),
    ).toBeNull()
  })

  describe('herdr-core restore_screen', () => {
    const answer = (body: unknown, status = 200) =>
      Promise.resolve(
        new Response(JSON.stringify(body), {
          status,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
    const name = 'Restore screen after a lost terminal'
    // Only the restore_screen route answers; any other read fails.
    const onRoute =
      (reply: (init?: RequestInit) => Promise<Response>) =>
      (url: string, init?: RequestInit) =>
        String(url).endsWith('/hc/restore-screen')
          ? reply(init)
          : Promise.reject(new Error('offline'))
    afterEach(() => vi.unstubAllGlobals())

    it('shows where the core reads it and writes the choice', async () => {
      const fetchMock = vi.fn(
        onRoute((init) =>
          init?.method === 'PUT'
            ? answer({ supported: true, readable: true, on: true })
            : answer({
                supported: true,
                readable: true,
                on: false,
                path: '~/.config/herdr-core/config.toml',
              }),
        ),
      )
      vi.stubGlobal('fetch', fetchMock)
      renderModal({ hcRestoreScreen: true })
      const sw = await screen.findByRole('switch', { name })
      expect(
        screen.getByText(/~\/\.config\/herdr-core\/config\.toml/),
      ).toBeInTheDocument()
      expect(sw).toHaveAttribute('aria-checked', 'false')
      fireEvent.click(sw)
      await waitFor(() => expect(sw).toHaveAttribute('aria-checked', 'true'))
      const put = fetchMock.mock.calls.find((c) => c[1]?.method === 'PUT')
      expect(put?.[0]).toMatch(/\/hc\/restore-screen$/)
      expect(JSON.parse(String(put?.[1]?.body))).toEqual({ on: true })
    })

    it('shows the sentence of a refusal and keeps the value', async () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(
          onRoute((init) =>
            init?.method === 'PUT'
              ? answer({ code: 'hc_config_changed', error: 'server text' }, 409)
              : answer({ supported: true, readable: true, on: false }),
          ),
        ),
      )
      renderModal({ hcRestoreScreen: true })
      const sw = await screen.findByRole('switch', { name })
      fireEvent.click(sw)
      expect(await screen.findByRole('alert')).toHaveTextContent(
        "herdr-core's config.toml changed meanwhile",
      )
      expect(screen.queryByText('server text')).toBeNull()
      expect(sw).toHaveAttribute('aria-checked', 'false')
    })

    it('says an unknown error when the write does not reach the server', async () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(
          onRoute((init) =>
            init?.method === 'PUT'
              ? Promise.reject(new TypeError('network'))
              : answer({ supported: true, readable: true, on: false }),
          ),
        ),
      )
      renderModal({ hcRestoreScreen: true })
      fireEvent.click(await screen.findByRole('switch', { name }))
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'The server could not finish this',
      )
    })

    it('cannot be changed while the file does not read', async () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(
          onRoute(() =>
            answer({ supported: true, readable: false, on: false }),
          ),
        ),
      )
      renderModal({ hcRestoreScreen: true })
      expect(await screen.findByRole('switch', { name })).toBeDisabled()
      expect(screen.getByRole('alert')).toHaveTextContent(
        "herdr-core's config.toml cannot be read",
      )
    })

    it('hides it when the server cannot say', async () => {
      const fetchMock = vi.fn(onRoute(() => answer({ error: 'x' }, 500)))
      vi.stubGlobal('fetch', fetchMock)
      renderModal({ hcRestoreScreen: true })
      await waitFor(() => expect(fetchMock).toHaveBeenCalled())
      expect(screen.queryByRole('switch', { name })).toBeNull()
    })

    it('hides it where the core does not read it, or elsewhere', async () => {
      const fetchMock = vi.fn(
        onRoute(() => answer({ supported: false, readable: false, on: false })),
      )
      vi.stubGlobal('fetch', fetchMock)
      renderModal({ hcRestoreScreen: true })
      await waitFor(() => expect(fetchMock).toHaveBeenCalled())
      expect(screen.queryByRole('switch', { name })).toBeNull()
      cleanup()
      fetchMock.mockClear()
      renderModal()
      expect(screen.queryByRole('switch', { name })).toBeNull()
      expect(
        fetchMock.mock.calls.some((c) =>
          String((c as unknown[])[0]).includes('restore-screen'),
        ),
      ).toBe(false)
    })
  })

  describe('herdr-core layout source', () => {
    const answer = (body: unknown, status = 200) =>
      Promise.resolve(
        new Response(JSON.stringify(body), {
          status,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
    const group = 'Layout source'
    const onRoute =
      (reply: (init?: RequestInit) => Promise<Response>) =>
      (url: string, init?: RequestInit) =>
        String(url).endsWith('/hc/layout-source')
          ? reply(init)
          : Promise.reject(new Error('offline'))
    const state = (over: Record<string, unknown> = {}) => ({
      supported: true,
      source: 'termote',
      readable: true,
      changeable: true,
      ...over,
    })
    afterEach(() => vi.unstubAllGlobals())

    it('shows the source and writes a new one', async () => {
      const fetchMock = vi.fn(
        onRoute((init) =>
          answer(
            init?.method === 'PUT' ? state({ source: 'herdr-app' }) : state(),
          ),
        ),
      )
      vi.stubGlobal('fetch', fetchMock)
      const onHcLayoutSourceChange = vi.fn()
      renderModal({ hcLayoutSource: true, onHcLayoutSourceChange })
      const radios = await screen.findByRole('radiogroup', { name: group })
      const termote = within(radios).getByRole('radio', { name: 'Termote' })
      const app = within(radios).getByRole('radio', { name: 'herdr-app' })
      expect(termote).toHaveAttribute('aria-checked', 'true')
      fireEvent.click(app)
      await waitFor(() => expect(app).toHaveAttribute('aria-checked', 'true'))
      const put = fetchMock.mock.calls.find(
        (c) =>
          ((c as unknown[])[1] as RequestInit | undefined)?.method === 'PUT',
      ) as [string, RequestInit] | undefined
      expect(put?.[0]).toMatch(/\/hc\/layout-source$/)
      expect(JSON.parse(String(put?.[1].body))).toEqual({
        source: 'herdr-app',
      })
      expect(onHcLayoutSourceChange).toHaveBeenCalledOnce()
    })

    it('shows the refusal and keeps the source', async () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(
          onRoute((init) =>
            init?.method === 'PUT'
              ? answer({ error: 'x', code: 'layout_busy' }, 503)
              : answer(state()),
          ),
        ),
      )
      const onHcLayoutSourceChange = vi.fn()
      renderModal({ hcLayoutSource: true, onHcLayoutSourceChange })
      const radios = await screen.findByRole('radiogroup', { name: group })
      fireEvent.click(within(radios).getByRole('radio', { name: 'herdr-app' }))
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'The layout changed meanwhile',
      )
      expect(
        within(radios).getByRole('radio', { name: 'Termote' }),
      ).toHaveAttribute('aria-checked', 'true')
      expect(onHcLayoutSourceChange).not.toHaveBeenCalled()
    })

    it('is off, with why, where this browser may not change it', async () => {
      const fetchMock = vi.fn(
        onRoute(() => answer(state({ changeable: false }))),
      )
      vi.stubGlobal('fetch', fetchMock)
      renderModal({ hcLayoutSource: true })
      const radios = await screen.findByRole('radiogroup', { name: group })
      expect(
        within(radios).getByRole('radio', { name: 'herdr-app' }),
      ).toBeDisabled()
      expect(screen.getByRole('alert')).toHaveTextContent(/--no-auth/)
      fireEvent.click(within(radios).getByRole('radio', { name: 'herdr-app' }))
      expect(
        fetchMock.mock.calls.some(
          (c) =>
            ((c as unknown[])[1] as RequestInit | undefined)?.method === 'PUT',
        ),
      ).toBe(false)
    })

    it('is off where the layout is not one Termote reads', async () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(
          onRoute(() => answer(state({ readable: false, source: undefined }))),
        ),
      )
      renderModal({ hcLayoutSource: true })
      const radios = await screen.findByRole('radiogroup', { name: group })
      expect(
        within(radios).getByRole('radio', { name: 'Termote' }),
      ).toBeDisabled()
      expect(screen.getByRole('alert')).toBeInTheDocument()
    })

    it('says the write failed when the server cannot be reached', async () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(
          onRoute((init) =>
            init?.method === 'PUT'
              ? Promise.reject(new TypeError('offline'))
              : answer(state()),
          ),
        ),
      )
      renderModal({ hcLayoutSource: true })
      const radios = await screen.findByRole('radiogroup', { name: group })
      fireEvent.click(within(radios).getByRole('radio', { name: 'herdr-app' }))
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'The server could not finish this',
      )
    })

    it('hides it when the source cannot be read', async () => {
      const fetchMock = vi.fn(onRoute(() => answer({ error: 'x' }, 500)))
      vi.stubGlobal('fetch', fetchMock)
      renderModal({ hcLayoutSource: true })
      await waitFor(() => expect(fetchMock).toHaveBeenCalled())
      await act(async () => {})
      expect(screen.queryByRole('radiogroup', { name: group })).toBeNull()
    })

    it('hides it on a view-only device or another backend', async () => {
      const fetchMock = vi.fn(
        onRoute(() =>
          answer({ supported: false, readable: false, changeable: false }),
        ),
      )
      vi.stubGlobal('fetch', fetchMock)
      renderModal({ hcLayoutSource: true })
      await waitFor(() => expect(fetchMock).toHaveBeenCalled())
      expect(screen.queryByRole('radiogroup', { name: group })).toBeNull()
      cleanup()
      fetchMock.mockClear()
      renderModal()
      expect(screen.queryByRole('radiogroup', { name: group })).toBeNull()
      expect(
        fetchMock.mock.calls.some((c) =>
          String((c as unknown[])[0]).includes('layout-source'),
        ),
      ).toBe(false)
    })
  })

  it('toggles showSessionTabs', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(screen.getByRole('switch', { name: 'Show session tabs' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('showSessionTabs', true)
  })

  it('toggles tabGroups', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(screen.getByRole('switch', { name: 'Tab groups' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('tabGroups', false)
  })

  it('picks the tab groups layout', () => {
    const { onUpdateSetting } = renderModal()
    const layout = screen.getByRole('radiogroup', { name: 'Tab groups layout' })
    expect(
      within(layout).getByRole('radio', { name: 'Inline' }),
    ).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(within(layout).getByRole('radio', { name: 'Row above' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('tabGroupsLayout', 'row')
  })

  it('toggles tabGroupsSort, offered only with tab groups', () => {
    const { onUpdateSetting, unmount } = renderModal()
    fireEvent.click(
      screen.getByRole('switch', { name: 'Sort tabs in a group by name' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('tabGroupsSort', true)
    unmount()
    renderModal({ settings: { ...DEFAULT_SETTINGS, tabGroups: false } })
    expect(
      screen.queryByRole('switch', { name: 'Sort tabs in a group by name' }),
    ).toBeNull()
  })

  it('has no tab groups layout while tab groups are off', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, tabGroups: false } })
    expect(
      screen.queryByRole('radiogroup', { name: 'Tab groups layout' }),
    ).toBeNull()
  })

  it('picks the sidebar layout', () => {
    const { onUpdateSetting } = renderModal()
    const layout = screen.getByRole('radiogroup', { name: 'Sidebar layout' })
    expect(
      within(layout).getByRole('radio', { name: 'Detailed' }),
    ).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(within(layout).getByRole('radio', { name: 'Compact' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('sidebarLayout', 'compact')
  })

  it('picks how plan limits show, and the window of the sidebar chip', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'Plan limits' })).getByRole(
        'radio',
        { name: 'Remaining' },
      ),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('planLimitsMode', 'remaining')
    fireEvent.click(
      within(
        screen.getByRole('radiogroup', { name: 'Limit in the sidebar' }),
      ).getByRole('radio', { name: 'Session' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('planLimitsWindow', 'session')
  })

  it('picks where the toolbar goes', () => {
    const { onUpdateSetting } = renderModal()
    const position = screen.getByRole('radiogroup', {
      name: 'Toolbar position',
    })
    expect(
      within(position).getByRole('radio', { name: 'Header' }),
    ).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(within(position).getByRole('radio', { name: 'Right bar' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('toolbarPosition', 'right')
  })

  it('keeps session tabs on and locked with the compact sidebar', () => {
    renderModal({
      settings: { ...DEFAULT_SETTINGS, sidebarLayout: 'compact' },
    })
    const tabs = screen.getByRole('switch', { name: 'Show session tabs' })
    expect(tabs).toBeDisabled()
    expect(tabs).toHaveAttribute('aria-checked', 'true')
    expect(
      screen.getByText(
        'Always shown with the compact sidebar, which keeps the tabs there',
      ),
    ).toBeInTheDocument()
  })

  it('turns Blocked sessions first off with the compact sidebar, saying why', () => {
    renderModal({
      settings: {
        ...DEFAULT_SETTINGS,
        sidebarLayout: 'compact',
        sortBlockedFirst: true,
      },
    })
    const sort = screen.getByRole('switch', { name: 'Blocked sessions first' })
    expect(sort).toBeDisabled()
    // The saved value stays, for the detailed layout
    expect(sort).toHaveAttribute('aria-checked', 'true')
    expect(
      screen.getByText(
        'Not used by the compact sidebar, which lists no sessions to sort',
      ),
    ).toBeInTheDocument()
  })

  it('starts with the Appearance group and lists the three styles', () => {
    renderModal()
    const groups = document.querySelectorAll('[data-group]')
    expect(groups[0]).toHaveAttribute('data-group', 'appearance')
    const radios = screen
      .getByRole('radiogroup', { name: 'Interface style' })
      .querySelectorAll('[role="radio"]')
    expect(Array.from(radios).map((r) => r.getAttribute('aria-label'))).toEqual(
      ['Neutral', 'Terminal', 'Native'],
    )
    expect(
      screen.getByRole('radio', { name: 'Neutral', checked: true }),
    ).toBeInTheDocument()
    expect(document.querySelectorAll('[data-preview]').length).toBe(3)
  })

  it('writes uiStyle when a style is picked', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(
      within(
        screen.getByRole('radiogroup', { name: 'Interface style' }),
      ).getByRole('radio', { name: 'Terminal' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('uiStyle', 'terminal')
  })

  it('offers Terminal or Chat for new tabs, Terminal by default', () => {
    const { onUpdateSetting } = renderModal()
    const group = screen.getByRole('radiogroup', { name: 'New tabs open on' })
    expect(
      within(group).getByRole('radio', { name: 'Terminal', checked: true }),
    ).toBeInTheDocument()
    fireEvent.click(within(group).getByRole('radio', { name: 'Chat' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('newTabView', 'chat')
  })

  it('marks the stored style as selected', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, uiStyle: 'native' } })
    expect(
      screen.getByRole('radio', { name: 'Native', checked: true }),
    ).toBeInTheDocument()
  })

  it('offers four Markdown styles as pictured cards, writing markdownStyle', () => {
    const { onUpdateSetting } = renderModal()
    const group = screen.getByRole('radiogroup', { name: 'Markdown' })
    expect(
      within(group)
        .getAllByRole('radio')
        .map((r) => r.getAttribute('aria-label')),
    ).toEqual(['Plain', 'Editorial', 'Tinted', 'Colorful'])
    expect(
      within(group).getByRole('radio', { name: 'Plain', checked: true }),
    ).toBeInTheDocument()
    expect(group.querySelectorAll('[data-markdown-preview]').length).toBe(4)
    fireEvent.click(within(group).getByRole('radio', { name: 'Tinted' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('markdownStyle', 'tinted')
  })

  it('offers four chat widths, wide checked, writing chatWidth', () => {
    const { onUpdateSetting } = renderModal()
    const group = screen.getByRole('radiogroup', { name: 'Chat width' })
    expect(
      within(group)
        .getAllByRole('radio')
        .map((r) => r.textContent),
    ).toEqual(['Narrow', 'Default', 'Wide', 'Full'])
    expect(
      within(group).getByRole('radio', { name: 'Wide', checked: true }),
    ).toBeInTheDocument()
    fireEvent.click(within(group).getByRole('radio', { name: 'Full' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('chatWidth', 'full')
  })

  it('offers running work in the composer, on, writing chatRunningChip', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', {
      name: 'Running work in the composer',
    })
    expect(sw).toBeChecked()
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('chatRunningChip', false)
  })

  it('offers three chat layouts, classic checked, writing chatLayout', () => {
    const { onUpdateSetting } = renderModal()
    const group = screen.getByRole('radiogroup', { name: 'Chat layout' })
    expect(
      within(group)
        .getAllByRole('radio')
        .map((r) => r.textContent),
    ).toEqual(['Classic', 'Cards', 'Bubbles'])
    expect(
      within(group).getByRole('radio', { name: 'Classic', checked: true }),
    ).toBeInTheDocument()
    fireEvent.click(within(group).getByRole('radio', { name: 'Bubbles' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('chatLayout', 'bubbles')
  })

  it('offers follow style and seven accent colors, writing uiAccent', () => {
    const { onUpdateSetting } = renderModal()
    const group = screen.getByRole('radiogroup', { name: 'Accent color' })
    const radios = within(group).getAllByRole('radio')
    expect(radios.map((r) => r.getAttribute('aria-label'))).toEqual([
      'Follow style',
      'Indigo',
      'Blue',
      'Teal',
      'Green',
      'Orange',
      'Pink',
      'Violet',
    ])
    expect(
      within(group).getByRole('radio', { name: 'Follow style', checked: true }),
    ).toBeInTheDocument()
    expect(document.querySelector('[data-accent-name]')).toHaveTextContent(
      'Follow style',
    )
    fireEvent.click(within(group).getByRole('radio', { name: 'Teal' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('uiAccent', 'teal')
    fireEvent.keyDown(group, { key: 'End' })
    expect(onUpdateSetting).toHaveBeenLastCalledWith('uiAccent', 'violet')
  })

  it('keeps each style own accent on follow style and the previews', () => {
    renderModal({
      settings: { ...DEFAULT_SETTINGS, uiStyle: 'terminal', uiAccent: 'teal' },
    })
    expect(
      screen.getByRole('radio', { name: 'Teal', checked: true }),
    ).toBeInTheDocument()
    expect(document.querySelector('[data-accent-name]')).toHaveTextContent(
      'Teal',
    )
    // Follow style: terminal's green, not the chosen teal
    const auto = document.querySelector<HTMLElement>(
      '[data-accent-dot="auto"]',
    )!
    expect(auto.style.background).toContain('rgb(13, 122, 65)')
    expect(auto.style.background).toContain('rgb(61, 220, 132)')
    const teal = document.querySelector<HTMLElement>(
      '[data-accent-dot="teal"]',
    )!
    expect(teal.style.background).toContain('rgb(15, 118, 110)')
    const preview = (id: string) =>
      document.querySelector<HTMLElement>(
        `[data-preview="${id}"] [data-preview-accent]`,
      )!
    expect(preview('neutral').style.getPropertyValue('--preview-light')).toBe(
      '#4f46e5',
    )
    expect(preview('native').style.getPropertyValue('--preview-dark')).toBe(
      '#4c9cf8',
    )
    expect(preview('terminal')).not.toHaveClass('bg-accent')
  })

  it('follows the color theme on screen with the accent, and says so', () => {
    localStorage.setItem('termote-theme', 'dark')
    renderModal({
      settings: { ...DEFAULT_SETTINGS, darkTheme: 'dracula' },
    })
    const auto = document.querySelector<HTMLElement>(
      '[data-accent-dot="auto"]',
    )!
    // Light has no theme: the style's own indigo
    expect(auto.style.background).toContain('rgb(79, 70, 229)')
    expect(auto.style.background).toContain('rgb(189, 147, 249)')
    const accents = screen.getByRole('radiogroup', { name: 'Accent color' })
    expect(accents).toHaveAccessibleDescription(
      /Follow theme takes the color of the chosen theme/,
    )
    expect(
      within(accents).getByRole('radio', { name: 'Follow theme' }),
    ).toBeChecked()
    expect(document.querySelector('[data-accent-name]')).toHaveTextContent(
      'Follow theme',
    )
  })

  it('follows the style with the accent while no theme is on screen', () => {
    localStorage.setItem('termote-theme', 'light')
    renderModal({ settings: { ...DEFAULT_SETTINGS, darkTheme: 'dracula' } })
    expect(document.querySelector('[data-accent-name]')).toHaveTextContent(
      'Follow style',
    )
    expect(
      screen.getByRole('radiogroup', { name: 'Accent color' }),
    ).toHaveAccessibleDescription(/keeps each style's own color/)
  })

  it('has the color mode and its themes between style and accent', () => {
    const { onUpdateSetting } = renderModal()
    const rows = [
      ...document.querySelectorAll('[data-group="appearance"] [data-setting]'),
    ].map((r) => r.getAttribute('data-setting'))
    expect([
      'settings.style',
      'shell.menu.theme',
      'settings.lightTheme',
      'settings.darkTheme',
      'settings.yourThemes',
      'settings.accent',
      'settings.language',
    ]).toEqual(rows)
    fireEvent.click(screen.getByRole('radio', { name: 'Dracula' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('darkTheme', 'dracula')
  })

  it('finds the color mode by the word theme', () => {
    renderModal()
    fireEvent.change(screen.getByRole('searchbox'), {
      target: { value: 'theme' },
    })
    expect(screen.getByRole('radiogroup', { name: 'Color mode' })).toBeVisible()
  })

  it('finds a color theme by its name', () => {
    renderModal()
    fireEvent.change(screen.getByRole('searchbox'), {
      target: { value: 'dracula' },
    })
    expect(
      [...document.querySelectorAll('[data-setting]:not([hidden])')].map((r) =>
        r.getAttribute('data-setting'),
      ),
    ).toEqual(['settings.darkTheme'])
  })

  it('shows one group at a time on desktop, switched from the left rail', () => {
    renderModal()
    const section = (id: string) =>
      document.querySelector(`[data-group="${id}"]`)!
    // Every group is in the page; the CSS hides the inactive ones
    expect(section('appearance')).not.toHaveClass('hidden')
    expect(section('keyboard')).toHaveClass('hidden')
    const nav = screen.getByRole('navigation', { name: 'Settings groups' })
    const keyboard = within(nav).getByRole('button', { name: 'Keyboard' })
    fireEvent.click(keyboard)
    expect(section('keyboard')).not.toHaveClass('hidden')
    expect(section('appearance')).toHaveClass('hidden')
    expect(keyboard).toHaveAttribute('aria-current', 'true')
    // No way back on desktop: the rail stays
    expect(
      screen.queryByRole('button', { name: 'Back to Settings' }),
    ).toBeNull()
  })

  it('scrolls the rail and the open group apart on desktop', () => {
    renderModal()
    const nav = screen.getByRole('navigation', { name: 'Settings groups' })
    const groups = document.querySelector('[data-group="appearance"]')!
      .parentElement!
    // Each column scrolls itself: a long rail never moves with the group
    expect(nav).toHaveClass('overflow-y-auto')
    expect(nav).not.toHaveClass('sticky')
    expect(groups).toHaveClass('md:overflow-y-auto')
    // Their scrollbars show only under the pointer
    expect(nav).toHaveClass('scrollbar-hover')
    expect(groups).toHaveClass('scrollbar-hover')
    // A group picked in the rail opens at its top
    groups.scrollTop = 300
    nav.scrollTop = 120
    fireEvent.click(within(nav).getByRole('button', { name: 'Sidebar & tabs' }))
    expect(groups.scrollTop).toBe(0)
    expect(nav.scrollTop).toBe(120)
  })

  it('names each group for a screen reader only: the rail shows it', () => {
    renderModal()
    const appearance = screen.getByRole('region', { name: 'Appearance' })
    expect(within(appearance).getByRole('heading')).toHaveClass('sr-only')
    // The gap the heading left stays, so the rows' top line does not meet
    // the header's
    expect(appearance).toHaveClass('pt-3')
  })

  it('grows a rail button with its label instead of a fixed height', () => {
    renderModal()
    const nav = screen.getByRole('navigation', { name: 'Settings groups' })
    const appearance = within(nav).getByRole('button', { name: 'Appearance' })
    expect(appearance).toHaveClass('min-h-9', 'font-semibold')
    expect(appearance).not.toHaveClass('h-9')
    expect(within(nav).getByRole('button', { name: 'Keyboard' })).toHaveClass(
      'text-fg-muted',
    )
  })

  it('picks the colour mode in Appearance, as the ⋯ menu does', () => {
    localStorage.setItem('termote-theme', 'light')
    renderModal()
    const modes = screen.getByRole('radiogroup', { name: 'Color mode' })
    expect(
      within(modes).getByRole('radio', { name: 'Light', checked: true }),
    ).toBeInTheDocument()
    fireEvent.click(within(modes).getByRole('radio', { name: 'Dark' }))
    expect(
      within(modes).getByRole('radio', { name: 'Dark', checked: true }),
    ).toBeInTheDocument()
    expect(document.documentElement).toHaveClass('dark')
    expect(localStorage.getItem('termote-theme')).toBe('dark')
  })

  it('sets how files are edited on desktop', () => {
    const { onUpdateSetting } = renderModal()
    const group = document.querySelector('[data-group="files"]') as HTMLElement
    fireEvent.change(within(group).getByLabelText('Editor font size'), {
      target: { value: '16' },
    })
    expect(onUpdateSetting).toHaveBeenLastCalledWith('editorFontSize', 16)
    fireEvent.change(within(group).getByLabelText('Tab size'), {
      target: { value: '2' },
    })
    expect(onUpdateSetting).toHaveBeenLastCalledWith('editorTabSize', 2)
    fireEvent.click(within(group).getByRole('switch', { name: 'Wrap lines' }))
    expect(onUpdateSetting).toHaveBeenLastCalledWith('editorWrap', true)
    fireEvent.click(within(group).getByRole('switch', { name: 'Vim mode' }))
    expect(onUpdateSetting).toHaveBeenLastCalledWith('editorVim', true)
  })

  it('edits the folders a file search never enters', () => {
    const { onUpdateSetting, rerender } = renderModal({
      settings: { ...DEFAULT_SETTINGS, findExcludes: ['dist', 'vendor'] },
    })
    const group = document.querySelector('[data-group="files"]') as HTMLElement
    const list = within(group).getByRole('list', {
      name: 'Folders never searched',
    })
    expect(within(list).getAllByRole('listitem')).toHaveLength(2)
    fireEvent.click(within(group).getByRole('button', { name: 'Remove dist' }))
    expect(onUpdateSetting).toHaveBeenLastCalledWith('findExcludes', ['vendor'])
    const input = within(group).getByLabelText('Excluded folders')
    // Refused with the reason, under the box
    for (const [name, why] of [
      ['a/b', 'One folder name, not a path'],
      ['vendor', 'Already in the list'],
      ['  ', 'Enter a folder name'],
    ]) {
      fireEvent.change(input, { target: { value: name } })
      fireEvent.click(within(group).getByRole('button', { name: 'Add' }))
      expect(within(group).getByRole('alert')).toHaveTextContent(why)
      expect(input).toHaveAttribute('aria-invalid', 'true')
    }
    // Typing again clears it; Enter adds
    fireEvent.change(input, { target: { value: ' build ' } })
    expect(within(group).queryByRole('alert')).toBeNull()
    fireEvent.keyDown(input, { key: 'a' })
    // Safari's Enter that confirms an IME word (keyCode 229) does not
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 })
    expect(input).toHaveValue(' build ')
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onUpdateSetting).toHaveBeenLastCalledWith('findExcludes', [
      'dist',
      'vendor',
      'build',
    ])
    expect(input).toHaveValue('')
    // Back to the defaults; disabled once there
    fireEvent.click(
      within(group).getByRole('button', { name: 'Reset to defaults' }),
    )
    expect(onUpdateSetting).toHaveBeenLastCalledWith(
      'findExcludes',
      FIND_EXCLUDES_DEFAULT,
    )
    rerender(
      <SettingsModal
        isOpen
        onClose={vi.fn()}
        settings={DEFAULT_SETTINGS}
        onUpdateSetting={onUpdateSetting}
      />,
    )
    expect(
      within(group).getByRole('button', { name: 'Reset to defaults' }),
    ).toBeDisabled()
  })

  it('refuses a folder past the cap', () => {
    const full = Array.from({ length: 50 }, (_, i) => `d${i}`)
    renderModal({ settings: { ...DEFAULT_SETTINGS, findExcludes: full } })
    const group = document.querySelector('[data-group="files"]') as HTMLElement
    fireEvent.change(within(group).getByLabelText('Excluded folders'), {
      target: { value: 'more' },
    })
    fireEvent.click(within(group).getByRole('button', { name: 'Add' }))
    expect(within(group).getByRole('alert')).toHaveTextContent(
      'At most 50 folders',
    )
  })

  it('lists the About group in the rail only when it has something to show', () => {
    const { unmount } = renderModal()
    const nav = () =>
      screen.getByRole('navigation', { name: 'Settings groups' })
    expect(within(nav()).queryByRole('button', { name: 'About' })).toBeNull()
    // Export and import are always there
    expect(
      within(nav()).getByRole('button', { name: 'Data' }),
    ).toBeInTheDocument()
    unmount()
    renderModal({ onShowWelcome: vi.fn() })
    expect(
      within(nav()).getByRole('button', { name: 'About' }),
    ).toBeInTheDocument()
  })

  it('falls back to the first group when the open one goes away', () => {
    const { rerender, onClose } = renderModal({ onShowWelcome: vi.fn() })
    fireEvent.click(screen.getByRole('button', { name: 'About' }))
    rerender(
      <SettingsModal
        isOpen
        onClose={onClose}
        settings={DEFAULT_SETTINGS}
        onUpdateSetting={vi.fn()}
      />,
    )
    expect(document.querySelector('[data-group="appearance"]')).not.toHaveClass(
      'md:hidden',
    )
  })

  it('saves the terminal font on blur, trimmed', () => {
    const { onUpdateSetting, getByLabelText } = renderModal()
    const input = getByLabelText('Terminal font') as HTMLInputElement
    fireEvent.change(input, { target: { value: '  Fira Code  ' } })
    expect(onUpdateSetting).not.toHaveBeenCalled()
    fireEvent.blur(input)
    expect(onUpdateSetting).toHaveBeenCalledWith('terminalFont', 'Fira Code')
  })

  it('saves the terminal font on Enter, only when it changed', () => {
    const { onUpdateSetting, getByLabelText } = renderModal({
      settings: { ...DEFAULT_SETTINGS, terminalFont: 'Hack' },
    })
    const input = getByLabelText('Terminal font') as HTMLInputElement
    expect(input.value).toBe('Hack')
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onUpdateSetting).not.toHaveBeenCalled()
    fireEvent.change(input, { target: { value: '' } })
    fireEvent.keyDown(input, { key: 'a' })
    // Safari's Enter that confirms an IME word (keyCode 229) saves nothing
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 })
    expect(onUpdateSetting).not.toHaveBeenCalled()
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onUpdateSetting).toHaveBeenCalledWith('terminalFont', '')
  })

  it('sets when a quiet working agent counts as stuck', () => {
    const { onUpdateSetting } = renderModal()
    expect(document.body.textContent).toContain('quiet for 10 min')
    fireEvent.change(screen.getByLabelText('Stuck agent after'), {
      target: { value: '30' },
    })
    expect(onUpdateSetting).toHaveBeenCalledWith('stuckMinutes', 30)
  })

  it('updates pollInterval via select', () => {
    const { onUpdateSetting } = renderModal()
    const select = screen.getByLabelText('Session poll interval')
    fireEvent.change(select, { target: { value: '30' } })
    expect(onUpdateSetting).toHaveBeenCalledWith('pollInterval', 30)
  })

  it('displays formatSeconds correctly for < 60s', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, pollInterval: 5 } })
    expect(document.body.textContent).toContain('5s')
  })

  it('displays formatSeconds correctly for >= 60s (minutes)', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, pollInterval: 60 } })
    expect(document.body.textContent).toContain('1m')
  })

  it('displays formatSeconds for 120s as 2m', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, pollInterval: 120 } })
    expect(document.body.textContent).toContain('2m')
  })

  it('does not render optional buttons when handlers not provided', () => {
    renderModal()
    expect(document.body.textContent).not.toContain('Show welcome screen')
    expect(document.body.textContent).not.toContain('Check for Updates')
    expect(document.body.textContent).not.toContain('Clear Command History')
  })

  it('renders Show welcome screen button when handler provided', () => {
    const onShowWelcome = vi.fn()
    renderModal({ onShowWelcome })
    expect(document.body.textContent).toContain('Show welcome screen')
  })

  it('calls onShowWelcome when button clicked', () => {
    const onShowWelcome = vi.fn()
    renderModal({ onShowWelcome })
    const btns = document.querySelectorAll('button')
    const welcomeBtn = Array.from(btns).find((b) =>
      b.textContent?.includes('Show welcome screen'),
    )!
    fireEvent.click(welcomeBtn)
    expect(onShowWelcome).toHaveBeenCalled()
  })

  it('takes the tour from About', () => {
    const onStartTour = vi.fn()
    renderModal({ onStartTour })
    fireEvent.click(screen.getByRole('button', { name: 'About' }))
    fireEvent.click(screen.getByRole('button', { name: 'Take the tour' }))
    expect(onStartTour).toHaveBeenCalled()
  })

  it("picks the app's language", () => {
    const { onUpdateSetting } = renderModal()
    const group = screen.getByRole('radiogroup', { name: 'Language' })
    expect(within(group).getByRole('radio', { name: 'Auto' })).toBeChecked()
    fireEvent.click(within(group).getByRole('radio', { name: 'Tiếng Việt' }))
    expect(onUpdateSetting).toHaveBeenCalledWith('language', 'vi')
  })

  it('shows the updates in About only when given', () => {
    renderModal()
    expect(screen.queryByTestId('updates-section')).not.toBeInTheDocument()
    const onReload = vi.fn()
    renderModal({
      updates: {
        server: { version: '1.2.3', install: 'release' },
        stale: true,
        reloading: false,
        onReload,
      },
    })
    const section = screen.getByTestId('updates-section')
    expect(section).toHaveTextContent('1.2.3 stale')
    fireEvent.click(within(section).getByRole('button', { name: 'Reload' }))
    expect(onReload).toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'About' })).toBeInTheDocument()
  })

  it('shows the Server group only in the desktop app', () => {
    renderModal()
    expect(screen.queryByTestId('server-section')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Desktop app' }),
    ).not.toBeInTheDocument()
    cleanup()
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderModal()
      fireEvent.click(
        screen.getByRole('button', { name: 'Termote on this computer' }),
      )
      // The logs are a card of the same page, not a group of their own
      expect(screen.queryByRole('button', { name: 'Logs' })).toBeNull()
      expect(
        within(
          document.querySelector<HTMLElement>('[data-group="server"]')!,
        ).getByRole('region', { name: 'Logs' }),
      ).toContainElement(screen.getByTestId('logs-section'))
      for (const [name, id] of [
        ['Machines', 'machines-section'],
        ['Skills', 'skills-section'],
        ['Desktop app', 'desktop-app-section'],
      ]) {
        fireEvent.click(screen.getByRole('button', { name }))
        expect(screen.getByTestId(id)).toBeInTheDocument()
      }
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it("the options form's update button opens About", () => {
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderModal({ initialGroup: 'server' })
      expect(screen.getByTestId('start-options-section')).toBeInTheDocument()
      expect(
        screen.queryByRole('button', { name: 'Go to About' }),
      ).not.toBeInTheDocument()
      cleanup()
      renderModal({
        initialGroup: 'server',
        updates: {
          server: null,
          stale: false,
          reloading: false,
          onReload: vi.fn(),
        },
      })
      fireEvent.click(screen.getByRole('button', { name: 'Go to About' }))
      expect(screen.getByTestId('updates-section')).toBeInTheDocument()
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('opens at the group it is given, picked in the rail', () => {
    renderModal({
      initialGroup: 'about',
      updates: {
        server: null,
        stale: false,
        reloading: false,
        onReload: vi.fn(),
      },
    })
    expect(screen.getByRole('button', { name: 'About' })).toHaveAttribute(
      'aria-current',
      'true',
    )
  })

  it('opens at Appearance without a group', () => {
    renderModal()
    expect(screen.getByRole('button', { name: 'Appearance' })).toHaveAttribute(
      'aria-current',
      'true',
    )
  })

  it('renders Clear Command History button when handler provided', () => {
    const onClearHistory = vi.fn()
    renderModal({ onClearHistory, historyCount: 5 })
    expect(document.body.textContent).toContain('Clear Command History (5)')
  })

  it('disables Clear Command History when historyCount is 0', () => {
    const onClearHistory = vi.fn()
    renderModal({ onClearHistory, historyCount: 0 })
    const btns = document.querySelectorAll('button')
    const clearBtn = Array.from(btns).find((b) =>
      b.textContent?.includes('Clear Command History'),
    )! as HTMLButtonElement
    expect(clearBtn.disabled).toBe(true)
  })

  it('calls onClearHistory when button clicked', () => {
    const onClearHistory = vi.fn()
    renderModal({ onClearHistory, historyCount: 3 })
    const btns = document.querySelectorAll('button')
    const clearBtn = Array.from(btns).find((b) =>
      b.textContent?.includes('Clear Command History'),
    )!
    fireEvent.click(clearBtn)
    expect(onClearHistory).toHaveBeenCalled()
  })

  it('historyCount defaults to 0', () => {
    const onClearHistory = vi.fn()
    renderModal({ onClearHistory })
    expect(document.body.textContent).toContain('Clear Command History (0)')
  })

  it('renders all optional action buttons in footer section', () => {
    const onShowWelcome = vi.fn()
    const onClearHistory = vi.fn()
    renderModal({
      onShowWelcome,
      onClearHistory,
      historyCount: 1,
    })
    expect(document.body.textContent).toContain('Show welcome screen')
    expect(document.body.textContent).toContain('Clear Command History')
  })

  it('switches report their checked state', () => {
    renderModal({
      settings: { ...DEFAULT_SETTINGS, toolbarDefaultExpanded: true },
    })
    expect(
      screen.getByRole('switch', { name: 'Toolbar default expanded' }),
    ).toBeChecked()
    expect(
      screen.getByRole('switch', { name: 'Show session tabs' }),
    ).not.toBeChecked()
  })

  it('Settings heading is present', () => {
    renderModal()
    expect(document.body.textContent).toContain('Settings')
  })

  it('poll interval select has correct options', () => {
    renderModal()
    const select = screen.getByLabelText(
      'Session poll interval',
    ) as HTMLSelectElement
    const options = Array.from(select.options).map((o) => o.value)
    expect(options).toContain('3')
    expect(options).toContain('60')
    expect(options).toContain('300')
  })

  it('IME send behavior and paste source groups have both options', () => {
    renderModal()
    const ime = screen.getByRole('radiogroup', {
      name: 'Text input send behavior',
    })
    expect(within(ime).getAllByRole('radio')).toHaveLength(2)
    const paste = screen.getByRole('radiogroup', {
      name: 'Paste button source',
    })
    expect(within(paste).getAllByRole('radio')).toHaveLength(2)
  })

  it('hides the paste source choice on a backend without a tmux buffer', () => {
    const { container } = renderModal({ tmuxBufferSupported: false })
    expect(container.ownerDocument.body).not.toHaveTextContent(
      'Paste button source',
    )
    expect(
      screen.queryByRole('radiogroup', { name: 'Paste button source' }),
    ).toBeNull()
  })

  it('toggles sortBlockedFirst', () => {
    const { onUpdateSetting } = renderModal()
    fireEvent.click(
      screen.getByRole('switch', { name: 'Blocked sessions first' }),
    )
    expect(onUpdateSetting).toHaveBeenCalledWith('sortBlockedFirst', true)
  })

  it('shows the description for sortBlockedFirst', () => {
    renderModal()
    expect(
      screen.getByText('List sessions waiting on you at the top of each group'),
    ).toBeInTheDocument()
  })

  it('toggles the estimated cost, on by default', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', { name: 'Estimated cost' })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('showCost', false)
  })

  it('toggles the usage chip, on by default', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', { name: 'Agent usage in the header' })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('showUsageChip', false)
  })

  it('toggles the tab in the page title, on by default', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', { name: 'Tab in the page title' })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('pageTitle', false)
  })

  it('toggles the app badge where the browser has one', () => {
    Object.defineProperty(navigator, 'setAppBadge', {
      configurable: true,
      value: async () => {},
    })
    try {
      const { onUpdateSetting } = renderModal()
      const sw = screen.getByRole('switch', { name: 'Count on the app icon' })
      expect(sw).toHaveAttribute('aria-checked', 'true')
      fireEvent.click(sw)
      expect(onUpdateSetting).toHaveBeenCalledWith('appBadge', false)
    } finally {
      Reflect.deleteProperty(navigator, 'setAppBadge')
    }
  })

  it('hides the app badge row without the Badging API', () => {
    renderModal()
    expect(
      screen.queryByRole('switch', { name: 'Count on the app icon' }),
    ).toBeNull()
  })

  it('toggles the host chip, on by default', () => {
    const { onUpdateSetting } = renderModal()
    const sw = screen.getByRole('switch', { name: 'Host stats in the header' })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(sw)
    expect(onUpdateSetting).toHaveBeenCalledWith('showHostChip', false)
  })

  it('reflects stored sortBlockedFirst state', () => {
    renderModal({ settings: { ...DEFAULT_SETTINGS, sortBlockedFirst: true } })
    const switchElement = screen.getByRole('switch', {
      name: 'Blocked sessions first',
    })
    expect(switchElement).toHaveAttribute('aria-checked', 'true')
  })

  describe('search', () => {
    const box = () => screen.getByRole('searchbox', { name: 'Search settings' })
    const type = (q: string) =>
      fireEvent.change(box(), { target: { value: q } })
    const section = (id: string) =>
      document.querySelector<HTMLElement>(`[data-group="${id}"]`)!
    const row = (key: string) =>
      document.querySelector<HTMLElement>(`[data-setting="${key}"]`)
    // What the CSS shows during a search: a group found by its title, or
    // with a row that is not hidden
    const found = () =>
      [...document.querySelectorAll<HTMLElement>('[data-group]')]
        .filter(
          (g) =>
            g.hasAttribute('data-found') ||
            g.querySelector('[data-setting]:not([hidden])'),
        )
        .map((g) => g.dataset.group)

    it('starts at the box on desktop, not when opened at a group', () => {
      const { unmount } = renderModal()
      expect(box()).toHaveFocus()
      unmount()
      renderModal({ initialGroup: 'keyboard' })
      expect(box()).not.toHaveFocus()
    })

    it('shows the rows found in every group, under a button for each', () => {
      renderModal()
      type('font')
      expect(found()).toEqual(['terminal', 'files'])
      expect(row('settings.font')).not.toHaveAttribute('hidden')
      expect(row('settings.fontSize')).not.toHaveAttribute('hidden')
      expect(row('settings.wrap')).toHaveAttribute('hidden')
      // Every group shows; the CSS hides one with nothing found
      expect(section('keyboard')).not.toHaveClass('hidden')
      expect(
        screen.getByRole('button', { name: 'Open Terminal' }),
      ).toBeInTheDocument()
      // No group is the current one in the rail
      const nav = screen.getByRole('navigation', { name: 'Settings groups' })
      expect(
        within(nav).getByRole('button', { name: 'Appearance' }),
      ).not.toHaveAttribute('aria-current')
      expect(box()).toHaveAttribute(
        'aria-controls',
        section('terminal').parentElement!.id,
      )
    })

    it('finds a row by its hint and its keywords, words in any order', () => {
      renderModal()
      type('clipboard')
      expect(row('settings.copyOnSelect')).not.toHaveAttribute('hidden')
      type('mode dark')
      expect(found()).toEqual(['appearance'])
      expect(row('shell.menu.theme')).not.toHaveAttribute('hidden')
    })

    it('shows the hint of a row found only by it, not of one found by its title', () => {
      renderModal()
      const hintOf = (key: string) =>
        document.getElementById(
          row(key)!
            .querySelector('[role="switch"], input')!
            .getAttribute('aria-describedby')!,
        )!
      // htop: a word only in Copy on select's hint
      type('htop')
      expect(row('settings.copyOnSelect')).not.toHaveAttribute('hidden')
      expect(hintOf('settings.copyOnSelect')).not.toHaveClass('sr-only')
      expect(hintOf('settings.copyOnSelect')).toHaveTextContent('htop')
      type('copy on select')
      expect(hintOf('settings.copyOnSelect')).toHaveClass('sr-only')
      type('')
      expect(hintOf('settings.copyOnSelect')).toHaveClass('sr-only')
    })

    it('closes a hint open on Escape first, keeping the search and Settings', () => {
      const { onClose } = renderModal()
      type('htop')
      const sw = within(row('settings.copyOnSelect')!).getByRole('switch')
      // Tab moves focus to the switch: its hint opens in a card
      fireEvent.keyDown(document, { key: 'Tab' })
      type('copy on select')
      act(() => sw.focus())
      expect(
        row('settings.copyOnSelect')!.querySelector('[data-row-hint-card]'),
      ).not.toBeNull()
      expect(fireEvent.keyDown(sw, { key: 'Escape' })).toBe(false)
      expect(
        row('settings.copyOnSelect')!.querySelector('[data-row-hint-card]'),
      ).toBeNull()
      expect(box()).toHaveValue('copy on select')
      expect(onClose).not.toHaveBeenCalled()
      // The next empties the box as before
      expect(fireEvent.keyDown(sw, { key: 'Escape' })).toBe(false)
      expect(box()).toHaveValue('')
    })

    it('shows a group found by its title whole', () => {
      renderModal()
      type('keyboard')
      expect(section('keyboard')).toHaveAttribute('data-found')
      for (const r of section('keyboard').querySelectorAll('[data-setting]'))
        expect(r).not.toHaveAttribute('hidden')
    })

    it('says when nothing matches', () => {
      renderModal()
      type('zzzz')
      expect(found()).toEqual([])
      expect(screen.getByRole('status')).toHaveTextContent('No settings match')
      type('')
      expect(screen.queryByText('No settings match')).toBeNull()
    })

    it('hides a section a search does not look into, keeping it', () => {
      renderModal({ devices: true })
      const devices = screen.getByTestId('devices-section')
      type('font')
      expect(devices).toBeInTheDocument()
      expect(devices.closest('[hidden]')).not.toBeNull()
      type('devices')
      expect(devices.closest('[hidden]')).toBeNull()
    })

    it('opens a group at the row found first, ringed and focused', () => {
      renderModal()
      type('copy select')
      fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }))
      // Out of the search, at the group
      expect(box()).toHaveValue('')
      expect(section('terminal')).not.toHaveClass('hidden')
      expect(section('appearance')).toHaveClass('hidden')
      expect(
        screen.getByRole('switch', { name: 'Copy on select' }),
      ).toHaveFocus()
      expect(row('settings.copyOnSelect')).toHaveAttribute('data-landed')
    })

    it('focuses the rail button of a group found by its title', () => {
      renderModal()
      type('keyboard')
      fireEvent.click(screen.getByRole('button', { name: 'Open Keyboard' }))
      const nav = screen.getByRole('navigation', { name: 'Settings groups' })
      expect(
        within(nav).getByRole('button', { name: 'Keyboard' }),
      ).toHaveFocus()
    })

    it('leaves the search for the group picked in the rail', () => {
      renderModal()
      type('font')
      const nav = screen.getByRole('navigation', { name: 'Settings groups' })
      const keyboard = within(nav).getByRole('button', { name: 'Keyboard' })
      fireEvent.click(keyboard)
      expect(box()).toHaveValue('')
      expect(section('keyboard')).not.toHaveClass('hidden')
      expect(section('terminal')).toHaveClass('hidden')
      expect(keyboard).toHaveAttribute('aria-current', 'true')
    })

    it("matches words across a row and its group's title", () => {
      renderModal()
      type('terminal font')
      expect(found()).toEqual(['terminal'])
      expect(row('settings.font')).not.toHaveAttribute('hidden')
      expect(row('settings.wrap')).toHaveAttribute('hidden')
    })

    it('finds a group by what it holds beyond its rows', () => {
      renderModal({ onStartTour: vi.fn() })
      type('tour')
      expect(section('about')).toHaveAttribute('data-found')
    })

    it('finds the pages that took in an old group by its words', () => {
      desktop.isDesktop.mockReturnValue(true)
      try {
        renderModal({
          devices: true,
          onLogout: vi.fn(),
          onLogoutClear: vi.fn(),
          onShowWelcome: vi.fn(),
        })
        // The old groups' own names
        type('Export & import')
        expect(section('data')).toHaveAttribute('data-found')
        type('Data & help')
        expect(section('about')).toHaveAttribute('data-found')
        type('help')
        expect(section('about')).toHaveAttribute('data-found')
        type('sign out')
        expect(section('devices')).toHaveAttribute('data-found')
        type('logs')
        expect(section('server')).toHaveAttribute('data-found')
        type('plan limits')
        expect(section('usage')).toHaveAttribute('data-found')
        type('export')
        expect(section('data')).toHaveAttribute('data-found')
        // A row moved to a new page is found there
        type('poll interval')
        expect(found()).toEqual(['layout'])
        type('badge')
        expect(found()).toContain('notifications')
      } finally {
        desktop.isDesktop.mockReturnValue(false)
      }
    })

    it('lands on the choice made in a row of choices', () => {
      renderModal({ settings: { ...DEFAULT_SETTINGS, uiStyle: 'native' } })
      type('interface style')
      fireEvent.click(screen.getByRole('button', { name: 'Open Appearance' }))
      expect(screen.getByRole('radio', { name: 'Native' })).toHaveFocus()
    })

    it('keeps a draft typed in a row a search hides', () => {
      renderModal()
      const input = screen.getByLabelText('Excluded folders')
      fireEvent.change(input, { target: { value: 'build' } })
      type('font')
      expect(row('settings.excluded')).toHaveAttribute('hidden')
      type('')
      expect(screen.getByLabelText('Excluded folders')).toHaveValue('build')
    })

    const mod = /mac/i.test(navigator.platform)
      ? { metaKey: true }
      : { ctrlKey: true }

    it('goes to the box on Mod+F, and on / outside a field', () => {
      renderModal()
      const style = screen.getByRole('radio', { name: 'Neutral' })
      style.focus()
      expect(fireEvent.keyDown(style, { key: 'f', ...mod })).toBe(false)
      expect(box()).toHaveFocus()
      // A control that takes no text: / goes to the box too
      const nav = screen.getByRole('navigation', { name: 'Settings groups' })
      const rail = within(nav).getByRole('button', { name: 'Keyboard' })
      rail.focus()
      expect(fireEvent.keyDown(rail, { key: '/' })).toBe(false)
      expect(box()).toHaveFocus()
      // Typed in a field, / is text
      const font = screen.getByLabelText('Terminal font')
      font.focus()
      expect(fireEvent.keyDown(font, { key: '/' })).toBe(true)
      expect(font).toHaveFocus()
    })

    it('leaves other chords with F or / alone', () => {
      renderModal({ initialGroup: 'keyboard' })
      const nav = screen.getByRole('navigation', { name: 'Settings groups' })
      const rail = within(nav).getByRole('button', { name: 'Keyboard' })
      for (const key of [
        { key: 'f', ...mod, altKey: true },
        { key: 'F', ...mod, shiftKey: true },
        { key: 'f', ctrlKey: true, metaKey: true },
        { key: 'f' },
        { key: '/', ctrlKey: true },
        { key: '/', metaKey: true },
      ]) {
        rail.focus()
        expect(fireEvent.keyDown(rail, key)).toBe(true)
        expect(rail).toHaveFocus()
      }
      // / from no element in particular (the page itself)
      expect(fireEvent.keyDown(document, { key: '/' })).toBe(false)
      expect(box()).toHaveFocus()
    })

    it('takes Cmd+F, not Ctrl+F, on Apple platforms', () => {
      const platform = vi
        .spyOn(navigator, 'platform', 'get')
        .mockReturnValue('MacIntel')
      try {
        renderModal({ initialGroup: 'keyboard' })
        const nav = screen.getByRole('navigation', { name: 'Settings groups' })
        const rail = within(nav).getByRole('button', { name: 'Keyboard' })
        rail.focus()
        expect(fireEvent.keyDown(rail, { key: 'f', ctrlKey: true })).toBe(true)
        expect(rail).toHaveFocus()
        expect(fireEvent.keyDown(rail, { key: 'f', metaKey: true })).toBe(false)
        expect(box()).toHaveFocus()
      } finally {
        platform.mockRestore()
      }
    })

    it('takes the ring off the row landed on after a moment', async () => {
      renderModal()
      type('copy select')
      fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }))
      expect(row('settings.copyOnSelect')).toHaveAttribute('data-landed')
      await waitFor(
        () =>
          expect(row('settings.copyOnSelect')).not.toHaveAttribute(
            'data-landed',
          ),
        { timeout: 3000 },
      )
    })

    it('empties the box on Escape, then closes on the next', () => {
      const { onClose } = renderModal()
      type('font')
      // The dialog gets no close request
      expect(fireEvent.keyDown(box(), { key: 'Escape' })).toBe(false)
      expect(box()).toHaveValue('')
      expect(box()).toHaveFocus()
      expect(fireEvent.keyDown(box(), { key: 'Escape' })).toBe(true)
      fireEvent(document.querySelector('dialog')!, new Event('cancel'))
      expect(onClose).toHaveBeenCalled()
    })

    it('empties a box of blanks only on Escape, staying open', () => {
      const { onClose } = renderModal()
      type('   ')
      expect(fireEvent.keyDown(box(), { key: 'Escape' })).toBe(false)
      expect(box()).toHaveValue('')
      expect(onClose).not.toHaveBeenCalled()
    })

    it('announces that nothing matches in a live region there all along', () => {
      renderModal()
      const status = screen.getByRole('status')
      expect(status).toHaveAttribute('aria-live', 'polite')
      expect(status).toBeEmptyDOMElement()
      type('font')
      expect(status).toBeEmptyDOMElement()
      type('zzzz')
      expect(screen.getByRole('status')).toBe(status)
      expect(status).toHaveTextContent('No settings match')
      type('')
      expect(status).toBeEmptyDOMElement()
    })

    it('leaves an Escape that ends an IME composition alone', () => {
      renderModal()
      type('font')
      fireEvent.keyDown(box(), { key: 'Escape', isComposing: true })
      expect(box()).toHaveValue('font')
    })

    it('starts over empty at each opening', () => {
      const { rerender, onClose, onUpdateSetting } = renderModal()
      type('font')
      const props = {
        onClose,
        onUpdateSetting,
        settings: DEFAULT_SETTINGS,
      }
      rerender(<SettingsModal {...props} isOpen={false} />)
      rerender(<SettingsModal {...props} isOpen />)
      expect(box()).toHaveValue('')
    })
  })

  describe('Notify when an agent needs me', () => {
    const NAME = 'Notify when an agent needs me'
    beforeEach(() => {
      notify.needsHomeScreenApp.mockReturnValue(false)
      notify.notificationSupport.mockReturnValue('default')
      notify.notifyWorkerReady.mockResolvedValue(true)
      notify.requestNotify.mockResolvedValue('granted')
    })

    async function renderReady(settings: Partial<Settings> = {}) {
      const r = renderModal({ settings: { ...DEFAULT_SETTINGS, ...settings } })
      const sw = screen.getByRole('switch', { name: NAME })
      await waitFor(() => expect(notify.notifyWorkerReady).toHaveBeenCalled())
      await act(async () => {})
      return { ...r, sw }
    }

    it('is hidden where notifications are unsupported', () => {
      notify.notificationSupport.mockReturnValue('unsupported')
      renderModal()
      expect(screen.queryByRole('switch', { name: NAME })).toBeNull()
    })

    it('offers the finished-turn choice without notifications', () => {
      notify.notificationSupport.mockReturnValue('unsupported')
      const { onUpdateSetting } = renderModal({
        settings: { ...DEFAULT_SETTINGS, notifyDone: 'long' },
      })
      const group = screen.getByRole('radiogroup', {
        name: 'When a turn finishes',
      })
      expect(
        within(group).getByRole('radio', { name: 'Long turns' }),
      ).toBeChecked()
      fireEvent.click(within(group).getByRole('radio', { name: 'Off' }))
      expect(onUpdateSetting).toHaveBeenCalledWith('notifyDone', 'off')
      // The banner needs no permission either
      fireEvent.click(screen.getByRole('switch', { name: 'Alert in the app' }))
      expect(onUpdateSetting).toHaveBeenCalledWith('inAppAlerts', false)
    })

    it('asks for the permission, then turns on', async () => {
      const { sw, onUpdateSetting } = await renderReady()
      await waitFor(() => expect(sw).not.toBeDisabled())
      await act(async () => fireEvent.click(sw))
      await waitFor(() =>
        expect(onUpdateSetting).toHaveBeenCalledWith('notifyAgents', true),
      )
      expect(notify.requestNotify).toHaveBeenCalled()
    })

    it('subscribes to push in the same click when the server sends it', async () => {
      const order: string[] = []
      const onEnableNotify = vi.fn(async () => {
        order.push('subscribe')
      })
      const onUpdateSetting = vi.fn(() => order.push('setting'))
      renderModal({ pushAvailable: true, onEnableNotify, onUpdateSetting })
      const sw = screen.getByRole('switch', { name: NAME })
      await waitFor(() => expect(sw).not.toBeDisabled())
      await act(async () => fireEvent.click(sw))
      await waitFor(() => expect(order).toEqual(['subscribe', 'setting']))
    })

    it('leaves push alone when the server does not send it', async () => {
      const onEnableNotify = vi.fn(async () => {})
      renderModal({ onEnableNotify })
      const sw = screen.getByRole('switch', { name: NAME })
      await waitFor(() => expect(sw).not.toBeDisabled())
      await act(async () => fireEvent.click(sw))
      expect(onEnableNotify).not.toHaveBeenCalled()
    })

    it('unsubscribes when turned off', async () => {
      notify.notificationSupport.mockReturnValue('granted')
      const onDisableNotify = vi.fn()
      renderModal({
        settings: { ...DEFAULT_SETTINGS, notifyAgents: true },
        onDisableNotify,
      })
      await act(async () =>
        fireEvent.click(screen.getByRole('switch', { name: NAME })),
      )
      expect(onDisableNotify).toHaveBeenCalled()
    })

    it('points iOS browsers to the Home Screen app', async () => {
      notify.notificationSupport.mockReturnValue('unsupported')
      notify.needsHomeScreenApp.mockReturnValue(true)
      const { sw } = await renderReady()
      expect(
        screen.getByText(
          'iPhone/iPad: works only from the Home Screen app (iOS 16.4+)',
        ),
      ).toBeInTheDocument()
      expect(sw).toBeDisabled()
    })

    it('stays off when the permission is not given', async () => {
      notify.requestNotify.mockResolvedValue('denied')
      const { sw, onUpdateSetting } = await renderReady()
      await act(async () => fireEvent.click(sw))
      expect(onUpdateSetting).not.toHaveBeenCalled()
      expect(
        screen.getByText('Blocked in browser settings'),
      ).toBeInTheDocument()
      expect(sw).toBeDisabled()
    })

    it('turns off without asking', async () => {
      notify.notificationSupport.mockReturnValue('granted')
      const { sw, onUpdateSetting } = await renderReady({ notifyAgents: true })
      expect(sw).toHaveAttribute('aria-checked', 'true')
      await act(async () => fireEvent.click(sw))
      expect(notify.requestNotify).not.toHaveBeenCalled()
      expect(onUpdateSetting).toHaveBeenCalledWith('notifyAgents', false)
    })

    it('reads as off and blocked once the browser denies it', async () => {
      notify.notificationSupport.mockReturnValue('denied')
      const { sw } = await renderReady({ notifyAgents: true })
      expect(sw).toHaveAttribute('aria-checked', 'false')
      expect(sw).toBeDisabled()
      expect(
        screen.getByText('Blocked in browser settings'),
      ).toBeInTheDocument()
    })

    it('asks for a reload while an older worker is active', async () => {
      notify.notifyWorkerReady.mockResolvedValue(false)
      const { sw } = await renderReady()
      expect(screen.getByText('Reload to turn on')).toBeInTheDocument()
      expect(sw).toBeDisabled()
    })

    it('ignores the worker answer after closing', async () => {
      let answer = (_: boolean) => {}
      notify.notifyWorkerReady.mockReturnValue(
        new Promise((r) => {
          answer = r
        }),
      )
      const { unmount } = renderModal()
      unmount()
      await act(async () => answer(false))
    })
  })
})

describe('SettingsModal for a view-only device or with devices', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi
      .fn()
      .mockImplementation(function (this: HTMLDialogElement) {
        this.removeAttribute('hidden')
        this.style.display = 'block'
      })
    HTMLDialogElement.prototype.close = vi.fn().mockImplementation(function (
      this: HTMLDialogElement,
    ) {
      this.style.display = 'none'
    })
    notify.notificationSupport.mockReturnValue('default')
    notify.notifyWorkerReady.mockResolvedValue(true)
  })

  const renderWith = (props: Record<string, unknown>) =>
    render(
      <SettingsModal
        isOpen
        onClose={vi.fn()}
        settings={DEFAULT_SETTINGS}
        onUpdateSetting={vi.fn()}
        {...props}
      />,
      { wrapper: ThemeProvider },
    )

  it('has no Devices & sign-in group unless the server offers a part of it', () => {
    renderWith({})
    expect(
      screen.queryByRole('button', { name: 'Devices & sign-in' }),
    ).toBeNull()
    // Connections still heads Machines
    expect(screen.getByText('Connections')).toBeInTheDocument()
  })

  it('has the LAN network group once the server tells its networks', () => {
    const { unmount } = renderWith({ lanVersion: 'n1' })
    expect(lan.calls.at(-1)?.slice(0, 2)).toEqual([true, 'n1 0'])
    expect(screen.queryByTestId('lan-network-section')).toBeNull()
    unmount()
    lan.view = { state: 'trusted' }
    try {
      const full = renderWith({ initialGroup: 'lan' })
      expect(screen.getByTestId('lan-network-section')).toBeInTheDocument()
      full.unmount()
      // A view-only device is told nothing of them
      renderWith({ readOnly: true })
      expect(screen.queryByTestId('lan-network-section')).toBeNull()
      expect(lan.calls.at(-1)?.[0]).toBe(false)
    } finally {
      lan.view = null
    }
  })

  it('reads the LAN networks again once the start options are applied', () => {
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderWith({ initialGroup: 'server' })
      expect(lan.calls.at(-1)?.[1]).toBe(' 0')
      fireEvent.click(screen.getByRole('button', { name: 'Options applied' }))
      expect(lan.calls.at(-1)?.[1]).toBe(' 1')
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('reads the state and options again after a move to another backend', () => {
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderWith({ initialGroup: 'server' })
      const reads = () =>
        ['server-section', 'backend-card', 'start-options-section'].map(
          (id) => screen.getByTestId(id).dataset.reread,
        )
      expect(reads()).toEqual(['0', '0', '0'])
      fireEvent.click(screen.getByRole('button', { name: 'Backend moved' }))
      expect(reads()).toEqual(['1', '0', '1'])
      // The form reads its own options again after Apply
      fireEvent.click(screen.getByRole('button', { name: 'Options applied' }))
      expect(reads()).toEqual(['2', '1', '1'])
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('only lists the machines in a browser', () => {
    renderWith({
      initialGroup: 'machines',
      readOnly: true,
      machines: [{ id: 'a', label: 'Box', status: 'online' }],
    })
    const list = screen.getByTestId('machine-list-section')
    expect(list).toHaveAttribute('data-count', '1')
    expect(list).toHaveAttribute('data-read-only', 'true')
    expect(screen.queryByTestId('machines-section')).toBeNull()
    cleanup()
    renderWith({ initialGroup: 'machines' })
    expect(screen.getByTestId('machine-list-section')).toHaveAttribute(
      'data-count',
      '0',
    )
    cleanup()
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderWith({ initialGroup: 'machines' })
      expect(screen.getByTestId('machines-section')).toBeInTheDocument()
      expect(screen.queryByTestId('machine-list-section')).toBeNull()
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  // The rail top to bottom: a page by its id, a run's heading by its text,
  // and the gap before the last run
  const railItems = () =>
    [
      ...screen.getByRole('navigation', { name: 'Settings groups' }).children,
    ].map((el) =>
      el.hasAttribute('data-cluster-heading')
        ? `# ${el.textContent}`
        : (el.getAttribute('data-group-button') ?? '-'),
    )

  it('heads the Agents and Connections runs of pages in the rail, not the first or last', () => {
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderWith({
        devices: true,
        templates: true,
        agentStartModes: 'all',
        onShowWelcome: vi.fn(),
        updates: {
          server: null,
          stale: false,
          reloading: false,
          onReload: vi.fn(),
        },
      })
      expect(railItems()).toEqual([
        'appearance',
        'layout',
        'chat',
        'terminal',
        'keyboard',
        'notifications',
        'files',
        '# Agents',
        'permissions',
        'agentStart',
        'usage',
        'claudeQuestions',
        'automation',
        'templates',
        'skills',
        '# Connections',
        'server',
        'machines',
        'devices',
        'desktopApp',
        '-',
        'data',
        'about',
      ])
      // A screen reader hears the pages, not the headings between them
      for (const heading of document.querySelectorAll('[data-cluster-heading]'))
        expect(heading).toHaveAttribute('aria-hidden', 'true')
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('keeps the extra start flags on a page of the Agents run, in the desktop app only', () => {
    renderWith({})
    expect(railItems()).not.toContain('agentStart')
    expect(screen.queryByTestId('agent-start-flags-section')).toBeNull()
    cleanup()
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderWith({})
      expect(
        screen.getByTestId('agent-start-flags-section').closest('[data-group]'),
      ).toHaveAttribute('data-group', 'agentStart')
      expect(
        screen.getByTestId('desktop-app-section').closest('[data-group]'),
      ).toHaveAttribute('data-group', 'desktopApp')
      // A server too old for the flags, or one that does not let this
      // client change them: no page at all
      cleanup()
      startFlags.shown = false
      renderWith({})
      expect(railItems()).not.toContain('agentStart')
      expect(railItems()).toContain('desktopApp')
    } finally {
      startFlags.shown = true
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('keeps "No settings match" to the themes another tab adds and deletes', () => {
    render(
      <SettingsModal
        isOpen
        onClose={vi.fn()}
        settings={DEFAULT_SETTINGS}
        onUpdateSetting={vi.fn()}
      />,
      { wrapper: ThemeProvider },
    )
    fireEvent.change(
      screen.getByRole('searchbox', { name: 'Search settings' }),
      { target: { value: 'zzdusk' } },
    )
    expect(screen.getByRole('status')).toHaveTextContent('No settings match')
    const side = { background: '#181613', foreground: '#d8d0c3' }
    act(() => {
      writeCustomThemes({ a: { name: 'Zzdusk', dark: side } })
    })
    expect(screen.queryByText('No settings match')).toBeNull()
    act(() => {
      writeCustomThemes({ a: null })
    })
    expect(screen.getByText('No settings match')).toBeInTheDocument()
  })

  it('drops "No settings match" when the LAN networks are read during a search', () => {
    const props = {
      isOpen: true,
      onClose: vi.fn(),
      settings: DEFAULT_SETTINGS,
      onUpdateSetting: vi.fn(),
    }
    try {
      const { rerender } = render(<SettingsModal {...props} />, {
        wrapper: ThemeProvider,
      })
      fireEvent.change(
        screen.getByRole('searchbox', { name: 'Search settings' }),
        { target: { value: 'wifi' } },
      )
      expect(screen.getByRole('status')).toHaveTextContent('No settings match')
      lan.view = { state: 'trusted' }
      rerender(<SettingsModal {...props} />)
      expect(screen.getByTestId('lan-network-section')).toBeInTheDocument()
      expect(screen.queryByText('No settings match')).toBeNull()
    } finally {
      lan.view = null
    }
  })

  it('drops "No settings match" when the Starting agents page comes in during a search', () => {
    desktop.isDesktop.mockReturnValue(true)
    startFlags.shown = false
    try {
      const props = {
        isOpen: true,
        onClose: vi.fn(),
        settings: DEFAULT_SETTINGS,
        onUpdateSetting: vi.fn(),
      }
      const { rerender } = render(<SettingsModal {...props} />, {
        wrapper: ThemeProvider,
      })
      fireEvent.change(
        screen.getByRole('searchbox', { name: 'Search settings' }),
        { target: { value: 'start flags' } },
      )
      expect(screen.getByText('No settings match')).toBeInTheDocument()
      // The read answers: the page, and with it a result
      startFlags.shown = true
      rerender(<SettingsModal {...props} />)
      expect(screen.queryByText('No settings match')).toBeNull()
    } finally {
      startFlags.shown = true
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('has Automation for this server or the open machine, not for a view-only device', () => {
    const { unmount } = renderWith({})
    fireEvent.click(screen.getByRole('button', { name: 'Automation' }))
    expect(screen.getByTestId('dispatch-section')).toHaveAttribute(
      'data-machine',
      '',
    )
    unmount()
    const { unmount: done } = renderWith({
      machine: 'pi',
      updates: {
        server: null,
        stale: false,
        reloading: false,
        onReload: vi.fn(),
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Automation' }))
    const section = screen.getByTestId('dispatch-section')
    expect(section).toHaveAttribute('data-machine', 'pi')
    // A machine too old for it: its updates are on the About page
    fireEvent.click(section)
    expect(
      document.querySelector('[data-group-button="about"]'),
    ).toHaveAttribute('aria-current')
    // From the search results too: the search ends, so About shows
    const box = screen.getByRole('searchbox', { name: 'Search settings' })
    fireEvent.change(box, { target: { value: 'automation' } })
    fireEvent.click(screen.getByTestId('dispatch-section'))
    expect(box).toHaveValue('')
    expect(
      document.querySelector('[data-group-button="about"]'),
    ).toHaveAttribute('aria-current')
    done()
    renderWith({ readOnly: true })
    expect(screen.queryByRole('button', { name: 'Automation' })).toBeNull()
  })

  it('has only Machines and Devices & sign-in under Connections in a browser', () => {
    renderWith({ devices: true })
    const items = railItems()
    expect(items.slice(items.indexOf('# Connections'))).toEqual([
      '# Connections',
      'machines',
      'devices',
      '-',
      'data',
    ])
  })

  it('drops the headings while searching: the results have their own', () => {
    renderWith({ devices: true })
    fireEvent.change(
      screen.getByRole('searchbox', { name: 'Search settings' }),
      {
        target: { value: 'tab' },
      },
    )
    expect(document.querySelector('[data-cluster-heading]')).toBeNull()
    expect(railItems()).not.toContain('-')
  })

  it('keeps Notifications for a view-only device, without the switch that subscribes it', async () => {
    renderWith({ readOnly: true, tasks: true })
    await act(async () => {})
    fireEvent.click(screen.getByRole('button', { name: 'Notifications' }))
    const page = document.querySelector<HTMLElement>(
      '[data-group="notifications"]',
    )!
    expect(
      within(page).getByRole('switch', { name: 'Alert in the app' }),
    ).toBeInTheDocument()
    expect(
      within(page).queryByRole('switch', {
        name: 'Notify when an agent needs me',
      }),
    ).toBeNull()
    expect(screen.queryByRole('button', { name: 'Tasks' })).toBeNull()
  })

  it.each([
    ['notifications', 'Notifications'],
    ['about', 'About'],
    ['templates', 'Prompt templates'],
    ['devices', 'Devices & sign-in'],
    ['shortcuts', 'Shortcuts'],
    ['usage', 'Usage'],
  ] as const)('opens straight at %s', (initialGroup, name) => {
    renderWith({
      initialGroup,
      templates: true,
      devices: true,
      updates: {
        server: null,
        stale: false,
        reloading: false,
        onReload: vi.fn(),
      },
      shortcuts: [
        { id: 'app.help', title: 'Show help', category: 'App', run: vi.fn() },
      ],
    })
    expect(screen.getByRole('button', { name })).toHaveAttribute(
      'aria-current',
      'true',
    )
  })

  it('shows the Shortcuts group after Keyboard on desktop only', () => {
    const { unmount } = renderWith({})
    expect(screen.queryByRole('button', { name: 'Shortcuts' })).toBeNull()
    unmount()
    renderWith({
      shortcuts: [
        {
          id: 'app.help',
          title: 'Show help',
          category: 'App',
          run: vi.fn(),
        },
      ],
      initialGroup: 'shortcuts',
    })
    const rail = screen.getByRole('navigation', { name: 'Settings groups' })
    const names = within(rail)
      .getAllByRole('button')
      .map((b) => b.textContent)
    expect(names.indexOf('Shortcuts')).toBe(names.indexOf('Keyboard') + 1)
    expect(screen.getByRole('button', { name: 'Shortcuts' })).toHaveAttribute(
      'aria-current',
      'true',
    )
    expect(
      screen.getByRole('button', { name: 'Change the key of Show help' }),
    ).toBeVisible()
  })

  it('shows the Devices group with the section in it', () => {
    renderWith({ devices: true })
    fireEvent.click(screen.getByRole('button', { name: 'Devices & sign-in' }))
    expect(
      screen.getByRole('region', { name: 'Paired devices' }),
    ).toContainElement(screen.getByTestId('devices-section'))
    expect(
      screen.queryByRole('region', { name: 'Signed-in browsers' }),
    ).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Go to the options' }),
    ).toBeNull()
  })

  it('reads the paired devices again once a browser beside them is signed out', () => {
    renderWith({ devices: true, signins: true })
    fireEvent.click(screen.getByRole('button', { name: 'Devices & sign-in' }))
    const list = screen.getByTestId('devices-section')
    expect(list).toHaveAttribute('data-reload', '0')
    fireEvent.click(
      screen.getByRole('button', { name: 'SignOutAnotherBrowser' }),
    )
    expect(list).toHaveAttribute('data-reload', '1')
  })

  it('in the desktop app, pairing points to Termote on this computer', () => {
    desktop.isDesktop.mockReturnValue(true)
    try {
      renderWith({ devices: true })
      // Pairing a phone lives in Devices: no group of its own
      expect(
        screen.queryByRole('button', { name: 'Open on your phone' }),
      ).toBeNull()
      fireEvent.click(screen.getByRole('button', { name: 'Devices & sign-in' }))
      fireEvent.click(screen.getByRole('button', { name: 'Go to the options' }))
      expect(
        screen.getByRole('button', { name: 'Termote on this computer' }),
      ).toHaveAttribute('aria-current', 'true')
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('shows the signed-in browsers only when the server offers them', () => {
    const { unmount } = renderWith({ devices: true })
    fireEvent.click(screen.getByRole('button', { name: 'Devices & sign-in' }))
    expect(
      screen.queryByRole('region', { name: 'Signed-in browsers' }),
    ).toBeNull()
    unmount()
    const onLogout = vi.fn()
    renderWith({ signins: true, onLogout })
    fireEvent.click(screen.getByRole('button', { name: 'Devices & sign-in' }))
    expect(
      screen.getByRole('region', { name: 'Signed-in browsers' }),
    ).toContainElement(screen.getByTestId('signins-section'))
    expect(screen.queryByRole('region', { name: 'Paired devices' })).toBeNull()
    // Signing this browser out is the app's Log out
    fireEvent.click(screen.getByTestId('signins-section'))
    expect(onLogout).toHaveBeenCalledTimes(1)
  })

  it('offers Sign out in the desktop app only, with both ways to sign out', () => {
    const onLogout = vi.fn()
    const onLogoutClear = vi.fn()
    const { unmount } = renderWith({ onLogout, onLogoutClear })
    // A browser signs out from the header's menu
    expect(
      screen.queryByRole('button', { name: 'Devices & sign-in' }),
    ).toBeNull()
    unmount()
    desktop.isDesktop.mockReturnValue(true)
    try {
      const { unmount: unmountNoAuth } = renderWith({ onLogout })
      // No sign-in on the server: nothing to sign out of
      expect(
        screen.queryByRole('button', { name: 'Devices & sign-in' }),
      ).toBeNull()
      unmountNoAuth()
      renderWith({ onLogout, onLogoutClear })
      fireEvent.click(screen.getByRole('button', { name: 'Devices & sign-in' }))
      expect(screen.getByRole('region', { name: 'Sign out' })).toBeVisible()
      fireEvent.click(screen.getByRole('button', { name: 'Log out' }))
      expect(onLogout).toHaveBeenCalledTimes(1)
      fireEvent.click(screen.getByRole('button', { name: 'Log out and clear' }))
      expect(onLogoutClear).toHaveBeenCalledTimes(1)
    } finally {
      desktop.isDesktop.mockReturnValue(false)
    }
  })

  it('shows the Prompt templates group only when the server keeps them', () => {
    const { unmount } = renderWith({})
    expect(
      screen.queryByRole('button', { name: 'Prompt templates' }),
    ).toBeNull()
    unmount()
    renderWith({ templates: true, readOnly: true })
    fireEvent.click(screen.getByRole('button', { name: 'Prompt templates' }))
    expect(screen.getByTestId('templates-section')).toHaveAttribute(
      'data-read-only',
      'true',
    )
  })

  it('shows the Tasks group only to a full device whose server has tasks', () => {
    const { unmount } = renderWith({})
    expect(screen.queryByRole('button', { name: 'Tasks' })).toBeNull()
    unmount()
    const view = renderWith({ tasks: true, userTasks: true, readOnly: true })
    expect(screen.queryByRole('button', { name: 'Tasks' })).toBeNull()
    view.unmount()
    renderWith({ tasks: true })
    expect(screen.getByRole('button', { name: 'Tasks' })).toBeInTheDocument()
  })

  it('the Tasks group offers the history read for Send to agent with tasks', () => {
    const onUpdateSetting = vi.fn()
    renderWith({ tasks: true, onUpdateSetting })
    fireEvent.click(screen.getByRole('button', { name: 'Tasks' }))
    const select = screen.getByRole('combobox', {
      name: 'History read for Send to agent',
    })
    expect(select).toHaveValue('400')
    expect(
      Array.from((select as HTMLSelectElement).options).map((o) => o.text),
    ).toEqual([
      '100 lines',
      '200 lines',
      '400 lines',
      '1000 lines',
      '2000 lines',
      '5000 lines',
    ])
    fireEvent.change(select, { target: { value: '1000' } })
    expect(onUpdateSetting).toHaveBeenCalledWith('taskHistoryLines', 1000)
    expect(screen.queryByTestId('user-tasks-section')).toBeNull()
  })

  it('the Tasks group turns the Tasks view off and on with tasks', () => {
    const onUpdateSetting = vi.fn()
    renderWith({ tasks: true, onUpdateSetting })
    fireEvent.click(screen.getByRole('button', { name: 'Tasks' }))
    const toggle = screen.getByRole('switch', { name: 'Show Tasks' })
    expect(toggle).toBeChecked()
    fireEvent.click(toggle)
    expect(onUpdateSetting).toHaveBeenCalledWith('showTasksView', false)
  })

  it('the Tasks group lists the user tasks, without the history select, with userTasks only', () => {
    renderWith({ userTasks: true })
    fireEvent.click(screen.getByRole('button', { name: 'Tasks' }))
    expect(screen.getByTestId('user-tasks-section')).toBeInTheDocument()
    expect(screen.queryByRole('switch', { name: 'Show Tasks' })).toBeNull()
    expect(
      screen.queryByRole('combobox', {
        name: 'History read for Send to agent',
      }),
    ).toBeNull()
  })

  it('offers notifications to a full device', async () => {
    renderWith({})
    await waitFor(() => expect(notify.notifyWorkerReady).toHaveBeenCalled())
    expect(
      screen.getByRole('switch', { name: 'Notify when an agent needs me' }),
    ).toBeInTheDocument()
  })

  it('a view-only device still picks which finished turns notify it', async () => {
    renderWith({ readOnly: true })
    await act(async () => {})
    expect(
      screen.getByRole('radiogroup', { name: 'When a turn finishes' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('switch', { name: 'Alert in the app' }),
    ).toBeInTheDocument()
  })

  it('a view-only device gets no notification switch, since that would subscribe it to Web Push', async () => {
    renderWith({ readOnly: true })
    await act(async () => {})
    expect(
      screen.queryByRole('switch', { name: 'Notify when an agent needs me' }),
    ).toBeNull()
    expect(notify.notifyWorkerReady).not.toHaveBeenCalled()
  })
})

describe('SettingsModal on a phone', () => {
  const desktopMatchMedia = window.matchMedia
  // The width listeners, to cross the 768px line while open
  const widthListeners = new Set<(e: { matches: boolean }) => void>()
  let phone = true

  beforeEach(() => {
    phone = true
    widthListeners.clear()
    type Listener = (e: { matches: boolean }) => void
    window.matchMedia = ((query: string) => ({
      ...desktopMatchMedia(query),
      matches: query === '(max-width: 767px)' && phone,
      addEventListener: (_: string, fn: Listener) => {
        if (query === '(max-width: 767px)') widthListeners.add(fn)
      },
      removeEventListener: (_: string, fn: Listener) => {
        widthListeners.delete(fn)
      },
    })) as unknown as typeof window.matchMedia
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
  })
  afterEach(async () => {
    window.matchMedia = desktopMatchMedia
    // Unmounted inside a group, a test leaves a Back in flight: the next
    // one starts once it has landed
    cleanup()
    await waitFor(() => expect(viewerClosing()).toBe(false))
  })

  const setPhone = (on: boolean) =>
    act(() => {
      phone = on
      for (const fn of widthListeners) fn({ matches: on })
    })

  function renderPhone(
    overrides: Partial<Parameters<typeof SettingsModal>[0]> = {},
  ) {
    const onClose = vi.fn()
    const props = {
      isOpen: true,
      onClose,
      settings: DEFAULT_SETTINGS,
      onUpdateSetting: vi.fn(),
      ...overrides,
    }
    const view = render(<SettingsModal {...props} />, {
      wrapper: ThemeProvider,
    })
    return { ...view, onClose, props }
  }

  it('puts a hidden icon before every group in the list', () => {
    renderPhone()
    const buttons = document.querySelectorAll('[data-group-button]')
    expect(buttons.length).toBeGreaterThan(1)
    for (const b of buttons) {
      expect(b.firstElementChild?.tagName.toLowerCase()).toBe('svg')
      expect(b.firstElementChild).toHaveAttribute('aria-hidden', 'true')
    }
  })

  const list = () =>
    screen.queryByRole('navigation', { name: 'Settings groups' })

  it('lists the pages in a card for each run, the middle two headed', () => {
    renderPhone({ devices: true, onShowWelcome: vi.fn() })
    const cards = [...list()!.children] as HTMLElement[]
    expect(
      cards.map(
        (c) => c.querySelector('[data-cluster-heading]')?.textContent ?? null,
      ),
    ).toEqual([null, 'Agents', 'Connections', null])
    expect(
      [...cards[3].querySelectorAll('[data-group-button]')].map((b) =>
        b.getAttribute('data-group-button'),
      ),
    ).toEqual(['data', 'about'])
    expect(
      within(cards[1]).getByRole('button', { name: 'Usage' }),
    ).toBeInTheDocument()
  })
  const back = () => screen.queryByRole('button', { name: 'Back to Settings' })
  // Back from the history: pops the group's entry, as a gesture would
  const historyBack = async () => {
    await act(async () => {
      window.history.back()
      await new Promise((r) => setTimeout(r, 20))
    })
  }

  it('opens at the list of groups, with no rows of any', () => {
    renderPhone()
    expect(list()).toBeInTheDocument()
    expect(screen.queryByRole('region')).toBeNull()
    expect(screen.queryByRole('radiogroup')).toBeNull()
    expect(back()).toBeNull()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Settings' }),
    ).toBeInTheDocument()
    // No group is "current" in a list that only opens them
    expect(
      within(list()!).getByRole('button', { name: 'Keyboard' }),
    ).not.toHaveAttribute('aria-current')
  })

  it.each([
    ['dark', 'Neutral · Dracula · Dark · Auto'],
    ['light', 'Neutral · One Light · Light · Auto'],
  ])('sums up Appearance with the color theme of the %s mode', (mode, text) => {
    localStorage.setItem('termote-theme', mode)
    renderPhone({
      settings: {
        ...DEFAULT_SETTINGS,
        darkTheme: 'dracula',
        lightTheme: 'one-light',
      },
    })
    expect(
      within(list()!).getByRole('button', { name: 'Appearance' }),
    ).toHaveAccessibleDescription(text)
  })

  it('sums up Appearance and Keyboard under their names', () => {
    localStorage.setItem('termote-theme', 'dark')
    renderPhone({
      settings: {
        ...DEFAULT_SETTINGS,
        uiStyle: 'terminal',
        uiAccent: 'pink',
        language: 'vi',
        imeSendBehavior: 'send-enter',
      },
    })
    const nav = list()!
    expect(
      within(nav).getByRole('button', { name: 'Appearance' }),
    ).toHaveAccessibleDescription('Terminal · Pink · Dark · Tiếng Việt')
    expect(
      within(nav).getByRole('button', { name: 'Keyboard' }),
    ).toHaveAccessibleDescription('Send + Enter')
    expect(
      within(nav).getByRole('button', { name: 'Sidebar & tabs' }),
    ).not.toHaveAttribute('aria-describedby')
  })

  it('opens one group with a way back, and goes back to the list on ‹', async () => {
    const before = window.history.length
    renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    expect(list()).toBeNull()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Keyboard' }),
    ).toBeInTheDocument()
    expect(screen.getAllByRole('region')).toHaveLength(1)
    expect(
      screen.getByRole('radiogroup', { name: 'Text input send behavior' }),
    ).toBeInTheDocument()
    // A phone sends a chat message with its button, never a key
    expect(
      screen.queryByRole('radiogroup', {
        name: 'Send messages and comments with',
      }),
    ).toBeNull()
    expect(window.history.length).toBe(before + 1)

    fireEvent.click(back()!)
    await waitFor(() => expect(list()).toBeInTheDocument())
    // Focus is back on the group just left
    expect(
      within(list()!).getByRole('button', { name: 'Keyboard' }),
    ).toHaveFocus()
    expect(screen.queryByRole('region')).toBeNull()
  })

  it('opens the folded theme a search found, in the results and after', () => {
    localStorage.setItem('termote-theme', 'dark')
    renderPhone()
    fireEvent.change(screen.getByRole('searchbox'), {
      target: { value: 'gruvbox light' },
    })
    const theme = () => screen.getByRole('radio', { name: 'Gruvbox Light' })
    expect(theme()).toBeVisible()
    fireEvent.click(document.querySelector('[data-search-group="appearance"]')!)
    expect(back()).toBeInTheDocument()
    expect(theme()).toBeVisible()
  })

  it('leaves the session tabs switch free with a compact sidebar saved', () => {
    renderPhone({
      settings: { ...DEFAULT_SETTINGS, sidebarLayout: 'compact' },
    })
    fireEvent.click(
      within(list()!).getByRole('button', { name: 'Sidebar & tabs' }),
    )
    const tabs = screen.getByRole('switch', { name: 'Show session tabs' })
    expect(tabs).toBeEnabled()
    expect(tabs).toHaveAttribute('aria-checked', 'false')
    expect(
      screen.getByRole('switch', { name: 'Blocked sessions first' }),
    ).toBeEnabled()
  })

  it('offers no key toolbar switch, a phone always showing the keys', () => {
    renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    expect(
      screen.getByRole('switch', { name: 'Toolbar default expanded' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('switch', { name: 'Show key toolbar' }),
    ).toBeNull()
  })

  it('offers no toolbar position, the phone header keeping its own', () => {
    renderPhone()
    fireEvent.click(
      within(list()!).getByRole('button', { name: 'Sidebar & tabs' }),
    )
    expect(
      screen.getByRole('switch', { name: 'Show session tabs' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('radiogroup', { name: 'Toolbar position' }),
    ).toBeNull()
  })

  it('goes back to the list on Back of the history, staying open', async () => {
    const { onClose } = renderPhone()
    fireEvent.click(
      within(list()!).getByRole('button', { name: 'Sidebar & tabs' }),
    )
    expect(back()).toBeInTheDocument()
    await historyBack()
    await waitFor(() => expect(list()).toBeInTheDocument())
    expect(onClose).not.toHaveBeenCalled()
    expect(back()).toBeNull()
  })

  it('waits for the Back of the group just left before opening another', async () => {
    const { rerender, props } = renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    const length = window.history.length
    // Closed from inside a group, then opened again before the Back that
    // takes its entry off has landed: a tap only names the group meanwhile
    rerender(<SettingsModal {...props} isOpen={false} />)
    rerender(<SettingsModal {...props} isOpen />)
    fireEvent.click(within(list()!).getByRole('button', { name: 'Terminal' }))
    fireEvent.click(
      within(list()!).getByRole('button', { name: 'Sidebar & tabs' }),
    )
    expect(list()).toBeInTheDocument()
    await waitFor(() =>
      expect(
        screen.getByRole('heading', { level: 2, name: 'Sidebar & tabs' }),
      ).toBeInTheDocument(),
    )
    // One entry of its own on top, not one under the old: Back leaves it
    expect(window.history.state).toHaveProperty('termoteViewer')
    expect(window.history.length).toBe(length)
    await historyBack()
    await waitFor(() => expect(list()).toBeInTheDocument())
  })

  const cancel = () =>
    fireEvent(document.querySelector('dialog')!, new Event('cancel'))

  it('closes on Escape from inside a group', () => {
    const { onClose } = renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    // The key, then the close request it makes
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
    cancel()
    expect(onClose).toHaveBeenCalled()
  })

  it("goes back to the list on Android's Back, a close request without Escape", async () => {
    const { onClose } = renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    cancel()
    await waitFor(() => expect(list()).toBeInTheDocument())
    expect(onClose).not.toHaveBeenCalled()
    // At the list it closes Settings
    cancel()
    expect(onClose).toHaveBeenCalled()
  })

  it('focuses the way back once a group opens from the list', () => {
    renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    expect(back()).toHaveFocus()
  })

  it('moves focus without a ring after a tap, with one after a key', async () => {
    const focus = vi.spyOn(HTMLElement.prototype, 'focus')
    try {
      renderPhone()
      // A tap: Safari would ring whatever focus() reaches after a touch
      fireEvent.click(
        within(list()!).getByRole('button', { name: 'Keyboard' }),
        {
          detail: 1,
        },
      )
      expect(back()).toHaveFocus()
      expect(focus).toHaveBeenLastCalledWith({ focusVisible: false })
      fireEvent.click(back()!, { detail: 1 })
      await waitFor(() => expect(list()).toBeInTheDocument())
      const group = within(list()!).getByRole('button', { name: 'Keyboard' })
      expect(group).toHaveFocus()
      expect(focus).toHaveBeenLastCalledWith({ focusVisible: false })
      // Enter or Space: a click with no detail
      fireEvent.click(group)
      expect(focus).toHaveBeenLastCalledWith({ focusVisible: true })
      fireEvent.click(back()!)
      await waitFor(() => expect(list()).toBeInTheDocument())
      expect(focus).toHaveBeenLastCalledWith({ focusVisible: true })
    } finally {
      focus.mockRestore()
    }
  })

  it('stays in the group on Back while a sheet of it is open over it', async () => {
    renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    // A sheet the group opened (a template editor, a confirmation)
    const child = document.createElement('dialog')
    child.setAttribute('open', '')
    document.body.append(child)
    try {
      await historyBack()
      // Still in the group, with its own entry pushed again
      await waitFor(() =>
        expect(window.history.state).toHaveProperty('termoteViewer'),
      )
      expect(list()).toBeNull()
      expect(back()).toBeInTheDocument()
    } finally {
      child.remove()
    }
    await historyBack()
    await waitFor(() => expect(list()).toBeInTheDocument())
  })

  it('takes its history entry off when closed from inside a group', async () => {
    const { rerender, props } = renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    const pushed = window.history.state
    expect(pushed).toHaveProperty('termoteViewer')
    rerender(<SettingsModal {...props} isOpen={false} />)
    await waitFor(() =>
      expect(window.history.state?.termoteViewer).toBeUndefined(),
    )
    // Opened again: at the list, not the group left
    rerender(<SettingsModal {...props} isOpen />)
    expect(list()).toBeInTheDocument()
  })

  it('opens straight at the group it is given', () => {
    renderPhone({
      initialGroup: 'about',
      updates: {
        server: null,
        stale: false,
        reloading: false,
        onReload: vi.fn(),
      },
    })
    expect(list()).toBeNull()
    expect(
      screen.getByRole('heading', { level: 2, name: 'About' }),
    ).toBeInTheDocument()
    expect(screen.getByTestId('updates-section')).toBeInTheDocument()
    expect(back()).toBeInTheDocument()
  })

  it('opens a group at its top', () => {
    renderPhone()
    const body = document.querySelector('dialog .overflow-y-auto')!
    body.scrollTop = 300
    fireEvent.click(
      within(list()!).getByRole('button', { name: 'Sidebar & tabs' }),
    )
    expect(body.scrollTop).toBe(0)
  })

  describe('search', () => {
    const box = () => screen.getByRole('searchbox', { name: 'Search settings' })
    const type = (q: string) =>
      fireEvent.change(box(), { target: { value: q } })
    const row = (key: string) =>
      document.querySelector<HTMLElement>(`[data-setting="${key}"]`)

    it('never takes focus on its own on a phone', () => {
      renderPhone()
      expect(box()).not.toHaveFocus()
    })

    it("shows the results in the list of groups' place", () => {
      renderPhone()
      type('toolbar')
      expect(list()).toBeNull()
      expect(row('settings.toolbarExpanded')).not.toHaveAttribute('hidden')
      // A desktop-only row is never a result on a phone
      expect(row('settings.keyToolbar')).toBeNull()
      expect(row('settings.toolbarPosition')).toBeNull()
      type('')
      expect(list()).toBeInTheDocument()
    })

    it('never mounts a section unless its group title is typed', () => {
      renderPhone({ devices: true })
      type('font')
      expect(screen.queryByTestId('devices-section')).toBeNull()
      type('devices')
      expect(screen.getByTestId('devices-section')).toBeInTheDocument()
    })

    it('opens a group at the row found, and Back shows the same results', async () => {
      renderPhone()
      type('copy select')
      // A tap
      fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }), {
        detail: 1,
      })
      expect(back()).toBeInTheDocument()
      expect(
        screen.getByRole('heading', { level: 2, name: 'Terminal' }),
      ).toBeInTheDocument()
      // A tap leaves focus on the way back, so no keyboard covers the group
      expect(back()).toHaveFocus()
      expect(row('settings.copyOnSelect')).toHaveAttribute('data-landed')
      // Every row of the group shows
      expect(row('settings.contextMenu')).not.toHaveAttribute('hidden')
      fireEvent.click(back()!)
      await waitFor(() => expect(box()).toHaveValue('copy select'))
      expect(list()).toBeNull()
      expect(
        screen.getByRole('button', { name: 'Open Terminal' }),
      ).toHaveFocus()
    })

    it("empties the search on Android's Back, then closes on the next", () => {
      const { onClose } = renderPhone()
      type('font')
      expect(list()).toBeNull()
      // A close request without Escape
      cancel()
      expect(box()).toHaveValue('')
      expect(list()).toBeInTheDocument()
      expect(onClose).not.toHaveBeenCalled()
      cancel()
      expect(onClose).toHaveBeenCalled()
    })

    it('focuses the field landed on after a key, not after a tap', () => {
      renderPhone()
      type('copy select')
      // Enter or Space: a click with no detail
      fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }))
      expect(
        screen.getByRole('switch', { name: 'Copy on select' }),
      ).toHaveFocus()
    })

    it('opens a group found by its title at its top, its way back focused', () => {
      renderPhone()
      type('keyboard')
      fireEvent.click(screen.getByRole('button', { name: 'Open Keyboard' }))
      expect(back()).toHaveFocus()
      expect(document.querySelector('[data-landed]')).toBeNull()
    })

    it('closes on Escape from a group opened from the results', () => {
      const { onClose } = renderPhone()
      type('font')
      fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }))
      fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
      cancel()
      expect(onClose).toHaveBeenCalled()
    })

    it('goes back to the list for Mod+F in a group, then to the box', async () => {
      renderPhone()
      fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
      fireEvent.keyDown(document.activeElement!, {
        key: 'f',
        ...(/mac/i.test(navigator.platform)
          ? { metaKey: true }
          : { ctrlKey: true }),
      })
      await waitFor(() => expect(list()).toBeInTheDocument())
      expect(box()).toHaveFocus()
    })
  })

  it('follows the width across 768px while open', async () => {
    renderPhone()
    fireEvent.click(within(list()!).getByRole('button', { name: 'Keyboard' }))
    // Wider: the group open is the one picked in the rail
    setPhone(false)
    expect(
      within(list()!).getByRole('button', { name: 'Keyboard' }),
    ).toHaveAttribute('aria-current', 'true')
    expect(back()).toBeNull()
    // Narrower again: the list
    setPhone(true)
    expect(list()).toBeInTheDocument()
    expect(screen.queryByRole('region')).toBeNull()
  })
})
