// Content that is replaced by other content of the same kind (a settings
// section, a group's nodes): the new content comes in from the side of the
// item chosen (dir 1: from below / the right, -1: from above / the left),
// so the eye follows the list. Windows' "Animation effects" off: nothing.

const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')

export function swapIn(el: Element | null | undefined, dir: number, axis: 'x' | 'y' = 'y') {
  if (!el || reduce.matches) return
  const d = (dir >= 0 ? 1 : -1) * (axis === 'y' ? 18 : 28)
  const from = axis === 'y' ? `translateY(${d}px)` : `translateX(${d}px)`
  el.animate([{ opacity: 0, transform: from }, { opacity: 1, transform: 'none' }], {
    duration: 300,
    easing: 'cubic-bezier(0.2, 0, 0, 1)', // --ease-decel, --t-slow
  })
}

/** The direction from the old position to the new one in a list of keys. */
export function direction<T>(keys: T[], from: T, to: T) {
  return keys.indexOf(to) >= keys.indexOf(from) ? 1 : -1
}
