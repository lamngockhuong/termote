import { describe, expect, it } from 'vitest'
import {
  asksOverviewPlan,
  asksSettingsUpdates,
  dropOverviewJob,
  formatDeepLink,
  formatOverviewJobLink,
  formatOverviewLink,
  OVERVIEW_HASH,
  OVERVIEW_PLAN_HASH,
  overviewPlanJob,
  parseDeepLink,
  parseScreenLink,
  parseSolo,
  SETTINGS_UPDATES_HASH,
} from './deep-link'

describe('parseDeepLink', () => {
  it('reads group and tab', () => {
    expect(parseDeepLink('#/s/main/2')).toEqual({ group: 'main', tab: '2' })
  })

  it('reads a pane and a view', () => {
    expect(parseDeepLink('#/s/w1/t3/p7?view=chat')).toEqual({
      group: 'w1',
      tab: 't3',
      pane: 'p7',
      view: 'chat',
    })
  })

  it('accepts a trailing slash', () => {
    expect(parseDeepLink('#/s/main/2/')).toEqual({ group: 'main', tab: '2' })
  })

  it('decodes each segment', () => {
    expect(parseDeepLink('#/s/my%20work/a%2Fb')).toEqual({
      group: 'my work',
      tab: 'a/b',
    })
  })

  it('ignores an empty view', () => {
    expect(parseDeepLink('#/s/main/2?view=')).toEqual({
      group: 'main',
      tab: '2',
    })
  })

  it.each([
    [''],
    ['#'],
    ['#/settings'],
    ['#/s/'],
    ['#/s/main'],
    ['#/s/main/1/2/3'],
    ['#/s//1'],
    ['#/s/main/..'],
    ['#/s/./1'],
    ['#/s/%E0%A4%A/1'],
  ])('refuses %j', (hash) => {
    expect(parseDeepLink(hash)).toBeNull()
  })
})

describe('formatDeepLink', () => {
  it('leaves out the pane and the default view', () => {
    expect(formatDeepLink({ group: 'main', tab: '2', view: 'terminal' })).toBe(
      '#/s/main/2',
    )
  })

  it('writes a pane and another view', () => {
    expect(
      formatDeepLink({ group: 'w1', tab: 't3', pane: 'p7', view: 'files' }),
    ).toBe('#/s/w1/t3/p7?view=files')
  })

  it('round-trips ids with special characters', () => {
    const link = { group: 'a b/c?', tab: '#1', pane: '..x%', view: 'chat' }
    expect(parseDeepLink(formatDeepLink(link))).toEqual(link)
  })
})

describe('asksOverviewPlan', () => {
  it("reads the overview's address that asks for its Plan", () => {
    expect(asksOverviewPlan(OVERVIEW_PLAN_HASH)).toBe(true)
    expect(asksOverviewPlan('#/overview?solo=1&plan=1')).toBe(true)
    expect(asksOverviewPlan('#/overview')).toBe(false)
    expect(asksOverviewPlan('#/overview?plan=0')).toBe(false)
    expect(asksOverviewPlan('#/s/g/t?plan=1')).toBe(false)
  })
})

describe('asksSettingsUpdates', () => {
  it('reads only the Settings > Updates address', () => {
    expect(asksSettingsUpdates(SETTINGS_UPDATES_HASH)).toBe(true)
    expect(asksSettingsUpdates('#/settings/updates/')).toBe(true)
    expect(asksSettingsUpdates('#/settings')).toBe(false)
    expect(asksSettingsUpdates('#/settings/devices')).toBe(false)
    expect(asksSettingsUpdates('#/overview')).toBe(false)
    expect(asksSettingsUpdates('')).toBe(false)
  })
  it('is no pane link', () => {
    expect(parseDeepLink(SETTINGS_UPDATES_HASH)).toBeNull()
  })
})

describe('the job an address asks the Plan for', () => {
  const ID = '0123456789abcdef'

  it('is read back from the link, and only as an id beside the Plan', () => {
    expect(formatOverviewJobLink(ID)).toBe(`#/overview?plan=1&job=${ID}`)
    expect(asksOverviewPlan(formatOverviewJobLink(ID))).toBe(true)
    expect(overviewPlanJob(formatOverviewJobLink(ID))).toBe(ID)
    expect(overviewPlanJob(`#/overview?job=${ID}`)).toBeUndefined()
    expect(overviewPlanJob('#/overview?plan=1&job="]x')).toBeUndefined()
    expect(overviewPlanJob(OVERVIEW_PLAN_HASH)).toBeUndefined()
  })

  it('leaves the address once shown, the rest kept', () => {
    const drop = (hash: string) => {
      window.history.replaceState(null, '', `/${hash}`)
      dropOverviewJob()
      return window.location.hash
    }
    expect(drop(`#/overview?solo=1&plan=1&job=${ID}`)).toBe(
      '#/overview?solo=1&plan=1',
    )
    expect(drop(OVERVIEW_PLAN_HASH)).toBe(OVERVIEW_PLAN_HASH)
    expect(drop('#/s/g/t')).toBe('#/s/g/t')
    window.history.replaceState(null, '', '/')
  })
})

