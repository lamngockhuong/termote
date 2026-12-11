// How the Chat view lays out a conversation: the agent's replies as cards,
// its tool runs as quiet rows between them and the reader's messages as
// tinted bubbles (cards); each step of the agent a titled message of its own,
// a reply cut into boxes where its subject changes (bubbles); or the timeline
// of dots down the left (classic, the default). Every layout keeps the column
// Settings → Appearance → Chat width sets (chat-width.ts); cards and bubbles
// are drawn by chat-cards.css, which reads data-chat-layout on the
// conversation.
export const CHAT_LAYOUTS = ['classic', 'cards', 'bubbles'] as const
export type ChatLayout = (typeof CHAT_LAYOUTS)[number]

export const DEFAULT_CHAT_LAYOUT: ChatLayout = 'classic'

// An edited or future config may hold a layout this version does not know.
export function resolveChatLayout(value: unknown): ChatLayout {
  return CHAT_LAYOUTS.find((l) => l === value) ?? DEFAULT_CHAT_LAYOUT
}
