import { render, screen } from '@testing-library/react'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { AgentFilterBar } from '../components/agent-filter-bar'
import { ChangeRowButton } from '../components/change-status'
import { FileTabBar } from '../components/file-tab-bar'
import { describeOp } from '../components/file-viewer'
import { LanNetworkBanner } from '../components/lan-network-banner'
import { OrchestratorIcon } from '../components/orchestrator-icon'
import { reorderPausedHint } from '../components/session-sidebar'
import { subagentFacts } from '../components/subagent-tree'
import { ToolbarRail } from '../components/toolbar-rail'
import { taskItems } from '../hooks/use-tasks'
import { formatRunning } from '../utils/running-commands'
import { resetLabel } from '../utils/usage-format'
import type { Locale } from '.'
import { loadLocale } from './catalogs'
import { tFor } from './i18n-context'
import { renderWithLocale } from './test-utils'

// Texts the code joins follow the language: full-width marks and no space
// after them in Chinese, English and Vietnamese as they always were

beforeAll(() => loadLocale('zh-CN'))

const RAIL = {
  views: [],
  viewId: 'terminal',
  onViewChange: vi.fn(),
  viewPanelId: (id: string) => id,
  isFullscreen: false,
} satisfies Parameters<typeof ToolbarRail>[0]

type Row = readonly [Locale, string]

