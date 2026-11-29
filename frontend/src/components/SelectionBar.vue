<script setup lang="ts">
// The bar above a list while picking several items (selection.ts): the tick
// box that ticks all or none, how many are ticked, the actions (slot) and
// leaving (Esc does too).
import { t } from '../i18n'
import Icon from './Icon.vue'
import TickBox from './TickBox.vue'

defineProps<{ count: number; all: boolean }>()
defineEmits<{ toggleAll: []; close: [] }>()
</script>

<template>
  <div class="sel-bar">
    <button class="all" :title="all ? t('取消全选') : t('全选')" @click="$emit('toggleAll')">
      <TickBox :on="all" :some="count > 0" />
    </button>
    <b class="count">{{ t('已选 {0} 个', count) }}</b>
    <span class="spacer" />
    <slot />
    <button class="btn ghost small icon" :title="t('退出多选（Esc）')" @click="$emit('close')"><Icon name="close" :size="14" /></button>
  </div>
</template>

<style scoped>
.sel-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 8px 6px 10px;
  margin-bottom: 10px;
  border-radius: var(--radius);
  background: var(--accent-soft);
  box-shadow: inset 0 0 0 1px var(--accent-line);
  animation: bar-in var(--t-slow) var(--ease-decel) both;
}
@keyframes bar-in {
  from {
    opacity: 0;
    transform: translateY(-6px);
  }
}
.all {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  cursor: default;
}
.all:hover {
  background: var(--hover);
}
.count {
  color: color-mix(in srgb, var(--accent) 80%, var(--text));
  white-space: nowrap;
}
</style>
