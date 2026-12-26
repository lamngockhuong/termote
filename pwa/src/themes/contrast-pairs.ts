// Which text lies on which ground in the app: one table, read by the test of
// the UI styles in index.css and by the test of the themes, and whose parts
// derive-theme.ts fits its colours to. Every pair keeps TEXT_CONTRAST.
import { flatten, mix } from './color-math'

// WCAG AA for text
export const TEXT_CONTRAST = 4.5

export const SURFACES = [
  '--tm-bg',
  '--tm-surface',
  '--tm-surface-raised',
] as const
export const TEXTS = ['--tm-fg', '--tm-fg-muted', '--tm-fg-subtle'] as const
export const DIFFS = ['--tm-diff-add', '--tm-diff-del'] as const
export const STATUSES = [
  '--tm-success',
  '--tm-warning',
  '--tm-danger',
  '--tm-info',
] as const
export const MARKDOWN = [
  '--tm-md-heading',
  '--tm-md-subheading',
  '--tm-md-strong',
  '--tm-md-emphasis',
  '--tm-md-code',
] as const
export const AVATARS = [1, 2, 3, 4, 5, 6, 7, 8].map(
  (n) => `--tm-avatar-${n}` as const,
)

// The part of a Markdown colour the tinted style keeps (markdown-style.ts),
// the rest being --tm-fg
export const MARKDOWN_TINT = 0.45
// Tinted grounds of that style: inline code on its own colour, a quote's
// text on the subheading's
export const MARKDOWN_CODE_GROUND = 0.08
export const MARKDOWN_QUOTE_GROUND = 0.06
// The strongest tint a component lays under a status's own text
// (bg-danger/15 text-danger)
export const STATUS_TINT = 0.15
// The part of the accent in the reader's own bubble in Chat, the rest being
// --tm-surface, mixed in OKLab (chat-cards.css)
export const BUBBLE_TINT = 0.24

// Tokens only a theme sets, which index.css and chat-cards.css read with a
// fallback: without a theme their rules draw what they always did. The
// ground of the reader's own bubble in Chat, its muted text, and a link on
// that bubble, or in a quote or a header cell with a ground of its own.
export const THEME_ONLY = [
  '--tm-chat-bubble',
  '--tm-chat-bubble-muted',
  '--tm-tint-link',
] as const

// Reads a token's value by name
export type ReadToken = (name: string) => string

export interface ContrastPair {
  group:
    | 'text'
    | 'markdown'
    | 'markdownGround'
    | 'accent'
    | 'accentText'
    | 'onAccentSoft'
    | 'diff'
    | 'avatar'
    | 'status'
    | 'statusTint'
    | 'dangerFill'
    | 'bubble'
    | 'quoteLink'
  name: string
  // Both as #rrggbb, for a set of tokens
  text: (read: ReadToken) => string
  ground: (read: ReadToken) => string
}

const plain = (
  group: ContrastPair['group'],
  texts: readonly string[],
  grounds: readonly string[],
): ContrastPair[] =>
  texts.flatMap((text) =>
    grounds.map((ground) => ({
      group,
      name: `${text} on ${ground}`,
      text: (read) => read(text),
      ground: (read) => read(ground),
    })),
  )