describe('joined texts', () => {
  it.each<Row>([
    ['en', 'Running: vim, npm.'],
    ['vi', 'Đang chạy: vim, npm.'],
    ['zh-CN', '正在运行：vim、npm。'],
  ])('lists names in %s', (locale, text) => {
    expect(formatRunning(['vim', 'npm'], tFor(locale), locale)).toBe(text)
  })

  it.each<Row>([
    ['en', 'Clear the search, Show All and turn off'],
    ['zh-CN', '请先清除搜索内容、点击“显示全部”'],
  ])('lists steps in %s', (locale, text) => {
    expect(reorderPausedHint(tFor(locale), locale, true, true, true)).toMatch(
      new RegExp(`^${text}`),
    )
  })

  it.each<Row>([
    ['en', 'Orchestrator: 1 job. Show its jobs in the Plan'],
    ['zh-CN', '编排器：1 个任务。在“计划”中查看它的任务'],
  ])('joins a name, what it is and a second sentence in %s', (locale, name) => {
    renderWithLocale(
      <OrchestratorIcon
        orchestration={{ jobs: ['j1'], asks: [], remote: 0 }}
        onOpen={vi.fn()}
      />,
      locale,
    )
    expect(screen.getByRole('button', { name })).toBeInTheDocument()
  })

  it.each<Row>([
    ['en', 'Needs you, 2 sessions'],
    ['vi', 'Chờ bạn, 2 phiên'],
    ['zh-CN', '等你处理，2 个会话'],
  ])('joins facts with a comma in %s', (locale, name) => {
    renderWithLocale(
      <AgentFilterBar
        summary={{ agents: 3, blocked: 2, working: 1 }}
        filter="all"
        onChange={vi.fn()}
      />,
      locale,
    )
    expect(screen.getByRole('radio', { name })).toBeInTheDocument()
  })

  it.each<Row>([
    ['en', 'Command palette (Ctrl+K)'],
    ['vi', 'Bảng lệnh (Ctrl+K)'],
    ['zh-CN', '命令面板（Ctrl+K）'],
  ])('puts a key in brackets in %s', (locale, title) => {
    renderWithLocale(
      <ToolbarRail {...RAIL} onOpenPalette={vi.fn()} paletteKey="Ctrl+K" />,
      locale,
    )
    expect(screen.getByTitle(title)).toBeInTheDocument()
  })

  it.each<Row>([
    ['en', 'PDM (pyproject.toml)'],
    ['zh-CN', 'PDM（pyproject.toml）'],
  ])('puts a file in brackets in %s', (locale, title) => {
    const tasks = {
      scripts: [],
      makeTargets: [],
      userTasks: [],
      toolGroups: [
        { tool: 'pdm', label: 'PDM', file: 'pyproject.toml', tasks: [] },
      ],
    } as unknown as Parameters<typeof taskItems>[0]
    expect(taskItems(tasks, locale).tools[0].title).toBe(title)
  })

  it.each<Row>([
    ['en', '. '],
    ['vi', '. '],
    ['zh-CN', '。'],
  ])('puts one sentence after another in %s', (locale, gap) => {
    const t = tFor(locale)
    renderWithLocale(
      <LanNetworkBanner
        lan={
          {
            id: 'n1',
            trust: 'local_only',
            blocking: false,
            trusted: false,
          } as unknown as Parameters<typeof LanNetworkBanner>[0]['lan']
        }
        machine="pi"
        onRefresh={vi.fn()}
        onNotice={vi.fn()}
      />,
      locale,
    )
    const second = t('shell.lan.localOnly')
    const third = t('shell.lan.notMachine', { machine: 'pi' })
    expect(document.body.textContent).toContain(
      `${gap}${second}${gap.slice(1)}${third}`,
    )
  })

  it.each<Row>([
    ['en', 'done (guessed)'],
    ['zh-CN', '已完成（推测）'],
  ])('marks a guess in %s', (locale, text) => {
    const node = {
      id: 'a',
      type: 'Explore',
      status: 'done',
      statusGuessed: true,
    } as unknown as Parameters<typeof subagentFacts>[0]
    expect(subagentFacts(node, 0, tFor(locale), locale)).toBe(text)
  })

  it.each<Row>([
    ['en', 'Deleting column "qty"'],
    ['vi', 'Xóa cột "qty"'],
    ['zh-CN', '删除列“qty”'],
  ])('puts a name in quotes in %s', (locale, text) => {
    const op = { kind: 'delete-col', col: 1, name: 'qty' } as Parameters<
      typeof describeOp
    >[0]
    expect(describeOp(op, tFor(locale), locale)).toBe(text)
  })

  it.each<Row>([
    ['en', 'Modified: a.ts'],
    ['vi', 'Đã sửa: a.ts'],
    ['zh-CN', '已修改：a.ts'],
  ])(
    'says the status of a changed file before its name in %s',
    (locale, text) => {
      renderWithLocale(
        <ChangeRowButton
          code="M"
          path="a.ts"
          sensitive={false}
          onOpen={vi.fn()}
        />,
        locale,
      )
      expect(screen.getByRole('button').textContent).toBe(`M${text}`)
    },
  )

  it.each<Row>([
    ['en', 'a.ts (preview) (unsaved changes)'],
    ['vi', 'a.ts (xem trước) (có thay đổi chưa lưu)'],
    ['zh-CN', 'a.ts（预览）（有未保存的更改）'],
  ])('says the state of a file tab after its name in %s', (locale, text) => {
    renderWithLocale(
      <FileTabBar
        tabs={[
          { id: 'a', name: 'a.ts', title: 'a.ts', pinned: false, dirty: true },
        ]}
        activeId="a"
        homeLabel="Files"
        onActivate={vi.fn()}
        onClose={vi.fn()}
        onPin={vi.fn()}
      />,
      locale,
    )
    expect(screen.getByRole('tab', { name: /^a\.ts/ }).textContent).toBe(text)
  })

  it.each<Row>([
    ['en', 'resets 28/10'],
    ['vi', 'làm mới ngày 28/10'],
    ['zh-CN', '10/28 重置'],
  ])('orders the day and month in %s', (locale, text) => {
    const now = new Date(2026, 9, 14, 12).getTime()
    const at = new Date(2026, 9, 28, 9).toISOString()
    expect(resetLabel(at, now, tFor(locale), locale)).toBe(text)
  })

  it('leaves English when no provider names a language', () => {
    render(
      <ToolbarRail {...RAIL} onOpenPalette={vi.fn()} paletteKey="Ctrl+K" />,
    )
    expect(screen.getByTitle('Command palette (Ctrl+K)')).toBeInTheDocument()
  })
})
