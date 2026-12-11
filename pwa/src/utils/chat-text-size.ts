// The size of the Chat view's text, in px (Settings → Appearance): the
// conversation only, its smaller parts (times, tool rows) as they are. 16 is
// the size it always had, the browser's.
export const CHAT_TEXT_SIZES = [12, 13, 14, 15, 16, 17, 18] as const
export type ChatTextSize = (typeof CHAT_TEXT_SIZES)[number]
export const DEFAULT_CHAT_TEXT_SIZE: ChatTextSize = 16

export function resolveChatTextSize(value: unknown): ChatTextSize {
  return CHAT_TEXT_SIZES.find((s) => s === value) ?? DEFAULT_CHAT_TEXT_SIZE
}
