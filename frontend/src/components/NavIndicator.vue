<script setup lang="ts">
// The highlight of the chosen item of a side list (settings sections, node
// groups): it slides to the newly chosen .nav-item instead of jumping. Put it
// inside the list's scrolling box, next to the rows; `at` is what is chosen.
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'

const props = defineProps<{ at: unknown }>()
const el = ref<HTMLElement>()
const box = ref({ x: 0, y: 0, w: 0, h: 0, show: false, still: true })

function place(still = false) {
  const host = el.value?.parentElement
  if (!host) return
  const item = host.querySelector<HTMLElement>('.nav-item.active')
  if (!item) {
    box.value = { ...box.value, show: false }
    return
  }
  const hr = host.getBoundingClientRect()
  const r = item.getBoundingClientRect()
  box.value = {
    x: r.left - hr.left + host.scrollLeft,
    y: r.top - hr.top + host.scrollTop,
    w: r.width,
    h: r.height,
    show: true,
    still: still || !box.value.show,
  }
}

watch(
  () => props.at,
  () => nextTick(() => place()),
)
// the list changed size (a new language, a group added): no slide
const observer = new ResizeObserver(() => place(true))
onMounted(() => {
  const host = el.value?.parentElement
  if (!host) return
  host.classList.add('has-ind')
  observer.observe(host)
  place(true)
})
onUnmounted(() => observer.disconnect())
</script>

<template>
  <span
    ref="el"
    class="nav-ind"
    :class="{ still: box.still, hidden: !box.show }"
    :style="{ width: box.w + 'px', height: box.h + 'px', transform: `translate(${box.x}px, ${box.y}px)` }"
    aria-hidden="true"
  />
</template>

<style>
/* global: the list's own .nav-item.active look is drawn by the indicator */
.has-ind {
  position: relative;
}
.has-ind .nav-item {
  z-index: 1;
}
.has-ind .nav-item.active {
  background: transparent;
}
.has-ind .nav-item.active::before {
  display: none;
}
.nav-ind {
  position: absolute;
  top: 0;
  left: 0;
  z-index: 0;
  border-radius: var(--radius-sm);
  background: var(--accent-soft);
  pointer-events: none;
  transition:
    transform var(--t-spring) var(--ease-bounce),
    height var(--t-spring) var(--ease-bounce),
    opacity var(--t-fast);
}
.nav-ind::before {
  content: '';
  position: absolute;
  left: 0;
  top: 10px;
  bottom: 10px;
  width: 3px;
  border-radius: 2px;
  background: var(--accent);
}
.nav-ind.still {
  transition: none;
}
.nav-ind.hidden {
  opacity: 0;
}
</style>
