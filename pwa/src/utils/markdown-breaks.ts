interface MdNode {
  type: string
  value?: string
  children?: MdNode[]
}

// Markdown already drops the blanks before a line end. Matching them here too
// would take quadratic time on a long run of spaces.
const LINE_END = /\r\n|\n|\r/

// A remark plugin for the Chat view: a line an agent ended is a line, as the
// terminal shows it, where CommonMark joins it to the next with a space (a
// list written with "•" would read as one paragraph). Code is no text node,
// so it stays as written. Files keep CommonMark: a document is often wrapped
// at a column.
export function keepLineBreaks() {
  const walk = (node: MdNode) => {
    node.children = node.children?.flatMap((child) => {
      walk(child)
      if (child.type !== 'text' || !child.value) return [child]
      const lines = child.value.split(LINE_END)
      if (lines.length < 2) return [child]
      return lines.flatMap((value, i): MdNode[] => [
        ...(i > 0 ? [{ type: 'break' }] : []),
        ...(value ? [{ type: 'text', value }] : []),
      ])
    })
  }
  return walk
}
