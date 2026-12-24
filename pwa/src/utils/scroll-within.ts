// Scrolls root, a scroll box, and the boxes inside it that target is in, a
// cut table cell too, until target is at the top or in the middle of root,
// and nothing around root. scrollIntoView also scrolls every overflow: hidden
// box around it once root cannot bring target there (it is near the end):
// the whole app went up, above a blank band.
export function scrollWithin(
  root: Element,
  target: Element | Range,
  block: 'start' | 'center',
) {
  // Not laid out (a hidden table column): nowhere to go
  if (!target.getClientRects().length) return
  const from =
    target instanceof Range ? target.startContainer : (target as Node)
  for (
    let box = from.parentElement;
    box && root.contains(box);
    box = box.parentElement
  ) {
    // Measured again: the boxes inside this one moved it
    const at = target.getBoundingClientRect()
    const view = box.getBoundingClientRect()
    const middle = at.height / 2 - view.height / 2
    const down = at.top - view.top + (block === 'center' ? middle : 0)
    // Sideways only as far as it takes to show it
    const left = at.left - view.left
    const right = at.right - view.right
    const across =
      left * right > 0
        ? Math.sign(left) * Math.min(Math.abs(left), Math.abs(right))
        : 0
    // A box that does not scroll stays as it is
    if (down) box.scrollTop += down
    if (across) box.scrollLeft += across
  }
}
