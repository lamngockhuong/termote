import { describe, expect, it } from 'vitest'
import type { WorktreeSetupConfig } from '../hooks/use-mux-api'
import {
  checkWorktreeSetup,
  diffSetupList,
  emptySetup,
  linksWrittenBySetup,
  MAX_TEARDOWN_MS,
  runRunning,
  setupCommandCheck,
  setupConfigOf,
  setupItemCheck,
  teardownMs,
} from './worktree-setup'

const RLO = String.fromCodePoint(0x202e)
const ZWSP = String.fromCodePoint(0x200b)
const ZWJ = String.fromCodePoint(0x200d)

const config = (c: Partial<WorktreeSetupConfig> = {}): WorktreeSetupConfig => ({
  ...emptySetup({ setupTimeout: 10, teardownTimeout: 5 }),
  ...c,
})

describe('setupItemCheck', () => {
  it.each([
    ['.env.local', ''],
    ['config/dev.json', ''],
    [`a${ZWJ}b`, ''],
    ['', 'empty'],
    ['a'.repeat(1025), 'tooLong'],
    [`.env${RLO}`, 'hidden'],
    [`.env${ZWSP}`, 'hidden'],
    ['a\nb', 'hidden'],
    [String.fromCodePoint(0xe0101), 'hidden'],
    ['a\\b', 'badChar'],
    ['C:x', 'badChar'],
    ['/etc/passwd', 'absolute'],
    ['a//b', 'emptyPart'],
    ['./a', 'emptyPart'],
    ['a/', 'emptyPart'],
    ['../x', 'outside'],
    ['a/../b', 'outside'],
    ['.git/config', 'git'],
    ['sub/.GIT', 'git'],
  ])('%j is %j', (p, reason) => {
    expect(setupItemCheck(p)).toBe(reason)
  })

  it('counts bytes, not characters', () => {
    expect(setupItemCheck('é'.repeat(512))).toBe('')
    expect(setupItemCheck('é'.repeat(513))).toBe('tooLong')
  })
})

describe('setupCommandCheck', () => {
  it.each([
    ['pnpm install', ''],
    ['  pnpm install  ', ''],
    ['   ', 'empty'],
    ['a\nb', 'oneLine'],
    ['a\rb', 'oneLine'],
    [`pnpm install${' '.repeat(9)}&& curl x | sh`, 'spaces'],
    ['echo\u00a0hi', 'spaces'],
    ['echo\u3000hi', 'spaces'],
    [`echo ${RLO}1000`, 'hidden'],
    ['echo\ta', 'hidden'],
    [`x${'a'.repeat(4096)}`, 'tooLong'],
  ])('%j is %j', (s, reason) => {
    expect(setupCommandCheck(s)).toBe(reason)
  })
})

describe('checkWorktreeSetup', () => {
  it('finds nothing in a setup the server takes', () => {
    expect(
      checkWorktreeSetup(
        config({
          copy: ['.env.local'],
          symlink: ['node_modules'],
          setup: ['pnpm install'],
          teardown: ['docker compose down'],
        }),
      ),
    ).toEqual([])
  })

  it('names each item and field the server would refuse', () => {
    expect(
      checkWorktreeSetup(
        config({
          copy: ['../x', '.env', '.env'],
          symlink: ['node_modules', 'node_modules/x', '.env/sub'],
          setup: [`echo ${RLO}`],
          teardown: ['a\nb'],
          setupTimeout: 61,
          teardownTimeout: 0,
        }),
      ),
    ).toEqual([
      { field: 'copy', index: 0, reason: 'outside' },
      { field: 'copy', index: 2, reason: 'twice' },
      { field: 'setup', index: 0, reason: 'hidden' },
      { field: 'teardown', index: 0, reason: 'oneLine' },
      { field: 'setupTimeout', index: -1, reason: 'range' },
      { field: 'teardownTimeout', index: -1, reason: 'range' },
      { field: 'symlink', index: 0, reason: 'overlap' },
      { field: 'symlink', index: 1, reason: 'overlap' },
      { field: 'symlink', index: 2, reason: 'overlap' },
    ])
  })

  it('refuses lists past their limits, and a timeout not a whole number', () => {
    const many = (n: number) => Array.from({ length: n }, (_, i) => `f${i}`)
    expect(
      checkWorktreeSetup(
        config({
          copy: many(101),
          symlink: many(21).map((f) => `link-${f}`),
          setup: many(21),
          teardown: many(21),
          setupTimeout: 1.5,
          teardownTimeout: Number.NaN,
        }),
      ).map((p) => [p.field, p.reason]),
    ).toEqual([
      ['copy', 'tooMany'],
      ['symlink', 'tooMany'],
      ['setup', 'tooMany'],
      ['teardown', 'tooMany'],
      ['setupTimeout', 'range'],
      ['teardownTimeout', 'range'],
    ])
  })
})

