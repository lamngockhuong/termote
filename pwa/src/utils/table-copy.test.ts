import { describe, expect, it } from 'vitest'
import type { HastNode } from './markdown-links'
import { tableCsv, tableMarkdown } from './table-copy'

const text = (value: string): HastNode => ({ type: 'text', value })
const el = (tagName: string, children: HastNode[]): HastNode => ({
  type: 'element',
  tagName,
  children,
})
const row = (
  tag: 'th' | 'td',
  cells: (string | HastNode[])[],
  align: (string | null)[] = [],
) =>
  el(
    'tr',
    cells.map((c, i) => ({
      ...el(tag, typeof c === 'string' ? [text(c)] : c),
      properties: { align: align[i] ?? null },
    })),
  )

describe('tableCsv', () => {
  it('writes the header row, then each body row', () => {
    const table = el('table', [
      el('thead', [row('th', ['Name', 'MB'])]),
      el('tbody', [row('td', ['GPU', '95.4']), row('td', ['Total', '591'])]),
    ])
    expect(tableCsv(table)).toBe('Name,MB\nGPU,95.4\nTotal,591')
  })

  it('keeps only the text of formatted cells', () => {
    const table = el('table', [
      el('tbody', [
        row('td', [
          [el('strong', [text('Renderer')])],
          [text('6.4 ('), el('code', [text('termote.exe')]), text(')')],
        ]),
      ]),
    ])
    expect(tableCsv(table)).toBe('Renderer,6.4 (termote.exe)')
  })

  it('quotes a cell with a comma, a quote or space at either end', () => {
    const table = el('table', [
      el('tbody', [row('td', ['a,b', 'say "hi"', ' x', 'plain'])]),
    ])
    expect(tableCsv(table)).toBe('"a,b","say ""hi"""," x",plain')
  })

  it('keeps an empty row of one cell as a quoted empty value', () => {
    const table = el('table', [
      el('tbody', [row('td', ['']), row('td', ['a'])]),
    ])
    expect(tableCsv(table)).toBe('""\na')
  })

  it('gives a row without cells an empty line', () => {
    const table = el('table', [
      { type: 'element', tagName: 'tr' },
      row('td', ['a']),
    ])
    expect(tableCsv(table)).toBe('\na')
  })

  it('is empty without a table', () => {
    expect(tableCsv(undefined)).toBe('')
  })
})

describe('tableMarkdown', () => {
  it('writes the header row, a divider with each alignment, then the rows', () => {
    const align = ['left', 'right', 'center', null]
    const table = el('table', [
      el('thead', [row('th', ['Name', 'MB', 'Mid', 'Note'], align)]),
      el('tbody', [row('td', ['GPU', '95.4', 'x', ''], align)]),
    ])
    expect(tableMarkdown(table)).toBe(
      '| Name | MB | Mid | Note |\n| :--- | ---: | :---: | --- |\n| GPU | 95.4 | x |  |',
    )
  })

  it('keeps a cell on one line and escapes its pipes', () => {
    const table = el('table', [
      el('thead', [row('th', ['a'])]),
      el('tbody', [row('td', [[el('strong', [text('x | y')]), text('\n z')]])]),
    ])
    expect(tableMarkdown(table)).toBe('| a |\n| --- |\n| x \\| y z |')
  })

  it('gives a cell without properties the plain divider', () => {
    const table = el('table', [el('tr', [el('th', [text('a')])])])
    expect(tableMarkdown(table)).toBe('| a |\n| --- |')
  })

  it('is empty without a table', () => {
    expect(tableMarkdown(undefined)).toBe('')
  })
})
