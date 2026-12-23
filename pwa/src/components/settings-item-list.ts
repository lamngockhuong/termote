// The rows of a settings group, and on a phone the list of groups: a hairline
// between items, a card in the native and neutral styles
export const ITEM_LIST =
  'divide-y divide-border border-y border-border ui-native:mx-4 ui-native:overflow-hidden ui-native:rounded-panel ui-native:border-0 ui-neutral:mx-4 ui-neutral:rounded-panel ui-neutral:border'

// The same list while a search hides rows: the hairline goes between the rows
// that show, since a hidden last row would leave the one above it with a line
// of its own
export const SEARCHED_LIST =
  'border-y border-border *:border-border [&>:not([hidden])~:not([hidden])]:border-t ui-native:mx-4 ui-native:overflow-hidden ui-native:rounded-panel ui-native:border-0 ui-neutral:mx-4 ui-neutral:rounded-panel ui-neutral:border'