// Pairs the UI styles and the themes both keep
export const SHARED_PAIRS: readonly ContrastPair[] = [
  ...plain('text', TEXTS, SURFACES),
  ...plain('markdown', MARKDOWN, SURFACES),
  ...plain('markdown', MARKDOWN, SURFACES).map(
    (pair, i): ContrastPair => ({
      ...pair,
      name: `tinted ${pair.name}`,
      text: (read) =>
        mix(
          read(MARKDOWN[Math.floor(i / SURFACES.length)]),
          read('--tm-fg'),
          MARKDOWN_TINT,
        ),
    }),
  ),
  ...plain('accent', ['--tm-accent'], SURFACES),
  ...plain('accent', ['--tm-accent-fg'], ['--tm-accent']),
  ...plain('accentText', ['--tm-accent-text'], SURFACES),
  // The text of a selected item, on the accent's tint
  ...[...SURFACES, '--tm-term-bg'].map(
    (under): ContrastPair => ({
      group: 'accentText',
      name: `--tm-accent-text on --tm-accent-soft over ${under}`,
      text: (read) => read('--tm-accent-text'),
      ground: (read) => flatten(read('--tm-accent-soft'), read(under)),
    }),
  ),
  // The editor's active line and what the editorial style tints. Each lies on
  // one tint: index.css takes the inner one away where two would meet.
  ...[
    "the editor's active line",
    'editorial inline code',
    'an editorial quote',
    'a quote in an editorial quote',
    'inline code in an editorial quote',
    'an editorial header cell',
    'inline code in an editorial header cell',
    'a header cell in an editorial quote',
  ].flatMap((place) =>
    SURFACES.map(
      (under): ContrastPair => ({
        group: 'onAccentSoft',
        name: `--tm-fg in ${place} over ${under}`,
        text: (read) => read('--tm-fg'),
        ground: (read) => flatten(read('--tm-accent-soft'), read(under)),
      }),
    ),
  ),
  ...SURFACES.flatMap((under): ContrastPair[] => [
    {
      group: 'markdownGround',
      name: `tinted inline code on its ground over ${under}`,
      text: (read) => mix(read('--tm-md-code'), read('--tm-fg'), MARKDOWN_TINT),
      ground: (read) =>
        mix(read('--tm-md-code'), read(under), MARKDOWN_CODE_GROUND),
    },
    {
      group: 'markdownGround',
      name: `tinted inline code in a quote over ${under}`,
      text: (read) => mix(read('--tm-md-code'), read('--tm-fg'), MARKDOWN_TINT),
      ground: (read) =>
        mix(
          read('--tm-md-code'),
          mix(read('--tm-md-subheading'), read(under), MARKDOWN_QUOTE_GROUND),
          MARKDOWN_CODE_GROUND,
        ),
    },
    {
      group: 'markdownGround',
      name: `--tm-fg-muted on a tinted quote over ${under}`,
      text: (read) => read('--tm-fg-muted'),
      ground: (read) =>
        mix(read('--tm-md-subheading'), read(under), MARKDOWN_QUOTE_GROUND),
    },
  ]),
  ...plain('diff', ['--tm-fg', '--tm-fg-muted'], DIFFS),
  ...AVATARS.map(
    (avatar): ContrastPair => ({
      group: 'avatar',
      name: `white on ${avatar}`,
      text: () => '#ffffff',
      ground: (read) => read(avatar),
    }),
  ),
]

// Pairs only the themes are held to: the UI styles miss some of them
export function themePairs(mode: 'light' | 'dark'): readonly ContrastPair[] {
  return [
    ...plain('status', STATUSES, SURFACES),
    ...STATUSES.flatMap((status) =>
      SURFACES.map(
        (under): ContrastPair => ({
          group: 'statusTint',
          name: `${status} on its own tint over ${under}`,
          text: (read) => read(status),
          ground: (read) => mix(read(status), read(under), STATUS_TINT),
        }),
      ),
    ),
    // text-white dark:text-bg on bg-danger
    {
      group: 'dangerFill',
      name: 'text on --tm-danger',
      text: (read) => (mode === 'dark' ? read('--tm-bg') : '#ffffff'),
      ground: (read) => read('--tm-danger'),
    },
    ...plain(
      'bubble',
      ['--tm-fg', '--tm-chat-bubble-muted', '--tm-tint-link'],
      ['--tm-chat-bubble'],
    ),
    ...SURFACES.flatMap((under): ContrastPair[] => [
      {
        group: 'quoteLink',
        name: `--tm-tint-link in an editorial quote or header cell over ${under}`,
        text: (read) => read('--tm-tint-link'),
        ground: (read) => flatten(read('--tm-accent-soft'), read(under)),
      },
      {
        group: 'markdownGround',
        name: `--tm-tint-link in a tinted quote over ${under}`,
        text: (read) => read('--tm-tint-link'),
        ground: (read) =>
          mix(read('--tm-md-subheading'), read(under), MARKDOWN_QUOTE_GROUND),
      },
    ]),
  ]
}
