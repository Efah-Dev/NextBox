<script setup lang="ts">
// Creates or edits a policy group: which nodes it holds (by country, by
// name keywords, or picked by hand) and how it chooses among them.
import { t } from '../../i18n'
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import Modal from '../../components/Modal.vue'
import Segmented from '../../components/Segmented.vue'
import Flag from '../../components/Flag.vue'
import Icon from '../../components/Icon.vue'
import { api, rt, type LatencyResult, type Policy, type Profile, type SortDir } from '../../api'
import { bareName, countryName, nodeCountry } from '../../country'
import { latencyTest, settings, speedTest, startSpeedTest, state, testMode } from '../../state'
import TestButton from '../../components/TestButton.vue'
import SortChip from '../../components/SortChip.vue'
import ResultCells from '../../components/ResultCells.vue'
import { nextDir, nextDirHighFirst } from '../../sorting'
import { flip } from '../../motion/flip'
import { groupName, run, serverOf, toast, typeName } from '../../util'
import HelpTip from '../../components/HelpTip.vue'
import Reveal from '../../motion/Reveal.vue'
import { refreshPolicies } from '../../policies'

const open = defineModel<boolean>({ required: true })
const props = defineProps<{ policy: Policy | null }>()

const blank = (): Policy => ({ id: 0, name: '', match: 'manual', country: '', keyword: '', members: [], groupId: 0, mode: 'auto', interval: 0 })

// how often an auto group tests its members (minutes; 0 = 10)
const intervals = [1, 3, 5, 10, 15, 30, 60]
const custom = ref(false)
const interval = computed({
  get: () => form.value.interval || 10,
  set: (v: number) => (form.value.interval = Math.max(1, Math.min(1440, Math.round(v) || 10))),
})
function pickInterval(v: string) {
  custom.value = v === 'custom'
  if (!custom.value) interval.value = Number(v)
}
const form = ref<Policy>(blank())
const all = ref<Profile[]>([])
const search = ref('')
const saving = ref(false)

watch(open, async (o) => {
  if (!o) return
  form.value = props.policy ? { ...blank(), ...props.policy, members: [...(props.policy.members ?? [])] } : blank()
  search.value = ''
  sortDir.value = ''
  custom.value = !intervals.includes(form.value.interval || 10)
  all.value = await api.getProfiles(0).catch(() => [])
  if (!form.value.country && countries.value.length) form.value.country = countries.value[0].code
})

const inScope = computed(() => all.value.filter((p) => !form.value.groupId || p.groupId === form.value.groupId))
const codeOf = (p: Profile) => nodeCountry(p, settings.value).code

// countries present among the nodes, most nodes first
const countries = computed(() => {
  const n = new Map<string, number>()
  for (const p of inScope.value) {
    const c = codeOf(p)
    if (c) n.set(c, (n.get(c) ?? 0) + 1)
  }
  return [...n.entries()].sort((a, b) => b[1] - a[1]).map(([code, count]) => ({ code, count }))
})

const keywords = computed(() => (form.value.keyword ?? '').toLowerCase().split(/[\s,，|]+/).filter(Boolean))

const matched = computed(() => {
  const f = form.value
  if (f.match === 'manual') {
    const byId = new Map(all.value.map((p) => [p.id, p]))
    return (f.members ?? []).map((id) => byId.get(id)).filter(Boolean) as Profile[]
  }
  return inScope.value.filter((p) =>
    f.match === 'country' ? !!f.country && codeOf(p) === f.country : keywords.value.some((k) => p.name.toLowerCase().includes(k)),
  )
})

