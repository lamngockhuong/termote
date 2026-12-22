import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from './api-base'
import { SIGNED_OUT_KEY, signedOut } from './files-persist'
import {
  addShellRun,
  anchorOf,
  clearShellDraft,
  clearShellRuns,
  commandOutput,
  exactPane,
  isKnownPrompt,
  isPromptAgain,
  loadShellDraft,
  MAX_OUTPUT_CHARS,
  promptLine,
  recordSentCommand,
  rememberPrompt,
  resetShellRunsForTest,
  saveShellDraft,
  screenTail,
  shellChatMode,
  shellDraftRevision,
  shellRuns,
  subscribeShellRuns,
  updateShellRun,
  wholeHistory,
} from './shell-chat'

// Where a test's commands were typed: at a bare $ prompt, the text's start
const AT = { prompt: '$', before: [] as string[] }

describe('commandOutput', () => {
  const at = (prompt: string, ...before: string[]) => ({ prompt, before })

  it('reads what the command printed, up to the prompt it typed at', () => {
    const text = [
      'old',
      'me@box:~/p$ ls -1',
      'a.txt',
      'b.txt',
      'me@box:~/p$',
    ].join('\n')
    const anchor = at('me@box:~/p$', 'old')
    expect(commandOutput(text, 'ls -1', anchor, true)).toEqual({
      found: true,
      output: 'a.txt\nb.txt',
      done: true,
    })
    // Not at the prompt (the shell not waiting, or the cursor elsewhere):
    // still running, the last line part of the output
    expect(commandOutput(text, 'ls -1', anchor, false)).toEqual({
      found: true,
      output: 'a.txt\nb.txt\nme@box:~/p$',
      done: false,
    })
  })

  it('never ends a run at a line a script, a read or a continuation prints', () => {
    // The review's three cases: tmux still shows bash, the cursor at the
    // end of the line, and each line ends in a prompt mark
    for (const [command, shown] of [
      ['./build.sh', 'step 1\nDownloading 100%'],
      ['read -p "Value> " v', 'Value>'],
      ['echo "abc', '>'],
    ]) {
      const text = `me@box:~$ ${command}\n${shown}`
      const out = commandOutput(text, command, at('me@box:~$'), true)
      expect(out.found).toBe(true)
      expect(out.done).toBe(false)
      expect(out.output).toBe(shown)
    }
    // A zsh prompt ending in % is not taken from a line ending in %
    const zsh = 'me@box ~ % ./build.sh\nDownloading 100%'
    expect(commandOutput(zsh, './build.sh', at('me@box ~ %'), true).done).toBe(
      false,
    )
  })

  it('ends at a prompt a cd changed only when it keeps its head and marks', () => {
    const text = 'me@box:~/p$ cd ../q\nme@box:~/q$'
    expect(commandOutput(text, 'cd ../q', at('me@box:~/p$'), true)).toEqual({
      found: true,
      output: '',
      done: true,
    })
    expect(isPromptAgain('me@box:~/q$', 'me@box:~/p$')).toBe(true)
    expect(isPromptAgain('other:~/q$', 'me@box:~/p$')).toBe(false)
    expect(isPromptAgain('me@box:~/q#', 'me@box:~/p$')).toBe(false)
    expect(isPromptAgain(`me@box:${'x'.repeat(300)}$`, 'me@box:~/p$')).toBe(
      false,
    )
    // A prompt with no head (a folder first) or no mark: only itself
    expect(isPromptAgain('~/q $', '~/p $')).toBe(false)
    expect(isPromptAgain('ready: x:', 'ready:')).toBe(false)
    expect(isPromptAgain('ready:', 'ready:')).toBe(true)
  })

  it('never takes an earlier run of the same command for this one', () => {
    // ls ran before; this ls has not echoed yet: the old echo is not at
    // the place this one was typed
    const text = '$ ls\na b\n$'
    expect(commandOutput(text, 'ls', at('$', '$ ls', 'a b'), true)).toEqual({
      found: false,
      output: '',
      done: false,
    })
    // Its echo, under the lines that were above the prompt
    expect(
      commandOutput(`${text} ls\na b\n$`, 'ls', at('$', '$ ls', 'a b'), true),
    ).toEqual({ found: true, output: 'a b', done: true })
    // Lines above that differ, or a text-start anchor somewhere else: not it
    expect(
      commandOutput('a\nb\nc\n$ ls\nq\n$', 'ls', at('$', 'x', 'y', 'z')).found,
    ).toBe(false)
    expect(commandOutput('h\n$ ls\nq\n$', 'ls', at('$')).found).toBe(false)
    // Three lines above: the echo found by them, wherever the text starts
    const long = 'x\ny\nz\n$ ls\nq\n$'
    expect(
      commandOutput(`h\n${long}`, 'ls', at('$', 'x', 'y', 'z'), true),
    ).toEqual({ found: true, output: 'q', done: true })
  })

  it('tells the same command run four times apart by its line, else takes none', () => {
    // echo x three times, the fourth typed at the prompt on line 6
    const ran = '$ echo x\nx\n$ echo x\nx\n$ echo x\nx\n$'
    const anchor = anchorOf(ran, true)
    expect(anchor).toEqual({
      prompt: '$',
      before: ['x', '$ echo x', 'x'],
      index: 6,
    })
    // Not echoed yet: the third run's echo, under the same lines, is not it
    expect(commandOutput(ran, 'echo x', anchor, true, true).found).toBe(false)
    const fourth = `${ran} echo x\nx\n$`
    expect(commandOutput(fourth, 'echo x', anchor, true, true)).toEqual({
      found: true,
      output: 'x',
      done: true,
    })
    // A read that does not hold the whole history: two echoes fit, none taken
    expect(commandOutput(fourth, 'echo x', anchor, true, false).found).toBe(
      false,
    )
    // Nor the third run's echo before the fourth appears, its prompt still
    // waiting under the same lines: never an earlier run's output
    const partial = anchorOf(ran, false)
    expect(partial.index).toBeUndefined()
    expect(commandOutput(ran, 'echo x', partial, true, false)).toEqual({
      found: false,
      output: '',
      done: false,
    })
    expect(commandOutput(ran, 'echo x', partial, true, true).found).toBe(false)
    // The line number past the text (the screen cleared): none
    expect(
      commandOutput('$', 'echo x', { ...anchor, index: 9 }, true, true).found,
    ).toBe(false)
  })

  it('finds nothing for an empty command or prompt, nor a command echoed elsewhere', () => {
    expect(commandOutput('$ ls', ' ', at('$')).found).toBe(false)
    expect(commandOutput('$ ls', 'ls', at('')).found).toBe(false)
    expect(commandOutput('# ls', 'ls', at('$')).found).toBe(false)
    expect(commandOutput('$ lsx', 'ls', at('$')).found).toBe(false)
  })

  it('reads a command of several lines by its first one', () => {
    const text = "$ echo 'a\n> b'\na\nb\n$"
    expect(commandOutput(text, "echo 'a\nb'", at('$'), true)).toEqual({
      found: true,
      output: "> b'\na\nb",
      done: true,
    })
  })
})

