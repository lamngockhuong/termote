import { quoteValue } from './csv-patch'
import { type HastNode, textOf } from './markdown-links'

// A Markdown table (react-markdown's hast node) copied out of the Chat view.
// Each cell gives only its text, without its formatting: a link or inline
// code keeps its text alone.

interface Cell {
  text: string
  align?: unknown
}

// The rows in order, the header row first
function tableRows(table: HastNode | undefined): Cell[][] {
  const rows: Cell[][] = []
  const walk = (node: HastNode) => {
    if (node.tagName === 'tr') {
      rows.push(
        (node.children ?? [])
          .filter((n) => n.tagName === 'th' || n.tagName === 'td')
          .map((c) => ({ text: textOf(c), align: c.properties?.align })),
      )
      return
    }
    node.children?.forEach(walk)
  }
  if (table) walk(table)
  return rows
}

// As CSV, to paste into a spreadsheet: one line per row, a cell quoted when
// it holds a comma, a quote, a line break or space at either end
export function tableCsv(table: HastNode | undefined): string {
  return tableRows(table)
    .map((cells) =>
      cells
        .map((c) => quoteValue(c.text, ',', false, cells.length === 1))
        .join(','),
    )
    .join('\n')
}

const DIVIDERS: Record<string, string> = {
  left: ':---',
  center: ':---:',
  right: '---:',
}

// A cell's text on one line, a pipe escaped so it does not end the cell
const mdCell = (text: string) =>
  text
    .replace(/\s*\n\s*/g, ' ')
    .replace(/\|/g, '\\|')
    .trim()

// As a GFM table, with each column's alignment: the header row, its divider,
// then the other rows
export function tableMarkdown(table: HastNode | undefined): string {
  const rows = tableRows(table)
  if (!rows.length) return ''
  const line = (cells: string[]) => `| ${cells.join(' | ')} |`
  const [head, ...body] = rows
  return [
    line(head.map((c) => mdCell(c.text))),
    line(head.map((c) => DIVIDERS[String(c.align)] ?? '---')),
    ...body.map((cells) => line(cells.map((c) => mdCell(c.text)))),
  ].join('\n')
}
