// A list whose leaving rows are taken out of the flow at once (nb-list-out-abs,
// such as the route steps being hidden): the list itself would shrink in one
// go, so whatever is below it jumped up, and near the bottom of a scrolled
// page so did everything above (the scroll position is cut back). Instead its
// height eases from the old one to the new one, as the rows close up.
//
//   useCloseUp(pathEl, () => pathItems.value.length)
//
// Windows' "Animation effects" switch off (prefers-reduced-motion): nothing.

import { watch, type Ref, type WatchSource } from 'vue'

const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')

// --t-slow and --ease-out of motion.css: the time the rows take to move up
const MS = 300
const EASE = 'cubic-bezier(0.2, 0.8, 0.3, 1)'

export function useCloseUp(el: Ref<HTMLElement | undefined>, source: WatchSource<unknown>) {
  let before = 0
  // before the DOM changes: the height it has now, held while the rows change
  // (laid out shorter even once, the page's scroll position would be cut back)
  watch(
    source,
    () => {
      const e = el.value
      if (!e || reduce.matches) return
      before = e.offsetHeight
      e.style.minHeight = before + 'px'
    },
    { flush: 'pre' },
  )
  watch(
    source,
    () => {
      const e = el.value
      if (!e || !e.style.minHeight) return
      const after = naturalHeight(e)
      e.style.minHeight = ''
      if (after < before - 1) e.animate([{ height: before + 'px' }, { height: after + 'px' }], { duration: MS, easing: EASE })
    },
    { flush: 'post' },
  )
}

// the height the rows in the flow make, read without the held height giving way
function naturalHeight(e: HTMLElement) {
  let bottom = 0
  for (const c of e.children) {
    if (!(c instanceof HTMLElement) || getComputedStyle(c).position === 'absolute') continue
    bottom = Math.max(bottom, c.offsetTop + c.offsetHeight + parseFloat(getComputedStyle(c).marginBottom))
  }
  return bottom + parseFloat(getComputedStyle(e).paddingBottom)
}