const pickable = computed(() => {
  const q = search.value.trim().toLowerCase()
  return inScope.value.filter((p) => !q || p.name.toLowerCase().includes(q))
})
// ---- testing and sorting the nodes listed (as the node picker of Android):
// by latency (normal → low to high → high to low) or by download speed
// (normal → high to low → low to high); nodes without a result go last
const sortBy = ref<'latency' | 'speed'>('latency')
const sortDir = ref<SortDir>('')
const listEl = ref<HTMLElement>()
const speedOf = (p: Profile) => speedTest.results.get(p.id)?.speed ?? 0
function sorted(list: Profile[]) {
  if (!sortDir.value) return list
  const key = sortBy.value === 'speed' ? speedOf : (p: Profile) => p.latency
  const ok = list.filter((p) => key(p) > 0).sort((a, b) => (sortDir.value === 'asc' ? key(a) - key(b) : key(b) - key(a)))
  return [...ok, ...list.filter((p) => !(key(p) > 0))]
}
const dirFor = (by: 'latency' | 'speed') => (sortBy.value === by ? sortDir.value : '')
const shownPick = computed(() => sorted(pickable.value))
const shownMatched = computed(() => sorted(matched.value).slice(0, 100))
const listed = computed(() => (form.value.match === 'manual' ? shownPick.value : shownMatched.value))
// starting: from the click until the test's first event, so the button spins at once
const starting = ref(false)
const testing = computed(() => starting.value || !!latencyTest.mode)
async function testListed() {
  if (testing.value) return run(() => api.stopTest())
  const ids = listed.value.map((p) => p.id)
  if (!ids.length) return
  starting.value = true
  const stop = watch(() => latencyTest.mode, (m) => m && (starting.value = false))
  await run(() => api.testLatency(ids, testMode(), ''))
  stop()
  starting.value = false
}
const speedTesting = computed(() => speedTest.running)
function testSpeedListed() {
  if (speedTesting.value) return run(() => api.stopTest())
  return startSpeedTest(listed.value.map((p) => p.id))
}
async function cycleSort(by: 'latency' | 'speed') {
  await flip(listEl.value, '.member', async () => {
    const d = dirFor(by)
    sortBy.value = by
    sortDir.value = by === 'speed' ? nextDirHighFirst(d) : nextDir(d)
    await nextTick()
  })
  listEl.value?.scrollTo({ top: 0, behavior: 'smooth' })
}
// the results come for every node, not only those of the group on the nodes page
const offLatency = rt.on('latency', (r: LatencyResult) => {
  const p = all.value.find((x) => x.id === r.id)
  if (p && !r.skipped) p.latency = r.latency
})
const offCleared = rt.on('results-cleared', (c: { ids: number[]; latency: boolean }) => {
  if (c.latency) for (const p of all.value) if (c.ids.includes(p.id)) p.latency = 0
})
onUnmounted(() => {
  offLatency()
  offCleared()
})

const isMember = (id: number) => form.value.members?.includes(id)
function toggleMember(id: number) {
  const m = form.value.members ?? []
  form.value.members = m.includes(id) ? m.filter((x) => x !== id) : [...m, id]
}

// a sensible default name
watch(
  () => [form.value.match, form.value.country, form.value.keyword, form.value.mode],
  (_, old) => {
    if (form.value.id || (form.value.name && form.value.name !== suggested(old as any))) return
    form.value.name = suggested()
  },
)
function suggested(o?: [string, string, string, string]) {
  const [match, country, keyword, mode] = o ?? [form.value.match, form.value.country, form.value.keyword, form.value.mode]
  const how = mode === 'auto' ? t('自动') : t('手选')
  if (match === 'country' && country) return `${countryName(country)} ${how}`
  if (match === 'keyword' && keyword) return `${keyword.trim()} ${how}`
  return ''
}

