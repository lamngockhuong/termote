import { afterEach, expect, it, vi } from 'vitest'

const installDesktop = vi.fn()

vi.mock('./utils/desktop-net', () => ({ installDesktop }))

afterEach(() => {
  vi.unstubAllEnvs()
  vi.resetModules()
  installDesktop.mockReset()
})

it('installs nothing in the web build', async () => {
  await import('./desktop-init')
  expect(installDesktop).not.toHaveBeenCalled()
})

it('installs the desktop app on the window', async () => {
  vi.stubEnv('MODE', 'desktop')
  await import('./desktop-init')
  expect(installDesktop).toHaveBeenCalledWith(window)
})
