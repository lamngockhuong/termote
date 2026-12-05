import { describe, expect, it } from 'vitest'
import { en } from '../i18n/messages/en'
import { createT } from '../i18n/translate'
import { toolProblem } from './desktop-tool-problem'

const t = createT(en, en, 'en')
const old = 'settings.logs.old' as const

describe('toolProblem', () => {
  it('words the app’s codes, else its message', () => {
    expect(toolProblem({ kind: 'failed' }, t, old)).toBe('It did not work.')
    expect(toolProblem({ kind: 'failed', message: 'x' }, t, old)).toBe(
      'It did not work: x',
    )
    expect(
      toolProblem({ kind: 'refused', code: 'old', message: 'x' }, t, old),
    ).toBe(en['settings.logs.old'])
    expect(
      toolProblem({ kind: 'refused', code: 'busy', message: 'x' }, t, old),
    ).toBe(en['settings.server.busy'])
    expect(
      toolProblem(
        { kind: 'refused', code: 'server_unsupported', message: '' },
        t,
        old,
      ),
    ).toBe('The app cannot reach this Termote.')
    expect(
      toolProblem(
        { kind: 'refused', code: 'cli_refused', message: 'no log dir' },
        t,
        old,
      ),
    ).toBe('It did not work: no log dir')
    expect(
      toolProblem({ kind: 'refused', code: 'toString', message: '' }, t, old),
    ).toBe('It did not work.')
  })
})
