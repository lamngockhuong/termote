import '@testing-library/jest-dom/vitest'
import { configure } from '@testing-library/react'
import { afterEach } from 'vitest'
import { forgetAllDrafts } from './components/prompt-draft'
import { resetFilesPersist } from './utils/files-persist'
import { setFocusWindowForTest } from './utils/focus-mode'
import { resetPaneKeys } from './utils/pane-remap'

// findBy* and waitFor wait for their condition up to this long (1 s by
// default): enough for a lazy view or a worker to answer on a loaded machine.
// A condition met sooner ends the wait at once. vite.config.ts raises the
// test's own limit to match.
configure({ asyncUtilTimeout: 5000 })

// What a test kept on the device (tabs, drafts, pane views), its cards'
// drafts and the pane keys it set are never seen by the next one, nor its
// focus window.
afterEach(() => {
  setFocusWindowForTest(false)
  forgetAllDrafts()
  localStorage.clear()
  resetFilesPersist()
  resetPaneKeys()
})

// Mock window.matchMedia (not available in jsdom)
Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  }),
})

// jsdom lays nothing out and has no Range rects: CodeMirror measures text
// ranges (the cursor, the selection, scrolling to it) in a later frame, and
// logs the TypeError to stderr in whichever test that frame lands in
Range.prototype.getClientRects ??= () =>
  Object.assign([], { item: () => null }) as unknown as DOMRectList
Range.prototype.getBoundingClientRect ??= () => new DOMRect()
