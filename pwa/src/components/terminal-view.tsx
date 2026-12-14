import { FitAddon } from '@xterm/addon-fit'
import { Unicode11Addon } from '@xterm/addon-unicode11'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
} from 'react'
import { DEFAULT_SIZE } from '../hooks/use-font-size'
import { MAX_SCROLL_LINES, scrollPane } from '../hooks/use-mux-api'
import { terminalShortcut } from '../hooks/use-shortcuts'
import { type StreamControl, useTermSocket } from '../hooks/use-term-socket'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import {
  accentColor,
  readToken,
  type UiAccent,
  type UiStyle,
} from '../ui-style'
import { attachAndroidInput } from '../utils/android-input'
import { backendIsPaneStream } from '../utils/backend'
import { replacementInput } from '../utils/ime-replacement'
import { safeUrl } from '../utils/markdown-safety'
import { recordSelection } from '../utils/pane-selection'
import { isAndroid, isApplePlatform } from '../utils/platform'
import {
  blockContextMenu,
  copyTerminalSelection,
  isCopyShortcut,
  remeasureTerminalFont,
  setTerminalFontFamily,
  setTerminalFontSize,
  setTerminalTheme,
  terminalRowHeight,
  unblockContextMenu,
} from '../utils/terminal-bridge'
import { quoteFamilies, terminalFontFamily } from '../utils/terminal-font'
import { registerTerminalProbe, visibleLines } from '../utils/terminal-probe'
import { loadWebgl, type WebglHandle } from '../utils/terminal-webgl'
import { imageFromClipboard } from '../utils/upload-image'
import { cancelLeftFrames } from '../utils/xterm-pending-work'
import { type ConnectionState, isDown } from './connection-indicator'
import { FOCUS_RING } from './ui/button'

// Keys that only change another key; one held is no key typed
const MODIFIER_KEYS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'CapsLock'])

// What terminal-bridge drives. The object is stable for the component's
// lifetime; its fields always reflect the current terminal.
export interface TerminalHandle {
  readonly term: Terminal | null
  readonly element: HTMLElement | null
  // Element that scrolls horizontally when a server-sized pane is wider
  // than the screen.
  readonly scroller: HTMLElement | null
  readonly connectionState: ConnectionState
  // Backend has tmux copy mode.
  readonly copyModeSupported: boolean
  // Whether this terminal is in tmux copy mode.
  copyMode: boolean
  // Scrolls the pane's history through the backend, lines rows back
  // (negative: toward the live screen); false when the backend does not.
  scrollHistory: (lines: number) => boolean
  // Sends raw input; false when the stream is not open.
  send: (data: string) => boolean
  // Pastes text; false when the stream is not open (nothing was sent).
  paste: (text: string) => boolean
  reconnect: () => void
}

interface Props {
  paneId?: string
  backend?: string
  // Reconnect when paneId changes (Caps.clientSideSelect).
  followPane?: boolean
  // Without followPane, reconnect when this changes (tmux: the session).
  streamKey?: string
  // A new value each time a snapshot still lists paneId: an exited stream
  // reconnects once at the next value.
  paneSeen?: unknown
  copyModeSupported?: boolean
  // The backend scrolls the pane's history (Caps.scroll): the stream only
  // carries screen renders, so the xterm.js scrollback is turned off.
  serverScroll?: boolean
  // The stream carries the program's own bytes (Caps.altScroll): a program
  // on the alternate screen that asked for mouse reports keeps its history
  // itself, so scrolls go to the backend, which types them as wheel reports
  // (herdr-core, Claude Code's fullscreen mode).
  altScroll?: boolean
  // Wrap pastes in bracketed-paste markers (herdr pane running an agent).
  bracketedPaste?: boolean
  fontSize?: number
  // Font installed on this device, tried before the default monospace fonts.
  fontFamily?: string
  // Draw with WebGL2 where the browser has it (the setting); else, and
  // whenever WebGL cannot run, xterm.js's DOM renderer draws.
  gpuRenderer?: boolean
  theme?: 'light' | 'dark'
  // Current UI style: a change re-reads the background token.
  uiStyle?: UiStyle
  // Accent color: other than 'auto', the cursor and the selection take it.
  uiAccent?: UiAccent
  disableContextMenu?: boolean
  // View-only role: the terminal shows the pane but sends nothing typed.
  readOnly?: boolean
  // The role is known to be full: keep a stream token for the next stream
  // (useTermSocket's spareToken).
  spareToken?: boolean
  // herdr: size the pane to this terminal while the page is shown
  // (Caps.driveSize and the setting both on).
  driveSize?: boolean
  // Driving stopped without being asked: another device took over, or the
  // backend could not drive the size.
  onDriveLost?: (reason: 'taken-over' | 'failed') => void
  // With driveSize, the size is taken back once this terminal is used again
  // (a key, the focus, the window resized) after another device took it.
  retakeDrive?: boolean
  // Another view covers the terminal: its size stays as it is. The view's
  // input area (a dialog card) grows and shrinks below it, which would
  // otherwise resize the pane, and Claude Code cuts a dialog taller than
  // the pane, so the card would come and go with it.
  covered?: boolean
  // A person is looking at this pane here: drawn, not covered by another
  // view than Chat, on a full client. Shared as herdr.seen (hc).
  watched?: boolean
  onConnectionStateChange?: (state: ConnectionState) => void
  // A paste that carries an image and no text goes here instead of the
  // terminal (the server has uploads); unset, every paste is text.
  onPasteImage?: (image: File) => void
  // Copy the selection when a mouse drag ends (the setting).
  copyOnSelect?: boolean
  // Layout view: the font size the tab's layout fits at. The grid is drawn
  // at it, never fitted to the view, and nothing pads or scrolls it.
  fixedFontSize?: number
  // herdr: the layout of the pane's tab may have changed (a layout frame, or
  // a size frame other than a stream's first).
  onLayoutSignal?: () => void
  // A selection was copied: by Ctrl+Shift+C ('key') or a drag ending with
  // copyOnSelect ('select').
  onCopy?: (result: 'ok' | 'failed', how: 'key' | 'select') => void
  // With copyOnSelect, a mouse drag went to the program in the pane as mouse
  // reports (tmux mouse on, vim mouse=a), so nothing was selected.
  onDragReported?: () => void
}