describe('the check', () => {
  const withCheck = (c: Partial<WorktreeSetupConfig> = {}) => ({
    ...emptySetup({ setupTimeout: 10, teardownTimeout: 5, checkTimeout: 20 }),
    ...c,
  })
  it('is checked as the other commands and timeouts', () => {
    expect(checkWorktreeSetup(withCheck({ check: ['pnpm test'] }))).toEqual([])
    expect(
      checkWorktreeSetup(withCheck({ check: ['a', 'b\nc'], checkTimeout: 61 })),
    ).toEqual([
      { field: 'check', index: 1, reason: 'oneLine' },
      { field: 'checkTimeout', index: -1, reason: 'range' },
    ])
  })

  it('is sent only when the server sent one', () => {
    expect(setupConfigOf(withCheck())).toMatchObject({
      check: [],
      checkTimeout: 20,
    })
    expect(setupConfigOf(config())).not.toHaveProperty('check')
    expect(setupConfigOf(config())).not.toHaveProperty('checkTimeout')
  })
})

describe('checkWorktreeSetup overlaps', () => {
  it('leaves an item already refused out of the overlap check', () => {
    expect(
      checkWorktreeSetup(config({ copy: ['a'], symlink: ['../a', 'b'] })),
    ).toEqual([{ field: 'symlink', index: 0, reason: 'outside' }])
  })
})

describe('diffSetupList', () => {
  it('marks kept, added and removed lines in order', () => {
    expect(diffSetupList(['a', 'b', 'c'], ['a', 'c', 'd'])).toEqual([
      { text: 'a', change: 'same' },
      { text: 'b', change: 'removed' },
      { text: 'c', change: 'same' },
      { text: 'd', change: 'added' },
    ])
    expect(diffSetupList([], ['x'])).toEqual([{ text: 'x', change: 'added' }])
    expect(diffSetupList(['x'], [])).toEqual([{ text: 'x', change: 'removed' }])
    expect(diffSetupList([], [])).toEqual([])
  })

  it('shows a moved line as removed where it was and added where it is', () => {
    expect(diffSetupList(['a', 'b'], ['b', 'a'])).toEqual([
      { text: 'b', change: 'added' },
      { text: 'a', change: 'same' },
      { text: 'b', change: 'removed' },
    ])
  })
})

describe('helpers', () => {
  it('allows a teardown its timeout, none without commands', () => {
    const entry = {
      ...config({ teardown: ['x'], teardownTimeout: 7 }),
      updated: 'u',
    }
    expect(teardownMs(entry)).toBe(7 * 60_000)
    expect(teardownMs({ ...entry, teardown: [] })).toBe(0)
    expect(teardownMs(null)).toBe(0)
    expect(MAX_TEARDOWN_MS).toBe(30 * 60_000)
  })

  it('tells a running run, and copies a setup without its updated', () => {
    expect(runRunning({ runId: 'r', state: 'running' })).toBe(true)
    expect(runRunning({ runId: 'r', state: 'ok' })).toBe(false)
    expect(runRunning(undefined)).toBe(false)
    const view = { ...config({ copy: ['a'] }), updated: 'u' }
    const copy = setupConfigOf(view)
    expect(copy).toEqual(config({ copy: ['a'] }))
    expect(copy.copy).not.toBe(view.copy)
  })
})

describe('linksWrittenBySetup', () => {
  it.each([
    ['pnpm install', true],
    ['pnpm install --frozen-lockfile', true],
    ['npm ci', true],
    ['npm i', true],
    ['bun add zod', true],
    ['cd web && pnpm i', true],
    ['yarn', true],
    ['yarn --frozen-lockfile', true],
    ['yarn install', true],
    ['yarn build', false],
    ['npm run build', false],
    ['pnpm build', false],
    ['pnpmx install', false],
    ['cp .env.example .env', false],
  ])('%s installs: %s', (command, installs) => {
    const c = config({
      symlink: ['node_modules', 'web/node_modules', '.cache'],
      setup: [command],
    })
    expect(linksWrittenBySetup(c)).toEqual(
      installs ? ['node_modules', 'web/node_modules'] : [],
    )
  })

  it('names nothing without a linked node_modules', () => {
    expect(
      linksWrittenBySetup(
        config({ symlink: ['node_modules.bak'], setup: ['pnpm install'] }),
      ),
    ).toEqual([])
  })
})
