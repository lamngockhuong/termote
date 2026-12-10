import { act, fireEvent, render, screen } from '@testing-library/react'
import { createRef } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import {
  ChatTurnRail,
  entryElement,
  RAIL_GUTTER_PX,
  type RailTurn,
  railCurrent,
  railSlots,
  railStep,
  railTurns,
  slotTurn,
  turnSlot,
} from './chat-turn-rail'

const user = (id: string, text: string): TranscriptEntry => ({
  id,
  role: 'user',
  parts: [{ kind: 'text', text }],
})

describe('railTurns', () => {
  it("takes the reader's own messages, with the start of their text", () => {
    const long = 'x'.repeat(200)
    const turns = railTurns([
      user('a', '  fix\n\nthe   bug '),
      { id: 'b', role: 'assistant', parts: [{ kind: 'text', text: 'ok' }] },
      // A tool result the agent reads as the user's: not the reader's own
      { id: 'c', role: 'user', parts: [{ kind: 'tool', result: 'r' }] },
      { id: 'd', role: 'user', parts: [{ kind: 'image', image: 'i' }] },
      user('e', long),
    ])
    expect(turns.map((t) => [t.id, t.index])).toEqual([
      ['a', 0],
      ['d', 3],
      ['e', 4],
    ])
    expect(turns[0].preview).toBe('fix the bug')
    expect(turns[1].preview).toBe('')
    expect(turns[2].preview).toHaveLength(120)
    expect(turns[2].preview.endsWith('…')).toBe(true)
  })
})

describe('rail slots', () => {
  it('gives every message a tick while they fit, else spreads them', () => {
    expect(railSlots(10, 0)).toBe(10)
    expect(railSlots(10, 400)).toBe(10)
    expect(railSlots(100, 40)).toBe(11)
    // All fit: a tick is its message
    expect(slotTurn(3, 10, 10)).toBe(3)
    expect(turnSlot(3, 10, 10)).toBe(3)
    // Shared: the last tick the newest message, the others spread
    expect(slotTurn(10, 11, 100)).toBe(99)
    expect(slotTurn(5, 11, 100)).toBe(45)
    expect(turnSlot(99, 11, 100)).toBe(10)
    expect(turnSlot(0, 11, 100)).toBe(0)
  })

  it('moves along the ticks with the arrows, Home and End', () => {
    expect(railStep(0, 5, 'ArrowUp')).toBe(0)
    expect(railStep(2, 5, 'ArrowUp')).toBe(1)
    expect(railStep(4, 5, 'ArrowDown')).toBe(4)
    expect(railStep(2, 5, 'Home')).toBe(0)
    expect(railStep(2, 5, 'End')).toBe(4)
    expect(railStep(2, 5, 'Enter')).toBeNull()
  })

  it('reads the last message above the middle, one not drawn counting as above', () => {
    expect(railCurrent([null, 50, 400], 200)).toBe(1)
    expect(railCurrent([null, 300], 200)).toBe(0)
    expect(railCurrent([300, 400], 200)).toBeNull()
  })

  it('finds a drawn message by its id as it is', () => {
    const list = document.createElement('div')
    list.innerHTML =
      '<div data-entry-id="a&quot;]"></div><div data-entry-id="b"></div>'
    expect(entryElement(list, 'a"]')).toBe(list.firstElementChild)
    expect(entryElement(list, 'z')).toBeNull()
  })
})

