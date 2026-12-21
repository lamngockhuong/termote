import { useEffect, useState } from 'react'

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
      tallest.height = Math.max(
        tallest.height,
        window.innerHeight,
        viewport.height,
      )
      return tallest.height
    }

    const handleResize = () => {
      // Open while the visible part is well short of the page's full height
      const heightDiff = fullHeight() - viewport.height
      const isKeyboardOpen = heightDiff > 150 // threshold to avoid false positives
      setIsVisible(isKeyboardOpen)
      setKeyboardHeight(isKeyboardOpen ? heightDiff : 0)
      setViewportHeight(viewport.height)
      setViewportOffsetTop(isKeyboardOpen ? viewport.offsetTop : 0)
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