// What the Reconnect button says, by why the stream is down
const FAILED_TEXT: Record<'disconnected' | 'error' | 'evicted', MessageKey> = {
  disconnected: 'shell.connection.disconnected',
  error: 'shell.terminal.lost',
  evicted: 'shell.connection.evicted',
}

// Foreground colours reach WCAG AA (4.5:1) on the terminal background of every
// UI style (ANSI black stays black: programs use it as a background). On the
// light background the bright colours are darker than the normal ones, so they
// stay AA and still tell apart. The backgrounds here are the neutral style's,
// used when no token is readable.
export const THEMES = {
  light: {
    background: '#f7f7f8',
    foreground: '#24292e',
    cursor: '#24292e',
    cursorAccent: '#f7f7f8',
    selectionBackground: 'rgba(3, 102, 214, 0.3)',
    selectionForeground: '#24292e',
    black: '#24292e',
    red: '#d42d3d',
    green: '#208037',
    yellow: '#8c6c00',
    blue: '#0366d6',
    magenta: '#6f42c1',
    cyan: '#1b7c83',
    white: '#68707a',
    brightBlack: '#586069',
    brightRed: '#b11f2b',
    brightGreen: '#19682b',
    brightYellow: '#705805',
    brightBlue: '#0052b0',
    brightMagenta: '#582fa3',
    brightCyan: '#226475',
    brightWhite: '#545b63',
  },
  dark: {
    background: '#0c0c0e',
    foreground: '#d2d2d2',
    cursor: '#adadad',
    cursorAccent: '#0c0c0e',
    selectionBackground: 'rgba(255, 255, 255, 0.2)',
    selectionForeground: '#ffffff',
    black: '#000000',
    red: '#f22200',
    green: '#5ea702',
    yellow: '#cfae00',
    blue: '#457fba',
    magenta: '#95709a',
    cyan: '#00a7aa',
    white: '#dbded8',
    brightBlack: '#7b7d79',
    brightRed: '#f54235',
    brightGreen: '#99e343',
    brightYellow: '#fdeb61',
    brightBlue: '#84b0d8',
    brightMagenta: '#bc94b7',
    brightCyan: '#37e6e8',
    brightWhite: '#f1f1f0',
  },
}

// Weight of a chosen accent under selected text: selectionForeground keeps
// 4.5:1 on it over the terminal background of every style
// (terminal-view.test.tsx).
const ACCENT_SELECTION_ALPHA = { light: 0.28, dark: 0.32 }

// xterm.js needs a concrete colour, not var(): the background comes from the
// --tm-term-bg token of the current style and theme, the palette from THEMES.
// Without the stylesheet (tests) THEMES keeps its own background. An accent
// color other than 'auto' paints the cursor and the selection; it comes from
// UI_ACCENTS, not the token, so it needs no stylesheet either.
export function terminalTheme(
  theme: 'light' | 'dark',
  accent: UiAccent = 'auto',
) {
  const background = readToken('--tm-term-bg')
  const base = background
    ? { ...THEMES[theme], background, cursorAccent: background }
    : THEMES[theme]
  const color = accentColor(accent)
  if (!color) return base
  const hex = color[theme][0]
  const [r, g, b] = [1, 3, 5].map((i) =>
    Number.parseInt(hex.slice(i, i + 2), 16),
  )
  return {
    ...base,
    cursor: hex,
    selectionBackground: `rgba(${r}, ${g}, ${b}, ${ACCENT_SELECTION_ALPHA[theme]})`,
  }
}

// Lines of history xterm.js keeps when the backend does not scroll the pane.
const SCROLLBACK = 5000

// Smallest font a server-sized pane is shrunk to; beyond that it scrolls.
export const MIN_FONT_SIZE = 6

// How long the first output of a stream opened again is held before it is
// written. The backend's redraw comes in pieces a moment apart, the first
// only clearing the screen (tmux's attach); written together, the old screen
// stays until the new one is drawn instead of a blank frame between.
export const REDRAW_HOLD_MS = 50

// Quiet time before a resized container is fitted again. An animated resize
// (the sidebar opening) changes the size at every frame; fitting each one
// would redraw the terminal and resize the pane on the server every frame.
export const RESIZE_SETTLE_MS = 100

