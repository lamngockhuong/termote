import { useEffect, useState } from 'react'

// The least visible height the app shrinks into with the keyboard up: one
// touch-sized row. Less than that (or Safari's negative height with a
// keyboard taller than the page) cannot hold the field being typed in.
const MIN_VISIBLE_HEIGHT = 44
// How much shorter than the page the visible part is with a keyboard up:
// less is a toolbar or a rounding, not a keyboard
const KEYBOARD_MIN = 150

export function useKeyboardVisible() {
  const [isVisible, setIsVisible] = useState(false)
  const [keyboardHeight, setKeyboardHeight] = useState(0)
  // Height of the part of the page the keyboard leaves visible
  const [viewportHeight, setViewportHeight] = useState(0)
  // How far iOS has panned the visible part down the page: focusing a field
  // with the keyboard up moves what is visible, not the page
  const [viewportOffsetTop, setViewportOffsetTop] = useState(0)

  useEffect(() => {
    const viewport = window.visualViewport
    if (!viewport) return

    // The tallest the page has been at this width: its height without a
    // keyboard. Safari keeps innerHeight there with the keyboard up, but
    // Chrome on iOS shrinks it with the visible part (to the same height
    // once the page is as tall as 100lvh), so innerHeight alone never told
    // it open there. Another width (the phone turned) starts again. Only a
    // touch screen has an on-screen keyboard: with a mouse, a window made
    // shorter is no keyboard, so innerHeight alone says it there.
    let tallest = { width: window.innerWidth, height: window.innerHeight }
    const fullHeight = () => {
      if (!window.matchMedia('(pointer: coarse)').matches) {
        return window.innerHeight
      }
      if (window.innerWidth !== tallest.width) {
        tallest = { width: window.innerWidth, height: 0 }
      }
      // Safari's toolbars shown again (folded on turning the phone) make
      // the page a little shorter with no keyboard: the visible part is the
      // whole page, short of the tallest by less than a keyboard. That is
      // the page's height now, or the toolbars' height would count as
      // keyboard. Chrome's keyboard shrinks both too, but by far more.
      const page = Math.round(window.innerHeight)
      const settled =
        page === Math.round(viewport.height) &&
        tallest.height - page <= KEYBOARD_MIN
      tallest.height = settled
        ? page
        : Math.max(tallest.height, window.innerHeight, viewport.height)
      return tallest.height
    }

    const handleResize = () => {
      // Open while the visible part is well short of the page's full height
      const full = fullHeight()
      const heightDiff = full - viewport.height
      const isKeyboardOpen = heightDiff > KEYBOARD_MIN
      // A keyboard taller than the page (Safari on a phone in landscape)
      // leaves nothing to fit the app into: the visible height comes as 0
      // or less, which no frame can take. The app then keeps its own
      // height, unmoved, and Safari scrolls the field into sight itself;
      // keyboardHeight 0 tells the app not to shrink to the visible part.
      const fits = viewport.height >= MIN_VISIBLE_HEIGHT
      setIsVisible(isKeyboardOpen)
      setKeyboardHeight(isKeyboardOpen && fits ? heightDiff : 0)
      setViewportHeight(fits ? viewport.height : window.innerHeight)
      setViewportOffsetTop(isKeyboardOpen && fits ? viewport.offsetTop : 0)
    }

    viewport.addEventListener('resize', handleResize)
    viewport.addEventListener('scroll', handleResize)

    return () => {
      viewport.removeEventListener('resize', handleResize)
      viewport.removeEventListener('scroll', handleResize)
    }
  }, [])

  return { isVisible, keyboardHeight, viewportHeight, viewportOffsetTop }
}
