import { chatColumnClass } from '../chat-width'
import { useSettings } from './use-settings'

// The classes of the Chat view's centered column, as wide as Settings →
// Appearance → Chat width says: every part of the view that holds it (the
// transcript, the questions, the composer) shares them, so they line up.
export function useChatColumn(): string {
  return chatColumnClass(useSettings().settings.chatWidth)
}
