<script setup lang="ts">
// A small test button (测延迟, 测下载): its icon and label, and while its test
// runs a turning icon, 停止 and the progress. Icon, words and numbers sit on
// one centre line, and the progress has a fixed width so the button does not
// change size as the numbers go up.
import { t } from '../i18n'
import Icon from './Icon.vue'

defineProps<{ icon: string; label: string; busy?: boolean; done?: number; total?: number; disabled?: boolean; title?: string }>()
defineEmits<{ click: [] }>()
</script>

<template>
  <button class="btn small test-btn" :class="{ busy }" :disabled="disabled" :title="title" @click="$emit('click')">
    <Icon :name="busy ? 'refresh' : icon" :size="13" :class="{ spin: busy }" />
    <span>{{ busy ? t('停止') : label }}</span>
    <span v-if="busy && total" class="test-count" :style="{ minWidth: String(total).length * 2 + 1 + 'ch' }">{{ done ?? 0 }}/{{ total }}</span>
  </button>
</template>

<style scoped>
.test-btn {
  line-height: 1;
}
.test-btn > * {
  flex-shrink: 0;
}
.test-btn.busy {
  color: var(--accent);
}
/* digits in the text face, tabular: the same height and centre line as the label */
.test-count {
  font-variant-numeric: tabular-nums;
  text-align: left;
}
</style>
