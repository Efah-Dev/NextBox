<script setup lang="ts">
// Picks nodes from any group: the groups on the left, a search across all of
// them, and the nodes with their flag, protocol, download speed and latency,
// which can be tested and sorted here (testedList.ts). Used for the hops
// of a chain proxy (several, in order) and for the node a rule sends traffic
// to (one).
import { computed, ref, watch } from 'vue'
import { t } from '../i18n'
import Modal from './Modal.vue'
import Icon from './Icon.vue'
import Flag from './Flag.vue'
import TickBox from './TickBox.vue'
import ResultCells from './ResultCells.vue'
import TestButton from './TestButton.vue'
import SortChip from './SortChip.vue'
import { api, type Profile } from '../api'
import { latencyTest, settings, speedTest, state } from '../state'
import { useTestedList } from '../testedList'
import { bareName, countryMatches, countryTitle, nodeCountry } from '../country'
import { groupName, toast, typeName } from '../util'

const open = defineModel<boolean>({ required: true })
const props = withDefaults(
  defineProps<{
    title: string
    /** how many can be picked; 1 picks on a click */
    limit?: number
    /** the group shown first */
    startGroup?: number
    /** chain proxies can be picked too */
    chains?: boolean
    /** a reason a node cannot be picked (e.g. already in the chain), or "" */
    blocked?: (p: Profile) => string
    note?: string
    confirmLabel?: (n: number) => string
  }>(),
  { limit: 1, startGroup: 0, chains: false, blocked: () => '', note: '', confirmLabel: undefined },
)
const emit = defineEmits<{ pick: [ids: number[]] }>()

const all = ref<Profile[]>([])
const group = ref(0)
const query = ref('')
const picked = ref<number[]>([])

watch(open, async (v) => {
  if (!v) return
  picked.value = []
  query.value = ''
  resetSort()
  all.value = await api.getProfiles(0).catch(() => [])
  const groups = state.app?.groups ?? []
  group.value = groups.some((g) => g.id === props.startGroup) ? props.startGroup : (groups[0]?.id ?? 0)
})

const candidates = computed(() => all.value.filter((p) => !p.info && (props.chains || p.type !== 'chain')))
const counts = computed(() => {
  const m = new Map<number, number>()
  for (const p of candidates.value) m.set(p.groupId, (m.get(p.groupId) ?? 0) + 1)
  return m
})
const list = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return candidates.value.filter((p) => p.groupId === group.value)
  // a search looks through every group
  return candidates.value.filter((p) => p.name.toLowerCase().includes(q) || countryMatches(nodeCountry(p, settings.value).code, q))
})
const listEl = ref<HTMLElement>()
const { sorted, dirFor, cycleSort, resetSort, testing, testListed, speedTesting, testSpeedListed } = useTestedList<Profile>(all, listEl, '.pick', () => list.value)
const shown = computed(() => sorted(list.value))
const groupLabel = (id: number) => groupName(state.app?.groups.find((g) => g.id === id))

function toggle(p: Profile) {
  if (props.blocked(p)) return
  if (props.limit === 1) {
    emit('pick', [p.id])
    open.value = false
    return
  }
  const i = picked.value.indexOf(p.id)
  if (i >= 0) picked.value.splice(i, 1)
  else if (picked.value.length < props.limit) picked.value.push(p.id)
  else toast(t('最多选 {0} 个节点', props.limit), 'error')
}

function confirm() {
  if (!picked.value.length) return
  emit('pick', [...picked.value])
  open.value = false
}
</script>