describe('anchorOf', () => {
  it('is the last line and up to three lines above it, its number when the read holds it all', () => {
    expect(anchorOf('a\nb\nc\nd\n$  \n\n')).toEqual({
      prompt: '$',
      before: ['b', 'c', 'd'],
    })
    expect(anchorOf('a\nb\nc\nd\n$', true)).toEqual({
      prompt: '$',
      before: ['b', 'c', 'd'],
      index: 4,
    })
    expect(anchorOf('')).toEqual({ prompt: '', before: [] })
  })

  it('takes a read as whole only when it is neither cut nor short of history', () => {
    expect(wholeHistory({})).toBe(true)
    expect(wholeHistory({ more: true })).toBe(false)
    expect(wholeHistory({ truncated: true })).toBe(false)
  })
})

describe('exactPane', () => {
  it('takes only a tmux pane by its own id: no other backend reads a cursor', () => {
    expect(exactPane('tmux', '%12')).toBe(true)
    expect(exactPane('tmux', '$1:2')).toBe(false)
    expect(exactPane('tmux', '%1x')).toBe(false)
    expect(exactPane('herdr', 'w1:p1')).toBe(false)
    expect(exactPane('hc', 't3')).toBe(false)
    expect(exactPane('zellij', 'main:3')).toBe(false)
    expect(exactPane(undefined, 'p1')).toBe(false)
  })
})

