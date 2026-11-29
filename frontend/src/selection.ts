// Multi-select of a list (多选), the same everywhere: nodes, policy groups,
// DNS overrides. A click ticks an item, Shift+click the items between it and
// the last one ticked, Ctrl+A all those listed; Esc leaves. The page shows
// SelectionBar.vue above its list while picking.
//
//   const sel = useSelection(() => list.value)
//   sel.start() / sel.stop() / sel.toggle(item, index, event) / sel.toggleAll()
//   sel.active, sel.ids (in list order), sel.all, sel.has(id)

import { computed, onMounted, onUnmounted, ref, watch, type Ref } from 'vue'

type Id = number | string

/** whole: the list before any search (by default items), to leave when it is empty. */
export function useSelection<T extends { id: Id }>(items: () => T[], whole: () => unknown[] = items) {
  type K = T['id']
  const picked = ref<Set<K> | null>(null) as Ref<Set<K> | null>
  let anchor = -1

  const active = computed(() => picked.value !== null)
  const ids = computed<K[]>(() => items().filter((x) => picked.value?.has(x.id)).map((x) => x.id))
  const all = computed(() => items().length > 0 && ids.value.length === items().length)

  function start() {
    picked.value = new Set()
    anchor = -1
  }
  function stop() {
    picked.value = null
  }
  const has = (id: K) => !!picked.value?.has(id)

  function toggle(item: T, index: number, e?: MouseEvent) {
    const next = new Set<K>(picked.value)
    if (e?.shiftKey && anchor >= 0) {
      for (const x of items().slice(Math.min(anchor, index), Math.max(anchor, index) + 1)) next.add(x.id)
    } else {
      if (next.has(item.id)) next.delete(item.id)
      else next.add(item.id)
      anchor = index
    }
    picked.value = next
  }
  function toggleAll() {
    picked.value = new Set(all.value ? [] : items().map((x) => x.id))
  }
  /** Adds an item (a right click on one not ticked yet: the menu is about the ticked ones). */
  function add(id: K) {
    if (picked.value && !picked.value.has(id)) picked.value = new Set([...picked.value, id])
  }
  /** After the ticked items were acted on (deleted): nothing ticked, still picking. */
  function clear() {
    if (picked.value) picked.value = new Set()
  }

  // nothing left to pick (all of them deleted, not just searched away): leave, so the bar goes too
  watch(() => whole().length, (n) => n === 0 && stop())

  function onKey(e: KeyboardEvent) {
    if (!picked.value) return
    const typing = e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement
    if (e.key === 'Escape') stop()
    else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a' && !typing) {
      e.preventDefault()
      picked.value = new Set(items().map((x) => x.id))
    }
  }
  onMounted(() => window.addEventListener('keydown', onKey))
  onUnmounted(() => window.removeEventListener('keydown', onKey))

  return { picked, active, ids, all, start, stop, has, toggle, toggleAll, add, clear }
}
