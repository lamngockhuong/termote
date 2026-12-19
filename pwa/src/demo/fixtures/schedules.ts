import type { ScheduleMissed, ScheduleRun } from '../../hooks/use-mux-api'

// A schedule as the demo's server keeps it: its repository by folder name
// (acme-api and web are the demo's repositories), its jobs by id, newest
// first
export interface DemoSchedule {
  id: string
  title: string
  cron: string
  timezone: string
  repo: string
  prompt: string
  run: ScheduleRun
  keep: number
  enabled: boolean
  lastFire?: string
  missed?: ScheduleMissed
  jobs: string[]
  updated: string
}

export interface DemoScheduleProposal {
  id: string
  title: string
  cron: string
  timezone: string
  workspace: string
  repo?: string
  prompt: string
  run: ScheduleRun
  keep?: number
  created: string
  expires: string
}

const DAY = 86_400_000

// The schedules at now (ms)
export function demoSchedules(now: number): DemoSchedule[] {
  const at = (ms: number) => new Date(now - ms).toISOString()
  return [
    {
      id: '5c4e3a2b1d0f9e8d',
      // i18n-ignore: demo data, as the user wrote it
      title: 'Nightly dependency check',
      cron: '0 2 * * *',
      timezone: 'UTC',
      repo: 'acme-api',
      prompt:
        'Check go.mod for outdated or vulnerable modules and list what to update. Change nothing.',
      run: { kind: 'claude', mode: 'plan', setup: 'full' },
      keep: 5,
      enabled: true,
      lastFire: at(DAY / 3),
      jobs: [],
      updated: at(3 * DAY),
    },
    {
      id: '6d5f4b3c2e1a0f9e',
      // i18n-ignore: demo data, as the user wrote it
      title: 'Weekly changelog',
      cron: '0 9 * * 1',
      timezone: 'Europe/Berlin',
      repo: 'web',
      prompt: "Draft the changelog of last week's merged pull requests.",
      run: {
        kind: 'claude',
        branch: 'chore/changelog',
        base: 'main',
        setup: 'full',
      },
      keep: 5,
      enabled: true,
      missed: { at: at(2 * DAY), count: 1, reason: 'late' },
      jobs: [],
      updated: at(10 * DAY),
    },
  ]
}

export function demoScheduleProposals(now: number): DemoScheduleProposal[] {
  return [
    {
      id: '7e6a5c4d3f2b1a0c',
      // i18n-ignore: demo data, as an agent wrote it
      title: 'Flaky test sweep',
      cron: '30 7 * * 1-5',
      timezone: 'UTC',
      workspace: 'w1',
      repo: 'acme-api',
      prompt:
        'Run the test suite three times and list the tests that failed in only some runs.',
      run: { kind: 'claude', setup: 'full' },
      keep: 3,
      created: new Date(now - 3_600_000).toISOString(),
      expires: new Date(now + 7 * DAY).toISOString(),
    },
  ]
}
