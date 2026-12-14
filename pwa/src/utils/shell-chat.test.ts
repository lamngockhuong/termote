import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from './api-base'
import { signedOut } from './files-persist'
import {
  addShellRun,
  clearShellRuns,
  commandOutput,
  exactPane,
  MAX_OUTPUT_CHARS,
  resetShellRunsForTest,
  screenTail,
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
    expect(commandOutput(text, 'ls -1', true)).toEqual({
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
    expect(commandOutput(text, 'date', true).output).toBe('Tue')
  })

  it('a line that reads as the same prompt does not end it while a program runs', () => {
    // printf '$ \n'; sleep 30 at a plain "$ " prompt
    const text = "$ printf '$ \\n'; sleep 30\n$"
    const cmd = "printf '$ \\n'; sleep 30"
    expect(commandOutput(text, cmd)).toEqual({
      found: true,
      output: '$',
      done: false,
    })
    expect(commandOutput(text, cmd, true).done).toBe(true)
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
    expect(commandOutput('$ ls\n\na\n\n$', 'ls', true).output).toBe('a')
  })

  it('matches the last line of a command of several lines', () => {
    const text = '$ for i in 1 2; do\n> echo $i; done\n1\n2\n$'
    expect(
      commandOutput(text, 'for i in 1 2; do\necho $i; done', true).output,
    ).toBe('1\n2')
  })
})

describe('exactPane', () => {
  it('takes a tmux pane only by its own id, any pane on another backend', () => {
    expect(exactPane('tmux', '%12')).toBe(true)
    expect(exactPane('tmux', '$1:2')).toBe(false)
    expect(exactPane('tmux', '%1x')).toBe(false)
    expect(exactPane('herdr', 'w1:p1')).toBe(true)
    expect(exactPane(undefined, 'p1')).toBe(true)
  })
})

describe('screenTail', () => {
  it('keeps what the screen ends with, without the prompt the shell waits at', () => {
    expect(screenTail('\nline 999\nline 1000\n\n$ \n')).toBe(
      'line 999\nline 1000',
    )
    expect(screenTail('a\nb')).toBe('a\nb')
    expect(screenTail('')).toBe('')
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

  it('keeps each machine its own runs for a pane of the same id', () => {
    try {
      addShellRun('%1', 'ls')
      setCurrentMachineForTest('0123456789abcdef')
      expect(shellRuns('%1')).toEqual([])
      let calls = 0
      subscribeShellRuns('%1', () => calls++)
      addShellRun('%1', 'pwd')
      expect(calls).toBe(1)
      expect(shellRuns('%1').map((r) => r.command)).toEqual(['pwd'])
      setCurrentMachineForTest('')
      expect(shellRuns('%1').map((r) => r.command)).toEqual(['ls'])
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('forgets every run on a sign-out that clears this device, not on a plain one', () => {
    addShellRun('p1', 'cat secrets.env')
    let calls = 0
    subscribeShellRuns('p1', () => calls++)
    signedOut(false)
    expect(shellRuns('p1')).toHaveLength(1)
    expect(calls).toBe(0)
    signedOut(true)
    expect(shellRuns('p1')).toEqual([])
    expect(sessionStorage.getItem('termote-shell-chat')).toBeNull()
    expect(calls).toBe(1)
  })

  it('forgets them in memory when storage refuses the removal', () => {
    addShellRun('p1', 'ls')
    const remove = vi
      .spyOn(Storage.prototype, 'removeItem')
      .mockImplementation(() => {
        throw new Error('no')
      })
    try {
      signedOut(true)
      expect(shellRuns('p1')).toEqual([])
    } finally {
      remove.mockRestore()
    }
  })
})