describe('parseScreenLink', () => {
  it('names the overview, with or without a trailing slash', () => {
    expect(parseScreenLink(OVERVIEW_HASH)).toBe('overview')
    expect(parseScreenLink('#/overview/')).toBe('overview')
  })
  it('is null for a pane link or anything else', () => {
    expect(parseScreenLink('#/s/main/0')).toBeNull()
    expect(parseScreenLink('#/overviews')).toBeNull()
    expect(parseScreenLink('')).toBeNull()
    expect(parseDeepLink(OVERVIEW_HASH)).toBeNull()
  })
})

describe('local links', () => {
  // The desktop app's termote:// links (desktop/internal/core/deep_link.go)
  it('reads local=1 after the view, and only 1', () => {
    expect(parseDeepLink('#/s/w1/t3/p7?view=chat&local=1')).toEqual({
      group: 'w1',
      tab: 't3',
      pane: 'p7',
      view: 'chat',
      local: true,
    })
    expect(parseDeepLink('#/s/w1/t3?local=1')).toEqual({
      group: 'w1',
      tab: 't3',
      local: true,
    })
    expect(parseDeepLink('#/s/w1/t3?local=0')).toEqual({
      group: 'w1',
      tab: 't3',
    })
  })

  it('never writes it back', () => {
    expect(
      formatDeepLink({ group: 'w1', tab: 't3', pane: 'p7', local: true }),
    ).toBe('#/s/w1/t3/p7')
  })
})

describe('focus links', () => {
  it('reads solo', () => {
    expect(parseDeepLink('#/s/main/2?solo=1')).toEqual({
      group: 'main',
      tab: '2',
      solo: true,
    })
    expect(parseDeepLink('#/s/main/2?solo=0')).toEqual({
      group: 'main',
      tab: '2',
    })
  })

  it('reads a file in the Files view', () => {
    expect(
      parseDeepLink('#/s/w1/t3/p7?view=files&solo=1&file=src%2Fa%20b.ts'),
    ).toEqual({
      group: 'w1',
      tab: 't3',
      pane: 'p7',
      view: 'files',
      solo: true,
      file: 'src/a b.ts',
    })
  })

  it('keeps staged and orig for the Changes view only', () => {
    expect(
      parseDeepLink('#/s/w/t?view=changes&file=b.ts&staged=1&orig=a.ts'),
    ).toEqual({
      group: 'w',
      tab: 't',
      view: 'changes',
      file: 'b.ts',
      staged: true,
      orig: 'a.ts',
    })
    expect(
      parseDeepLink('#/s/w/t?view=files&file=b.ts&staged=1&orig=a.ts'),
    ).toEqual({ group: 'w', tab: 't', view: 'files', file: 'b.ts' })
  })

  it('reads and writes the unstaged side of a diff', () => {
    const link = { group: 'w', tab: 't', view: 'changes', file: 'b.ts' }
    expect(parseDeepLink('#/s/w/t?view=changes&file=b.ts')).toEqual(link)
    expect(formatDeepLink(link)).toBe('#/s/w/t?view=changes&file=b.ts')
  })

  it('ignores a file in a view that shows none', () => {
    expect(parseDeepLink('#/s/w/t?file=a.ts')).toEqual({ group: 'w', tab: 't' })
    expect(parseDeepLink('#/s/w/t?view=chat&file=a.ts')).toEqual({
      group: 'w',
      tab: 't',
      view: 'chat',
    })
  })

  it.each([
    [''],
    ['/etc/passwd'],
    ['../x'],
    ['a/../../x'],
    ['a//b'],
    ['./a'],
    ['a/'],
    ['C:%5Cx'],
    ['C:x'],
    ['a%5Cb'],
    ['a%00b'],
  ])('marks the file %j as bad', (file) => {
    expect(parseDeepLink(`#/s/w/t?view=files&file=${file}`)).toEqual({
      group: 'w',
      tab: 't',
      view: 'files',
      badFile: true,
    })
  })

  it('marks a bad orig as a bad file', () => {
    expect(parseDeepLink('#/s/w/t?view=changes&file=b.ts&orig=..%2Fa')).toEqual(
      { group: 'w', tab: 't', view: 'changes', badFile: true },
    )
  })

  it('formats the focus fields in a fixed order', () => {
    expect(
      formatDeepLink({
        group: 'w',
        tab: 't',
        view: 'changes',
        solo: true,
        file: 'dir/b c.ts',
        staged: true,
        orig: 'a+b.ts',
      }),
    ).toBe(
      '#/s/w/t?view=changes&solo=1&file=dir%2Fb%20c.ts&staged=1&orig=a%2Bb.ts',
    )
    expect(formatDeepLink({ group: 'w', tab: 't', solo: true })).toBe(
      '#/s/w/t?solo=1',
    )
  })

  it('leaves out a file the view does not show, and staged outside Changes', () => {
    expect(
      formatDeepLink({ group: 'w', tab: 't', view: 'chat', file: 'a.ts' }),
    ).toBe('#/s/w/t?view=chat')
    expect(formatDeepLink({ group: 'w', tab: 't', file: 'a.ts' })).toBe(
      '#/s/w/t',
    )
    expect(
      formatDeepLink({
        group: 'w',
        tab: 't',
        view: 'files',
        file: 'a.ts',
        staged: true,
        orig: 'b.ts',
      }),
    ).toBe('#/s/w/t?view=files&file=a.ts')
  })

  it.each([
    [{ group: 'w', tab: 't', view: 'files', solo: true, file: 'ü/ñ +x.md' }],
    [
      {
        group: 'a b',
        tab: '#1',
        pane: 'p',
        view: 'changes',
        file: 'x&y=z.ts',
        staged: true,
        orig: 'q?.ts',
      },
    ],
  ])('round-trips %j', (link) => {
    expect(parseDeepLink(formatDeepLink(link as never))).toEqual(link)
  })
})

