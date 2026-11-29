// Layout changes that move things (list ↔ grid, a new order): each item is
// remembered where it is, the change is made, then it moves from its old
// place and size to the new one, so the eye can follow it. The item's
// contents fade back as it settles, rather than being seen stretched.
//
//   await flip(listEl, '.node', async () => { view.value = 'grid'; await nextTick() })
//
// Windows' "Animation effects" switch off (prefers-reduced-motion): the
// change is simply made.

const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')

// the morph timing of motion.css (--t-morph, --ease-decel with a hint of overshoot)
const MORPH_MS = 380
const MORPH_EASE = 'cubic-bezier(0.2, 0.9, 0.3, 1.02)'
const STAGGER_MS = 10
// items further apart than this (scrolled out of view) just appear
const MAX_ITEMS = 80

export async function flip(container: HTMLElement | undefined, selector: string, change: () => unknown | Promise<unknown>) {
  if (!container || reduce.matches) {
    await change()
    return
  }
  const view = container.getBoundingClientRect()
  const before = new Map<Element, DOMRect>()
  for (const el of container.querySelectorAll(selector)) {
    const r = el.getBoundingClientRect()
    if (r.bottom >= view.top && r.top <= view.bottom) before.set(el, r)
  }
  await change()
  let i = 0
  for (const el of container.querySelectorAll<HTMLElement>(selector)) {
    const a = before.get(el)
    if (!a || i >= MAX_ITEMS) continue
    const b = el.getBoundingClientRect()
    if (!b.width || !b.height) continue
    const dx = a.left - b.left
    const dy = a.top - b.top
    const sx = a.width / b.width
    const sy = a.height / b.height
    if (Math.abs(dx) < 1 && Math.abs(dy) < 1 && Math.abs(sx - 1) < 0.01 && Math.abs(sy - 1) < 0.01) continue
    const delay = Math.min(i, 24) * STAGGER_MS
    el.animate(
      [
        { transformOrigin: 'top left', transform: `translate(${dx}px, ${dy}px) scale(${sx}, ${sy})` },
        { transformOrigin: 'top left', transform: 'none' },
      ],
      { duration: MORPH_MS, delay, easing: MORPH_EASE, fill: 'backwards' },
    )
    for (const child of el.children) {
      // back to the child's own opacity: hidden things (buttons shown on
      // hover) stay hidden instead of flashing up during the move
      const own = Number(getComputedStyle(child).opacity)
      if (!own) continue
      child.animate([{ opacity: 0 }, { opacity: 0, offset: 0.35 }, { opacity: own }], { duration: MORPH_MS, delay, easing: 'ease-out', fill: 'backwards' })
    }
    i++
  }
}
