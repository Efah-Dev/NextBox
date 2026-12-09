<script setup lang="ts">
// The download speed and latency of a node as two cells of a grid row (the
// node lists of dialogs): live while tested, 等待中 while queued, 无数据
// when never measured or cleared (quiet: left empty, for the small member
// chips of a policy group card).
import { computed } from 'vue'
import { t } from '../i18n'
import Icon from './Icon.vue'
import { latencyTest, speedTest } from '../state'
import { agoText, formatSpeed, latencyClass, latencyText } from '../util'

const props = defineProps<{ node: { id: number; latency: number; latencyError?: string }; quiet?: boolean }>()
const speed = computed(() => speedTest.results.get(props.node.id))
const speedTitle = computed(() => {
  const r = speed.value
  if (!r) return undefined
  return [r.error, r.at ? t('测于 {0}', agoText(r.at)) : ''].filter(Boolean).join(' · ') || undefined
})
</script>

<template>
  <span class="cells">
    <span v-if="speedTest.waiting.has(node.id)" class="spd faint">{{ t('等待中') }}</span>
    <span v-else-if="!speed" class="spd none">{{ quiet ? '' : t('无数据') }}</span>
    <span v-else class="spd" :class="{ bad: speed.error, live: speedTest.current === node.id }" :title="speedTitle">
      {{ speed.error ? t('失败') : formatSpeed(speed.speed) }}
    </span>
    <span v-if="latencyTest.running.has(node.id)" class="lat"><Icon name="refresh" :size="12" class="spin faint" /></span>
    <span v-else-if="latencyTest.waiting.has(node.id)" class="lat faint">{{ t('等待中') }}</span>
    <span v-else class="lat" :class="latencyClass(node.latency)" :title="node.latencyError">{{ latencyText(node.latency, node.latencyError) }}</span>
  </span>
</template>

<style scoped>
.cells {
  display: contents;
}
.spd,
.lat {
  text-align: right;
  font-family: var(--mono);
  font-size: 11.5px;
  white-space: nowrap;
}
.spd {
  color: var(--text-2);
}
.spd.none {
  font-family: inherit;
  font-size: 11px;
  color: var(--text-3);
}
.spd.live {
  color: var(--accent);
}
.spd.bad {
  color: var(--bad);
}
</style>
