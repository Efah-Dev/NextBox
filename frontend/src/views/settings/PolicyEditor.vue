<script setup lang="ts">
// Creates or edits a policy group: which nodes it holds (by country, by
// name keywords, or picked by hand) and how it chooses among them.
import { t } from '../../i18n'
import { computed, ref, watch } from 'vue'
import Modal from '../../components/Modal.vue'
import Segmented from '../../components/Segmented.vue'
import Flag from '../../components/Flag.vue'
import Icon from '../../components/Icon.vue'
import { api, type Policy, type Profile } from '../../api'
import { bareName, countryName, nodeCountry } from '../../country'
import { latencyTest, settings, speedTest, state } from '../../state'
import TestButton from '../../components/TestButton.vue'
import SortChip from '../../components/SortChip.vue'
import ResultCells from '../../components/ResultCells.vue'
import { useTestedList } from '../../testedList'
import { groupName, run, serverOf, toast, typeName } from '../../util'
import HelpTip from '../../components/HelpTip.vue'
import Reveal from '../../motion/Reveal.vue'
import { refreshPolicies } from '../../policies'

const open = defineModel<boolean>({ required: true })
const props = defineProps<{ policy: Policy | null }>()

const blank = (): Policy => ({ id: 0, name: '', match: 'manual', country: '', keyword: '', members: [], groupId: 0, mode: 'auto', interval: 0, schedule: '', times: [], speedTop: 0 })

// how often an automatic group tests its members (minutes; 0 = 10). A
// download test uses traffic: at least every 30 minutes (store.MinSpeedInterval).
const minEvery = computed(() => (form.value.mode === 'speed' ? 30 : 1))
const intervals = computed(() => (form.value.mode === 'speed' ? [30, 60, 120, 180, 360, 720] : [1, 3, 5, 10, 15, 30, 60]))
const custom = ref(false)
const interval = computed({
  get: () => Math.max(minEvery.value, form.value.interval || 10),
  set: (v: number) => (form.value.interval = Math.max(minEvery.value, Math.min(1440, Math.round(v) || 10))),
})

const schedule = computed({
  get: (): string => form.value.schedule ?? '',
  set: (v: string) => {
    form.value.schedule = v === 'daily' ? 'daily' : ''
    if (v === 'daily' && !form.value.times?.length) form.value.times = ['21:00']
  },
})
// a daily schedule: its times, in order
const newTime = ref('')
const adding = ref(false)
function addTime() {
  const v = newTime.value
  adding.value = false
  newTime.value = ''
  if (!/^\d{2}:\d{2}$/.test(v) || form.value.times?.includes(v)) return
  form.value.times = [...(form.value.times ?? []), v].sort()
}
function removeTime(v: string) {
  form.value.times = (form.value.times ?? []).filter((x) => x !== v)
}
// a download test takes the members with the lowest latency, and at most this much each
const tops = [3, 5, 8, 10]
const top = computed({ get: () => form.value.speedTop || 5, set: (v: number) => (form.value.speedTop = v) })
const perNode = computed(() => settings.value?.speedTestMb || 50)

const modeHelp = computed(() =>
  form.value.mode === 'auto'
    ? t('连接期间按设定的时间测试组内所有节点的延迟，使用最快的一个；延迟相差 50 ms 以内不切换，当前节点不可用时立即换用其他节点。')
    : form.value.mode === 'speed'
      ? t('按设定的时间测试下载速度，使用下载最快的节点。测下载会用掉一些流量，建议每天测一两次。')
      : form.value.mode === 'fallback'
        ? t('按设定的时间测试，使用排在最前、可用的节点；前面的节点恢复后自动换回去。适合主线路加备用线路（同 Clash 的 fallback）。')
        : t('始终使用你选定的节点，可以在分组代理卡片、节点页或托盘菜单里随时切换。'),
)
function pickInterval(v: string) {
  custom.value = v === 'custom'
  if (!custom.value) interval.value = Number(v)
}
const form = ref<Policy>(blank())
// switching to 下载最快 tests at 21:00 each day unless told otherwise
function setMode(m: Policy['mode']) {
  if (m === 'speed' && form.value.mode !== 'speed' && form.value.schedule !== 'daily') {
    form.value.schedule = 'daily'
    if (!form.value.times?.length) form.value.times = ['21:00']
  }
  form.value.mode = m
  custom.value = !intervals.value.includes(interval.value)
}
const all = ref<Profile[]>([])
const search = ref('')
const saving = ref(false)

