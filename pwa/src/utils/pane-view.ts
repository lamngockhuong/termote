import { loadView, saveView } from './files-persist'

// The view each pane was last left on (Terminal, Chat, Files, Changes), the
// desktop side panel open next to it and whether that panel was maximized,
// on this device, so coming back to a pane (or to the app) shows what it
// showed. Kept under the pane's key (files-persist.ts): a pane without one
// (before a snapshot) keeps nothing.

export interface PaneView {
  view: string
  // Side panel view on desktop, null when none is open
  panel: string | null
  // The side panel covers the main area; never without a panel
  maximized: boolean
}

export function loadPaneView(paneId: string): PaneView | null {
  const v = loadView<Partial<PaneView>>(paneId)
  if (typeof v?.view !== 'string') return null
  const panel = typeof v.panel === 'string' ? v.panel : null
  return {
    view: v.view,
    panel,
    maximized: panel !== null && v.maximized === true,
  }
}

export function savePaneView(paneId: string, value: PaneView | null) {
  saveView(paneId, value)
}

// Another main view for a pane, its side panel kept as it was left
export function savePaneMainView(paneId: string, view: string) {
  const saved = loadPaneView(paneId)
  savePaneView(paneId, {
    view,
    panel: saved?.panel ?? null,
    maximized: saved?.maximized ?? false,
  })
}
