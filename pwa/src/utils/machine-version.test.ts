import { afterEach, describe, expect, it } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from './api-base'
import {
  machineSupport,
  olderMachine,
  refusedByOlderMachine,
} from './machine-version'

const ID = '0123456789abcdef'
const caps = { clientSideSelect: false, copyMode: true }

afterEach(() => setCurrentMachineForTest(''))

describe('machineSupport', () => {
  it("is ready on this server's own page, whatever its caps", () => {
    expect(machineSupport('bridgeRuns', caps, false)).toBe('ready')
    expect(machineSupport('bridgeRuns', caps, true)).toBe('ready')
  })

  it("reads a machine's flag once its caps are known", () => {
    setCurrentMachineForTest(ID)
    expect(machineSupport('bridgeRuns', caps, false)).toBe('unknown')
    expect(machineSupport('bridgeRuns', caps, true)).toBe('old')
    expect(
      machineSupport('bridgeRuns', { ...caps, bridgeRuns: true }, true),
    ).toBe('ready')
  })
})

describe('the answers of an older machine', () => {
  const missing = new RequestError(404, '', 'not found')
  const refused = new RequestError(403, 'machine_forbidden', 'x')

  it('are a 404 without a code, and a refusal of a route kept to itself', () => {
    setCurrentMachineForTest(ID)
    expect([missing, refused].map(olderMachine)).toEqual([true, false])
    expect([missing, refused].map(refusedByOlderMachine)).toEqual([true, true])
  })

  it('are nothing else', () => {
    const others = [
      new Error('offline'),
      new RequestError(404, 'machine_route_forbidden', 'x'),
      new RequestError(403, 'run_user_only', 'x'),
    ]
    setCurrentMachineForTest(ID)
    expect(others.some(refusedByOlderMachine)).toBe(false)
    setCurrentMachineForTest('')
    expect([missing, refused].some(refusedByOlderMachine)).toBe(false)
  })
})
