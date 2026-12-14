import { MessageSquare } from 'lucide-react'
import { describe, expect, it } from 'vitest'
import {
  APP_VIEWS,
  type AppView,
  availableViews,
  CHAT_VIEW_ID,
  chatAvailable,
  shellChatOffered,
  TASKS_VIEW_ID,
  TERMINAL_VIEW_ID,
  type ViewContext,
  viewLabel,
  viewPanelId,
} from './app-views'
import { tFor } from './i18n/i18n-context'
import { addShellRun, clearShellRuns } from './utils/shell-chat'

// Where a test's commands were typed: at a bare $ prompt, the text's start
const AT = { prompt: '$', before: [] as string[] }

const ctx: ViewContext = {
  mux: { backend: 'tmux', caps: { clientSideSelect: false, copyMode: true } },
  session: { id: '1', name: 'Shell', icon: '💻', description: '' },
  readOnly: false,
}

describe('app views', () => {
  it('offers only the terminal today', () => {
    expect(availableViews(APP_VIEWS, ctx).map((v) => v.id)).toEqual([
      TERMINAL_VIEW_ID,
    ])
  })

  it('offers a view only where it says it is available', () => {
    const chat: AppView = {
      id: 'chat',
      label: 'Chat',
      Icon: MessageSquare,
      available: (c) => !!c.session.hasAgent,
    }
    const views = [...APP_VIEWS, chat]
    expect(availableViews(views, ctx)).toHaveLength(1)
    expect(
      availableViews(views, {
        ...ctx,
        session: { ...ctx.session, hasAgent: true },
      }),
    ).toHaveLength(2)
  })

  it('offers Chat on a pane that shows only its shell, with caps.agentStart', () => {
    const idle: ViewContext = {
      mux: {
        backend: 'herdr',
        caps: { clientSideSelect: true, copyMode: false, agentChat: true },
      },
      session: {
        id: 'w1:t1',
        name: 'tab',
        icon: '',
        description: '',
        paneId: 'w1:p1',
        hasAgent: false,
        panes: [
          { id: 'w1:p1', label: 'Pane 1', hasAgent: false, command: 'zsh' },
        ],
      },
      readOnly: false,
    }
    const ids = (c: ViewContext) =>
      availableViews(APP_VIEWS, c).map((v) => v.id)
    expect(ids(idle)).not.toContain(CHAT_VIEW_ID)
    const startable = {
      ...idle,
      mux: { ...idle.mux, caps: { ...idle.mux.caps, agentStart: true } },
    }
    expect(ids(startable)).toContain(CHAT_VIEW_ID)
    // View only: nothing that sends input
    expect(ids({ ...startable, readOnly: true })).not.toContain(CHAT_VIEW_ID)
    // A pane running something else
    const busy = {
      ...startable,
      session: {
        ...startable.session,
        panes: [
          { id: 'w1:p1', label: 'Pane 1', hasAgent: false, command: 'vim' },
        ],
      },
    }
    expect(ids(busy)).not.toContain(CHAT_VIEW_ID)
    // ...unless a start made there from this page is still followed
    const following = {
      ...busy,
      agentStart: {
        starts: {
          'w1:p1': {
            kind: 'claude' as const,
            phase: 'starting' as const,
            since: 0,
          },
        },
        start: async () => true,
        takeQueued: () => undefined,
        clearFirst: () => {},
      },
    }
    expect(ids(following)).toContain(CHAT_VIEW_ID)
    // A refused start does not keep it offered on a busy pane
    const refused = {
      ...busy,
      agentStart: {
        starts: {
          'w1:p1': {
            kind: 'claude' as const,
            phase: 'failed' as const,
            since: 0,
          },
        },
        start: async () => true,
        takeQueued: () => undefined,
        clearFirst: () => {},
      },
    }
    expect(ids(refused)).not.toContain(CHAT_VIEW_ID)
    // A ready start the snapshot has not shown yet still keeps it offered
    // (the agent is not reported yet)...
    const ready = (seen: boolean) => ({
      ...busy,
      agentStart: {
        starts: {
          'w1:p1': {
            kind: 'claude' as const,
            phase: 'ready' as const,
            since: 0,
            seen,
          },
        },
        start: async () => true,
        takeQueued: () => undefined,
        clearFirst: () => {},
      },
    })
    expect(ids(ready(false))).toContain(CHAT_VIEW_ID)
    // ...but not once its agent showed and left: the agent quit, and a pane
    // still naming its process is no start in progress
    expect(ids(ready(true))).not.toContain(CHAT_VIEW_ID)
    // A tab with no pane yet (first load)
    expect(
      ids({ ...following, session: { ...busy.session, paneId: undefined } }),
    ).not.toContain(CHAT_VIEW_ID)
  })

  it('keeps offering a held Chat on a pane that has no agent and runs no shell', () => {
    const busy: ViewContext = {
      mux: {
        backend: 'tmux',
        caps: {
          clientSideSelect: false,
          copyMode: true,
          agentChat: true,
          agentStart: true,
        },
      },
      session: {
        id: '@1',
        name: 'tab',
        icon: '',
        description: '',
        paneId: '%1',
        hasAgent: false,
        panes: [{ id: '%1', label: '', hasAgent: false, command: 'claude' }],
      },
      readOnly: false,
    }
    const ids = (c: ViewContext) =>
      availableViews(APP_VIEWS, c).map((v) => v.id)
    // Its own condition does not hold: Claude Code runs, the snapshot has
    // no agent yet
    expect(chatAvailable(busy)).toBe(false)
    expect(ids(busy)).not.toContain(CHAT_VIEW_ID)
    expect(ids({ ...busy, chatHeld: 'starting' })).toContain(CHAT_VIEW_ID)
    expect(ids({ ...busy, chatHeld: 'leaving' })).toContain(CHAT_VIEW_ID)
    // The hold never counts as the condition itself
    expect(chatAvailable({ ...busy, chatHeld: 'starting' })).toBe(false)
  })

  it('keeps Chat offered for commands run from it, only with the setting on', () => {
    // A program runs in the pane: neither an agent nor a start is offered
    const busy: ViewContext = {
      mux: {
        backend: 'tmux',
        caps: { clientSideSelect: false, copyMode: true, paneText: true },
      },
      session: {
        id: '@1',
        name: 'tab',
        icon: '',
        description: '',
        paneId: '%1',
        hasAgent: false,
        panes: [{ id: '%1', label: '', hasAgent: false, command: 'sleep' }],
      },
      readOnly: false,
      shellChat: true,
    }
    // No command run from it yet
    expect(shellChatOffered(busy)).toBe(false)
    addShellRun('%1', 'sleep 30', AT)
    try {
      expect(shellChatOffered(busy)).toBe(true)
      expect(chatAvailable(busy)).toBe(true)
      // Off by default, view-only, no pane text, no pane, an agent: none
      expect(shellChatOffered({ ...busy, shellChat: undefined })).toBe(false)
      expect(chatAvailable({ ...busy, shellChat: false })).toBe(false)
      expect(shellChatOffered({ ...busy, readOnly: true })).toBe(false)
      expect(
        shellChatOffered({
          ...busy,
          mux: { ...busy.mux, caps: { ...busy.mux.caps, paneText: false } },
        }),
      ).toBe(false)
      expect(
        shellChatOffered({
          ...busy,
          session: { ...busy.session, paneId: undefined },
        }),
      ).toBe(false)
      expect(
        shellChatOffered({
          ...busy,
          session: { ...busy.session, hasAgent: true },
        }),
      ).toBe(false)
      // tmux naming the pane only by its tab (no %N): not offered, the read
      // and the typing would reach whichever pane has the focus
      addShellRun('@1', 'sleep 30', AT)
      expect(
        shellChatOffered({
          ...busy,
          session: { ...busy.session, paneId: '@1' },
        }),
      ).toBe(false)
      // Herdr keeps it in the simple mode; Zellij runs none
      expect(
        shellChatOffered({
          ...busy,
          mux: { ...busy.mux, backend: 'herdr' },
          session: { ...busy.session, paneId: '@1' },
        }),
      ).toBe(true)
      expect(
        shellChatOffered({
          ...busy,
          mux: { ...busy.mux, backend: 'zellij' },
          session: { ...busy.session, paneId: '@1' },
        }),
      ).toBe(false)
    } finally {
      clearShellRuns('@1')
      clearShellRuns('%1')
    }
  })

  it('offers Tasks only with caps.tasks and to a full client', () => {
    const ids = (c: ViewContext) =>
      availableViews(APP_VIEWS, c).map((v) => v.id)
    const withTasks: ViewContext = {
      ...ctx,
      mux: { ...ctx.mux, caps: { ...ctx.mux.caps, tasks: true } },
    }
    expect(ids(ctx)).not.toContain(TASKS_VIEW_ID)
    expect(ids(withTasks)).toContain(TASKS_VIEW_ID)
    expect(ids({ ...withTasks, readOnly: true })).not.toContain(TASKS_VIEW_ID)
  })

  it('names the element that shows a view', () => {
    expect(viewPanelId('chat')).toBe('view-panel-chat')
  })

  it("names a view in the app's language, or by its own text or id", () => {
    const [terminal] = APP_VIEWS
    expect(viewLabel(terminal, tFor('en'))).toBe('Terminal')
    expect(viewLabel(APP_VIEWS[2], tFor('vi'))).toBe('File')
    const own = { ...terminal, labelKey: undefined }
    expect(viewLabel({ ...own, label: 'Logs' }, tFor('en'))).toBe('Logs')
    expect(viewLabel(own, tFor('en'))).toBe(TERMINAL_VIEW_ID)
  })
})
