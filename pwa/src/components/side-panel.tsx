import { Expand, Maximize2, Minimize2, Shrink } from 'lucide-react'
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import {
  clampPanelWidth,
  maxPanelWidth,
  SIDE_PANEL_DEFAULT,
  SIDE_PANEL_MIN,
  SIDE_PANEL_STEP,
} from '../utils/side-panel-width'
import { IconButton } from './ui/button'
import { ResizeHandle } from './ui/resize-handle'

interface PanelState {
  maximized: boolean
  toggleMaximized: () => void
  fullWindow: boolean
  toggleFullWindow: () => void
}

// Set only inside the desktop side panel: the same views in the main area
// (mobile) have nothing to maximize.
const SidePanelContext = createContext<PanelState | null>(null)

interface Props {
  label: string
  // Saved width; the panel shows it within the limits of its row
  width: unknown
  onWidthChange: (width: number) => void
  maximized: boolean
  onMaximizedChange: (maximized: boolean) => void
  // Maximized with the sidebar and the header's tabs hidden too: the panel
  // takes the whole window but the right bar. Turning it on maximizes the
  // panel; restoring the panel (button or Escape) turns it off.
  fullWindow: boolean
  onFullWindowChange: (fullWindow: boolean) => void
  // True while the handle is dragged: the terminal next to the panel keeps
  // its size until the drag ends, so the tmux pane is resized once.
  onResizingChange: (resizing: boolean) => void
  // Covered (the agent overview): nothing in it takes focus
  inert?: boolean
  children: ReactNode
}

// The desktop side panel (Files, Changes): resized from a handle on its left
// edge, or maximized over the main area. The row it sits in must be
// positioned (relative) for the maximized panel to cover it.
export function SidePanel({
  label,
  width,
  onWidthChange,
  maximized,
  onMaximizedChange,
  fullWindow,
  onFullWindowChange,
  onResizingChange,
  inert,
  children,
}: Props) {
  const { t } = useT()
  const asideRef = useRef<HTMLElement>(null)
  // Width of the row the panel shares with the main area: null until
  // measured, and with no ResizeObserver (tests) the panel has no maximum.
  const [rowWidth, setRowWidth] = useState<number | null>(null)
  // Before paint: a saved width too wide for the row never shows first.
  useLayoutEffect(() => {
    const row = asideRef.current?.parentElement
    if (!row || typeof ResizeObserver === 'undefined') return
    setRowWidth(row.clientWidth)
    const ro = new ResizeObserver(() => setRowWidth(row.clientWidth))
    ro.observe(row)
    return () => ro.disconnect()
  }, [])

  // While dragging, only this follows the pointer; it is saved on release.
  const [dragWidth, setDragWidth] = useState<number | null>(null)
  const shown = clampPanelWidth(dragWidth ?? width, rowWidth)
  const max = maxPanelWidth(rowWidth)

  // Escape restores a maximized panel, wherever the focus is (a click on the
  // panel's background leaves it on the body), unless something used the key
  // first: a dialog, or a list or field that calls preventDefault on it.
  const restoreRef = useRef(onMaximizedChange)
  restoreRef.current = onMaximizedChange
  useEffect(() => {
    if (!maximized) return
    const onKeyDown = (e: globalThis.KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return
      if (e.target instanceof Element && e.target.closest('dialog')) return
      restoreRef.current(false)
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [maximized])

  const state: PanelState = {
    maximized,
    toggleMaximized: () => onMaximizedChange(!maximized),
    fullWindow,
    toggleFullWindow: () => onFullWindowChange(!fullWindow),
  }
  return (
    <aside
      ref={asideRef}
      inert={inert}
      aria-label={label}
      style={maximized ? undefined : { width: shown }}
      className={`flex flex-col bg-bg ${
        maximized
          ? 'absolute inset-0 z-20'
          : 'relative shrink-0 border-l border-border'
      }`}
    >
      {!maximized && (
        <ResizeHandle
          edge="left"
          label={t('shell.panel.resize', { name: label })}
          value={shown}
          min={SIDE_PANEL_MIN}
          max={max}
          step={SIDE_PANEL_STEP}
          clamp={(w) => clampPanelWidth(w, rowWidth)}
          onPreview={setDragWidth}
          onCommit={onWidthChange}
          onReset={() => onWidthChange(SIDE_PANEL_DEFAULT)}
          // The terminal next to the panel keeps its size until the drag
          // ends, also when an unmount cuts it short.
          onDraggingChange={onResizingChange}
        />
      )}
      <SidePanelContext.Provider value={state}>
        {children}
      </SidePanelContext.Provider>
    </aside>
  )
}

// Maximize/restore button for a view's header; nothing outside the side
// panel.
export function PanelMaximizeButton() {
  const panel = useContext(SidePanelContext)
  const { t, locale } = useT()
  if (!panel) return null
  const label = panel.maximized
    ? t('shell.panel.restore')
    : t('shell.panel.maximize')
  const [open, close] = LANGUAGES[locale].parens
  const Icon = panel.maximized ? Minimize2 : Maximize2
  return (
    <IconButton
      size="sm"
      variant="ghost"
      onClick={panel.toggleMaximized}
      aria-label={label}
      title={panel.maximized ? `${label}${open}Esc${close}` : label}
    >
      <Icon size={15} aria-hidden="true" />
    </IconButton>
  )
}

// Hides or shows the sidebar and the header's tabs around the side panel,
// which then takes the whole window; nothing outside the side panel.
export function PanelFullWindowButton() {
  const panel = useContext(SidePanelContext)
  const { t } = useT()
  if (!panel) return null
  const label = panel.fullWindow
    ? t('shell.panel.leaveFullWindow')
    : t('shell.panel.fullWindow')
  const Icon = panel.fullWindow ? Shrink : Expand
  return (
    <IconButton
      size="sm"
      variant="ghost"
      onClick={panel.toggleFullWindow}
      aria-label={label}
      aria-pressed={panel.fullWindow}
      title={label}
    >
      <Icon size={15} aria-hidden="true" />
    </IconButton>
  )
}