watch(open, async (o) => {
  if (!o) return
  form.value = props.policy ? { ...blank(), ...props.policy, members: [...(props.policy.members ?? [])] } : blank()
  search.value = ''
  resetSort()
  custom.value = !intervals.value.includes(interval.value)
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
// testing and sorting the nodes listed (testedList.ts)
const listEl = ref<HTMLElement>()
const { sorted, dirFor, cycleSort, resetSort, testing, testListed, speedTesting, testSpeedListed } = useTestedList<Profile>(all, listEl, '.member', (): Profile[] => listed.value)
const shownPick = computed(() => sorted(pickable.value))
const shownMatched = computed(() => sorted(matched.value).slice(0, 100))
const listed = computed((): Profile[] => (form.value.match === 'manual' ? shownPick.value : shownMatched.value))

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
  const how = mode === 'auto' ? t('自动') : mode === 'speed' ? t('下载最快') : mode === 'fallback' ? t('按顺序') : t('手选')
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
        <span>{{ t('选用方式') }}<HelpTip :text="modeHelp" /></span>
      </div>
      <div class="control">
        <Segmented
          :model-value="form.mode"
          style="width: 380px"
          :options="[
            { value: 'auto', label: t('延迟最低') },
            { value: 'speed', label: t('下载最快') },
            { value: 'fallback', label: t('按顺序') },
            { value: 'select', label: t('手动选择') },
          ]"
          @update:model-value="(v: string) => setMode(v as Policy['mode'])"
        />
      </div>
    </div>
    <Reveal :open="form.mode !== 'select'">
      <div class="form-row rv">
        <div class="label">
          <span>{{ t('测试时间') }}<HelpTip :text="t('按间隔：连接期间每隔一段时间测试一次。每天定时：每天到了这些时间测试一次；那时没有连接就跳过，电脑睡眠时醒来后补测。切换网络后都会立即测一次。')" /></span>
        </div>
        <div class="control">
          <Segmented
            v-model="schedule"
            style="width: 190px"
            :options="[
              { value: '', label: t('按间隔') },
              { value: 'daily', label: t('每天定时') },
            ]"
          />
          <template v-if="form.schedule !== 'daily'">
            <select class="select" style="width: 120px" :value="custom ? 'custom' : String(interval)" @change="pickInterval(($event.target as HTMLSelectElement).value)">
              <option v-for="m in intervals" :key="m" :value="String(m)">{{ t('{0} 分钟', m) }}</option>
              <option value="custom">{{ t('自定义') }}</option>
            </select>
            <template v-if="custom">
              <input v-model.lazy.number="interval" type="number" :min="minEvery" max="1440" class="input mono w-num" />
              <span class="faint">{{ t('分钟') }}</span>
            </template>
          </template>
        </div>
      </div>
      <Reveal :open="form.schedule === 'daily'">
        <div class="form-row rv">
          <div class="label">{{ t('时间点') }}<span class="hint">{{ t('可以添加多个') }}</span></div>
          <div class="control times">
            <span v-for="v in form.times" :key="v" class="time-chip mono">
              {{ v }}<button class="x" :title="t('删除')" @click="removeTime(v)"><Icon name="close" :size="11" /></button>
            </span>
            <input v-if="adding" v-model="newTime" type="time" class="input mono time-input" autofocus @change="addTime" @keydown.enter="addTime" @blur="addTime" />
            <button v-else class="btn ghost small" @click="adding = true"><Icon name="plus" :size="12" /> {{ t('添加时间') }}</button>
          </div>
        </div>
      </Reveal>
      <Reveal :open="form.mode === 'speed'">
        <div class="form-row rv">
          <div class="label">
            <span>{{ t('测下载') }}<HelpTip :text="t('先测全部节点的延迟，再对延迟最低的几个测下载速度，用最快的一个。新节点要比正在用的快 20% 以上才切换；正在用的节点不可用时立即换掉。')" /></span>
            <span class="hint">{{ t('先测延迟再挑') }}</span>
          </div>
          <div class="control speed-ctl">
            <span class="nw">{{ t('延迟最低的前') }}</span>
            <select v-model.number="top" class="select" style="width: 80px">
              <option v-for="n in tops" :key="n" :value="n">{{ t('{0} 个', n) }}</option>
            </select>
            <span class="faint small note">{{ t('每次最多用 {0} MB 流量（{1} 个 × {2} MB，大小在「设置 → 测速」里改）', top * perNode, top, perNode) }}</span>
          </div>
        </div>
      </Reveal>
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
        <SortChip icon="download" :label="t('按下载排序')" :dir="dirFor('speed')" @click="cycleSort('speed')" />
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
/* the rows in a Reveal are the last of their block: keep their line */
.form-row.rv:last-child {
  border-bottom: 1px dashed var(--line);
}
.speed-ctl {
  flex-wrap: wrap;
  row-gap: 4px;
}
.speed-ctl .nw {
  white-space: nowrap;
}
.speed-ctl .note {
  flex-basis: 100%;
}
.times {
  flex-wrap: wrap;
  gap: 6px;
}
.time-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 26px;
  padding: 0 4px 0 9px;
  border-radius: 8px;
  border: 1px solid var(--accent);
  background: var(--accent-soft);
  font-size: 12.5px;
}
.time-chip .x {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--muted);
  cursor: default;
}
.time-chip .x:hover {
  background: color-mix(in srgb, var(--accent) 18%, transparent);
  color: var(--text);
}
.time-input {
  width: 110px;
  height: 26px;
}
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
