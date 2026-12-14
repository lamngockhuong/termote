import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { NotifyOptions } from '../app-views'
import { agentLabel } from '../chat-agents'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { loadDraft, saveDraft } from '../utils/chat-draft'
import { imageTokensIn } from '../utils/chat-image-tokens'
import { CHAT_VIEW_ID, TERMINAL_VIEW_ID } from '../view-ids'
import {
  type ChatAttachment,
  restoreChatAttachments,
  takeChatAttachments,
} from './use-chat-attachments'
import {
  type AgentStartState,
  agentStartState,
  fetchAgentPrompt,
  RequestError,
  type StartAgentKind,
  startAgent,
} from './use-mux-api'

// Starting Claude Code, Codex or OpenCode in an idle pane from the Chat view, then
// following the start through the server (GET agent/start) until the agent
// is ready, asks something, or never comes up. One instance lives in App,
// so a start goes on being followed when the user moves to another pane.

// How often a start is read while it runs.
export const START_POLL_MS = 2000
// A start still not over this long after it was sent stops being followed
// (the server says timeout after 35 s; this covers a server that cannot be
// read).
export const START_GIVE_UP_MS = 60_000
// A ready agent the snapshot has not shown this long after it was ready is
// forgotten (it exited before a snapshot saw it).
export const READY_UNSEEN_MS = 30_000

// sending: the POST is on its way; starting: followed until a final state;
// ready: the agent can take a message; failed: refused, with why.
export type StartPhase = 'sending' | 'starting' | 'ready' | 'failed'

// The first message a start was sent with: as the server takes it (text,
// the uploads and where each goes: messageWithImages), as typed (draft,
// image tokens included), and the composer's attachments, put back with the
// draft should it never go.
export interface FirstMessage {
  text: string
  ids: string[]
  at: number[]
  draft: string
  items?: ChatAttachment[]
}

export interface StartRecord {
  kind: StartAgentKind
  phase: StartPhase
  // failed: what to tell the user
  error?: MessageKey
  // When the start was sent, or when it became ready or failed (Date.now())
  since: number
  // ready: the snapshot has shown the agent in the pane
  seen?: boolean
  // The first message, shown as the user's bubble until the conversation
  // shows (clearFirst)
  first?: string
  // That message while it has not reached the agent: put back in the pane's
  // draft if the start ends first. Handed over once the agent runs with it
  // as its prompt, or once the Chat takes it from the queue.
  pending?: FirstMessage
  // The server could not hand the prompt over (a shell that cannot read
  // it, images, an older server): Claude Code gets it from the Chat once it
  // takes messages (takeQueued)...
  queued?: boolean
  // ...Codex and OpenCode take none before their first one: the user sends
  // it in the terminal.
  inTerminal?: boolean
  // The mode the server started it in ('default' when none) and how many
  // extra flags it added: a start with either that exits is told apart
  mode?: string
  extraFlags?: number
}

// A start's mode, and whether to leave the desktop app's extra flags out
export interface StartChoice {
  mode?: string
  noExtraFlags?: boolean
  // The extra flags the server holds for kind, as last read: a start
  // followed without an answer (start_unknown) may have them
  extraFlags?: number
}

// A start still under way: sent, followed, or ready while the snapshot has
// not shown its agent yet. A refused one is over, and so is a ready one whose
// agent the snapshot showed: once that agent is gone it has quit (its record
// is dropped a moment later), and nothing is starting.
export function startUnderWay(record: StartRecord | undefined): boolean {
  return (
    !!record &&
    record.phase !== 'failed' &&
    !(record.phase === 'ready' && record.seen)
  )
}

// A start in one pane, as the effects below key on it
interface Keyed {
  id: string
  kind: StartAgentKind
  since: number
}

const keyOf = (
  starts: Record<string, StartRecord>,
  keep: (r: StartRecord) => boolean,
) =>
  JSON.stringify(
    Object.entries(starts)
      .filter(([, r]) => keep(r))
      .map(([id, r]): Keyed => ({ id, kind: r.kind, since: r.since })),
  )

