// Marks <html> with data-page-hidden while the page is hidden (a minimized
// or covered window, a tab in the background), which index.css reads to turn
// CSS transitions off. Chromium queues each transition's events for the next
// animation frame, and a hidden page draws none: every element a transition
// touched, removed from the page since or not, stays in memory until the page
// is shown again. Nothing hidden is seen to move, so nothing is lost.
export function markHiddenPage(doc: Document = document): () => void {
  const mark = () => {
    if (doc.visibilityState === 'hidden') {
      doc.documentElement.dataset.pageHidden = ''
    } else {
      delete doc.documentElement.dataset.pageHidden
    }
  }
  mark()
  doc.addEventListener('visibilitychange', mark)
  return () => doc.removeEventListener('visibilitychange', mark)
}
