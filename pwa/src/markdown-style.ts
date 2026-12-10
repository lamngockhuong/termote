// How rendered Markdown reads: an agent's reply in Chat and a Markdown or Word
// preview in Files (the bodies marked .md-styled). Each one is a block of
// rules in index.css, selected by data-markdown-style on <html>; plain keeps
// the body's own rules. The colors of tinted and colorful are the style's
// --tm-md-* tokens (theme-tokens.test.ts checks their contrast).
export const MARKDOWN_STYLES = [
  'plain',
  'editorial',
  'tinted',
  'colorful',
] as const

export type MarkdownStyle = (typeof MARKDOWN_STYLES)[number]

export const DEFAULT_MARKDOWN_STYLE: MarkdownStyle = 'plain'

// A stored value from an older or edited config may be anything.
export function resolveMarkdownStyle(value: unknown): MarkdownStyle {
  return MARKDOWN_STYLES.includes(value as MarkdownStyle)
    ? (value as MarkdownStyle)
    : DEFAULT_MARKDOWN_STYLE
}

export function applyMarkdownStyle(style: MarkdownStyle) {
  document.documentElement.dataset.markdownStyle = resolveMarkdownStyle(style)
}
