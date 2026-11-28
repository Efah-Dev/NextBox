<script setup lang="ts">
// The sort control of a column: its three states as an icon (see sorting.ts).
// Hidden until the pointer is over an element with the class "sort-reveal"
// around it, except while it is the active sort.
import { computed } from 'vue'
import Icon from './Icon.vue'
import { dirLabel, sortIcon } from '../sorting'
import type { SortDir } from '../api'

const props = defineProps<{ dir: SortDir; label: string }>()
defineEmits<{ click: [] }>()
const title = computed(() => props.label + ' · ' + dirLabel(props.dir))
</script>

<template>
  <button class="sort-btn" :class="{ on: dir !== '' }" :title="title" :aria-label="title" @click.stop="$emit('click')">
    <Icon :name="sortIcon(dir)" :size="13" />
  </button>
</template>

<style scoped>
.sort-btn {
  display: inline-grid;
  place-items: center;
  width: 20px;
  height: 20px;
  margin-left: 2px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-3);
  cursor: pointer;
  opacity: 0;
  transition:
    opacity var(--dur, 0.18s) ease,
    background 0.15s,
    color 0.15s;
}
.sort-reveal:hover .sort-btn,
.sort-btn:focus-visible {
  opacity: 1;
}
.sort-btn:hover {
  background: var(--accent-soft);
  color: var(--accent);
}
.sort-btn.on {
  opacity: 1;
  background: var(--accent-soft);
  color: var(--accent);
}
@media (prefers-reduced-motion: reduce) {
  .sort-btn {
    transition: none;
  }
}
</style>
