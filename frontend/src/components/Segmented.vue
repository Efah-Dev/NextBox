<script setup lang="ts">
// A few choices side by side; a raised thumb slides to the chosen one (it
// springs, it does not jump). Options have a label, or an icon with a title
// (compact: icons only, as the node page's list / grid switch).
import { computed } from 'vue'
import Icon from './Icon.vue'

export interface SegOption {
  value: string
  label?: string
  icon?: string
  title?: string
}

const model = defineModel<string>({ required: true })
const props = defineProps<{ options: SegOption[] }>()

const index = computed(() => Math.max(0, props.options.findIndex((o) => o.value === model.value)))
const iconOnly = computed(() => props.options.every((o) => !o.label))
</script>

<template>
  <div class="seg" :class="{ 'icon-only': iconOnly }" role="radiogroup" :style="{ '--n': options.length, '--idx': index }">
    <span class="thumb" />
    <button
      v-for="o in options"
      :key="o.value"
      type="button"
      role="radio"
      class="seg-btn"
      :class="{ active: o.value === model }"
      :aria-checked="o.value === model"
      :title="o.title"
      @click="model = o.value"
    >
      <Icon v-if="o.icon" :name="o.icon" :size="15" />
      <template v-if="o.label">{{ o.label }}</template>
    </button>
  </div>
</template>

<style scoped>
.seg {
  position: relative;
  display: grid;
  /* equal columns that never grow past the control, even with long labels */
  grid-template-columns: repeat(var(--n), minmax(0, 1fr));
  background: var(--fill);
  box-shadow: inset 0 0 0 1px var(--stroke);
  border-radius: 9px;
  padding: 2px;
  flex-shrink: 0;
}
.thumb {
  position: absolute;
  top: 2px;
  bottom: 2px;
  left: 2px;
  width: calc((100% - 4px) / var(--n));
  transform: translateX(calc(var(--idx) * 100%));
  background: var(--thumb);
  border-radius: 7px;
  box-shadow:
    0 1px 2px rgba(17, 40, 80, 0.14),
    0 0 0 1px var(--stroke);
  transition: transform var(--t-spring) var(--ease-bounce);
}
.seg-btn {
  position: relative;
  height: 28px;
  min-width: 0;
  padding: 0 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  border: none;
  border-radius: 7px;
  background: transparent;
  font: inherit;
  color: var(--text-2);
  cursor: default;
  transition: color var(--t-base);
}
.seg-btn:hover:not(.active) {
  color: var(--text);
}
.seg-btn:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.seg-btn.active {
  color: var(--text);
  font-weight: 700;
}
.icon-only .seg-btn {
  width: 30px;
  padding: 0;
  color: var(--text-3);
}
.icon-only .seg-btn.active {
  color: var(--text);
}
</style>