// Replies xterm.js generates for terminal queries: device attributes
// (CSI ? … c, CSI > … c), cursor position (CSI row;col R) and focus
// reports (CSI I, CSI O). herdr answers queries itself, so any such reply
// typed into a herdr pane would show up as garbage at the prompt.
// biome-ignore lint/suspicious/noControlCharactersInRegex: matches escape sequences
const TERMINAL_REPLY = /\x1b\[[?>][\d;]*c|\x1b\[\d+;\d+R|\x1b\[[IO]/g

export function stripTerminalReplies(data: string): string {
  return data.replace(TERMINAL_REPLY, '')
}

// How far the mouse has to move between press and release for a drag
const DRAG_MIN_PX = 4

// biome-ignore lint/suspicious/noControlCharactersInRegex: matches the paste end marker
const PASTE_END = /\x1b\[201~/g

// Control characters other than tab and line breaks, DEL and C1 (0x9b is an
// 8-bit CSI): with ESC gone, no end marker can be rebuilt from what is left
// after the markers are removed ("\x1b[20" + "\x1b[201~" + "1~").
// biome-ignore lint/suspicious/noControlCharactersInRegex: matches control characters
const PASTE_CONTROL = /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f]/g

// Opens a link (OSC 8) a program printed: only http(s), in a new tab that
// cannot reach this one. Terminal output is untrusted, and a javascript: URL
// would run in the origin that controls the shell.
export function openTerminalLink(uri: string): void {
  const url = safeUrl(uri)
  if (url) window.open(url.href, '_blank', 'noopener,noreferrer')
}

// A paste without end markers or control characters: whatever brackets it
// (xterm, or bracketPaste), nothing in it ends the paste early and reaches
// the program as typed keys.
export function cleanPaste(text: string): string {
  return text.replace(PASTE_END, '').replace(PASTE_CONTROL, '')
}

export function bracketPaste(text: string): string {
  return `\x1b[200~${cleanPaste(text)}\x1b[201~`
}

// Rows a wheel event scrolls into the history (negative: toward the live
// screen). Pixel deltas are counted in rows of rowHeight pixels.
export function wheelRows(
  ev: Pick<WheelEvent, 'deltaY' | 'deltaMode'>,
  rowHeight: number,
  pageRows: number,
): number {
  if (ev.deltaMode === 1) return -ev.deltaY
  if (ev.deltaMode === 2) return -ev.deltaY * pageRows
  return -ev.deltaY / rowHeight
}

// Font size at which a cols×rows grid fits the space available at fontSize.
export function fitFontSize(
  fontSize: number,
  available: { cols: number; rows: number } | undefined,
  size: { cols: number; rows: number },
): number {
  if (!available?.cols || !available.rows) return fontSize
  const scale = Math.min(
    1,
    available.cols / size.cols,
    available.rows / size.rows,
  )
  return Math.max(MIN_FONT_SIZE, Math.floor(fontSize * scale))
}

// Font shown for a server-fixed grid: the chosen size counts zoom steps from
// the default, one pixel per step of 2, added to the size the grid fits at
// (base, measured at the default size). A scaled font would stick at the
// minimum for every step on a phone, where base is often already there.
export function zoomFontSize(base: number, chosen: number): number {
  return Math.max(MIN_FONT_SIZE, Math.floor(base + (chosen - DEFAULT_SIZE) / 2))
}

export const TerminalView = forwardRef<TerminalHandle, Props>(
  (
    {
      paneId,
      backend = 'tmux',
      followPane = false,
      streamKey,
      paneSeen,
      copyModeSupported = true,
      serverScroll = false,
      altScroll = false,
      bracketedPaste = false,
      fontSize = 14,
      fontFamily = '',
      gpuRenderer = false,
      theme = 'dark',
      uiStyle,
      uiAccent = 'auto',
      disableContextMenu = true,
      readOnly = false,
      spareToken = false,
      driveSize = false,
      onDriveLost,
      retakeDrive = false,
      covered = false,
      watched = false,
      onConnectionStateChange,
      onPasteImage,
      copyOnSelect = false,
      onCopy,
      onDragReported,
      fixedFontSize,
      onLayoutSignal,
    },
    ref,
  ) => {
    const fixedFontRef = useRef(fixedFontSize)
    fixedFontRef.current = fixedFontSize
    const onLayoutSignalRef = useRef(onLayoutSignal)
    onLayoutSignalRef.current = onLayoutSignal
    // The stream's first size frame came: a later one is the layout changing.
    const sizedRef = useRef(false)
    const coveredRef = useRef(covered)
    coveredRef.current = covered
    // Fitted at least once: a covered terminal then keeps that size, also
    // when its stream opens again or its font changes
    const fittedRef = useRef(false)
    const containerRef = useRef<HTMLDivElement>(null)
    const scrollerRef = useRef<HTMLDivElement>(null)
    const termRef = useRef<Terminal | null>(null)
    const fitRef = useRef<FitAddon | null>(null)
    // Size fixed by the backend (herdr); while set, the client never resizes
    // the pane and only scales its font.
    const serverSizeRef = useRef<{ cols: number; rows: number } | null>(null)
    const fontSizeRef = useRef(fontSize)
    fontSizeRef.current = fontSize
    const fontFamilyRef = useRef(fontFamily)
    fontFamilyRef.current = fontFamily
    const gpuRendererRef = useRef(gpuRenderer)
    gpuRendererRef.current = gpuRenderer
    const uiAccentRef = useRef(uiAccent)
    uiAccentRef.current = uiAccent
    // The WebGL renderer while it is wanted (it may still be loading)
    const webglRef = useRef<WebglHandle | null>(null)
    // herdr (and herdr-core) fixes the pane size and answers terminal
    // queries itself.
    const isHerdr = backendIsPaneStream(backend)
    const isHerdrRef = useRef(isHerdr)
    isHerdrRef.current = isHerdr
    const copyModeRef = useRef(copyModeSupported)
    copyModeRef.current = copyModeSupported
    const bracketedRef = useRef(bracketedPaste)
    bracketedRef.current = bracketedPaste
    const serverScrollRef = useRef(serverScroll)
    serverScrollRef.current = serverScroll
    const altScrollRef = useRef(altScroll)
    altScrollRef.current = altScroll
    const paneIdRef = useRef(paneId)
    paneIdRef.current = paneId
    const streamKeyRef = useRef(streamKey)
    streamKeyRef.current = streamKey
    // The stream the screen shows (pane and stream key at its open): the
    // same one opening again keeps the screen until its first output.
    const drawnStreamRef = useRef<string | null>(null)
    // That first output starts with a reset of the screen
    const pendingResetRef = useRef(false)
    // A fixed grid was laid out: the first output parsed after it scrolls
    // the cursor's row into view again (the size frame comes before the
    // redraw at that size, so the cursor is not known when it is laid out)
    const cursorScrollRef = useRef(false)
    // The output held meanwhile (REDRAW_HOLD_MS), and its timer
    const heldRef = useRef<Uint8Array[]>([])
    const heldTimerRef = useRef<ReturnType<typeof setTimeout> | undefined>(
      undefined,
    )
    const { t } = useT()
    // For the handlers set once: the language at the time they run
    const tRef = useRef(t)
    tRef.current = t
    const readOnlyRef = useRef(readOnly)
    readOnlyRef.current = readOnly
    const onPasteImageRef = useRef(onPasteImage)
    onPasteImageRef.current = onPasteImage
    const onCopyRef = useRef(onCopy)
    onCopyRef.current = onCopy
    const onDragReportedRef = useRef(onDragReported)
    onDragReportedRef.current = onDragReported
    const driveSizeRef = useRef(driveSize)
    driveSizeRef.current = driveSize
    const onDriveLostRef = useRef(onDriveLost)
    onDriveLostRef.current = onDriveLost
    // This client drives the pane size: the server said so in its latest
    // size frame. Reset with every stream.
    const drivingRef = useRef(false)
    // Driving was lost (taken over or failed); not asked for again until the
    // page is shown again or the setting is turned on again.
    const driveLostRef = useRef(false)
    const wantsDrive = useCallback(
      () =>
        isHerdrRef.current &&
        driveSizeRef.current &&
        !driveLostRef.current &&
        document.visibilityState === 'visible',
      [],
    )
    // Rows scrolled but not sent yet, and the pane they are for; one request
    // is in flight at a time, so a fast wheel does not queue one per event.
    const scrollPendingRef = useRef(0)
    const scrollPaneRef = useRef<string | undefined>(undefined)
    const scrollBusyRef = useRef(false)
    // The view may be above the live screen; the next input returns it.
    // The view is the backend's and outlives a stream, so a new stream starts
    // out assuming it is scrolled (returning costs nothing when it is not).
    const scrolledRef = useRef(true)
    // Fraction of a row left over from pixel wheel deltas.
    const wheelRestRef = useRef(0)

    const flushScroll = useCallback(async () => {
      if (scrollBusyRef.current) return
      scrollBusyRef.current = true
      try {
        while (scrollPendingRef.current !== 0) {
          const lines = Math.max(
            -MAX_SCROLL_LINES,
            Math.min(MAX_SCROLL_LINES, scrollPendingRef.current),
          )
          scrollPendingRef.current = 0
          const pane = scrollPaneRef.current
          if (pane) await scrollPane(pane, lines).catch(() => false)
        }
      } finally {
        scrollBusyRef.current = false
      }
    }, [])

    // Scrolls go to the backend: it scrolls the pane, or the program on the
    // alternate screen takes them as the wheel.
    const backendScrolls = useCallback(() => {
      if (serverScrollRef.current) return true
      const term = termRef.current
      return (
        altScrollRef.current &&
        !!term &&
        term.buffer.active.type === 'alternate' &&
        term.modes.mouseTrackingMode !== 'none'
      )
    }, [])

    const scrollHistory = useCallback(
      (lines: number) => {
        if (!backendScrolls()) return false
        if (lines > 0) scrolledRef.current = true
        if (lines !== 0) {
          // Rows still pending for another pane are dropped, not moved.
          if (scrollPaneRef.current !== paneIdRef.current) {
            scrollPaneRef.current = paneIdRef.current
            scrollPendingRef.current = 0
          }
          scrollPendingRef.current += lines
          void flushScroll()
        }
        return true
      },
      [backendScrolls, flushScroll],
    )

    // Input goes to the live screen, so show it again before sending any.
    const toLiveScreen = useCallback(() => {
      if (scrolledRef.current && backendScrolls()) {
        scrolledRef.current = false
        scrollHistory(-MAX_SCROLL_LINES)
      }
    }, [backendScrolls, scrollHistory])

    // Keeps the cursor's row, where the prompt is, at the bottom of the view
    // while a fixed grid is taller than it: the bottom rows of a full
    // screen, the top of one whose shell has written only a few lines (a
    // 200x120 terminal no viewer sized). The scroll clamps to 0 when it fits.
    const scrollToCursor = useCallback(() => {
      const term = termRef.current
      const el = scrollerRef.current
      const fixed = serverSizeRef.current
      if (!term || !el || !fixed) return
      const below = term.buffer.active.cursorY + 1
      el.scrollTop = Math.max(
        0,
        (el.scrollHeight * below) / fixed.rows - el.clientHeight,
      )
    }, [])

    // Writes output, scrolling to the cursor once it is parsed when a
    // fixed grid was laid out since the last output
    const writeOutput = useCallback(
      (term: Terminal, data: Uint8Array) => {
        if (!cursorScrollRef.current) {
          term.write(data)
          return
        }
        cursorScrollRef.current = false
        term.write(data, scrollToCursor)
      },
      [scrollToCursor],
    )

    const layout = useCallback(() => {
      const term = termRef.current
      const fit = fitRef.current
      /* v8 ignore next */
      if (!term || !fit) return
      const fixed = serverSizeRef.current
      const fixedFont = fixedFontRef.current
      if (fixedFont) {
        term.options.fontSize = fixedFont
        if (fixed) term.resize(fixed.cols, fixed.rows)
        return
      }
      if (!fixed) {
        if (coveredRef.current && fittedRef.current) return
        // A fixed grid may have left a zoomed font behind.
        term.options.fontSize = fontSizeRef.current
        fit.fit()
        fittedRef.current = true
        return
      }
      const chosen = fontSizeRef.current
      term.options.fontSize = DEFAULT_SIZE
      const base = fitFontSize(DEFAULT_SIZE, fit.proposeDimensions(), fixed)
      if (base < DEFAULT_SIZE) {
        term.options.fontSize = zoomFontSize(base, chosen)
      } else {
        // The grid fits at the default size (a large screen): the chosen
        // size applies as is, shrunk only as far as the grid needs.
        term.options.fontSize = chosen
        term.options.fontSize = fitFontSize(
          chosen,
          fit.proposeDimensions(),
          fixed,
        )
      }
      term.resize(fixed.cols, fixed.rows)
      // A grid still taller than the view (the font is at its minimum, e.g.
      // with the keyboard open) keeps the cursor's row in view: now, with
      // the screen shown, and again once the next output is parsed.
      cursorScrollRef.current = true
      requestAnimationFrame(scrollToCursor)
    }, [scrollToCursor])

    // Drops what is held for the stream that showed last
    const dropHeld = useCallback(() => {
      clearTimeout(heldTimerRef.current)
      heldRef.current = []
    }, [])

    // The reset a stream opened again put off, done now with the output
    // held: in the write stream (RIS, which xterm.js runs as term.reset()),
    // so it is parsed in the same pass as what follows it and no blank
    // screen is drawn between.
    const flushReset = useCallback(
      (term: Terminal) => {
        if (!pendingResetRef.current) return
        pendingResetRef.current = false
        const held = heldRef.current
        dropHeld()
        term.write('\x1bc')
        for (const data of held) writeOutput(term, data)
      },
      [dropHeld, writeOutput],
    )

    const onControl = useCallback(
      (msg: StreamControl) => {
        const term = termRef.current
        /* v8 ignore next */
        if (!term) return
        if (msg.type === 'layout') {
          onLayoutSignalRef.current?.()
        } else if (msg.type === 'size') {
          if (sizedRef.current) onLayoutSignalRef.current?.()
          sizedRef.current = true
          drivingRef.current = !!msg.driving
          if (msg.reason) {
            driveLostRef.current = true
            // Shown again, the page asks again: nothing to tell then.
            if (document.visibilityState === 'visible') {
              onDriveLostRef.current?.(msg.reason)
            }
          } else if (isHerdrRef.current && !!msg.driving !== wantsDrive()) {
            // A request made while the socket was still opening was dropped,
            // or this frame is older than the latest request: ask again.
            socketRef.current.sendDrive(wantsDrive())
          }
          if (msg.driving) {
            // Sized like tmux: the chosen font, fitted, and sent once the
            // view has a size to fit.
            serverSizeRef.current = null
            layout()
            const dims = fitRef.current?.proposeDimensions()
            if (dims?.cols && dims.rows) {
              socketRef.current.sendResize({ cols: term.cols, rows: term.rows })
            }
            return
          }
          serverSizeRef.current = { cols: msg.cols, rows: msg.rows }
          layout()
        } else if (msg.type === 'exit') {
          // Not on the screen kept from before the stream opened again
          flushReset(term)
          term.write(`\r\n[${tRef.current('shell.terminal.exited')}]\r\n`)
          // What reconnects after an exit is never the same stream: tmux,
          // restarted after its last session ended, numbers its sessions
          // and panes from 0 again
          drawnStreamRef.current = null
        } else if (msg.type === 'error') {
          flushReset(term)
          term.write(
            `\r\n[${msg.message ?? tRef.current('shell.terminal.streamError')}]\r\n`,
          )
        }
      },
      [layout, wantsDrive, flushReset],
    )

    const socket = useTermSocket({
      paneId,
      followPane,
      streamKey,
      paneSeen,
      visible: watched && !readOnly,
      spareToken,
      // The size the client would take, so measured at the chosen font,
      // not the zoomed one a fixed grid shows.
      getSize: () => {
        const term = termRef.current
        const fit = fitRef.current
        /* v8 ignore next */
        if (!term || !fit) return null
        const shown = term.options.fontSize
        if (shown !== fontSizeRef.current) {
          term.options.fontSize = fontSizeRef.current
        }
        const dims = fit.proposeDimensions()
        if (term.options.fontSize !== shown) term.options.fontSize = shown
        return dims?.cols && dims.rows ? dims : null
      },
      // WebGL draws narrower cells than the DOM renderer that draws until
      // it loads: measured before, a herdr stream would drive the pane at
      // fewer columns than the terminal then fits, and resize it twice.
      sizeReady: () => webglRef.current?.ready,
      drive: () => wantsDrive(),
      onOutput: (data) => {
        const term = termRef.current
        if (!term) return
        if (pendingResetRef.current) {
          if (!heldRef.current.length) {
            heldTimerRef.current = setTimeout(
              () => flushReset(termRef.current!),
              REDRAW_HOLD_MS,
            )
          }
          heldRef.current.push(data)
          return
        }
        writeOutput(term, data)
      },
      onControl,
      onOpen: () => {
        const term = termRef.current
        /* v8 ignore next */
        if (!term) return
        // Every stream starts with a full redraw from the backend. The same
        // stream opening again (the page shown again, the network back)
        // keeps its screen until that redraw comes, reset just before it.
        // Another stream (another tmux session, another pane) clears it at
        // once: its keys must never go out under the old one's screen, nor
        // with the old program's modes (mouse, keypad, bracketed paste).
        const stream = `${paneIdRef.current}\n${streamKeyRef.current ?? ''}`
        // Output held for a stream that closed again: the new one redraws
        dropHeld()
        if (drawnStreamRef.current === stream) {
          pendingResetRef.current = true
        } else {
          drawnStreamRef.current = stream
          pendingResetRef.current = false
          term.reset()
        }
        scrolledRef.current = true
        serverSizeRef.current = null
        // The old stream's mode does not carry over; wait for a size frame.
        drivingRef.current = false
        sizedRef.current = false
        layout()
        if (!isHerdrRef.current) {
          socket.sendResize({ cols: term.cols, rows: term.rows })
        }
      },
    })
    const socketRef = useRef(socket)
    socketRef.current = socket

    useEffect(() => {
      onConnectionStateChange?.(socket.state)
    }, [socket.state, onConnectionStateChange])

    // One stable handle; getters read the latest refs.
    const handleRef = useRef<TerminalHandle | null>(null)
    if (!handleRef.current) {
      handleRef.current = {
        get term() {
          return termRef.current
        },
        get element() {
          return containerRef.current
        },
        get scroller() {
          return scrollerRef.current
        },
        get connectionState() {
          return socketRef.current.state
        },
        get copyModeSupported() {
          return copyModeRef.current
        },
        copyMode: false,
        scrollHistory: (lines) => scrollHistory(lines),
        // View-only: every path that sends input (toolbar keys, tmux copy
        // mode scrolling, paste) stops here, not only xterm's own onData.
        send: (data) => {
          if (readOnlyRef.current) return false
          toLiveScreen()
          return socketRef.current.send(data)
        },
        paste: (text) => {
          if (readOnlyRef.current) return false
          toLiveScreen()
          if (bracketedRef.current) {
            return socketRef.current.send(bracketPaste(text))
          }
          // xterm sends it through onData, which cannot report back. It
          // brackets the paste but leaves an end marker inside it.
          const term = termRef.current
          if (!term || socketRef.current.state !== 'connected') return false
          term.paste(cleanPaste(text))
          return true
        },
        reconnect: () => socketRef.current.reconnect(),
      }
    }
    useImperativeHandle(ref, () => handleRef.current!, [])

    // Create the terminal once.
    // biome-ignore lint/correctness/useExhaustiveDependencies: options are applied by the effects below
    useEffect(() => {
      const container = containerRef.current
      /* v8 ignore next */
      if (!container) return
      const term = new Terminal({
        fontSize: fontSizeRef.current,
        fontFamily: terminalFontFamily(fontFamilyRef.current),
        theme: terminalTheme(theme, uiAccentRef.current),
        cursorBlink: true,
        scrollback: SCROLLBACK,
        // xterm.js sizes its scrollbar (and FitAddon the room it keeps for
        // it) from this width, 14px when unset; 8px matches the thin
        // scrollbars in index.css. With no decorations the ruler draws nothing.
        overviewRuler: { width: 8 },
        linkHandler: { activate: (_event, uri) => openTerminalLink(uri) },
        // On a Mac, Option+drag selects in a pane that takes the mouse, as
        // Shift+drag does elsewhere.
        macOptionClickForcesSelection: true,
        // term.unicode, which Unicode11Addon registers its widths through
        allowProposedApi: true,
      })
      const fit = new FitAddon()
      term.loadAddon(fit)
      // The widths the programs and the multiplexers use: with the default
      // Unicode 6 table an emoji such as ✅ takes one cell here and two
      // there, so the text after it shifts and the cell a screen render
      // (Herdr) skips as the emoji's right half keeps what it showed before.
      term.loadAddon(new Unicode11Addon())
      term.unicode.activeVersion = '11'
      term.open(container)
      termRef.current = term
      fitRef.current = fit
      if (gpuRendererRef.current) webglRef.current = loadWebgl(term)
      // Android keyboards edit text instead of sending keys; see android-input
      const detachAndroidInput = isAndroid() ? attachAndroidInput(term) : null
      layout()
      const unprobe = registerTerminalProbe({
        paneId: () => paneIdRef.current,
        lines: () => visibleLines(term),
        webgl: () => !!webglRef.current?.active(),
        write: (data) => new Promise((done) => term.write(data, done)),
      })

      // With serverScroll the wheel scrolls the backend's history, unless the
      // program in the pane asked for mouse reports.
      term.attachCustomWheelEventHandler((ev) => {
        if (!serverScrollRef.current || term.modes.mouseTrackingMode !== 'none')
          return true
        const rows =
          wheelRestRef.current +
          wheelRows(ev, terminalRowHeight(term), term.rows)
        const whole = Math.trunc(rows)
        wheelRestRef.current = rows - whole
        scrollHistory(whole)
        return false
      })

      // Ctrl+Shift+C with a selection copies it and sends nothing; without
      // one the keys go to the pane as before. Allowed view-only too: it
      // only reads what the screen shows. Then an app shortcut marked to
      // run in the terminal is left to the window's dispatcher.
      term.attachCustomKeyEventHandler((ev) => {
        if (!isCopyShortcut(ev) || !term.hasSelection())
          return !terminalShortcut(ev)
        ev.preventDefault()
        void copyTerminalSelection(handleRef.current).then((result) => {
          if (result !== 'empty') onCopyRef.current?.(result, 'key')
        })
        return false
      })

      const subs = [
        term.onData((data) => {
          if (readOnlyRef.current) return
          const out = isHerdrRef.current ? stripTerminalReplies(data) : data
          if (!out) return
          toLiveScreen()
          socketRef.current.send(out)
        }),
        // Non-UTF-8 input (legacy mouse reports) arrives as a binary string,
        // one char per byte.
        term.onBinary((data) => {
          if (readOnlyRef.current) return
          socketRef.current.send(
            Uint8Array.from(data, (c) => c.charCodeAt(0) & 0xff),
          )
        }),
        term.onResize((size) => {
          if (!isHerdrRef.current || drivingRef.current) {
            socketRef.current.sendResize(size)
          }
        }),
      ]
      let settle: ReturnType<typeof setTimeout> | undefined
      const observer = new ResizeObserver(() => {
        clearTimeout(settle)
        if (coveredRef.current) return
        settle = setTimeout(layout, RESIZE_SETTLE_MS)
      })
      observer.observe(container)
      return () => {
        detachAndroidInput?.()
        unprobe()
        dropHeld()
        clearTimeout(settle)
        observer.disconnect()
        for (const s of subs) s.dispose()
        webglRef.current?.dispose()
        webglRef.current = null
        term.dispose()
        // A frame xterm.js left queued would keep this terminal while the
        // page is hidden
        cancelLeftFrames(term)
        termRef.current = null
        fitRef.current = null
      }
    }, [])

    // biome-ignore lint/correctness/useExhaustiveDependencies: a new style changes the background token
    useEffect(() => {
      setTerminalTheme(handleRef.current, terminalTheme(theme, uiAccent))
    }, [theme, uiStyle, uiAccent])

    useEffect(() => {
      setTerminalFontSize(handleRef.current, fontSize)
      layout()
    }, [fontSize, layout])

    // biome-ignore lint/correctness/useExhaustiveDependencies: a new size is read through its ref
    useEffect(() => {
      layout()
    }, [fixedFontSize, layout])

    // Shown again: fit the space it has now.
    useEffect(() => {
      if (!covered) layout()
    }, [covered, layout])

    // The setting turned on or off while the terminal is open
    useEffect(() => {
      const term = termRef.current
      /* v8 ignore next */
      if (!term) return
      if (gpuRenderer && !webglRef.current) {
        webglRef.current = loadWebgl(term)
      } else if (!gpuRenderer && webglRef.current) {
        webglRef.current.dispose()
        webglRef.current = null
      }
    }, [gpuRenderer])

    // Another font changes the cell size, so the grid is fitted again. The
    // WebGL renderer keeps the glyphs it drew in an atlas: drawn again in
    // the new font.
    // A font shipped with Termote (bundled-fonts.css) arrives after the cells
    // were measured in a fallback: measured again once its file is here.
    useEffect(() => {
      let live = true
      const apply = (again = false) => {
        if (!live) return
        if (again) remeasureTerminalFont(handleRef.current)
        else
          setTerminalFontFamily(
            handleRef.current,
            terminalFontFamily(fontFamily),
          )
        termRef.current?.clearTextureAtlas()
        layout()
      }
      apply()
      // Each name of a list: the one drawn may be a later one, the first
      // missing on this device
      const fonts = (document as { fonts?: FontFaceSet }).fonts
      if (fonts?.load)
        for (const family of quoteFamilies(fontFamily))
          fonts
            .load(`16px ${family}`)
            .then((faces) => faces.length > 0 && apply(true))
            .catch(() => {})
      return () => {
        live = false
      }
    }, [fontFamily, layout])

    // A font that finished loading after glyphs were drawn in a fallback:
    // the web fonts at start, and the Nerd Font symbols, which load only when
    // the first icon shows (their unicode-range, index.css).
    useEffect(() => {
      const fonts = (document as { fonts?: FontFaceSet }).fonts
      if (!fonts) return
      const clear = () => termRef.current?.clearTextureAtlas()
      void fonts.ready.then(clear)
      fonts.addEventListener('loadingdone', clear)
      return () => fonts.removeEventListener('loadingdone', clear)
    }, [])

    // Drive the pane size while the setting is on and the page is shown;
    // give it back as soon as the page is hidden, so the desktop is not left
    // at this device's size. A stream opened while wanted asks with drive=1.
    const prevDriveRef = useRef(driveSize)
    useEffect(() => {
      if (!isHerdr) return
      const changed = prevDriveRef.current !== driveSize
      prevDriveRef.current = driveSize
      if (changed) {
        if (driveSize) driveLostRef.current = false
        socketRef.current.sendDrive(wantsDrive())
      }
      if (!driveSize) return
      const onVisibility = () => {
        if (document.visibilityState === 'visible') driveLostRef.current = false
        socketRef.current.sendDrive(wantsDrive())
      }
      const onPageHide = () => socketRef.current.sendDrive(false)
      // Back from the back/forward cache, where visibilitychange may not fire.
      const onPageShow = (e: PageTransitionEvent) => {
        if (!e.persisted) return
        driveLostRef.current = false
        socketRef.current.sendDrive(wantsDrive())
      }
      document.addEventListener('visibilitychange', onVisibility)
      window.addEventListener('pagehide', onPageHide)
      window.addEventListener('pageshow', onPageShow)
      return () => {
        document.removeEventListener('visibilitychange', onVisibility)
        window.removeEventListener('pagehide', onPageHide)
        window.removeEventListener('pageshow', onPageShow)
      }
    }, [driveSize, isHerdr, wantsDrive])

    // Taken over by another device: used here again, it drives again (the
    // device used last keeps the size).
    useEffect(() => {
      const container = containerRef.current
      /* v8 ignore next */
      if (!retakeDrive || !driveSize || !container) return
      const retake = () => {
        if (!driveLostRef.current) return
        driveLostRef.current = false
        socketRef.current.sendDrive(wantsDrive())
      }
      container.addEventListener('keydown', retake, true)
      container.addEventListener('focusin', retake)
      container.addEventListener('pointerdown', retake)
      window.addEventListener('resize', retake)
      return () => {
        container.removeEventListener('keydown', retake, true)
        container.removeEventListener('focusin', retake)
        container.removeEventListener('pointerdown', retake)
        window.removeEventListener('resize', retake)
      }
    }, [retakeDrive, driveSize, wantsDrive])

    // Every paste is taken before xterm sees it: capture phase on the
    // container runs ahead of xterm's own listener, and stopping it there
    // keeps xterm from sending it. Text goes through the handle's paste,
    // cleaned like the toolbar's (xterm's own paste would send an end marker
    // inside it as is); an image pasted without text goes to onPasteImage.
    useEffect(() => {
      const container = containerRef.current
      /* v8 ignore next */
      if (!container) return
      const onPaste = (e: ClipboardEvent) => {
        const text = e.clipboardData?.getData('text/plain') ?? ''
        if (text) {
          e.preventDefault()
          e.stopImmediatePropagation()
          handleRef.current?.paste(text)
          return
        }
        const handler = onPasteImageRef.current
        if (!handler || readOnlyRef.current) return
        const image = imageFromClipboard(e.clipboardData)
        if (!image) return
        e.preventDefault()
        e.stopImmediatePropagation()
        handler(image)
      }
      container.addEventListener('paste', onPaste, true)
      return () => container.removeEventListener('paste', onPaste, true)
    }, [])

    // An input method that replaces text it typed instead of composing it
    // (the macOS Vietnamese ones in Safari and the desktop app) fires
    // insertReplacementText, which xterm.js ignores: only the first letter
    // of a word reached the pane. Read before the textarea changes, what the
    // replacement covers is what the pane already has; only the difference
    // is sent. The textarea itself still changes, since the input method
    // reads the word back from it on the next key.
    // Those input methods also insert a letter before its keydown. xterm.js
    // drops such an insertText while any key is down, Shift too, so the
    // first Shift+T typed nothing; here only a key other than a modifier
    // counts, and the letter is sent once, without xterm.js.
    // On Android the textarea is android-input's: it sends every edit itself,
    // so these would send a replacement or a letter a second time.
    useEffect(() => {
      const container = containerRef.current
      /* v8 ignore next */
      if (!container || isAndroid()) return
      const onBeforeInput = (e: InputEvent) => {
        const area = e.target
        if (
          e.inputType !== 'insertReplacementText' ||
          e.isComposing ||
          e.data == null ||
          !(area instanceof HTMLTextAreaElement) ||
          area !== termRef.current?.textarea
        )
          return
        const replaced = area.value.slice(
          area.selectionStart,
          area.selectionEnd,
        )
        const out = replacementInput(replaced, e.data)
        if (out) handleRef.current?.send(out)
      }
      let keyDown = false
      const onKey = (e: KeyboardEvent) => {
        if (!MODIFIER_KEYS.has(e.key)) keyDown = e.type === 'keydown'
      }
      const onInput = (e: Event) => {
        const ev = e as InputEvent
        if (
          keyDown ||
          ev.inputType !== 'insertText' ||
          ev.isComposing ||
          !ev.data ||
          ev.target !== termRef.current?.textarea
        )
          return
        e.stopPropagation()
        handleRef.current?.send(ev.data)
      }
      container.addEventListener('beforeinput', onBeforeInput, true)
      container.addEventListener('keydown', onKey, true)
      container.addEventListener('keyup', onKey, true)
      container.addEventListener('input', onInput, true)
      return () => {
        container.removeEventListener('beforeinput', onBeforeInput, true)
        container.removeEventListener('keydown', onKey, true)
        container.removeEventListener('keyup', onKey, true)
        container.removeEventListener('input', onInput, true)
      }
    }, [])

    // With copyOnSelect, the end of a mouse drag copies what it selected,
    // inside the mouseup gesture (Safari and Firefox let a page write the
    // clipboard only then), once per selection. A drag that starts in the
    // terminal may end anywhere on the page. A drag the program in the pane
    // took as mouse reports selects nothing: onDragReported says so, unless
    // the drag held the key that makes xterm.js select anyway.
    useEffect(() => {
      const container = containerRef.current
      const term = termRef.current
      /* v8 ignore next */
      if (!copyOnSelect || !container || !term) return
      const apple = isApplePlatform()
      let copied = ''
      let start: MouseEvent | null = null
      const onMouseDown = (e: MouseEvent) => {
        if (e.button === 0) start = e
      }
      const onMouseUp = (e: MouseEvent) => {
        if (e.button !== 0 || !start) return
        const down = start
        start = null
        const text = term.hasSelection() ? term.getSelection() : ''
        if (!text) {
          const moved =
            Math.hypot(e.clientX - down.clientX, e.clientY - down.clientY) >=
            DRAG_MIN_PX
          const forced = apple ? down.altKey : down.shiftKey
          if (moved && !forced && term.modes.mouseTrackingMode !== 'none')
            onDragReportedRef.current?.()
          return
        }
        if (text === copied) return
        copied = text
        void copyTerminalSelection(handleRef.current).then((result) => {
          if (result !== 'empty') onCopyRef.current?.(result, 'select')
        })
      }
      const sub = term.onSelectionChange(() => {
        if (!term.hasSelection()) copied = ''
      })
      container.addEventListener('mousedown', onMouseDown, true)
      document.addEventListener('mouseup', onMouseUp, true)
      return () => {
        container.removeEventListener('mousedown', onMouseDown, true)
        document.removeEventListener('mouseup', onMouseUp, true)
        sub.dispose()
      }
    }, [copyOnSelect])

    // Whatever the copy setting, a selection is kept for the pane shown,
    // for a prompt template's {{selection}}.
    useEffect(() => {
      const term = termRef.current
      /* v8 ignore next */
      if (!term) return
      const sub = term.onSelectionChange(() => {
        const pane = paneIdRef.current
        if (pane && term.hasSelection())
          recordSelection(pane, term.getSelection(), 'chat.fill.from.terminal')
      })
      return () => sub.dispose()
    }, [])

    // The backend keeps the history when it scrolls it: lines a shrinking
    // grid pushes out would sit in a scrollback that xterm.js's own wheel
    // handling scrolls besides the backend, showing a stale screen above
    // the live one's top rows.
    useEffect(() => {
      const term = termRef.current
      /* v8 ignore next */
      if (!term) return
      term.options.scrollback = serverScroll ? 0 : SCROLLBACK
    }, [serverScroll])

    // No cursor or keyboard focus for input that would go nowhere.
    useEffect(() => {
      const term = termRef.current
      /* v8 ignore next */
      if (!term) return
      term.options.disableStdin = readOnly
    }, [readOnly])

    useEffect(() => {
      if (disableContextMenu) blockContextMenu(handleRef.current)
      else unblockContextMenu(handleRef.current)
    }, [disableContextMenu])

    const { state } = socket
    const failed = isDown(state)
    return (
      <div
        ref={scrollerRef}
        className={`relative flex-1 w-full h-full bg-term ${fixedFontSize ? 'overflow-hidden' : 'overflow-x-auto'}`}
        // App blocks the context menu everywhere; let it through here when
        // the setting allows it.
        onContextMenu={
          disableContextMenu ? undefined : (e) => e.stopPropagation()
        }
      >
        {/* The text keeps off the edges (4px on a phone, where every column
            counts). On .xterm itself: FitAddon takes its padding out of the
            room it measures here, so no column is cut. xterm.css paints its
            viewport, which spans that padding, black: the terminal's own
            background goes there instead (important: xterm.css is not in a
            layer, so it beats a utility). */}
        <div
          ref={containerRef}
          data-testid="terminal-view"
          data-tour="terminal"
          className={`w-full h-full [&_.xterm-viewport]:bg-term! ${fixedFontSize ? '' : '[&>.xterm]:px-1 md:[&>.xterm]:px-2 md:[&>.xterm]:pt-1'}`}
        />
        {failed && (
          <div className="absolute inset-x-0 bottom-4 flex justify-center pointer-events-none">
            <button
              onClick={socket.reconnect}
              className={`pointer-events-auto h-9 rounded-control border border-border bg-surface-raised px-3 text-sm text-fg shadow-lg hover:border-border-strong pointer-coarse:h-touch ${FOCUS_RING}`}
            >
              {t('shell.terminal.reconnect', {
                reason: t(FAILED_TEXT[state as keyof typeof FAILED_TEXT]),
              })}
            </button>
          </div>
        )}
      </div>
    )
  },
)

TerminalView.displayName = 'TerminalView'
