<script setup lang="ts">
// The members of a policy group card (分组代理 on the node page): a line to
// test this group alone (latency, download speed) and sort it, as in the
// policy group editor (useTestedList), then the members with their speed and
// latency. Sorting only changes what is shown: the group keeps its order and
// an automatic group still picks by latency. While a test of another card
// runs, this card's test buttons wait.
import { computed, ref, toRef, watch } from 'vue'
import { t } from '../i18n'
import Flag from './Flag.vue'
import Icon from './Icon.vue'
import TestButton from './TestButton.vue'
import SortChip from './SortChip.vue'
import ResultCells from './ResultCells.vue'
import type { PolicyView } from '../api'
import { bareName } from '../country'
import { latencyTest, speedTest } from '../state'
import { useTestedList } from '../testedList'

const SHOWN = 24 // the most members a card lists
const props = defineProps<{ p: PolicyView; now?: number }>()
const emit = defineEmits<{ pick: [id: number] }>()

const listEl = ref<HTMLElement>()
const nodes = toRef(() => props.p.nodes)
const { sorted, dirFor, cycleSort, testing, testListed, speedTesting, testSpeedListed } = useTestedList(nodes, listEl, '.member', () => props.p.nodes)
const shown = computed(() => sorted(props.p.nodes).slice(0, SHOWN))

// which test this card started: only that button turns into 停止
const mine = ref<'' | 'lat' | 'spd'>('')
watch([testing, speedTesting], ([a, b]) => !a && !b && (mine.value = ''))
const busy = computed(() => testing.value || speedTesting.value)
function testLat() {
  if (!busy.value) mine.value = 'lat'
  testListed()
}
function testSpd() {
  if (!busy.value) mine.value = 'spd'
  testSpeedListed()
}
</script>

<template>
  <div class="tools">
    <span class="faint count">{{ t('{0} 个节点', p.nodes.length) }}</span>
    <TestButton
      icon="download"
      :label="t('测下载')"
      :busy="speedTesting && mine === 'spd'"
      :done="speedTest.done"
      :total="speedTest.total"
      :disabled="busy && mine !== 'spd'"
      :title="speedTesting && mine === 'spd' ? t('停止测速') : t('测这一组节点的下载速度')"
      @click="testSpd"
    />
    <SortChip icon="download" :label="t('按下载排序')" :dir="dirFor('speed')" @click="cycleSort('speed')" />
    <TestButton
      icon="zap"
      :label="t('测延迟')"
      :busy="testing && mine === 'lat'"
      :done="latencyTest.done"
      :total="latencyTest.total"
      :disabled="busy && mine !== 'lat'"
      :title="testing && mine === 'lat' ? t('停止测速') : t('测这一组节点的延迟')"
      @click="testLat"
    />
    <SortChip icon="zap" :label="t('按延迟排序')" :dir="dirFor('latency')" @click="cycleSort('latency')" />
  </div>
  <div ref="listEl" class="members">
    <button
      v-for="n in shown"
      :key="n.id"
      class="member"
      :class="{ now: now === n.id, pickable: true, pinned: !!p.pinned && p.pinned === n.id }"
      :title="p.mode === 'select' ? t('使用这个节点') : p.pinned === n.id ? t('已固定。点「恢复自动」让分组重新自动选择') : t('固定使用这个节点（测试照常进行）')"
      @click="emit('pick', n.id)"
    >
      <Icon v-if="p.pinned === n.id" name="pin" :size="12" class="pin" />
      <Flag v-else :code="n.country" :size="13" />
      <span class="ellipsis">{{ bareName(n.name) }}</span>
      <ResultCells :node="n" quiet />
    </button>
    <span v-if="p.nodes.length > SHOWN" class="faint more">{{ t('等 {0} 个', p.nodes.length) }}</span>
  </div>
</template>

<style scoped>
.tools {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 14px 8px 42px;
  padding-top: 8px;
  border-top: 1px solid var(--line);
}
.count {
  margin-right: auto;
  font-size: 12px;
}
/* members in columns: flag | name | speed | latency, the numbers
   right-aligned and on the same line as the names */
.members {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 6px;
  padding: 0 14px 12px 42px;
}
.member {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  column-gap: 8px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--card);
  color: var(--text-2);
  font: inherit;
  font-size: 12px;
  line-height: 1;
  text-align: left;
  cursor: default;
  transition: border-color var(--t-fast), background var(--t-fast), color var(--t-fast);
}
.member.pickable:hover {
  border-color: var(--accent-line);
  color: var(--text);
}
.member .pin {
  color: var(--accent);
}
.member.now {
  border-color: var(--accent);
  background: var(--accent-soft-2);
  color: var(--text);
  font-weight: 700;
}
.more {
  align-self: center;
  font-size: 12px;
  padding-left: 4px;
}
</style>
