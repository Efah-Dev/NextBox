<script setup lang="ts">
// A service's icon: its brand mark in white on the brand colour, or the
// first letter of its name on the theme's soft colour (serviceIcons.ts).
import { computed } from 'vue'
import { serviceIcons } from '../serviceIcons'

const props = withDefaults(defineProps<{ id: string; label: string; size?: number }>(), { size: 18 })
const icon = computed(() => serviceIcons[props.id])
// a very light brand colour gets a dark mark
const dark = computed(() => {
  const h = icon.value?.hex
  if (!h) return false
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.6
})
</script>

<template>
  <span class="svc-ic" :class="{ letter: !icon }" :style="{ width: size + 'px', height: size + 'px', background: icon ? '#' + icon.hex : undefined, borderRadius: size * 0.28 + 'px' }">
    <svg v-if="icon" viewBox="0 0 24 24" :width="size * 0.6" :height="size * 0.6" :fill="dark ? '#1d2433' : '#fff'"><path :d="icon.d" /></svg>
    <b v-else :style="{ fontSize: size * 0.5 + 'px' }">{{ label.trim().slice(0, 1).toUpperCase() }}</b>
  </span>
</template>

<style scoped>
.svc-ic {
  flex-shrink: 0;
  display: inline-grid;
  place-items: center;
}
.svc-ic.letter {
  background: var(--accent-soft);
  color: var(--accent);
}
.svc-ic b {
  font-weight: 900;
  line-height: 1;
}
</style>