export interface AgentStartControl {
  // Starts made from this page, by pane id
  starts: Readonly<Record<string, StartRecord>>
  // Starts kind, with message as its first message when given, in the
  // mode choice names. Resolves true once the start is on its way
  // (followed), false when refused (the record says why; the caller keeps
  // the message).
  start: (
    paneId: string,
    kind: StartAgentKind,
    message?: FirstMessage,
    choice?: StartChoice,
  ) => Promise<boolean>
  // The queued first message, taken to be sent now (never twice)
  takeQueued: (paneId: string) => FirstMessage | undefined
  // The conversation shows: the first message is no longer shown apart
  clearFirst: (paneId: string) => void
}

export interface StartAgentOptions {
  // Pane on screen: only that one switches view
  activePaneId?: string
  // Panes the snapshot shows running an agent: a ready start is kept until
  // its agent has shown and gone again
  agentPanes: ReadonlySet<string>
  showView: (id: string) => void
  notify: (message: string, options?: NotifyOptions) => void
}

// What a refused start tells the user, kept as a key in the record
export function startErrorKey(
  err: RequestError,
  kind: StartAgentKind,
): MessageKey {
  switch (err.code) {
    // A mode only a signed-in browser or the desktop app may pick, one the
    // agent lacks, or a shell the server types no mode or flag for
    case 'mode_refused':
    case 'invalid_mode':
    case 'unsupported_shell':
      return `errors.${err.code}`
    case 'pane_busy':
      return 'dialogs.startAgent.paneBusy'
    case 'unsupported':
      if (kind === 'opencode') return 'dialogs.startAgent.opencodeUnsupported'
      return kind === 'codex'
        ? 'dialogs.startAgent.codexUnsupported'
        : 'dialogs.startAgent.herdrUnsupported'
    case 'not_found':
      return 'dialogs.startAgent.gone'
    case 'start_pending':
      return 'dialogs.startAgent.pending'
    case 'starting':
      return 'dialogs.startAgent.alreadyStarting'
  }
  return 'dialogs.startAgent.failed'
}

// A refusal after which the start is followed anyway: another device's
// start is running, or the request failed after Herdr may have typed it.
const followAfter = (err: unknown) =>
  !(err instanceof RequestError) ||
  err.code === 'starting' ||
  err.code === 'start_unknown'

const LOST: MessageKey = 'dialogs.startAgent.lost'

// The only agent that takes a message from the Chat before its first one:
// Claude Code's empty conversation has a cursor; Codex has no session yet
// and OpenCode refuses one to a session it has not made.
export const queueableKind = (kind: StartAgentKind) => kind === 'claude'

// Puts a first message that never reached its agent back in the pane's
// draft (before what the draft holds now) and its images in its list.
function putBack(paneId: string, message: FirstMessage | undefined) {
  if (!message) return
  const draft = loadDraft(paneId)
  saveDraft(
    paneId,
    draft && draft !== message.draft
      ? `${message.draft}\n\n${draft}`
      : message.draft,
  )
  restoreChatAttachments(paneId, message.items ?? [])
}

// Takes a first message putBack put in the pane's draft out again, to send
// it once more: the draft keeps only what was there besides it (a draft
// changed since keeps the change), and its images leave the list.
function takeBack(paneId: string, message: FirstMessage) {
  const draft = loadDraft(paneId)
  let kept = draft
  if (draft === message.draft) kept = ''
  else if (draft.startsWith(`${message.draft}\n\n`)) {
    kept = draft.slice(message.draft.length + 2)
  }
  if (kept !== draft) saveDraft(paneId, kept)
  // An image the draft kept still names stays with it
  const named = imageTokensIn(kept)
  takeChatAttachments(
    paneId,
    (message.items ?? []).filter((a) => !named.has(a.n)).map((a) => a.key),
  )
}