// A list 600 high with its column `gutter` px in, each message's top given
function setup(
  n: number,
  {
    gutter = 40,
    tops = [] as number[],
    height = 600,
    column: withColumn = true,
  } = {},
) {
  const turns: RailTurn[] = Array.from({ length: n }, (_, i) => ({
    id: `u${i}`,
    index: i * 2,
    preview: i === 1 ? '' : `ask ${i}`,
  }))
  const list = document.createElement('section')
  const column = document.createElement('div')
  column.setAttribute('data-chat-column', '')
  tops.forEach((top, i) => {
    const el = document.createElement('div')
    el.dataset.entryId = `u${i}`
    el.getBoundingClientRect = () => ({ top }) as DOMRect
    column.append(el)
  })
  if (withColumn) list.append(column)
  document.body.append(list)
  Object.defineProperty(list, 'clientHeight', { value: height })
  list.getBoundingClientRect = () => ({ top: 0, left: 0 }) as DOMRect
  column.getBoundingClientRect = () => ({ left: gutter }) as DOMRect
  list.scrollBy = vi.fn()
  const ref = createRef<HTMLElement>()
  ;(ref as { current: HTMLElement }).current = list
  const onJump = vi.fn()
  const view = render(
    <ChatTurnRail turns={turns} listRef={ref} onJump={onJump} />,
  )
  return { turns, list, onJump, view }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('ChatTurnRail', () => {
  it('a tick per message; pressing one jumps to it', () => {
    const { turns, onJump } = setup(5)
    const ticks = screen.getAllByRole('button')
    expect(ticks).toHaveLength(5)
    expect(
      screen.getByRole('navigation', { name: 'Your messages' }),
    ).toBeInTheDocument()
    expect(ticks[0]).toHaveAccessibleName('Go to message 1: ask 0')
    expect(ticks[1]).toHaveAccessibleName('Go to message 2')
    fireEvent.click(ticks[3])
    expect(onJump).toHaveBeenCalledWith(turns[3])
  })

  it('marks the message being read and lets Tab reach it', () => {
    setup(4, { tops: [-500, -100, 350, 700] })
    const ticks = screen.getAllByRole('button')
    expect(ticks[1]).toHaveAttribute('aria-current', 'true')
    expect(ticks[0]).not.toHaveAttribute('aria-current')
    expect(ticks[1]).toHaveAttribute('tabindex', '0')
    expect(ticks[0]).toHaveAttribute('tabindex', '-1')
  })

  it('follows the list as it scrolls', () => {
    const frames: FrameRequestCallback[] = []
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
      frames.push(cb)
      return frames.length
    })
    vi.stubGlobal('cancelAnimationFrame', vi.fn())
    const tops = [-500, -100, 250, 700]
    const { list, view } = setup(4, { tops })
    const entries = list.querySelectorAll<HTMLElement>('[data-entry-id]')
    entries[3].getBoundingClientRect = () => ({ top: 100 }) as DOMRect
    fireEvent.scroll(list)
    fireEvent.scroll(list) // one measure per frame
    expect(frames).toHaveLength(1)
    act(() => frames[0](0))
    expect(screen.getAllByRole('button')[3]).toHaveAttribute(
      'aria-current',
      'true',
    )
    fireEvent.scroll(list)
    view.unmount()
    expect(cancelAnimationFrame).toHaveBeenCalled()
    vi.unstubAllGlobals()
  })

  it('shows the start of a message pointed at or focused, not touched', () => {
    setup(4)
    const ticks = screen.getAllByRole('button')
    fireEvent.pointerEnter(ticks[2], { pointerType: 'mouse' })
    expect(screen.getByText('Message 3')).toBeInTheDocument()
    expect(screen.getByText('ask 2')).toBeInTheDocument()
    fireEvent.pointerLeave(screen.getByRole('navigation'))
    expect(screen.queryByText('Message 3')).toBeNull()
    fireEvent.pointerEnter(ticks[2], { pointerType: 'touch' })
    expect(screen.queryByText('Message 3')).toBeNull()
    // Focus a click left: no preview once the pointer goes
    fireEvent.focus(ticks[1])
    expect(screen.queryByText('Message 2')).toBeNull()
    // Focus from the keyboard; a message of images only: its number alone
    vi.spyOn(ticks[1], 'matches').mockReturnValue(true)
    fireEvent.focus(ticks[1])
    expect(screen.getByText('Message 2')).toBeInTheDocument()
    expect(screen.queryByText('ask 1')).toBeNull()
  })

  it('moves focus with the keys and forgets it on leaving', () => {
    setup(5)
    const nav = screen.getByRole('navigation')
    const ticks = screen.getAllByRole('button')
    // Nothing read yet: Tab reaches the newest
    expect(ticks[4]).toHaveAttribute('tabindex', '0')
    fireEvent.keyDown(nav, { key: 'Home' })
    expect(ticks[0]).toHaveFocus()
    fireEvent.keyDown(nav, { key: 'ArrowDown' })
    expect(ticks[1]).toHaveFocus()
    expect(screen.getByText('Message 2')).toBeInTheDocument()
    fireEvent.keyDown(nav, { key: 'x' })
    expect(ticks[1]).toHaveFocus()
    // Focus moving between ticks keeps it; leaving the rail drops it
    fireEvent.blur(nav, { relatedTarget: ticks[2] })
    expect(screen.getByText('Message 2')).toBeInTheDocument()
    fireEvent.blur(nav, { relatedTarget: document.body })
    expect(screen.queryByText('Message 2')).toBeNull()
  })

  it('scrolls the conversation when the wheel turns over it', () => {
    const { list } = setup(4)
    fireEvent.wheel(screen.getByRole('navigation'), { deltaY: 120 })
    expect(list.scrollBy).toHaveBeenCalledWith({ top: 120 })
  })

  it('shares ticks when the messages outnumber the room', () => {
    // 200 messages on a 600 high list: 440 px of rail, a tick every 4 px
    setup(200)
    expect(screen.getAllByRole('button')).toHaveLength(111)
    expect(screen.getAllByRole('button').at(-1)).toHaveAccessibleName(
      'Go to message 200: ask 199',
    )
  })

  it('stays away when the column leaves it no room, over its text', () => {
    setup(5, { gutter: RAIL_GUTTER_PX - 1 })
    expect(screen.queryByRole('navigation')).toBeNull()
  })

  it('with every message below the middle, Tab reaches the newest', () => {
    setup(4, { tops: [400, 500, 600, 700] })
    const ticks = screen.getAllByRole('button')
    expect(ticks.some((b) => b.hasAttribute('aria-current'))).toBe(false)
    expect(ticks[3]).toHaveAttribute('tabindex', '0')
  })

  it('without a column, stays away', () => {
    setup(5, { column: false })
    expect(screen.queryByRole('navigation')).toBeNull()
  })

  it('measures again when the list changes size', () => {
    let resized: (() => void) | undefined
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          resized = cb
        }
        observe() {}
        disconnect = disconnect
      },
    )
    const frames: FrameRequestCallback[] = []
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
      frames.push(cb)
      return frames.length
    })
    const { list, view } = setup(5, { gutter: 10 })
    expect(screen.queryByRole('navigation')).toBeNull()
    // The column narrows: room for the rail
    ;(list.firstElementChild as HTMLElement).getBoundingClientRect = () =>
      ({ left: 40 }) as DOMRect
    act(() => resized?.())
    act(() => frames[0](0))
    expect(screen.getByRole('navigation')).toBeInTheDocument()
    view.unmount()
    expect(disconnect).toHaveBeenCalled()
    vi.unstubAllGlobals()
  })

  it('stays away with few messages or a list too short', () => {
    setup(3)
    expect(screen.queryByRole('navigation')).toBeNull()
    document.body.innerHTML = ''
    setup(5, { height: 100 })
    expect(screen.queryByRole('navigation')).toBeNull()
    document.body.innerHTML = ''
    // Room for fewer than its least ticks
    setup(50, { height: 170 })
    expect(screen.queryByRole('navigation')).toBeNull()
  })

  it('without a list, measures nothing', () => {
    render(
      <ChatTurnRail
        turns={[{ id: 'a', index: 0, preview: '' }]}
        listRef={createRef()}
        onJump={vi.fn()}
      />,
    )
    expect(screen.queryByRole('navigation')).toBeNull()
  })
})
