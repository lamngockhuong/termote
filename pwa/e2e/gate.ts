import { type ChildProcess, spawn } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Page } from './fixtures'

// Commands run through `termote gate` beside a throwaway server: they share
// its queue by its state directory (XDG_STATE_HOME), as every process of one
// user does. With the server's configuration directory too (XDG_CONFIG_HOME)
// they follow the same settings; without, they have none.

const bin = process.env.TERMOTE_E2E_BIN || path.resolve(import.meta.dirname, '../../server/termote-dev')

// Levels a busy runner stays under, so a command waits for a slot and never
// for the machine.
const CALM = {
  TERMOTE_GATE_CPU_HOLD: '100',
  TERMOTE_GATE_MEMORY_HOLD: '100',
  TERMOTE_GATE_DISK_HOLD: '100',
  TERMOTE_GATE_LATENCY_HOLD: '60000',
  TERMOTE_GATE_PSI_MEMORY_HOLD: '100',
  TERMOTE_GATE_PSI_IO_HOLD: '100',
  TERMOTE_GATE_HARD_FREE: '1MB',
}

export class Gates {
  private dir = mkdtempSync(path.join(tmpdir(), 'termote-gate-'))
  private children: ChildProcess[] = []

  constructor(
    private stateDir: string,
    private configDir = '',
  ) {}

  // The number of slots, which else follows the machine the test runs on.
  setSlots(slots: number) {
    const dir = path.join(this.configDir, 'termote')
    mkdirSync(dir, { recursive: true, mode: 0o700 })
    writeFileSync(path.join(dir, 'gate.json'), JSON.stringify({ slots }), { mode: 0o600 })
  }

  // Runs a command that ends when finish(label) is called.
  start(label: string) {
    const done = path.join(this.dir, label)
    // No TERMOTE_* of this process: one started under a gate would count as
    // part of that one
    const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('TERMOTE_')))
    const child = spawn(
      bin,
      ['gate', '--label', label, '--', 'sh', '-c', 'while [ ! -e "$1" ]; do sleep 0.1; done', 'sh', done],
      {
        cwd: this.dir,
        stdio: 'ignore',
        env: { ...env, ...CALM, HOME: this.dir, XDG_CONFIG_HOME: this.configDir || this.dir, XDG_STATE_HOME: this.stateDir },
      },
    )
    this.children.push(child)
  }

  finish(label: string) {
    writeFileSync(path.join(this.dir, label), '')
  }

  // Ends every command, whatever a test left running.
  async stop() {
    await Promise.all(
      this.children.map((c) => {
        if (c.exitCode !== null || c.signalCode !== null) return
        const gone = new Promise((r) => c.once('exit', r))
        c.kill('SIGTERM')
        return gone
      }),
    )
    rmSync(this.dir, { recursive: true, force: true })
  }
}

// Opens the Host sheet: from the chip, or through the status menu on a phone.
export async function openHostSheet(page: Page) {
  const chip = page.getByRole('button', { name: /^Host: .*Open the host details$/ })
  const menu = page.getByTestId('header-status-menu')
  await expect(chip.or(menu).first()).toBeVisible({ timeout: 15000 })
  if (!(await chip.isVisible())) await menu.click()
  await chip.click()
  const sheet = page.getByRole('dialog', { name: 'Host', exact: true })
  await expect(sheet).toBeVisible()
  return sheet
}