// A record that turned ready: a prompt the agent was started with has
// reached it; a queued one has not. (One that asks first, its trust dialog,
// has not read it yet: declined, the agent quits and it is put back.)
const handedOver = (r: StartRecord): StartRecord =>
  r.queued ? r : { ...r, pending: undefined }

export function useStartAgent(opts: StartAgentOptions): AgentStartControl {
  const [starts, setStarts] = useState<Record<string, StartRecord>>({})
  // The records as last set: read by the callbacks, which put a message
  // back outside any state update
  const startsRef = useRef(starts)
  const optsRef = useRef(opts)
  optsRef.current = opts
  // The callbacks below stay stable; they read the language shown now
  const { t } = useT()
  const tRef = useRef(t)
  tRef.current = t
  const inFlight = useRef(new Set<string>())

  const commit = useCallback((next: Record<string, StartRecord>) => {
    startsRef.current = next
    setStarts(next)
  }, [])

  // Sets the pane's record (undefined: drops it).
  const put = useCallback(
    (paneId: string, rec: StartRecord | undefined) => {
      const next = { ...startsRef.current }
      if (rec) next[paneId] = rec
      else delete next[paneId]
      commit(next)
    },
    [commit],
  )

  // Drops the pane's record (or replaces it by rec), putting back a first
  // message that has not reached the agent.
  const end = useCallback(
    (paneId: string, rec?: StartRecord) => {
      putBack(paneId, startsRef.current[paneId]?.pending)
      put(paneId, rec)
    },
    [put],
  )

  const start = useCallback(
    async (
      paneId: string,
      kind: StartAgentKind,
      message?: FirstMessage,
      choice: StartChoice = {},
    ) => {
      const since = Date.now()
      const { mode, noExtraFlags } = choice
      const asked = mode && mode !== 'default' ? mode : undefined
      // The start's prompt is text only: images go from the Chat after it
      const viaPrompt = !!message && message.ids.length === 0
      const base: StartRecord = {
        kind,
        phase: 'sending',
        since,
        first: message?.draft,
        pending: message,
      }
      put(paneId, base)
      let late = !!message && !viaPrompt
      const followed = () => {
        const queued = late && queueableKind(kind)
        const inTerminal = late && !queued
        put(paneId, {
          ...base,
          phase: 'starting',
          mode: applied.mode,
          extraFlags: applied.extraFlags,
          queued,
          inTerminal,
          // Shown with Copy for the terminal: never put back in a draft,
          // where it would come back after the user sent it there
          pending: inTerminal ? undefined : base.pending,
        })
        return true
      }
      // What the server says it started with; the mode as asked until then
      let applied = {
        mode: asked ?? 'default',
        extraFlags: noExtraFlags ? 0 : (choice.extraFlags ?? 0),
      }
      const took = (r: { mode: string; extraFlags: number }) => {
        applied = { mode: r.mode || 'default', extraFlags: r.extraFlags }
        // An older server or machine starts the agent in its own mode
        if (asked && r.mode !== asked) {
          optsRef.current.notify(
            tRef.current('dialogs.startAgent.modeNotApplied', {
              agent: agentLabel(kind),
            }),
            { variant: 'warning' },
          )
        }
      }
      try {
        try {
          const r = await startAgent(paneId, kind, {
            prompt: viaPrompt ? message.text : undefined,
            mode: asked,
            noExtraFlags,
          })
          if (viaPrompt && !r.prompt) late = true // an older server
          took(r)
        } catch (err) {
          // A shell that cannot read a prompt from a file (pwsh, Windows):
          // refused before anything was typed, so started without it.
          if (
            !viaPrompt ||
            !(err instanceof RequestError) ||
            err.code !== 'prompt_unsupported_shell'
          ) {
            throw err
          }
          late = true
          // Sent again without the prompt: the same mode and flags
          took(await startAgent(paneId, kind, { mode: asked, noExtraFlags }))
        }
      } catch (err) {
        // Another device's start: this message is not its prompt
        const theirs =
          !!message && err instanceof RequestError && err.code === 'starting'
        if (followAfter(err) && !theirs) return followed()
        put(paneId, {
          kind,
          phase: 'failed',
          error: startErrorKey(err as RequestError, kind),
          since: Date.now(),
        })
        return false
      }
      return followed()
    },
    [put],
  )

  // The start, for a retry offered once a start has ended
  const startRef = useRef(start)
  startRef.current = start

  const takeQueued = useCallback(
    (paneId: string) => {
      const r = startsRef.current[paneId]
      if (!r?.queued || !r.pending) return undefined
      put(paneId, { ...r, queued: false, pending: undefined })
      return r.pending
    },
    [put],
  )

  const clearFirst = useCallback(
    (paneId: string) => {
      const r = startsRef.current[paneId]
      if (!r || (r.first === undefined && !r.pending && !r.inTerminal)) return
      put(paneId, {
        ...r,
        first: undefined,
        pending: undefined,
        queued: false,
        inTerminal: false,
      })
    },
    [put],
  )

  const onState = useCallback(
    (paneId: string, kind: StartAgentKind, state: AgentStartState) => {
      const { activePaneId, notify } = optsRef.current
      const here = paneId === activePaneId
      const t = tRef.current
      const vars = { agent: agentLabel(kind) }
      switch (state) {
        case 'starting':
          return
        case 'ready': {
          const r = startsRef.current[paneId]
          // Another agent than the one started with the message: it never
          // reached that one
          if (r && r.kind !== kind) putBack(paneId, r.pending)
          put(
            paneId,
            handedOver({
              ...(r?.kind === kind ? r : {}),
              kind,
              phase: 'ready',
              since: Date.now(),
              seen: undefined,
            }),
          )
          if (!here) notify(t('dialogs.startAgent.readyElsewhere', vars))
          return
        }
        case 'blocked': {
          // A start with a first message stays, as ready: the Chat keeps
          // showing it while the agent asks, and sends a queued one after
          const r = startsRef.current[paneId]
          if (r?.first !== undefined && r.kind === kind) {
            put(paneId, { ...r, phase: 'ready', since: Date.now() })
          } else {
            end(paneId)
          }
          if (!here) {
            notify(t('dialogs.startAgent.askingElsewhere', vars))
            return
          }
          // A trust dialog at start is answered from the Chat; any other
          // question needs the terminal.
          void trustAsked(paneId).then((trust) => {
            const { showView: show, notify: say } = optsRef.current
            show(trust ? CHAT_VIEW_ID : TERMINAL_VIEW_ID)
            say(
              tRef.current(
                trust
                  ? 'dialogs.startAgent.askingChat'
                  : 'dialogs.startAgent.askingHere',
                vars,
              ),
            )
          })
          return
        }
        default: {
          const r = startsRef.current[paneId]
          end(paneId)
          // Exited with a mode or extra flags: they may be why, and a start
          // without the extra flags can be tried again
          const flagged =
            state === 'exited' &&
            r?.kind === kind &&
            // A record of another start carries no mode
            (![undefined, 'default'].includes(r.mode) ||
              Number(r.extraFlags) > 0)
          if (flagged && here) {
            const mode = r.mode
            // Put back in the draft by end(): taken out again and sent
            // with the retry, in one click
            const message = r.pending
            notify(t('dialogs.startAgent.notStartedFlags', vars), {
              variant: 'warning',
              action:
                Number(r.extraFlags) > 0
                  ? {
                      label: t('dialogs.startAgent.retryWithoutFlags'),
                      onClick: () => {
                        // Another start took the pane since: its message
                        // and record stay as they are
                        const now = startsRef.current[paneId]
                        // ...or still holds a message not yet sent
                        if (startUnderWay(now) || now?.pending) return
                        if (message) takeBack(paneId, message)
                        void startRef
                          .current(paneId, kind, message, {
                            mode,
                            noExtraFlags: true,
                          })
                          .then((sent) => {
                            // Refused (the pane got busy): back in the draft
                            if (!sent) putBack(paneId, message)
                          })
                      },
                    }
                  : {
                      label: t('shell.openTerminal'),
                      onClick: () => optsRef.current.showView(TERMINAL_VIEW_ID),
                    },
            })
            return
          }
          notify(
            t(
              here
                ? 'dialogs.startAgent.notStartedHere'
                : 'dialogs.startAgent.notStartedElsewhere',
              vars,
            ),
            {
              variant: 'warning',
              action: here
                ? {
                    label: t('shell.openTerminal'),
                    onClick: () => optsRef.current.showView(TERMINAL_VIEW_ID),
                  }
                : undefined,
            },
          )
        }
      }
    },
    [put, end],
  )

  // Starts followed now
  const followingKey = keyOf(starts, (r) => r.phase === 'starting')

  useEffect(() => {
    const following: Keyed[] = JSON.parse(followingKey)
    if (following.length === 0) return
    // A followed start that cannot be followed any more
    const lose = ({ id, kind }: Keyed, error: MessageKey) =>
      end(id, { kind, phase: 'failed', error, since: Date.now() })
    const poll = () => {
      for (const s of following) {
        // Never followed for ever, whatever the server answers
        if (Date.now() - s.since > START_GIVE_UP_MS) {
          lose(s, LOST)
          continue
        }
        if (inFlight.current.has(s.id)) continue
        inFlight.current.add(s.id)
        agentStartState(s.id)
          .then(
            (r) => onState(s.id, r.kind, r.state),
            (err) => {
              // No start on the server (it restarted, or the POST never
              // reached it), or the server cannot be asked (it no longer
              // starts agents, a refused read): nothing to follow. A
              // network failure is retried.
              if (err instanceof RequestError) {
                lose(s, err.status === 404 ? 'dialogs.startAgent.failed' : LOST)
              }
            },
          )
          .finally(() => inFlight.current.delete(s.id))
      }
    }
    const timer = setInterval(poll, START_POLL_MS)
    // A page shown again reads the true state at once.
    const onVisible = () => {
      if (document.visibilityState === 'visible') poll()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [followingKey, onState, end])

  // A ready start lives as long as its agent: marked seen once the snapshot
  // shows it, dropped once it has gone, or when it never showed. Read again
  // when a start turns ready too: Herdr can report the agent before the
  // server calls its start ready, and no later snapshot changes agentKey.
  const agentKey = [...opts.agentPanes].sort().join('\n')
  const readyKey = keyOf(starts, (r) => r.phase === 'ready')
  useEffect(() => {
    // Only a ready start is marked or dropped here
    if (readyKey === '[]') return
    const running = new Set(agentKey.split('\n'))
    const prev = startsRef.current
    const next = { ...prev }
    let changed = false
    for (const [id, r] of Object.entries(prev)) {
      if (r.phase !== 'ready' || running.has(id) === !!r.seen) continue
      if (running.has(id)) next[id] = { ...r, seen: true }
      else {
        // Gone before its first message reached it
        putBack(id, r.pending)
        delete next[id]
      }
      changed = true
    }
    // Unchanged: no render for every snapshot
    if (changed) commit(next)
  }, [agentKey, readyKey, commit])

  const unseenKey = keyOf(starts, (r) => r.phase === 'ready' && !r.seen)
  useEffect(() => {
    const unseen: Keyed[] = JSON.parse(unseenKey)
    const timers = unseen.map(({ id, since }) =>
      setTimeout(() => end(id), since + READY_UNSEEN_MS - Date.now()),
    )
    return () => timers.forEach(clearTimeout)
  }, [unseenKey, end])

  return useMemo(
    () => ({ starts, start, takeQueued, clearFirst }),
    [starts, start, takeQueued, clearFirst],
  )
}

// trustAsked: the pane shows its agent's trust dialog at start, answerable
// as a card (a failed read is not one).
function trustAsked(paneId: string): Promise<boolean> {
  return fetchAgentPrompt(paneId).then(
    (r) => r.prompt?.kind === 'trust',
    () => false,
  )
}
