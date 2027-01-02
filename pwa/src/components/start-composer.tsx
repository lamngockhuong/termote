import {
  ChevronDown,
  ImagePlus,
  SendHorizontal,
  SquareTerminal,
} from 'lucide-react'
import {
  type ClipboardEvent,
  type KeyboardEvent,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { agentLabel } from '../chat-agents'
import { useChatAttachments } from '../hooks/use-chat-attachments'
import {
  AGENT_START_FLAGS_EVENT,
  fetchAgentStartFlags,
  type StartAgentKind,
} from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import {
  type FirstMessage,
  type StartChoice as ModeChoice,
  queueableKind,
  type StartRecord,
} from '../hooks/use-start-agent'
import { useT } from '../i18n/i18n-context'
import {
  AGENT_MODE_SETTING,
  type AgentModes,
  startModeOf,
} from '../utils/agent-modes'
import { loadDraft, saveDraft } from '../utils/chat-draft'
import {
  imageTokensIn,
  insertImageToken,
  messageWithImages,
  removeImageToken,
} from '../utils/chat-image-tokens'
import { isSendKey } from '../utils/send-key'
import {
  clearShellDraft,
  loadShellDraft,
  onShellDraftCleared,
  saveShellDraft,
  shellDraftRevision,
  shellRuns,
} from '../utils/shell-chat'
import { imageFromClipboard, pickImageFile } from '../utils/upload-image'
import { AgentLogo } from './agent-logo'
import { AgentModeChip } from './agent-mode-chip'
import { ChatAttachments } from './chat-attachments'
import { byteLength, MAX_MESSAGE_BYTES } from './chat-composer'
import { ShellSendConfirm } from './shell-send-confirm'
import { Banner } from './ui/banner'
import { IconButton } from './ui/button'
import { Menu, MenuItemRadio } from './ui/menu'

const MAX_ROWS = 6
// The agent picked last on this device, offered first next time. Never
// Terminal: a message meant for an agent in another pane must not run as a
// shell command there
const KIND_KEY = 'termote-start-kind'

// An agent to start, or the pane's shell to run a command in
export type StartChoice = StartAgentKind | 'shell'

function savedKind(kinds: StartChoice[]): StartChoice {
  try {
    const k = localStorage.getItem(KIND_KEY) as StartChoice | null
    // An older version saved Terminal too: not taken
    if (k && k !== 'shell' && kinds.includes(k)) return k
  } catch {
    // No storage: the first kind
  }
  return kinds[0]
}

function saveKind(kind: StartChoice) {
  try {
    localStorage.setItem(KIND_KEY, kind)
  } catch {
    // Remembered for this page only
  }
}

interface StartComposerProps {
  paneId: string
  // The agents the server can start (Codex only where it has a Chat view)
  kinds: StartAgentKind[]
  // This pane's start, if one was made from this page: a refused one says why
  record?: StartRecord
  // The server takes images
  uploads: boolean
  isMobile?: boolean
  // The server takes a permission mode (caps.agentStartModes): the mode chip
  modes?: AgentModes
  // Starts kind with the message in choice's mode; true once on its way,
  // false when refused
  onStart: (
    kind: StartAgentKind,
    message: FirstMessage,
    choice: ModeChoice,
  ) => Promise<boolean>
  // Offers the pane's shell too: the message runs as a command in the pane
  // (shell-chat.tsx); what to say when it did not
  onRunCommand?: RunCommand
  // Said under the box while Terminal is picked (how the command is typed)
  shellNote?: string
  // Drawn under a conversation of commands: no lead line
  compact?: boolean
  // As wide as its parent (the Chat view's column), not its own max-width
  fill?: boolean
}

// typed, when given, is called once the command is in the pane and before
// Chat shows it, which may draw this composer anew (the simple mode)
type RunCommand = (
  command: string,
  typed?: () => void,
) => Promise<string | null>

function ChoiceLogo({ kind, size }: { kind: StartChoice; size: number }) {
  if (kind === 'shell') {
    return <SquareTerminal size={size} aria-hidden="true" />
  }
  return (
    <AgentLogo
      agent={kind}
      className={size === 14 ? 'text-[14px]' : 'text-[16px]'}
    />
  )
}

// The Chat view's composer in a pane that shows only its shell: the agent
// to start is a chip inside it, and the first message starts it with that
// message. The text and images stay until the start is on its way, and come
// back when it is refused.
export function StartComposer({
  paneId,
  kinds,
  record,
  uploads,
  isMobile,
  modes,
  onStart,
  onRunCommand,
  shellNote,
  compact,
  fill,
}: StartComposerProps) {
  const { t } = useT()
  const { settings } = useSettings()
  const enterSends = settings.chatSendKey === 'enter'
  const choices: StartChoice[] = onRunCommand ? [...kinds, 'shell'] : kinds
  // Terminal first only in a pane that already ran commands from Chat and
  // holds no message written for an agent, else the agent picked last
  const [picked, setKind] = useState<StartChoice>(() =>
    onRunCommand &&
    shellRuns(paneId).length > 0 &&
    (loadDraft(paneId) === '' || loadShellDraft(paneId) !== '')
      ? 'shell'
      : savedKind(choices),
  )
  // A choice no longer offered (Run commands from Chat turned off while
  // this shows) gives way to one that is; the draft stays
  const kind = choices.includes(picked) ? picked : savedKind(choices)
  // Each recipient's own draft: Terminal's apart from the agents'
  const draftOf = (k: StartChoice) =>
    k === 'shell' ? loadShellDraft(paneId) : loadDraft(paneId)
  const keep = (k: StartChoice, value: string) =>
    k === 'shell' ? saveShellDraft(paneId, value) : saveDraft(paneId, value)
  // This start's mode: the agent's default from Settings until the chip
  // picks another (picking another agent goes back to its default)
  const [pickedMode, setPickedMode] = useState<{
    kind: StartAgentKind
    mode: string
  }>()
  // Either one only while this client may still pick it
  const mode =
    kind === 'shell'
      ? 'default'
      : startModeOf(
          kind,
          pickedMode?.kind === kind
            ? pickedMode.mode
            : settings[AGENT_MODE_SETTING[kind]],
          modes,
        )
  // How many extra flags the desktop app set for each agent, on the machine
  // the start runs on
  const [extra, setExtra] = useState<Partial<Record<StartAgentKind, number>>>(
    {},
  )
  useEffect(() => {
    if (!modes) return
    let live = true
    // Only the newest read counts: an older one answering later is dropped
    let reads = 0
    const read = () => {
      const n = ++reads
      return fetchAgentStartFlags(true).then(
        (r) => {
          if (!live || n !== reads) return
          const counts: Partial<Record<StartAgentKind, number>> = {}
          for (const [k, v] of Object.entries(r.kinds)) {
            counts[k as StartAgentKind] = v.count
          }
          setExtra(counts)
        },
        () => {
          // No count shown: the start still adds them
        },
      )
    }
    read()
    // Saved again in Settings while this is open
    window.addEventListener(AGENT_START_FLAGS_EVENT, read)
    return () => {
      live = false
      window.removeEventListener(AGENT_START_FLAGS_EVENT, read)
    }
  }, [modes])
  const [text, setText] = useState(() => draftOf(kind))
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // A "!" message waits for the user to confirm it
  const [confirmingShell, setConfirmingShell] = useState(false)
  const boxRef = useRef<HTMLTextAreaElement>(null)
  const limitId = useId()
  const showError = useCallback((m: string) => setError(m), [])
  const images = useChatAttachments(paneId, showError)
  const shell = kind === 'shell'
  // The command sent from here, or from the composer this one replaced,
  // was typed: its box empties (an agent's draft is never touched)
  const shellRef = useRef(shell)
  shellRef.current = shell
  useEffect(
    () =>
      onShellDraftCleared(paneId, () => {
        if (shellRef.current) setText('')
      }),
    [paneId],
  )
  const label = (k: StartChoice) =>
    k === 'shell' ? t('chat.shell.name') : agentLabel(k)
  const agent = label(kind)
  // The start's prompt is text only; only Claude Code takes images from the
  // Chat before its first message, so the others get none here
  const imagesOn = uploads && !shell && queueableKind(kind as StartAgentKind)

  // Another recipient picked: the text written goes with it (the user chose
  // it for that text), else that recipient's own draft shows
  const pick = (k: StartChoice) => {
    if ((k === 'shell') !== shell) {
      if (text !== '') {
        keep(kind, '')
        keep(k, text)
      } else {
        setText(draftOf(k))
      }
    }
    setKind(k)
  }

  const update = (value: string) => {
    setText(value)
    keep(kind, value)
    // An image goes with its token: deleting "[Image #n]" removes it
    const kept = imageTokensIn(value)
    for (const a of images.items) if (!kept.has(a.n)) images.remove(a.key)
  }

  const bytes = byteLength(text)
  const tooLong = bytes > MAX_MESSAGE_BYTES
  const hasImages = images.items.length > 0
  const canSend =
    !sending &&
    (text.trim() !== '' || images.ids.length > 0) &&
    !tooLong &&
    !images.uploading &&
    !images.failed &&
    // Images only go with an agent that takes them
    (!hasImages || imagesOn)

  const send = async (confirmed = false) => {
    if (!canSend) return
    if (shell) {
      // Terminal is a choice only with onRunCommand
      const run = onRunCommand as RunCommand
      // The draft as sent: cleared after only if nothing changed it since
      const revision = shellDraftRevision(paneId)
      // Empties this box and any composer drawn in its place meanwhile
      const sent = () => clearShellDraft(paneId, revision)
      setSending(true)
      const refused = await run(text.trim(), sent)
      setSending(false)
      if (refused !== null) {
        setError(refused)
        return
      }
      setError(null)
      sent()
      return
    }
    // "!" runs the rest as a shell command in the agent when the message
    // reaches its input box (sent after the start): asked as the Chat's
    // composer asks
    if (!confirmed && text.trimStart().startsWith('!')) {
      setConfirmingShell(true)
      return
    }
    const m = messageWithImages(text, images.ready)
    const message: FirstMessage = { ...m, draft: text, items: images.items }
    setSending(true)
    setError(null)
    saveKind(kind)
    const ok = await onStart(kind as StartAgentKind, message, {
      mode,
      extraFlags: extra[kind as StartAgentKind] ?? 0,
    })
    setSending(false)
    if (!ok) return // the record says why; the message stays
    setText('')
    saveDraft(paneId, '')
    images.clear()
  }

  const attachImage = (file: File) => {
    const added = images.add(file, imageTokensIn(text))
    if (!added) return
    // The image goes where the caret is (the box is always drawn)
    const box = boxRef.current as HTMLTextAreaElement
    update(
      insertImageToken(text, box.selectionStart, box.selectionEnd, added.n)
        .text,
    )
  }

  const attach = async () => {
    const file = await pickImageFile()
    if (file) attachImage(file)
  }

  const onPaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    if (!imagesOn || sending) return
    const file = imageFromClipboard(e.clipboardData)
    if (!file) return
    e.preventDefault()
    attachImage(file)
  }

  const removeImage = (key: number) => {
    for (const a of images.items) {
      if (a.key === key) update(removeImageToken(text, a.n))
    }
    images.remove(key)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (!isSendKey(e, enterSends)) return
    e.preventDefault()
    void send()
  }

  // Images attached, then an agent picked that takes none at its start
  const imagesHeld = hasImages && !imagesOn
  const refused = record?.phase === 'failed' && record.error && t(record.error)
  const notice = error ?? (sending ? null : refused)
  const rows = Math.min(MAX_ROWS, Math.max(2, text.split('\n').length))
  return (
    <div className={`w-full text-left ${fill ? '' : 'max-w-2xl'}`}>
      {!compact && (
        <p className="mb-2 text-center">
          {shell ? t('chat.shell.lead') : t('chat.start.lead', { agent })}
        </p>
      )}
      {notice && (
        <div role="alert">
          <Banner variant="danger">{notice}</Banner>
        </div>
      )}
      {tooLong && (
        <p id={limitId} className="px-3 pt-2 text-[12px] text-danger">
          {t('chat.composer.size', {
            used: Math.ceil(bytes / 1024),
            max: MAX_MESSAGE_BYTES / 1024,
          })}
        </p>
      )}
      {imagesHeld && (
        <p className="px-3 pt-2 text-[12px] text-warning">
          {t('chat.start.noImages', { agent })}
        </p>
      )}
      <ChatAttachments
        items={images.items}
        onRemove={removeImage}
        disabled={sending}
      />
      <div
        onPointerDown={(e) => {
          if ((e.target as Element).closest('button, textarea, [role="menu"]'))
            return
          e.preventDefault()
          boxRef.current?.focus()
        }}
        className="m-2 flex cursor-text flex-col rounded-panel border border-border-strong bg-surface-raised focus-within:border-accent has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-accent ui-terminal:bg-bg"
      >
        <textarea
          ref={boxRef}
          aria-label={
            shell
              ? t('chat.shell.placeholder')
              : t('chat.composer.messageTo', { agent })
          }
          aria-describedby={tooLong ? limitId : undefined}
          value={text}
          rows={rows}
          readOnly={sending}
          aria-busy={sending}
          onChange={(e) => update(e.target.value)}
          onKeyDown={onKeyDown}
          onPaste={onPaste}
          placeholder={
            shell
              ? t('chat.shell.placeholder')
              : t('chat.start.placeholder', { agent })
          }
          className="block w-full min-w-0 resize-none border-0 bg-transparent px-3 pt-2.5 pb-1 text-[15px] text-fg placeholder:text-fg-subtle focus:outline-hidden"
        />
        {/* The chips give way on a narrow row (a phone, a long label), cut
            short with an ellipsis: their menus' boxes would otherwise keep
            their labels' width and push the send button out of the card */}
        <div className="flex items-center gap-1 px-1 pb-1">
          <div className="min-w-0">
            <Menu
              label={t('chat.start.agentChoice', { agent })}
              menuLabel={t('chat.start.agent')}
              align="start"
              // Opens over the chip: the recent sessions under the composer
              // stay in sight
              side="above"
              disabled={sending}
              textTrigger="inline-flex h-7 max-w-full items-center gap-1.5 rounded-full px-2.5 text-[12px] font-medium text-fg-muted hover:bg-surface hover:text-fg aria-expanded:bg-surface aria-expanded:text-fg disabled:opacity-50 disabled:hover:bg-transparent pointer-coarse:h-9"
              trigger={
                <>
                  <ChoiceLogo kind={kind} size={14} />
                  <span className="truncate">{agent}</span>
                  <ChevronDown
                    size={14}
                    aria-hidden="true"
                    className="shrink-0 text-fg-subtle"
                  />
                </>
              }
            >
              {choices.map((k) => (
                <MenuItemRadio
                  key={k}
                  checked={k === kind}
                  icon={<ChoiceLogo kind={k} size={16} />}
                  onSelect={() => {
                    // Another agent: back to its default; the same one keeps
                    // the mode picked
                    if (k !== kind) setPickedMode(undefined)
                    pick(k)
                  }}
                >
                  {label(k)}
                </MenuItemRadio>
              ))}
            </Menu>
          </div>
          {modes && !shell && (
            <div className="min-w-0">
              <AgentModeChip
                kind={kind as StartAgentKind}
                mode={mode}
                modes={modes}
                onChange={(m) =>
                  setPickedMode({ kind: kind as StartAgentKind, mode: m })
                }
                disabled={sending}
                extraFlags={extra[kind as StartAgentKind]}
              />
            </div>
          )}
          {uploads && !shell && (
            <IconButton
              aria-label={t('chat.composer.attach')}
              title={
                imagesOn
                  ? t('chat.composer.attach')
                  : t('chat.start.noImages', { agent })
              }
              disabled={!imagesOn || sending || images.full}
              onClick={attach}
            >
              <ImagePlus size={18} aria-hidden="true" />
            </IconButton>
          )}
          {/* The send button is an item of the row itself: in a box that
              shrinks with the hint it ran out past the card's border */}
          {!isMobile && (
            <span className="ml-auto mr-1 min-w-0 truncate text-[12px] text-fg-subtle">
              {t(enterSends ? 'chat.composer.hintEnter' : 'chat.composer.hint')}
            </span>
          )}
          <IconButton
            aria-label={t('chat.composer.send')}
            title={t('chat.composer.send')}
            variant="primary"
            disabled={!canSend}
            onClick={() => void send()}
            className={isMobile ? 'ml-auto' : ''}
          >
            <SendHorizontal size={18} aria-hidden="true" />
          </IconButton>
        </div>
      </div>
      {shell && shellNote && (
        <p className="px-3 pt-1.5 text-[12px] text-fg-subtle">{shellNote}</p>
      )}
      <ShellSendConfirm
        message={confirmingShell ? text : null}
        agent={agent}
        onCancel={() => setConfirmingShell(false)}
        onConfirm={() => {
          setConfirmingShell(false)
          void send(true)
        }}
      />
    </div>
  )
}
