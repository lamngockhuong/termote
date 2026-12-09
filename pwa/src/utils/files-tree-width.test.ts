import { describe, expect, it } from 'vitest'
import {
  clampTreeWidth,
  FILES_TREE_DEFAULT,
  FILES_TREE_MIN,
  FILES_TREE_SAVED_MAX,
  FILES_VIEWER_MIN,
  maxTreeWidth,
  resolveFilesTreeWidth,
} from './files-tree-width'

describe('files tree width', () => {
  it('has no maximum before the row is measured', () => {
    expect(maxTreeWidth(null)).toBe(Number.POSITIVE_INFINITY)
    expect(clampTreeWidth(900, null)).toBe(900)
  })

  it('leaves the viewer its minimum', () => {
    expect(maxTreeWidth(800)).toBe(800 - FILES_VIEWER_MIN)
    expect(clampTreeWidth(700, 800)).toBe(800 - FILES_VIEWER_MIN)
    expect(clampTreeWidth(300, 800)).toBe(300)
  })

  it('keeps the list minimum, also in a row too narrow for both', () => {
    expect(clampTreeWidth(50, 800)).toBe(FILES_TREE_MIN)
    expect(maxTreeWidth(400)).toBe(FILES_TREE_MIN)
    expect(clampTreeWidth(260, 400)).toBe(FILES_TREE_MIN)
  })

  it('reads a saved value that is not a number as the default', () => {
    expect(clampTreeWidth(undefined, null)).toBe(FILES_TREE_DEFAULT)
    expect(clampTreeWidth('wide', null)).toBe(FILES_TREE_DEFAULT)
    expect(clampTreeWidth(Number.NaN, null)).toBe(FILES_TREE_DEFAULT)
    expect(clampTreeWidth(250.6, null)).toBe(251)
  })

  it('resolves a saved width within the limits kept in the settings', () => {
    expect(resolveFilesTreeWidth(300)).toBe(300)
    expect(resolveFilesTreeWidth(10)).toBe(FILES_TREE_MIN)
    expect(resolveFilesTreeWidth(99999)).toBe(FILES_TREE_SAVED_MAX)
    expect(resolveFilesTreeWidth(300.4)).toBe(300)
    expect(resolveFilesTreeWidth('300')).toBe(FILES_TREE_DEFAULT)
    expect(resolveFilesTreeWidth(Number.POSITIVE_INFINITY)).toBe(
      FILES_TREE_DEFAULT,
    )
  })
})