describe('shellChatMode', () => {
  it('is strict on tmux by %N, simple on Herdr and herdr-core, none elsewhere', () => {
    expect(shellChatMode('tmux', '%12')).toBe('strict')
    expect(shellChatMode('tmux', '$1:2')).toBeNull()
    expect(shellChatMode('herdr', 'w1:p1')).toBe('simple')
    expect(shellChatMode('hc', 't3')).toBe('simple')
    expect(shellChatMode('zellij', 'main:3')).toBeNull()
    expect(shellChatMode('psmux', '$1:2')).toBeNull()
    expect(shellChatMode(undefined, 'p1')).toBeNull()
  })
})

describe('recordSentCommand', () => {
  beforeEach(() => {
    sessionStorage.clear()
    resetShellRunsForTest()
  })

  it('keeps a sent command as a run already done, after the runs before it', () => {
    const changed = vi.fn()
    subscribeShellRuns('w1:p1', changed)
    recordSentCommand('w1:p1', 'ls', 5)
    recordSentCommand('w1:p1', 'pwd', 6)
    expect(shellRuns('w1:p1')).toEqual([
      {
        id: 1,
        command: 'ls',
        at: 5,
        prompt: '',
        before: [],
        output: '',
        done: true,
      },
      {
        id: 2,
        command: 'pwd',
        at: 6,
        prompt: '',
        before: [],
        output: '',
        done: true,
      },
    ])
    expect(changed).toHaveBeenCalledTimes(2)
    clearShellRuns('w1:p1')
    expect(shellRuns('w1:p1')).toEqual([])
  })

  it('keeps the last 50', () => {
    for (let i = 0; i < 55; i++) recordSentCommand('w1:p1', `echo ${i}`)
    const runs = shellRuns('w1:p1')
    expect(runs).toHaveLength(50)
    expect(runs[0].command).toBe('echo 5')
  })
})

describe('promptLine', () => {
  it('is the last line that is not blank, without trailing spaces', () => {
    expect(promptLine('out\nready: echo >  \n\n')).toBe('ready: echo >')
    expect(promptLine('')).toBe('')
  })
})

describe('known prompts', () => {
  beforeEach(() => {
    localStorage.removeItem(SIGNED_OUT_KEY)
    sessionStorage.clear()
    resetShellRunsForTest()
  })

  it('keeps the lines confirmed empty per pane and machine, the last 20', () => {
    rememberPrompt('%1', 'ready:', 5)
    expect(isKnownPrompt('%1', 'ready:')).toBe(true)
    // Exactly the line: text typed after it is not the prompt
    expect(isKnownPrompt('%1', 'ready: echo >')).toBe(false)
    expect(isKnownPrompt('%2', 'ready:')).toBe(false)
    setCurrentMachineForTest('0123456789abcdef')
    try {
      expect(isKnownPrompt('%1', 'ready:')).toBe(false)
    } finally {
      setCurrentMachineForTest('')
    }
    // Confirmed again: once, moved last
    for (let i = 0; i < 20; i++) rememberPrompt('%1', `p${i}$`, 10 + i)
    rememberPrompt('%1', 'p0$', 50)
    expect(isKnownPrompt('%1', 'ready:')).toBe(false)
    expect(isKnownPrompt('%1', 'p0$')).toBe(true)
    expect(isKnownPrompt('%1', 'p19$')).toBe(true)
    // Kept for this tab across a reload
    resetShellRunsForTest()
    expect(isKnownPrompt('%1', 'p0$')).toBe(true)
  })

  it('forgets them when the device is cleared, here or before a restore', () => {
    rememberPrompt('%1', '$', 1000)
    signedOut(true)
    expect(isKnownPrompt('%1', '$')).toBe(false)
    expect(sessionStorage.getItem('termote-shell-prompts')).toBeNull()
    resetShellRunsForTest()
    sessionStorage.setItem(
      'termote-shell-prompts',
      JSON.stringify({ '%1': [{ line: '$', at: 1 }] }),
    )
    expect(isKnownPrompt('%1', '$')).toBe(false)
  })
})