<template>
  <Modal v-model="open" :title="title" :width="720">
    <div class="search wide">
      <Icon name="search" :size="14" />
      <input v-model="query" class="input" :placeholder="t('搜索所有分组的节点，也可以搜地区，例如“香港”')" />
    </div>
    <div class="tests">
      <TestButton
        icon="download"
        :label="t('测下载')"
        :busy="speedTesting"
        :done="speedTest.done"
        :total="speedTest.total"
        :disabled="testing || (!speedTesting && !list.length)"
        :title="speedTesting ? t('停止测速') : t('测列出节点的下载速度')"
        @click="testSpeedListed"
      />
      <SortChip icon="download" :label="t('按下载排序')" :dir="dirFor('speed')" @click="cycleSort('speed')" />
      <TestButton
        icon="zap"
        :label="t('测延迟')"
        :busy="testing"
        :done="latencyTest.done"
        :total="latencyTest.total"
        :disabled="speedTesting || (!testing && !list.length)"
        :title="testing ? t('停止测速') : t('测列出节点的延迟')"
        @click="testListed"
      />
      <SortChip icon="zap" :label="t('按延迟排序')" :dir="dirFor('latency')" @click="cycleSort('latency')" />
    </div>
    <div class="picker">
      <div class="nav-list pick-groups" :class="{ dim: query.trim() }">
        <div
          v-for="g in state.app?.groups"
          :key="g.id"
          class="nav-item"
          :class="{ active: g.id === group && !query.trim() }"
          @click="(group = g.id), (query = '')"
        >
          <Icon :name="g.url ? 'rss' : 'folder'" :size="15" />
          <span class="ellipsis">{{ groupName(g) }}</span>
          <span class="count">{{ counts.get(g.id) ?? 0 }}</span>
        </div>
      </div>
      <div ref="listEl" class="pick-list scroll">
        <div v-for="p in shown" :key="p.id" class="pick" :class="{ on: picked.includes(p.id), off: !!blocked(p) }" @click="toggle(p)">
          <TickBox v-if="limit > 1" :on="picked.includes(p.id)" />
          <span v-else />
          <Flag :code="nodeCountry(p, settings).code" :title="countryTitle(nodeCountry(p, settings), settings)" />
          <span class="pick-name ellipsis">
            {{ bareName(p.name) }}
            <small v-if="blocked(p)" class="faint">{{ blocked(p) }}</small>
            <small v-else-if="query.trim()" class="faint">{{ groupLabel(p.groupId) }}</small>
          </span>
          <span class="badge">{{ typeName(p.type) }}</span>
          <ResultCells :node="p" />
          <span v-if="limit > 1 && picked.includes(p.id)" class="order mono">{{ picked.indexOf(p.id) + 1 }}</span>
          <span v-else />
        </div>
        <div v-if="!list.length" class="empty small-empty">
          <Icon name="nodes" :size="32" :stroke="1.5" />
          <div>{{ query.trim() ? t('没有匹配“{0}”的节点', query) : t('这个分组还没有节点') }}</div>
        </div>
      </div>
    </div>
    <template #footer>
      <span class="foot-note">{{ note }}</span>
      <button class="btn" @click="open = false">{{ t('取消') }}</button>
      <button v-if="limit > 1" class="btn primary" :disabled="!picked.length" @click="confirm">
        {{ confirmLabel ? confirmLabel(picked.length) : t('确定') }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.search.wide {
  display: flex;
  align-items: center;
  gap: 8px;
  position: relative;
}
.search.wide .icon {
  position: absolute;
  left: 10px;
  color: var(--text-3);
}
.search.wide .input {
  width: 100%;
  padding-left: 30px;
}
.tests {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 10px;
}
.picker {
  margin-top: 10px;
  display: grid;
  grid-template-columns: 170px minmax(0, 1fr);
  gap: 12px;
  height: 340px;
}
.pick-groups {
  overflow-y: auto;
  padding-right: 10px;
  border-right: 1px solid var(--line);
  transition: opacity 0.15s;
}
.pick-groups.dim {
  opacity: 0.55;
}
.pick-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding-right: 4px;
}
.pick {
  flex-shrink: 0;
  display: grid;
  grid-template-columns: 16px 20px minmax(0, 1fr) auto 74px 58px 18px;
  align-items: center;
  gap: 9px;
  height: 40px;
  padding: 0 10px;
  border-radius: var(--radius);
  border: 1px solid var(--card-border);
  cursor: default;
  transition: border-color 0.15s, background 0.15s;
}
.pick:hover {
  border-color: var(--accent-line);
}
.pick.on {
  background: var(--accent-soft);
  border-color: var(--accent-line);
}
.pick.off {
  opacity: 0.5;
}
.pick-name {
  font-weight: 600;
}
.pick-name small {
  margin-left: 6px;
  font-weight: 400;
  font-size: 11px;
}
.order {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--accent);
  color: #fff;
  font-size: 11px;
  display: grid;
  place-items: center;
}
.small-empty {
  padding: 40px 0;
}
.foot-note {
  margin-right: auto;
  font-size: 12px;
  color: var(--text-3);
}
</style>
