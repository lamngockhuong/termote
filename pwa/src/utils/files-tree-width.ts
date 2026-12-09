// Width of the files list beside an open file in Files, dragged from its
// right edge.
export const FILES_TREE_DEFAULT = 260
export const FILES_TREE_MIN = 200
// Widest width kept in the settings (server/pwa_settings_schema.json); the
// row narrows it further
export const FILES_TREE_SAVED_MAX = 1024
// Room the file viewer always keeps next to the list
export const FILES_VIEWER_MIN = 320
// One arrow key press on the resize handle
export const FILES_TREE_STEP = 16
// Narrowest Files area that shows the list as a column; a narrower one opens
// it over the viewer instead
export const FILES_TREE_COLUMN_MIN = 640

// Widest the list can be in a row this wide (null: not measured yet).
// A row too narrow for both minimums keeps the list's.
export function maxTreeWidth(rowWidth: number | null): number {
  if (rowWidth === null) return Number.POSITIVE_INFINITY
  return Math.max(FILES_TREE_MIN, rowWidth - FILES_VIEWER_MIN)
}

// The width shown for a saved one: within the limits of the row. A saved
// value that is not a number (an edited config) is the default.
export function clampTreeWidth(
  width: unknown,
  rowWidth: number | null,
): number {
  const w =
    typeof width === 'number' && Number.isFinite(width)
      ? Math.round(width)
      : FILES_TREE_DEFAULT
  return Math.min(Math.max(w, FILES_TREE_MIN), maxTreeWidth(rowWidth))
}

// A saved width, a whole number within the limits kept in the settings;
// anything else the default
export function resolveFilesTreeWidth(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value))
    return FILES_TREE_DEFAULT
  return Math.min(
    Math.max(Math.round(value), FILES_TREE_MIN),
    FILES_TREE_SAVED_MAX,
  )
}