describe('overview focus links', () => {
  it('formats the overview, solo or not', () => {
    expect(formatOverviewLink()).toBe(OVERVIEW_HASH)
    expect(formatOverviewLink({ solo: true })).toBe('#/overview?solo=1')
  })

  it('names the overview with a query', () => {
    expect(parseScreenLink('#/overview?solo=1')).toBe('overview')
    expect(parseScreenLink('#/overview/?solo=1')).toBe('overview')
  })
})

describe('parseSolo', () => {
  it.each([
    ['#/overview?solo=1', true],
    ['#/overview', false],
    ['#/overview?solo=0', false],
    ['#/s/w/t?solo=1', true],
    ['#/s/w/t?view=files&solo=1&file=a', true],
    ['#/s/w/t', false],
    ['#/s/w?solo=1', false],
    ['', false],
  ])('%j is %s', (hash, solo) => {
    expect(parseSolo(hash)).toBe(solo)
  })
})

describe('a Place in a link', () => {
  it('keeps the Place of a Files path, both ways', () => {
    const link = {
      group: '$0',
      tab: '@1',
      view: 'files',
      file: 'a.md',
      place: 'ab12cd34ab12cd34',
    }
    const hash = formatDeepLink(link)
    expect(hash).toBe(
      '#/s/%240/%401?view=files&file=a.md&place=ab12cd34ab12cd34',
    )
    expect(parseDeepLink(hash)).toEqual(link)
  })

  it('never in Changes or without a file', () => {
    expect(
      formatDeepLink({
        group: 'g',
        tab: 't',
        view: 'changes',
        file: 'a',
        place: 'p',
      }),
    ).toBe('#/s/g/t?view=changes&file=a')
    expect(parseDeepLink('#/s/g/t?view=changes&file=a&place=p')).toEqual({
      group: 'g',
      tab: 't',
      view: 'changes',
      file: 'a',
    })
    expect(parseDeepLink('#/s/g/t?view=files&place=p')?.place).toBeUndefined()
  })

  it('refuses a Place that cannot be an id', () => {
    expect(
      parseDeepLink('#/s/g/t?view=files&file=a&place=a%2Fb'),
    ).toMatchObject({
      badFile: true,
    })
    expect(parseDeepLink('#/s/g/t?view=files&file=a&place=')).toEqual({
      group: 'g',
      tab: 't',
      view: 'files',
      file: 'a',
    })
  })
})
