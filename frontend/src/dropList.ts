// NextBox's own drop-down list, for TargetSelect and DropSelect. The system's
// select lets WebView2 place its popup itself (often upwards); this list
// always opens below its box. The page is scrolled for room first; what is
// still missing makes the list shorter (it scrolls inside). The list is
// teleported to the page's top layer (class "drop-list" in style.css), so no
// card cuts it off. It closes on a click elsewhere, on resize, and when what
// holds the box scrolls (the list would float away).
import { onBeforeUnmount, ref, type Ref } from 'vue'
import { roomBelow } from './util'

export function useDropList(box: Ref<HTMLElement | undefined>, listEl: Ref<HTMLElement | undefined>, listH = 320, minWidth = 0) {
  const open = ref(false)
  const at = ref({ left: 0, top: 0, width: 0, height: listH })

  function place() {
    const el = box.value
    if (!el) return
    const r = el.getBoundingClientRect()
    const width = Math.max(r.width, minWidth)
    const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8))
    const top = r.bottom + 4
    at.value = { left, top, width, height: Math.max(120, Math.min(listH, window.innerHeight - top - 10)) }
  }
  async function show() {
    if (box.value) roomBelow(box.value, listH + 8)
    // the scroll made for room lands first: the page scrolling later closes the list
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
    place()
    open.value = true
    document.addEventListener('mousedown', onDoc, true)
    document.addEventListener('scroll', onScroll, true)
    window.addEventListener('resize', close)
  }
  function close() {
    open.value = false
    document.removeEventListener('mousedown', onDoc, true)
    document.removeEventListener('scroll', onScroll, true)
    window.removeEventListener('resize', close)
  }
  function onDoc(e: MouseEvent) {
    const n = e.target as Node
    if (box.value?.contains(n) || listEl.value?.contains(n)) return
    close()
  }
  // only what holds the box matters (other lists, like the settings
  // navigation following the page, scroll by themselves)
  function onScroll(e: Event) {
    const t = e.target
    if (t === document || (t instanceof Node && box.value && t.contains(box.value))) close()
  }
  onBeforeUnmount(close)
  return { open, at, show, close }
}

/** The keys a drop-down box answers: opens on Enter, space or ↓; in the list
 * ↑↓ move, Enter or space choose, Esc closes. Returns the new active row. */
export function dropKey(e: KeyboardEvent, open: boolean, active: number, rows: number, show: () => void, close: () => void, choose: (i: number) => void): number {
  if (!open) {
    if (['Enter', ' ', 'ArrowDown'].includes(e.key)) {
      e.preventDefault()
      show()
    }
    return active
  }
  if (e.key === 'Escape') close()
  else if (e.key === 'ArrowDown') active = (active + 1) % rows
  else if (e.key === 'ArrowUp') active = (active - 1 + rows) % rows
  else if (e.key === 'Enter' || e.key === ' ') {
    if (active >= 0) choose(active)
  } else return active
  e.preventDefault()
  return active
}
