import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  addShellRun,
  clearShellRuns,
  commandOutput,
  MAX_OUTPUT_CHARS,
  resetShellRunsForTest,
  shellRuns,
  subscribeShellRuns,
  updateShellRun,
} from './shell-chat'

describe('commandOutput', () => {
  it('reads what the command printed, up to the prompt it came back to', () => {
    const text = [
      'me@box:~/p$ echo old',
      'old',
      'me@box:~/p$ ls -1',
      'a.txt',
      'b.txt',
      'me@box:~/p$',
    ].join('\n')
    expect(commandOutput(text, 'ls -1')).toEqual({
      found: true,
      output: 'a.txt\nb.txt',
      done: true,
    })
  })

  it('is still running while no prompt came back', () => {
    const text = 'me@box:~$ npm test\n> running\n 3 passed'
    expect(commandOutput(text, 'npm test')).toEqual({
      found: true,
      output: '> running\n 3 passed',
      done: false,
    })
  })

  it('takes the last echo of a command run twice', () => {
    const text = '$ date\nMon\n$ date\nTue\n$'
    expect(commandOutput(text, 'date').output).toBe('Tue')
  })

  it('ends at another prompt only once the pane shows its shell', () => {
    const text = 'me@box:~$ cd /tmp\nme@box:/tmp$'
    expect(commandOutput(text, 'cd /tmp').done).toBe(false)
    expect(commandOutput(text, 'cd /tmp', true)).toEqual({
      found: true,
      output: '',
      done: true,
    })
  })

  it('never takes an output line that only repeats the command', () => {
    const text = '$ cat notes\nfirst\ncat notes\n'
    expect(commandOutput(text, 'cat notes').output).toBe('first\ncat notes')
  })

  it('says when the echo is gone (the screen was cleared)', () => {
    expect(commandOutput('$ ', 'clear')).toEqual({
      found: false,
      output: '',
      done: false,
    })
  })

  it('finds nothing for an empty command', () => {
    expect(commandOutput('$ ls\na', '   ')).toEqual({
      found: false,
      output: '',
      done: false,
    })
  })

  it('has no output yet while the echo is the last line', () => {
    expect(commandOutput('x\n$ ls', 'ls')).toEqual({
      found: true,
      output: '',
      done: false,
    })
  })

  it('drops blank lines around the output', () => {
    expect(commandOutput('$ ls\n\na\n\n$', 'ls').output).toBe('a')
  })

  it('matches the last line of a command of several lines', () => {
    const text = '$ for i in 1 2; do\n> echo $i; done\n1\n2\n$'
    expect(
      commandOutput(text, 'for i in 1 2; do\necho $i; done', true).output,
    ).toBe('1\n2')
  })
})

describe('shell runs', () => {
  beforeEach(() => {
    sessionStorage.clear()
    resetShellRunsForTest()
  })

  it('keeps each pane its runs, an earlier one closed by the next', () => {
    let calls = 0
    const off = subscribeShellRuns('p1', () => calls++)
    addShellRun('p1', 'ls', 1)
    addShellRun('p1', 'pwd', 2)
    expect(shellRuns('p1').map((r) => [r.id, r.command, r.done])).toEqual([
      [1, 'ls', true],
      [2, 'pwd', false],
    ])
    expect(shellRuns('p2')).toEqual([])
    expect(calls).toBe(2)
    off()
    addShellRun('p1', 'x')
    expect(calls).toBe(2)
  })

  it('updates a run, keeping the end of a long output', () => {
    const run = addShellRun('p1', 'yes')
    updateShellRun('p1', run.id, {
      output: `a${'y'.repeat(MAX_OUTPUT_CHARS)}`,
      done: true,
    })
    const [r] = shellRuns('p1')
    expect(r.output.length).toBe(MAX_OUTPUT_CHARS)
    expect(r.output.startsWith('a')).toBe(false)
    expect(r.done).toBe(true)
  })

  it('leaves the runs as they are for an unknown run or an unchanged one', () => {
    const run = addShellRun('p1', 'ls')
    let calls = 0
    subscribeShellRuns('p1', () => calls++)
    updateShellRun('p1', 99, { done: true })
    updateShellRun('p1', run.id, { output: '' })
    expect(calls).toBe(0)
    updateShellRun('p1', run.id, { lost: true })
    expect(calls).toBe(1)
  })

  it('starts empty from storage it cannot read', () => {
    for (const raw of ['{not json', 'null', '42']) {
      sessionStorage.setItem('termote-shell-chat', raw)
      resetShellRunsForTest()
      expect(shellRuns('p1')).toEqual([])
    }
  })

  it('keeps the runs for the page when storage refuses them', () => {
    const set = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('full')
      })
    try {
      addShellRun('p1', 'ls')
      expect(shellRuns('p1').map((r) => r.command)).toEqual(['ls'])
    } finally {
      set.mockRestore()
    }
  })

  it('survives a reload of the page, and clears', () => {
    addShellRun('p1', 'ls')
    resetShellRunsForTest()
    expect(shellRuns('p1')).toHaveLength(1)
    clearShellRuns('p1')
    resetShellRunsForTest()
    expect(shellRuns('p1')).toEqual([])
  })
})
