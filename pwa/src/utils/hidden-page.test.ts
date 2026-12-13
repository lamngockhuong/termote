import { afterEach, describe, expect, it, vi } from 'vitest'
import { markHiddenPage } from './hidden-page'

const visibility = vi.spyOn(document, 'visibilityState', 'get')

describe('hidden page', () => {
  afterEach(() => {
    delete document.documentElement.dataset.pageHidden
  })

  it('marks <html> while the page is hidden, and unmarks it when shown', () => {
    visibility.mockReturnValue('visible')
    const stop = markHiddenPage()
    expect(document.documentElement).not.toHaveAttribute('data-page-hidden')
    visibility.mockReturnValue('hidden')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(document.documentElement).toHaveAttribute('data-page-hidden')
    visibility.mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(document.documentElement).not.toHaveAttribute('data-page-hidden')
    stop()
    visibility.mockReturnValue('hidden')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(document.documentElement).not.toHaveAttribute('data-page-hidden')
  })

  it('marks a page that starts hidden', () => {
    visibility.mockReturnValue('hidden')
    const stop = markHiddenPage()
    expect(document.documentElement).toHaveAttribute('data-page-hidden')
    stop()
  })
})