describe('Terminal drafts', () => {
  it('keeps one per pane, clears one only at the revision it was sent at', () => {
    saveShellDraft('%1', 'ls')
    saveShellDraft('%2', 'pwd')
    expect(loadShellDraft('%1')).toBe('ls')
    const sent = shellDraftRevision('%1')
    saveShellDraft('%1', 'ls -la')
    expect(clearShellDraft('%1', sent)).toBe(false)
    expect(loadShellDraft('%1')).toBe('ls -la')
    expect(clearShellDraft('%1', shellDraftRevision('%1'))).toBe(true)
    expect(loadShellDraft('%1')).toBe('')
    expect(loadShellDraft('%2')).toBe('pwd')
    // Kept for this tab across a reload
    resetShellRunsForTest()
    expect(loadShellDraft('%2')).toBe('pwd')
  })

  it('forgets them when the device is cleared', () => {
    // Its sign-out listeners again (the test setup drops them)
    resetShellRunsForTest()
    saveShellDraft('%1', 'cat secrets.env', 1000)
    signedOut(true)
    expect(loadShellDraft('%1')).toBe('')
    expect(sessionStorage.getItem('termote-shell-drafts')).toBeNull()
  })
})

describe('screenTail', () => {
  it('keeps what the screen ends with, without the prompt the shell waits at', () => {
    expect(screenTail('\nline 999\nline 1000\n\n$ \n')).toBe(
      'line 999\nline 1000',
    )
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
    addShellRun('p1', 'ls', AT, 1)
    addShellRun('p1', 'pwd', AT, 2)
    expect(shellRuns('p1').map((r) => [r.id, r.command, r.done])).toEqual([
      [1, 'ls', true],
      [2, 'pwd', false],
    ])
    expect(shellRuns('p2')).toEqual([])
    expect(calls).toBe(2)
    off()
    addShellRun('p1', 'x', AT)
    expect(calls).toBe(2)
  })

  it('updates a run, keeping the end of a long output', () => {
    const run = addShellRun('p1', 'yes', AT)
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
    const run = addShellRun('p1', 'ls', AT)
    let calls = 0
    subscribeShellRuns('p1', () => calls++)
    updateShellRun('p1', 99, { done: true })
    updateShellRun('p1', run.id, { output: '' })
    expect(calls).toBe(0)
    updateShellRun('p1', run.id, { lost: true })
    expect(calls).toBe(1)
  })

  it('starts empty from storage it cannot read', () => {
    for (const raw of ['{not json', 'null', '42', '{"p1":5}']) {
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
      addShellRun('p1', 'ls', AT)
      expect(shellRuns('p1').map((r) => r.command)).toEqual(['ls'])
    } finally {
      set.mockRestore()
    }
  })

  it('survives a reload of the page, and clears', () => {
    addShellRun('p1', 'ls', AT)
    resetShellRunsForTest()
    expect(shellRuns('p1')).toHaveLength(1)
    clearShellRuns('p1')
    resetShellRunsForTest()
    expect(shellRuns('p1')).toEqual([])
  })

  it('keeps each machine its own runs for a pane of the same id', () => {
    try {
      addShellRun('%1', 'ls', AT)
      setCurrentMachineForTest('0123456789abcdef')
      expect(shellRuns('%1')).toEqual([])
      let calls = 0
      subscribeShellRuns('%1', () => calls++)
      addShellRun('%1', 'pwd', AT)
      expect(calls).toBe(1)
      expect(shellRuns('%1').map((r) => r.command)).toEqual(['pwd'])
      setCurrentMachineForTest('')
      expect(shellRuns('%1').map((r) => r.command)).toEqual(['ls'])
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('forgets every run on a sign-out that clears this device, not on a plain one', () => {
    addShellRun('p1', 'cat secrets.env', AT)
    let calls = 0
    subscribeShellRuns('p1', () => calls++)
    signedOut(false)
    expect(shellRuns('p1')).toHaveLength(1)
    expect(calls).toBe(0)
    signedOut(true)
    expect(shellRuns('p1')).toEqual([])
    expect(sessionStorage.getItem('termote-shell-chat')).toBeNull()
    expect(calls).toBe(1)
    // A run stopped by the user keeps its flag; the same change twice is one
    addShellRun('p1', 'top', AT)
    const [top] = shellRuns('p1')
    updateShellRun('p1', top.id, { done: true, stopped: true })
    const after = shellRuns('p1')
    updateShellRun('p1', top.id, { done: true, stopped: true })
    expect(shellRuns('p1')).toBe(after)
    expect(after[0].stopped).toBe(true)
  })

  it('a tab reloaded after another cleared the device drops what it ran before', () => {
    addShellRun('p1', 'cat secrets.env', AT, 1000)
    addShellRun('p1', 'ls', AT, 3000)
    addShellRun('p2', 'env', AT, 1500)
    // Another tab cleared the device at 2000 while this one was discarded
    localStorage.setItem(SIGNED_OUT_KEY, '2000')
    try {
      resetShellRunsForTest()
      expect(shellRuns('p1').map((r) => r.command)).toEqual(['ls'])
      expect(shellRuns('p2')).toEqual([])
      // Gone from storage too
      const stored = sessionStorage.getItem('termote-shell-chat') ?? ''
      expect(stored).not.toMatch(/secrets|env/)
      // Unreadable marker, or none: kept as they are
      localStorage.setItem(SIGNED_OUT_KEY, 'x')
      resetShellRunsForTest()
      expect(shellRuns('p1')).toHaveLength(1)
    } finally {
      localStorage.removeItem(SIGNED_OUT_KEY)
    }
  })

  it('drops them from storage as the PWA loads, before any pane is opened', async () => {
    addShellRun('p1', 'old run', AT, 1000)
    rememberPrompt('p1', 'old prompt', 1000)
    saveShellDraft('p1', 'old draft', 1000)
    saveShellDraft('p2', 'new draft', 3000)
    localStorage.setItem(SIGNED_OUT_KEY, '2000')
    try {
      vi.resetModules()
      await import('./shell-chat')
      const left = JSON.stringify({ ...sessionStorage })
      expect(left).not.toContain('old')
      expect(left).toContain('new draft')
    } finally {
      localStorage.removeItem(SIGNED_OUT_KEY)
    }
  })

  it('reads no clear time where localStorage cannot be read', () => {
    addShellRun('p1', 'ls', AT, 1000)
    const get = vi
      .spyOn(Storage.prototype, 'getItem')
      .mockImplementation(function (this: Storage, key: string) {
        if (this === localStorage) throw new Error('blocked')
        return key === 'termote-shell-chat'
          ? JSON.stringify({
              p1: [{ id: 1, command: 'ls', at: 1000, output: '', done: true }],
            })
          : null
      })
    try {
      resetShellRunsForTest()
      expect(shellRuns('p1')).toHaveLength(1)
    } finally {
      get.mockRestore()
    }
  })

  it('forgets them in memory when storage refuses the removal', () => {
    addShellRun('p1', 'ls', AT)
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

it('loads though what is stored holds an entry that is none', async () => {
  sessionStorage.setItem(
    'termote-shell-prompts',
    JSON.stringify({ p1: [null, { text: 'kept', at: 1000 }] }),
  )
  try {
    vi.resetModules()
    await import('./shell-chat')
    expect(sessionStorage.getItem('termote-shell-prompts')).toBe(
      JSON.stringify({ p1: [{ text: 'kept', at: 1000 }] }),
    )
  } finally {
    sessionStorage.clear()
  }
})
