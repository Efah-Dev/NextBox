<script setup lang="ts">
// A sort button for one measure (延迟, 速度) beside a list: the measure's icon
// and the direction (see sorting.ts), lit while it is the active sort.
import { computed } from 'vue'
import Icon from './Icon.vue'
import { dirLabel, sortIcon } from '../sorting'
import type { SortDir } from '../api'

const props = defineProps<{ icon: string; label: string; dir: SortDir }>()
defineEmits<{ click: [] }>()
const title = computed(() => props.label + ' · ' + dirLabel(props.dir))
</script>

<template>
  <button class="btn small sort-chip" :class="{ on: dir !== '' }" :title="title" :aria-label="title" @click="$emit('click')">
    <Icon :name="icon" :size="12" />
    <Icon :name="sortIcon(dir)" :size="13" />
  </button>
</template>

<style scoped>
.sort-chip {
  gap: 2px;
  padding: 0 6px;
}
.sort-chip.on {
  background: var(--accent-soft);
  color: var(--accent);
}
</style>