async function save() {
  saving.value = true
  try {
    const p = { ...form.value }
    if (p.match !== 'manual') p.members = []
    if (p.match !== 'country') p.country = ''
    if (p.match !== 'keyword') p.keyword = ''
    await api.savePolicy(p)
    await refreshPolicies()
    toast(t('已保存分组代理“{0}”', p.name), 'success')
    open.value = false
  } catch (e) {
    toast((e as Error).message, 'error')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Modal v-model="open" :title="policy ? t('编辑分组代理') : t('新建分组代理')" :width="720">
    <div class="form-row">
      <div class="label">{{ t('名称') }}</div>
      <div class="control"><input v-model="form.name" class="input" :placeholder="t('例如：日本 自动')" /></div>
    </div>
    <div class="form-row">
      <div class="label">{{ t('节点来源') }}</div>
      <div class="control">
        <Segmented
          v-model="form.match"
          style="width: 300px"
          :options="[
            { value: 'manual', label: t('手动挑选') },
            { value: 'country', label: t('按地区') },
            { value: 'keyword', label: t('按关键词') },
          ]"
        />
      </div>
    </div>
    <div class="form-row">
      <div class="label">{{ t('范围') }}</div>
      <div class="control">
        <select v-model.number="form.groupId" class="select">
          <option :value="0">{{ t('全部分组') }}</option>
          <option v-for="g in state.app?.groups ?? []" :key="g.id" :value="g.id">{{ groupName(g) }}</option>
        </select>
      </div>
    </div>
    <Reveal :open="form.match === 'country'">
    <div class="form-row">
      <div class="label">{{ t('地区') }}<span class="hint">{{ t('订阅更新后自动包含新节点') }}</span></div>
      <div class="control">
        <select v-model="form.country" class="select">
          <option v-for="c in countries" :key="c.code" :value="c.code">{{ countryName(c.code) }}（{{ c.count }}）</option>
        </select>
        <Flag :code="form.country" :size="18" />
      </div>
    </div>
    </Reveal>
    <Reveal :open="form.match === 'keyword'">
    <div class="form-row">
      <div class="label">{{ t('关键词') }}<span class="hint">{{ t('空格分隔，包含任意一个即匹配') }}</span></div>
      <div class="control"><input v-model="form.keyword" class="input" :placeholder="t('例如：IPLC 洛杉矶')" /></div>
    </div>
    </Reveal>
    <div class="form-row">
      <div class="label">
        <span>{{ t('选用方式') }}<HelpTip :text="form.mode === 'auto' ? t('连接期间按设定的间隔测试组内所有节点的延迟，使用最快的一个；延迟相差 50 ms 以内不切换，当前节点不可用时立即换用其他节点。') : t('始终使用你选定的节点，可以在分组代理卡片、节点页或托盘菜单里随时切换。')" /></span>
      </div>
      <div class="control">
        <Segmented
          v-model="form.mode"
          style="width: 220px"
          :options="[
            { value: 'auto', label: t('自动选最快') },
            { value: 'select', label: t('手动选择') },
          ]"
        />
      </div>
    </div>
    <Reveal :open="form.mode === 'auto'">
      <div class="form-row">
        <div class="label">
          <span>{{ t('测试间隔') }}<HelpTip :text="t('间隔越短，切换到更快节点越及时，也越费流量。设置范围 1–1440 分钟。')" /></span>
        </div>
        <div class="control">
          <select class="select" style="width: 140px" :value="custom ? 'custom' : String(interval)" @change="pickInterval(($event.target as HTMLSelectElement).value)">
            <option v-for="m in intervals" :key="m" :value="String(m)">{{ t('{0} 分钟', m) }}</option>
            <option value="custom">{{ t('自定义') }}</option>
          </select>
          <template v-if="custom">
            <input v-model.lazy.number="interval" type="number" min="1" max="1440" class="input mono w-num" />
            <span class="faint">{{ t('分钟') }}</span>
          </template>
        </div>
      </div>
    </Reveal>

    <div class="members">
      <div class="members-head">
        <b>{{ form.match === 'manual' ? t('挑选节点') : t('包含的节点') }}</b>
        <span class="faint">{{ t('{0} 个', matched.length) }}</span>
        <span class="spacer" />
        <input v-if="form.match === 'manual'" v-model="search" class="input small search" :placeholder="t('搜索')" />
        <TestButton
          icon="download"
          :label="t('测下载')"
          :busy="speedTesting"
          :done="speedTest.done"
          :total="speedTest.total"
          :disabled="testing || (!speedTesting && !listed.length)"
          :title="speedTesting ? t('停止测速') : t('测列出节点的下载速度')"
          @click="testSpeedListed"
        />
        <TestButton
          icon="zap"
          :label="t('测延迟')"
          :busy="testing"
          :done="latencyTest.done"
          :total="latencyTest.total"
          :disabled="speedTesting || (!testing && !listed.length)"
          :title="testing ? t('停止测速') : t('测列出节点的延迟')"
          @click="testListed"
        />
        <SortChip icon="zap" :label="t('按延迟排序')" :dir="dirFor('latency')" @click="cycleSort('latency')" />
        <SortChip icon="download" :label="t('按速度排序')" :dir="dirFor('speed')" @click="cycleSort('speed')" />
      </div>
      <div ref="listEl" class="member-list scroll">
        <Transition name="nb-fade" mode="out-in">
        <div v-if="form.match === 'manual'" key="pick">
          <label v-for="p in shownPick" :key="p.id" class="member pick" :class="{ on: isMember(p.id) }">
            <input type="checkbox" :checked="isMember(p.id)" @change="toggleMember(p.id)" />
            <Flag :code="codeOf(p)" :size="14" />
            <span class="ellipsis">{{ bareName(p.name) }}</span>
            <span class="badge">{{ p.type === 'chain' ? t('链式') : typeName(p.type) }}</span>
            <span class="server mono ellipsis" :title="serverOf(p.outbound)">{{ serverOf(p.outbound) }}</span>
            <ResultCells :node="p" />
          </label>
        </div>
        <div v-else key="matched">
          <div v-for="p in shownMatched" :key="p.id" class="member">
            <Flag :code="codeOf(p)" :size="14" />
            <span class="ellipsis">{{ bareName(p.name) }}</span>
            <span class="badge">{{ p.type === 'chain' ? t('链式') : typeName(p.type) }}</span>
            <span class="server mono ellipsis" :title="serverOf(p.outbound)">{{ serverOf(p.outbound) }}</span>
            <ResultCells :node="p" />
          </div>
          <div v-if="!matched.length" class="faint none"><Icon name="info" :size="14" /> {{ t('没有符合条件的节点') }}</div>
        </div>
        </Transition>
      </div>
      <p v-if="matched.length > 100" class="faint small">{{ t('最多使用前 100 个节点') }}</p>
    </div>

    <template #footer>
      <button class="btn" @click="open = false">{{ t('取消') }}</button>
      <button class="btn primary" :disabled="saving || !form.name.trim() || !matched.length" @click="save">{{ t('保存') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.members {
  margin-top: 6px;
}
.members-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
.input.search {
  width: 150px;
}
/* one scroll area: the list gets what the dialog has left, not a second scroll bar */
.member-list {
  max-height: clamp(150px, calc(100vh - 480px), 320px);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 4px;
}
/* flag | name | protocol | server | speed | latency */
.member {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) 96px minmax(0, 0.9fr) 74px 60px;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  border-radius: var(--radius-sm);
}
.member.pick {
  grid-template-columns: auto auto minmax(0, 1fr) 96px minmax(0, 0.9fr) 74px 60px;
  cursor: default;
}
.member.pick.on {
  background: var(--accent-soft);
}
.member .badge {
  display: block; /* a flex badge does not cut its text with … */
  line-height: 20px;
  justify-self: center;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.member .server {
  font-size: 11.5px;
  color: var(--text-2);
}
.member:hover {
  background: var(--hover);
}
.member input {
  accent-color: var(--accent);
}
.none {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 12px;
}
/* small text; not the small buttons and fields (.btn.small, .input.small) */
.small:not(.btn, .input, .select) {
  font-size: 11.5px;
  margin: 6px 0 0;
}
</style>
