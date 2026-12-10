// How wide the Chat view's column reads on a wide screen: the transcript,
// the messages waiting to go, the questions under it and the composer share
// one max-width, centered, so their edges line up. full keeps the whole
// width of the view. A view narrower than the chosen width is unchanged.
export const CHAT_WIDTHS = ['narrow', 'default', 'wide', 'full'] as const

export type ChatWidth = (typeof CHAT_WIDTHS)[number]

export const DEFAULT_CHAT_WIDTH: ChatWidth = 'wide'

// The column's max-width, in px, of every width but full (also the E2E's)
export const CHAT_WIDTH_PX: Record<Exclude<ChatWidth, 'full'>, number> = {
  narrow: 640,
  default: 768,
  wide: 960,
}

// Literal class names, for Tailwind to find in this file
const COLUMN: Record<ChatWidth, string> = {
  narrow: 'mx-auto w-full max-w-[640px]',
  default: 'mx-auto w-full max-w-[768px]',
  wide: 'mx-auto w-full max-w-[960px]',
  full: '',
}

// A stored value from an older or edited config may be anything.
export function resolveChatWidth(value: unknown): ChatWidth {
  return CHAT_WIDTHS.includes(value as ChatWidth)
    ? (value as ChatWidth)
    : DEFAULT_CHAT_WIDTH
}

// The classes of an element that holds the column's content
export function chatColumnClass(width: ChatWidth): string {
  return COLUMN[resolveChatWidth(width)]
}
