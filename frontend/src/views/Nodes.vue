<script setup lang="ts">
import { t } from '../i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import Menu from '../components/Menu.vue'
import Flag from '../components/Flag.vue'
import SortButton from '../components/SortButton.vue'
import TaskBar from '../components/TaskBar.vue'
import Segmented from '../components/Segmented.vue'
import { flip } from '../motion/flip'
import { useSelection } from '../selection'
import NavIndicator from '../components/NavIndicator.vue'
import { direction, swapIn } from '../motion/swap'
import { activeKey, dirOf, flipSort, headerSort, sortIcon, sortMenu } from '../sorting'
import NodeEditor from './NodeEditor.vue'
import NicDialog from '../components/NicDialog.vue'
import ChainEditor from './ChainEditor.vue'
import DupDialog from './DupDialog.vue'
import { api, rt, type Group, type Profile, type TestMode } from '../api'
import { askClash, askNewClash, clashReading } from '../clashImport'
import { editGroupDialog } from '../groupEdit'
import { importText } from '../importer'
import { checkUnlock, unlockDialog, unlockTest } from '../unlock'
import PolicyPanel from './PolicyPanel.vue'
import ContextMenu, { type CtxItem } from '../components/ContextMenu.vue'
import PolicyEditor from './settings/PolicyEditor.vue'
import { policies, refreshPolicies } from '../policies'
import Reveal from '../motion/Reveal.vue'
import { clearing, clearResults, startSpeedTest, currentGroup, latencyTest, nodesAdded, testingText, patchSettings, settings, sortChosen, speedTest, state, testMode, testNodes } from '../state'
import { bareName, countryMatches, countryTitle, nodeCountry } from '../country'
import { moveItem, useDragSort } from '../drag'
import { transportLabel,
  agoText, busyToast, choiceDialog, confirmDialog, formatBytes, formatSpeed, groupName, shortTime, httpWarning, latencyClass, latencyText, promptDialog, run, serverOf, toast, typeName,
  type MenuItem,
} from '../util'
import { showSkipped } from '../skipped'

// The search of each group stays (on this computer) until cleared: a group
// of hundreds of nodes is often narrowed to the same few. Which view was
// open (a group or the 分组代理) comes back too.
const QUERIES = 'nb-node-queries'
const PLACE = 'nb-node-place'
function savedQueries(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(QUERIES) ?? '{}') ?? {}
  } catch {
    return {}
  }
}
const query = ref(savedQueries()[String(state.app?.currentGroupId ?? 0)] ?? '')
watch(query, (q) => {
  const all = savedQueries()
  const key = String(state.app?.currentGroupId ?? 0)
  if (q.trim()) all[key] = q
  else delete all[key]
  localStorage.setItem(QUERIES, JSON.stringify(all))
})
const updating = ref(false)
const editorOpen = ref(false)
const editing = ref<Profile | null>(null)
const chainOpen = ref(false)
const editingChain = ref<Profile | null>(null)
const nicOpen = ref(false)

const groupId = computed(() => state.app?.currentGroupId ?? 0)
// each group brings back its own search
watch(groupId, (id) => (query.value = savedQueries()[String(id)] ?? ''))

// list or grid (Settings.nodeView, kept on this computer): the nodes move
// and reshape into the other layout (motion/flip.ts), they do not jump
const view = computed<'list' | 'grid'>({
  get: () => (settings.value?.nodeView === 'grid' ? 'grid' : 'list'),
  set: (v) => {
    if (v === view.value) return
    flip(listEl.value, '.node', async () => {
      run(() => patchSettings({ nodeView: v }))
      await nextTick()
    })
  },
})
const viewOptions = [
  { value: 'list', icon: 'list', title: t('列表') },
  { value: 'grid', icon: 'grid', title: t('网格') },
]

// 分组代理 in the side bar: the policy groups, to connect through one
const showPolicies = ref(localStorage.getItem(PLACE) === 'policies')
watch(showPolicies, (v) => localStorage.setItem(PLACE, v ? 'policies' : 'group'))
const policyEditorOpen = ref(false)
onMounted(refreshPolicies)
const testing = computed(() => !!state.app?.testing)

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return state.profiles
  return state.profiles.filter(
    (p) =>
      p.name.toLowerCase().includes(q) ||
      p.type.includes(q) ||
      serverOf(p.outbound).toLowerCase().includes(q) ||
      // 香港 finds HK-01, 🇭🇰 01 and nodes detected in Hong Kong
      countryMatches(nodeCountry(p, settings.value).code, q) ||
      !!p.members?.some((m) => m.name.toLowerCase().includes(q)),
  )
})

/** A chain proxy that cannot be used: which hops are gone. */
const brokenHops = (p: Profile) => (p.members ?? []).flatMap((m, i) => (m.missing ? [i + 1] : []))

// ---- drag to reorder (not while searching: the list is then partial) ----
const listEl = ref<HTMLElement>()
const sorter = useDragSort({
  container: listEl,
  item: '.node',
  count: () => state.profiles.length,
  enabled: () => !query.value.trim() && !picked.value && state.profiles.length > 1,
  // the grid sorts too: the cards make way along the rows
  grid: () => view.value === 'grid',
  ignore: '.node-actions, button',
  onDrop: (from, to) => {
    moveItem(state.profiles, from, to)
    run(() => api.reorderProfiles(groupId.value, state.profiles.map((p) => p.id)))
  },
})

const usage = computed(() => {
  const u = currentGroup.value?.usage
  if (!u) return null
  const used = u.upload + u.download
  return {
    used,
    total: u.total,
    percent: u.total > 0 ? Math.min(100, (used / u.total) * 100) : 0,
    expire: u.expire > 0 ? new Date(u.expire * 1000).toLocaleDateString() : '',
    // the subscription stopped sending it: the figures are from an older update
    stale: (currentGroup.value?.usageAt ?? 0) > 0 && (currentGroup.value?.updatedAt ?? 0) - (currentGroup.value?.usageAt ?? 0) > 3600 ? agoText(currentGroup.value!.usageAt!) : '',
  }
})

function selectGroup(id: number) {
  showPolicies.value = false
  run(() => api.setCurrentGroup(id))
}

async function addGroup() {
  const r = await promptDialog(t('新建分组'), [{ label: t('分组名称'), placeholder: t('例如：自建节点') }])
  if (r) run(() => api.addGroup(r[0]), t('分组已创建'))
}

async function addSubscription() {
  const r = await promptDialog(t('添加订阅'), [
    { label: t('名称'), placeholder: t('节点名称') },
    { label: t('订阅地址'), placeholder: 'https://...', warn: httpWarning },
  ], t('支持 Base64 链接列表、Clash / Clash.Meta YAML 与 sing-box JSON 格式。'))
  if (!r) return
  updating.value = true
  const note = busyToast(t('正在获取订阅「{0}」…', r[0] || r[1]))
  const ok = await api.addSubscription(r[0], r[1]).then((m) => (note.done(m), m), (e) => (note.done((e as Error).message, 'error'), undefined))
  updating.value = false
  if (ok) {
    nodesAdded()
    askNewClash([state.app?.currentGroupId ?? 0])
  }
}

// the nodes keep their order; new ones are added at the end
async function updateSubscription() {
  updating.value = true
  const note = busyToast(t('正在更新订阅「{0}」…', groupName(currentGroup.value)))
  const ok = await api.updateSubscription(groupId.value).then((m) => (note.done(m), m), (e) => (note.done((e as Error).message, 'error'), undefined))
  updating.value = false
  if (ok !== undefined) askNewClash([groupId.value])
}

// ---- the groups in the side bar: a right-click menu, and dragging to reorder
const groupsEl = ref<HTMLElement>()
const groupSorter = useDragSort({
  container: groupsEl,
  item: '.nav-item.grp',
  count: () => state.app?.groups.length ?? 0,
  enabled: () => (state.app?.groups.length ?? 0) > 1,
  onDrop: (from, to) => {
    const ids = (state.app?.groups ?? []).map((g) => g.id)
    moveItem(ids, from, to)
    run(() => api.reorderGroups(ids))
  },
})
const groupMenu = ref<{ x: number; y: number; g: Group } | null>(null)
const groupMenuItems = computed<CtxItem[]>(() => {
  const g = groupMenu.value?.g
  if (!g) return []
  return [
    ...(g.url ? [{ label: t('更新订阅'), icon: 'refresh', action: () => run(() => api.updateSubscription(g.id), (m) => m) }] : []),
    { label: t('编辑分组'), icon: 'edit', action: () => editGroupDialog(g) },
    ...(g.url ? [{ label: t('复制订阅链接'), icon: 'link', action: () => rt.clipboardSet(g.url).then(() => toast(t('已复制'), 'success')) }] : []),
    { sep: true },
    { label: t('删除失效节点'), icon: 'trash', danger: true, action: () => deleteUnavailable(g.id) },
    { label: t('删除分组'), icon: 'trash', danger: true, action: () => deleteGroup(g) },
  ]
})

function editGroup() {
  if (currentGroup.value) editGroupDialog(currentGroup.value)
}

async function deleteGroup(other?: Group) {
  const g = other ?? currentGroup.value
  if (!g) return
  const here = g.id === groupId.value
  let msg = here ? t('确定删除“{0}”及其中的 {1} 个节点吗？', groupName(g), state.profiles.length) : t('确定删除“{0}”及其中的节点吗？', groupName(g))
  if (here) msg += await chainNote(state.profiles.map((p) => p.id))
  if (await confirmDialog(t('删除分组'), msg, true)) {
    run(() => api.deleteGroup(g.id), t('分组已删除'))
  }
}

/** A warning about the chain proxies that deleting these nodes would break. */
async function chainNote(ids: number[]) {
  const names = await api.chainsUsing(ids).catch(() => [] as string[])
  if (!names.length) return ''
  const list = names.map((n) => `“${bareName(n)}”`).join('、')
  return '\n\n' + (ids.length === 1
    ? t('⚠ 它是 {0} 个链式代理的成员：{1}。删除后这些链式代理会失效。', names.length, list)
    : t('⚠ 其中有节点是 {0} 个链式代理的成员：{1}。删除后这些链式代理会失效。', names.length, list))
}

// subscriptions and share links alike (importer.ts); Ctrl+V does the same
const importClipboard = async () => importText(await rt.clipboardGet())

function newProfile() {
  editing.value = null
  editorOpen.value = true
}

function newChain() {
  editingChain.value = null
  chainOpen.value = true
}

function editProfile(p: Profile) {
  if (p.type === 'chain') {
    editingChain.value = p
    chainOpen.value = true
    return
  }
  editing.value = p
  editorOpen.value = true
}

const addItems = computed<MenuItem[]>(() => [
  { label: t('新建节点'), hint: t('手动填写一个节点'), icon: 'edit', action: newProfile },
  { label: t('新建链式代理'), hint: t('让流量依次经过多个节点'), icon: 'route', action: newChain },
  { label: t('生成 WARP 节点'), hint: t('Cloudflare 免费的 WireGuard 落地节点'), icon: 'nodes', sep: true, action: addWarp },
])

// B7: a Cloudflare WARP device as a WireGuard node, in the WARP group
const warping = ref(false)
async function addWarp() {
  if (warping.value) return
  warping.value = true
  const p = await run(() => api.addWarp(), (n) => t('已生成 WARP 节点：{0}', n.name))
  warping.value = false
  if (p) selectGroup(p.groupId)
}

async function shareProfile(p: Profile) {
  const link = await run(() => api.exportLinks([p.id]))
  if (link) {
    await rt.clipboardSet(link)
    toast(t('分享链接已复制到剪贴板'), 'success')
  }
}

async function deleteProfile(p: Profile) {
  const msg = t('确定删除“{0}”吗？', p.name) + (await chainNote([p.id]))
  if (await confirmDialog(t('删除节点'), msg, true)) run(() => api.deleteProfiles([p.id]))
}

/** Explains why a node cannot be used (a broken chain, an information entry); true when it can. */
function usable(p: Profile) {
  if (p.info) {
    toast(t('“{0}”是订阅里的信息条目，不是节点', p.name), 'error')
    return false
  }
  const gone = brokenHops(p)
  if (gone.length) toast(t('链式代理“{0}”的第 {1} 跳已不存在，请编辑后再使用', p.name, gone.join('、')), 'error')
  return !gone.length
}

// ---- another group, or 分组代理: the new list comes in from the side of
// its place in the side list (motion/swap.ts); the nodes' own entrance is
// skipped then, the list moves as one
const mainEl = ref<HTMLElement>()
const sideKey = computed(() => (showPolicies.value ? 'policies' : groupId.value))
watch(sideKey, (to, from) => {
  const keys = [...(state.app?.groups ?? []).map((g) => g.id as number | string), 'policies']
  const dir = direction(keys, from, to)
  // the nodes come a moment later than the group (state.profiles)
  const settle = () =>
    nextTick(() => {
      mainEl.value?.querySelectorAll('.node').forEach((n) => n.getAnimations().forEach((a) => a.finish()))
      swapIn(to === 'policies' ? mainEl.value : listEl.value, dir)
    })
  if (to === 'policies' || from === 'policies') settle()
  else {
    const stop = watch(
      () => state.profiles,
      () => {
        stop()
        settle()
      },
    )
    setTimeout(stop, 1500)
  }
})

// ---- multi-select (多选节点, selection.ts): click, Shift+click, Ctrl+A, Esc
const sel = useSelection(() => filtered.value, () => state.profiles)
const picked = sel.picked
const pickedIds = sel.ids
const allPicked = sel.all
const startPicking = sel.start
const stopPicking = sel.stop
const togglePick = (p: Profile, i: number, e: MouseEvent) => sel.toggle(p, i, e)
const pickAll = sel.toggleAll
watch(groupId, stopPicking)

/** Tests the ticked nodes (a part of the group: its order is left alone). */
function testPicked(ids = pickedIds.value) {
  if (ids.length) run(() => api.testLatency(ids, testMode(), ''))
}
async function deletePicked(ids = pickedIds.value) {
  if (ids.length && (await confirmDialog(t('删除节点'), t('要删除选中的 {0} 个节点吗？', ids.length), true))) {
    await run(() => api.deleteProfiles(ids))
    picked.value = new Set()
  }
}

// ---- sorting: the list's column headers and the sort button (sorting.ts)
const sortItems = computed<MenuItem[]>(() => sortMenu(currentGroup.value))
const activeSort = computed(() => activeKey(currentGroup.value))
// the list header's columns; the server is shown, not sorted by
const headCols = computed(() => [
  { key: 'name' as const, label: t('名称') },
  { key: 'type' as const, label: t('协议') },
  { key: null, label: t('服务器') },
  { key: 'latency' as const, label: t('延迟') },
])
// a right click on the header: the sort menu where the pointer is
const sortCtx = ref<{ x: number; y: number } | null>(null)
const sortCtxItems = computed<CtxItem[]>(() => sortItems.value.map((m) => ({ label: m.label, icon: m.icon, hint: m.hint, action: m.action })))

function select(p: Profile) {
  if (sorter.wasDragged() || !usable(p)) return
  if (p.id !== state.app?.selectedId) run(() => api.selectProfile(p.id))
}

async function selectAndConnect(p: Profile) {
  if (picked.value || sorter.wasDragged() || !usable(p)) return
  await run(() => api.selectProfile(p.id))
  if (!state.app?.running) run(() => api.connect(), t('连接成功'))
}

async function testAll() {
  const ids = filtered.value.map((p) => p.id)
  if (ids.length && (await sortChosen(ids.length))) run(() => testNodes(ids))
}

// ---- download speed: one node after another, with a limit of time and data
const speedLimits = computed(() => ({ secs: settings.value?.speedTestSeconds || 10, mb: settings.value?.speedTestMb || 50 }))
const testSpeed = (ids: number[]) => startSpeedTest(ids)
const speedOf = (id: number) => speedTest.results.get(id)
/** The tooltip of a speed result: why it failed, and when it was measured. */
const speedTitle = (id: number) => {
  const r = speedOf(id)
  if (!r) return undefined
  const when = r.at ? t('测于 {0}', agoText(r.at)) : ''
  return [r.error, when].filter(Boolean).join(' · ') || undefined
}
const speedText = (id: number) => {
  const r = speedOf(id)
  if (!r) return ''
  if (r.error) return t('失败')
  return '↓ ' + formatSpeed(r.speed)
}
/** The nodes whose download speed can be tested (chain proxies need all their hops). */
const speedTestable = (list: Profile[]) => list.filter((p) => p.type !== 'chain' || !brokenHops(p).length).map((p) => p.id)
// clearing results: the nodes of the group, or the ticked ones
const clearable = computed(() => {
  const list = picked.value ? filtered.value.filter((p) => picked.value?.has(p.id)) : state.profiles
  return { ids: list.map((p) => p.id), latency: list.some((p) => p.latency !== 0), speed: list.some((p) => speedTest.results.has(p.id)) }
})
const testItems = computed<MenuItem[]>(() => {
  const latencyHint = t('当前设置 {0} 请求', testMode() === 'tcp' ? 'TCP' : 'URL')
  const speedHint = t('当前设置 {0} 秒 / {1} MB', speedLimits.value.secs, speedLimits.value.mb)
  const c = clearable.value
  const busy = testing.value
  const clear: MenuItem[] = picked.value
    ? [
        { label: t('清除选中节点的延迟结果'), icon: 'eraser', sep: true, disabled: busy || !c.latency, action: () => clearResults(c.ids, true, false) },
        { label: t('清除选中节点的测速结果'), icon: 'eraser', disabled: busy || !c.speed, action: () => clearResults(c.ids, false, true) },
      ]
    : [
        { label: t('清除延迟结果'), hint: t('清除当前分组的延迟结果'), icon: 'eraser', sep: true, disabled: busy || !c.latency, action: () => clearResults(c.ids, true, false) },
        { label: t('清除测速结果'), hint: t('清除当前分组的测速结果'), icon: 'eraser', disabled: busy || !c.speed, action: () => clearResults(c.ids, false, true) },
      ]
  const tests: MenuItem[] = picked.value
    ? [
        { label: t('测选中节点的延迟'), hint: latencyHint, icon: 'zap', action: () => testPicked() },
        { label: t('测选中节点的下载速度'), hint: speedHint, icon: 'download', action: () => testSpeed(speedTestable(filtered.value.filter((p) => picked.value?.has(p.id)))) },
        { label: t('检测选中节点的解锁'), hint: t('Netflix、ChatGPT 等能不能用'), icon: 'globe', disabled: busy, action: () => checkUnlock(filtered.value.filter((p) => picked.value?.has(p.id)).map((p) => p.id)) },
      ]
    : [
        { label: t('测延迟'), hint: latencyHint, icon: 'zap', action: testAll },
        { label: t('测下载速度'), hint: speedHint, icon: 'download', action: () => testSpeed(speedTestable(filtered.value)) },
        { label: t('检测解锁'), hint: t('Netflix、ChatGPT 等能不能用'), icon: 'globe', disabled: busy, action: () => checkUnlock(filtered.value.filter((p) => !p.info).map((p) => p.id)) },
      ]
  return [...tests, ...clear, { label: t('测试设置…'), icon: 'settings', sep: true, action: openTestSettings }]
})

/** Copies the share links of some nodes; those without one are left out. */
async function copyLinks(ids: number[]) {
  const list = filtered.value.filter((p) => ids.includes(p.id))
  const nodes = list.filter((p) => p.type !== 'chain')
  const chains = list.length - nodes.length
  if (!nodes.length) return toast(t('链式代理没有分享链接'), 'error')
  const text = await run(() => api.exportLinks(nodes.map((p) => p.id)))
  if (text) {
    await rt.clipboardSet(text)
    const copied = text.split('\n').length
    let msg = t('已复制 {0} 个节点的链接', copied)
    if (chains) msg += t('（跳过 {0} 个链式代理，它们没有分享链接）', chains)
    // nodes such as Shadowsocks with ShadowTLS have no share link either
    if (copied < nodes.length) msg += t('（跳过 {0} 个没有分享链接格式的节点）', nodes.length - copied)
    toast(msg, 'success')
  }
}

const dupOpen = ref(false)

// the nodes whose last test failed; asked first, with how many go, and
// whether an update of the subscription may bring them back
async function deleteUnavailable(gid = groupId.value) {
  const d = await api.deadNodes(gid).catch(() => null)
  if (!d) return
  if (!d.count) {
    toast(d.untested ? t('没有测试失败的节点；还有 {0} 个节点没测过，建议先测一遍', d.untested) : t('没有测试失败的节点'))
    return
  }
  const g = state.app?.groups.find((x) => x.id === gid)
  let msg = t('将删除 {0} 个最近测试失败的节点：{1}', d.count, d.names.join('、') + (d.count > d.names.length ? t(' 等') : ''))
  if (d.untested) msg += '\n\n' + t('还有 {0} 个节点没测过，建议先测一遍。', d.untested)
  let exclude = false
  if (g?.url) {
    const r = await choiceDialog(t('删除失效节点'), msg, [
      { value: 'delete', label: t('只删除（更新订阅后会回来）') },
      { value: 'exclude', label: t('删除，更新订阅后也不再导入') },
    ], 'delete', { confirmText: t('删除 {0} 个', d.count) })
    if (r === null) return
    exclude = r === 'exclude'
  } else if (!(await confirmDialog(t('删除失效节点'), msg, true, t('删除 {0} 个', d.count)))) return
  run(() => api.deleteDeadNodes(gid, exclude), (n) => t('已删除 {0} 个节点', n))
}

function openTestSettings() {
  state.settingsSection = 'test'
  state.page = 'settings'
}


// ---- progress of the running test ----
const testPercent = computed(() => (latencyTest.total ? (latencyTest.done / latencyTest.total) * 100 : 0))
const testNow = computed(() => {
  const now = testingText(latencyTest, latencyTest.running.size)
  if (!now) return latencyTest.mode === 'url' && !latencyTest.done ? t('正在启动测试内核…') : ''
  return now
})
const speedNow = computed(() => {
  if (speedTest.current) return testingText(speedTest)
  return (speedTest.group ? speedTest.group + ' · ' : '') + t('正在启动测试内核…')
})
const testConfig = computed(() => {
  const s = settings.value
  if (!s) return ''
  const sec = +(s.testTimeout / 1000).toFixed(1)
  if (latencyTest.mode === 'tcp') return t('直连节点服务器 · 超时 {0} 秒 · 并发 {1}', sec, s.testConcurrency)
  let host = s.testUrl
  try {
    host = new URL(s.testUrl).host
  } catch {}
  return t('测试地址 {0} · 超时 {1} 秒 · 并发 {2}', host, sec, s.testConcurrency)
})

// ---- a narrow window: the toolbar gives up parts in this order, so that
// its last buttons (⋯, stop selecting) never leave the window:
// 1 the search box becomes a button, 2 update and import move into ⋯
const toolbarEl = ref<HTMLElement>()
const searchEl = ref<HTMLInputElement>()
const squeeze = ref(0)
const searchOpen = ref(false)
let fitting = false
async function fitToolbar() {
  const el = toolbarEl.value
  if (!el || fitting) return
  fitting = true
  squeeze.value = 0
  await nextTick()
  while (squeeze.value < 2 && el.scrollWidth > el.clientWidth + 1) {
    squeeze.value++
    await nextTick()
  }
  fitting = false
}
const toolbarObserver = new ResizeObserver(() => fitToolbar())
watch(toolbarEl, (el, old) => {
  if (old) toolbarObserver.unobserve(old)
  if (el) toolbarObserver.observe(el)
})
onUnmounted(() => toolbarObserver.disconnect())
// what the toolbar holds changes with these
watch([() => !!picked.value, view, testing, () => currentGroup.value?.url, () => currentGroup.value?.sortBy], () => fitToolbar())
async function openSearch() {
  searchOpen.value = true
  await nextTick()
  searchEl.value?.focus()
}

const moreItems = computed<MenuItem[]>(() => [
  ...(squeeze.value >= 2
    ? [
        ...(currentGroup.value?.url ? [{ label: t('更新订阅'), icon: 'refresh', disabled: updating.value, action: updateSubscription }] : []),
        { label: t('从剪贴板导入'), icon: 'clipboard', action: importClipboard },
      ]
    : []),
  { label: t('多选节点'), icon: 'check', disabled: !filtered.value.length, action: startPicking },
  { label: t('编辑分组'), icon: 'edit', action: editGroup },
  ...(currentGroup.value?.url ? [{ label: t('导入 Clash 设置'), icon: 'layers', action: () => askClash(groupId.value, true) }] : []),
  { label: t('删除重复节点'), icon: 'trash', danger: true, action: () => (dupOpen.value = true) },
  { label: t('删除失效节点'), icon: 'trash', danger: true, action: () => deleteUnavailable() },
  { label: t('删除分组'), icon: 'trash', danger: true, action: () => deleteGroup() },
])

// ---- right-click menu of a node (the only way to its actions in the grid,
// where buttons on the card would cover its name and latency)
const nodeMenu = ref<{ x: number; y: number; p: Profile } | null>(null)
function openNodeMenu(e: MouseEvent, p: Profile) {
  if (picked.value && !picked.value.has(p.id)) picked.value = new Set([...picked.value, p.id])
  nodeMenu.value = { x: e.clientX, y: e.clientY, p }
}
const nodeMenuItems = computed<CtxItem[]>(() => {
  const m = nodeMenu.value
  if (!m) return []
  if (picked.value) {
    // a node not ticked yet is ticked first: the menu is about the ticked ones
    const ids = picked.value.has(m.p.id) ? pickedIds.value : [...pickedIds.value, m.p.id]
    const busy = !!latencyTest.mode || speedTest.running
    return [
      { title: true, label: t('选中的 {0} 个节点', ids.length) },
      { label: t('测延迟'), icon: 'zap', disabled: busy, action: () => testPicked(ids) },
      { label: t('测下载速度'), icon: 'download', disabled: busy, action: () => testSpeed(speedTestable(filtered.value.filter((p) => ids.includes(p.id)))) },
      { label: t('复制分享链接'), icon: 'link', action: () => copyLinks(ids) },
      { sep: true },
      { label: t('删除'), icon: 'trash', danger: true, action: () => deletePicked(ids) },
    ]
  }
  const p = m.p
  const chain = p.type === 'chain'
  return [
    { title: true, label: bareName(p.name) },
    { label: t('使用这个节点'), icon: 'check', disabled: p.id === state.app?.selectedId && !state.app?.selectedPolicy, action: () => select(p) },
    { label: t('测延迟'), icon: 'zap', disabled: !!latencyTest.mode || speedTest.running, action: () => run(() => testNodes([p.id], urlOnly(p) ? 'url' : testMode())) },
    { label: t('测下载速度'), icon: 'download', disabled: !!latencyTest.mode || speedTest.running, action: () => testSpeed([p.id]) },
    { label: p.unlockAt ? t('解锁结果…') : t('检测解锁'), icon: 'globe', disabled: unlockTest.running && !p.unlockAt, action: () => (p.unlockAt ? (unlockDialog.node = p.id) : checkUnlock([p.id], p.id)) },
    { sep: true },
    { label: t('编辑'), icon: 'edit', action: () => editProfile(p) },
    { label: t('复制分享链接'), icon: 'link', disabled: chain, action: () => shareProfile(p) },
    { label: t('复制地址'), icon: 'copy', hint: chain ? '' : String(p.outbound?.server ?? ''), disabled: chain || !p.outbound?.server, action: () => copyServer(p) },
    { sep: true },
    { label: t('删除'), icon: 'trash', danger: true, action: () => deleteProfile(p) },
  ]
})

// ---- copy a node's address (without the port) ----
const copiedId = ref(0)
let copiedTimer = 0
async function copyServer(p: Profile) {
  const host = String(p.outbound.server)
  if (!(await rt.clipboardSet(host))) return toast(t('复制失败'), 'error')
  copiedId.value = p.id
  clearTimeout(copiedTimer)
  copiedTimer = window.setTimeout(() => (copiedId.value = 0), 1500)
  toast(t('已复制 {0}', host), 'success')
}

// ---- single node test (the bolt on each row) ----

// Protocols on top of UDP (QUIC) cannot be reached by a TCP handshake, and a
// TCP test of a chain proxy would only reach its first hop: these always use
// a URL test.
// (keep in sync with core.URLOnly, which does the same for batch TCP tests)
const urlOnlyTypes = new Set(['hysteria', 'hysteria2', 'tuic', 'wireguard', 'chain'])
const urlOnly = (p: Profile) =>
  urlOnlyTypes.has(p.type) ||
  (p.type === 'naive' && p.outbound.quic === true) || // HTTP/3 runs over UDP
  !!p.outbound.nextbox_via || // reached through another node (Clash dialer-proxy): a chain
  (p.outbound.transport as { type?: string } | undefined)?.type === 'quic' // vmess / vless / trojan over QUIC

// Shift picks the other method
const otherMode = (m: TestMode): TestMode => (m === 'tcp' ? 'url' : 'tcp')
function testOne(p: Profile, e: MouseEvent) {
  if (latencyTest.mode) return toast(t('正在测试，请稍候'), 'error')
  const mode = urlOnly(p) ? 'url' : e.shiftKey ? otherMode(testMode()) : testMode()
  run(() => testNodes([p.id], mode))
}

function boltTitle(p: Profile) {
  if (urlOnly(p)) return p.type === 'chain' ? t('URL 测试（链式代理要测整条链路）') : t('URL 测延迟（基于 UDP 的协议无法用 TCP 测试）')
  return testMode() === 'tcp'
    ? t('TCP 测延迟：只测服务器端口能否连上。按住 Shift 点击改用 URL 测延迟')
    : t('URL 测延迟：经节点请求测试地址。按住 Shift 点击改用 TCP 测延迟')
}
</script>

<template>
  <div class="page">
    <aside class="side">
      <div class="groups-wrap">
        <div class="side-title">{{ t('分组') }}</div>
        <div ref="groupsEl" class="nav-list scroll groups" :class="{ 'sort-settling': groupSorter.drag.settling }">
          <div
            v-for="(g, gi) in state.app?.groups"
            :key="g.id"
            class="nav-item grp"
            :class="[{ active: g.id === groupId && !showPolicies }, groupSorter.classes(gi)]"
            :style="groupSorter.style(gi)"
            @pointerdown="groupSorter.start($event, gi)"
            @click="!groupSorter.wasDragged() && selectGroup(g.id)"
            @contextmenu.prevent="groupMenu = { x: $event.clientX, y: $event.clientY, g }"
          >
            <Icon :name="g.url ? 'rss' : 'folder'" :size="16" />
            <span class="ellipsis">{{ groupName(g) }}</span>
            <button
              v-if="g.skipped?.count"
              class="skipped"
              :title="t('上次更新有 {0} 个节点没有导入，点击查看原因', g.skipped.count)"
              @pointerdown.stop
              @click.stop="showSkipped(g.skipped)"
            >
              {{ t('{0} 个未导入', g.skipped.count) }}
            </button>
            <span v-if="g.id === groupId" class="count" :class="{ after: g.skipped?.count }">{{ state.profiles.length }}</span>
          </div>
          <NavIndicator :at="showPolicies ? 'policies' : groupId" />
          <template v-if="policies.list.length">
            <div class="side-title policy-title">{{ t('分组代理') }}</div>
            <div class="nav-item" :class="{ active: showPolicies }" @click="showPolicies = true">
              <Icon name="layers" :size="16" />
              <span class="ellipsis">{{ t('分组代理') }}</span>
              <span v-if="state.app?.selectedPolicy" class="dot" :title="t('正在使用')" />
              <span class="count">{{ policies.list.length }}</span>
            </div>
          </template>
        </div>
      </div>

      <div v-if="usage" class="usage">
        <div class="row">
          <span class="faint">{{ t('已用流量') }}</span>
          <span class="spacer" />
          <b>{{ formatBytes(usage.used) }}</b>
          <span class="faint">/ {{ usage.total ? formatBytes(usage.total) : '∞' }}</span>
        </div>
        <div class="bar"><span :style="{ width: usage.percent + '%' }" /></div>
        <div v-if="usage.expire" class="faint" style="font-size: 12px">{{ t('到期：{0}', usage.expire) }}</div>
        <div v-if="usage.stale" class="faint" style="font-size: 11px" :title="t('最近一次更新订阅时，机场没有提供流量信息，这里显示的是更早的数据')">{{ t('流量信息来自 {0}', usage.stale) }}</div>
      </div>

      <div class="side-actions">
        <button class="btn" @click="addGroup"><Icon name="plus" /> {{ t('新建分组') }}</button>
        <button class="btn primary" :disabled="updating" @click="addSubscription"><Icon name="rss" /> {{ t('添加订阅') }}</button>
      </div>
    </aside>

    <main v-if="showPolicies" ref="mainEl" class="content">
      <PolicyPanel @edit="policyEditorOpen = true" />
    </main>
    <main v-else ref="mainEl" class="content">
      <div ref="toolbarEl" class="toolbar" :class="{ picking: !!picked, searching: squeeze > 0 && (searchOpen || !!query) }">
        <div v-if="picked" class="title">
          <b class="pick-count">{{ t('已选 {0} 个', pickedIds.length) }}</b>
        </div>
        <div v-else class="title">
          <b>{{ groupName(currentGroup) }}</b>
          <span v-if="currentGroup?.updatedAt" class="faint" :title="new Date(currentGroup.updatedAt * 1000).toLocaleString()">
            {{ t('更新于 {0}', shortTime(currentGroup.updatedAt)) }}
          </span>
        </div>
        <div v-if="squeeze === 0 || searchOpen || query" class="search">
          <Icon name="search" :size="14" />
          <input ref="searchEl" v-model="query" class="input" :placeholder="t('搜索节点')" @blur="searchOpen = false" @keydown.esc="query = ''" />
          <span v-if="query.trim()" class="kept" :title="t('关闭软件后仍然保留，点 ✕ 清除')">{{ t('已保存') }}</span>
          <button v-if="query" class="clear" :title="t('清除')" @mousedown.prevent @click="query = ''"><Icon name="close" :size="12" /></button>
        </div>
        <button v-else class="btn icon" :title="t('搜索节点')" @click="openSearch"><Icon name="search" /></button>
        <template v-if="picked">
          <button class="btn" :disabled="!pickedIds.length" @click="copyLinks(pickedIds)"><Icon name="link" /><span class="lbl">{{ t('复制分享链接') }}</span></button>
          <button class="btn" :disabled="!pickedIds.length" :title="t('出站网卡')" @click="nicOpen = true"><Icon name="ethernet" /><span class="lbl">{{ t('网卡') }}</span></button>
          <button class="btn danger-text" :disabled="!pickedIds.length" @click="deletePicked()"><Icon name="trash" /><span class="lbl">{{ t('删除') }}</span></button>
        </template>
        <template v-else>
          <button v-if="currentGroup?.url && squeeze < 2" class="btn" :disabled="updating" :title="t('更新订阅')" @click="updateSubscription">
            <Icon name="refresh" :class="{ spin: updating }" /><span class="lbl">{{ t('更新') }}</span>
          </button>
          <button v-if="squeeze < 2" class="btn" :title="t('从剪贴板导入（Ctrl+V）')" @click="importClipboard"><Icon name="clipboard" /><span class="lbl">{{ t('导入') }}</span></button>
          <Menu :items="addItems" icon="plus" />
        </template>
        <Transition name="nb-swap" mode="out-in">
        <button v-if="testing" key="stop" class="btn danger" @click="run(() => api.stopTest())"><Icon name="close" /> {{ t('停止测试') }}</button>
        <div v-else key="test" class="split">
          <button v-if="picked" class="btn primary" :disabled="!pickedIds.length" @click="testPicked()">
            <Icon name="zap" /> {{ squeeze >= 2 ? t('测延迟') : t('测选中的 {0} 个', pickedIds.length) }}
          </button>
          <button v-else class="btn primary" :disabled="!filtered.length" :title="testMode() === 'tcp' ? t('TCP 测延迟 · 可在设置里改') : t('URL 测延迟 · 可在设置里改')" @click="testAll">
            <Icon name="zap" /> {{ t('测延迟') }}
          </button>
          <Menu :items="testItems" icon="chevron" btn-class="primary chev-down" :title="t('更多测试')" />
        </div>
        </Transition>
        <Menu
          :items="sortItems"
          :icon="sortIcon(activeSort ? (currentGroup?.sortDir ?? '') : '')"
          :label="squeeze ? undefined : (activeSort?.label() ?? t('排序'))"
          :btn-class="activeSort ? 'sort-on' : ''"
          :click-opens="!activeSort"
          :title="activeSort ? t('点击切换升降序，右键换排序方式') : t('排序')"
          @click="flipSort(currentGroup)"
        />
        <Segmented v-model="view" :options="viewOptions" :aria-label="t('视图')" />
        <button v-if="picked" class="btn icon" :title="t('退出多选（Esc）')" @click="stopPicking"><Icon name="close" /></button>
        <Menu v-else :items="moreItems" />
      </div>

      <Reveal :open="!!latencyTest.mode">
      <TaskBar
        :icon="latencyTest.mode === 'tcp' ? 'gauge' : 'zap'"
        :title="latencyTest.mode === 'tcp' ? t('TCP 测延迟') : t('URL 测延迟')"
        :count="latencyTest.done + ' / ' + latencyTest.total"
        :now="testNow"
        :note="testConfig"
        :percent="testPercent"
      >
        <button class="btn ghost small icon" :title="t('测试设置…')" @click="openTestSettings"><Icon name="settings" :size="14" /></button>
      </TaskBar>
      </Reveal>

      <Reveal :open="speedTest.running">
      <TaskBar
        icon="download"
        :title="t('下载测速')"
        :count="speedTest.done + ' / ' + speedTest.total"
        :now="speedNow"
        :note="t('每个节点最多 {0} 秒 / {1} MB · 一次一个节点', speedLimits.secs, speedLimits.mb)"
        :percent="speedTest.total ? (speedTest.done / speedTest.total) * 100 : 0"
      >
        <button class="btn ghost small icon" :title="t('测试设置…')" @click="openTestSettings"><Icon name="settings" :size="14" /></button>
      </TaskBar>
      </Reveal>

      <Reveal :open="unlockTest.running">
      <TaskBar
        icon="globe"
        :title="t('解锁检测')"
        :count="unlockTest.done + ' / ' + unlockTest.total"
        :now="unlockTest.current ? (unlockTest.names.get(unlockTest.current) ?? '') : ''"
        :note="t('Netflix、Disney+、YouTube Premium、ChatGPT、Gemini、TikTok')"
        :percent="unlockTest.total ? (unlockTest.done / unlockTest.total) * 100 : 0"
      />
      </Reveal>

      <TaskBar
        v-if="clashReading.groupId && clashReading.groupId === groupId"
        icon="layers"
        :title="t('导入 Clash 设置')"
        :now="t('正在读取订阅：{0}', groupName(currentGroup))"
        :note="t('读完后选择要导入的分组、规则和 DNS')"
      />

      <div v-if="filtered.length && view === 'list'" class="list-head-wrap">
        <div class="list-head sort-reveal" @contextmenu.prevent="sortCtx = { x: $event.clientX, y: $event.clientY }">
          <button v-if="picked" class="radio pick" :class="{ on: allPicked, some: !allPicked && pickedIds.length > 0 }" :title="allPicked ? t('取消全选') : t('全选')" @click="pickAll" />
          <span v-else />
          <span v-for="(k, n) in headCols" :key="n" class="head-col" :class="{ center: n === 1 || n === 3 }">
            <span class="head-label" :class="{ plain: !k.key }" @click="k.key && headerSort(currentGroup, k.key)">{{ k.label }}</span>
            <SortButton v-if="k.key" :dir="dirOf(currentGroup, k.key)" :label="k.label" @click="headerSort(currentGroup, k.key)" />
          </span>
          <span />
        </div>
      </div>
      <div ref="listEl" class="list scroll" :class="{ 'sort-settling': sorter.drag.settling, sortable: !query.trim() && !picked, grid: view === 'grid', picking: !!picked }">
        <div
          v-for="(p, i) in filtered"
          :key="p.id"
          class="node"
          :class="[{
            selected: p.id === state.app?.selectedId && !state.app?.selectedPolicy,
            running: p.id === state.app?.runningId,
            probing: latencyTest.running.has(p.id),
            broken: brokenHops(p).length > 0,
            'has-speed': !!speedOf(p.id) || speedTest.waiting.has(p.id),
            clearing: clearing.has(p.id),
            info: !!p.info,
            picked: picked?.has(p.id),
          }, sorter.classes(i)]"
          :style="[{ '--i': Math.min(i, 12) }, sorter.style(i)]"
          @pointerdown="sorter.start($event, i)"
          @click="picked ? togglePick(p, i, $event) : select(p)"
          @dblclick="selectAndConnect(p)"
          @contextmenu.prevent="openNodeMenu($event, p)"
        >
          <span class="radio" :class="{ pick: !!picked, on: picked?.has(p.id) }" />
          <div class="node-name">
            <span v-if="picked && view === 'grid'" class="radio pick" :class="{ on: picked.has(p.id) }" />
            <Flag v-else :code="nodeCountry(p, settings).code" :title="countryTitle(nodeCountry(p, settings), settings)" />
            <span class="ellipsis" :title="p.name">{{ bareName(p.name) }}</span>
            <span v-if="p.upload + p.download > 0" class="faint traffic">{{ formatBytes(p.upload + p.download) }}</span>
          </div>
          <span class="node-type">
            <span v-if="brokenHops(p).length" class="badge bad"><Icon name="warn" :size="11" />{{ t('失效') }}</span>
            <span v-else-if="p.info" class="badge plain" :title="t('订阅里的信息条目，不是节点')">{{ t('信息') }}</span>
            <span v-else-if="p.type === 'chain'" class="badge chain"><Icon name="route" :size="11" />{{ t('链式') }}</span>
            <span v-else class="badge">{{ typeName(p.type) }}</span>
          </span>
          <span v-if="brokenHops(p).length" class="ellipsis node-route bad">{{ t('第 {0} 跳的节点已不存在', brokenHops(p).join('、')) }}</span>
          <span v-else-if="p.type === 'chain'" class="ellipsis node-route" :title="p.members?.map((m) => m.name).join(' → ')">
            <template v-for="(m, k) in p.members" :key="k"><span v-if="k" class="sep">→</span>{{ bareName(m.name) }}</template>
          </span>
          <span v-else class="node-server">
            <span v-if="transportLabel(p.type, p.outbound)" class="transport">{{ transportLabel(p.type, p.outbound) }}</span>
            <span v-if="p.interface" class="transport nic" :title="t('从网卡 {0} 连接', p.interface)"><Icon name="ethernet" :size="11" />{{ p.interface }}</span>
            <span class="faint mono ellipsis">{{ serverOf(p.outbound) }}</span>
            <button
              v-if="p.outbound?.server"
              class="btn ghost small icon copy-ip"
              :class="{ done: copiedId === p.id }"
              :title="t('复制地址')"
              @click.stop="copyServer(p)"
              @dblclick.stop
            >
              <Icon :name="copiedId === p.id ? 'check' : 'copy'" :size="13" />
            </button>
          </span>
          <span v-if="latencyTest.running.has(p.id)" class="lat" :title="t('测试中')"><span class="probe-bars"><i /><i /><i /><i /></span></span>
          <span v-else-if="latencyTest.waiting.has(p.id)" class="lat lat-none waiting">{{ t('等待中') }}</span>
          <span v-else class="lat" :class="latencyClass(p.latency)" :title="p.latencyError">
            <span v-if="p.latencyKind && p.latency" class="lat-kind" :title="p.latencyKind === 'tcp' ? t('TCP 测延迟：只说明服务器端口能连上') : t('URL 测延迟：通过节点访问测试地址')">{{ p.latencyKind.toUpperCase() }}</span>{{ latencyText(p.latency, p.latencyError) }}
          </span>
          <Transition name="nb-fade">
            <span v-if="speedOf(p.id) || speedTest.waiting.has(p.id)" class="speed" :class="{ bad: speedOf(p.id)?.error, live: speedTest.current === p.id, faint: speedTest.waiting.has(p.id) }" :title="speedTitle(p.id)">
              {{ speedTest.waiting.has(p.id) ? t('等待中') : speedText(p.id) }}
            </span>
          </Transition>
          <div class="node-actions" @click.stop @dblclick.stop>
            <button class="btn ghost small icon bolt" :class="{ busy: latencyTest.running.has(p.id) }" :title="boltTitle(p)" @click="testOne(p, $event)"><Icon name="zap" :size="14" /></button>
            <button class="btn ghost small icon" :title="t('编辑')" @click="editProfile(p)"><Icon name="edit" :size="14" /></button>
            <button class="btn ghost small icon" :disabled="p.type === 'chain'" :title="p.type === 'chain' ? t('链式代理没有分享链接') : t('复制分享链接')" @click="shareProfile(p)"><Icon name="link" :size="14" /></button>
            <button class="btn ghost small icon danger" :title="t('删除')" @click="deleteProfile(p)"><Icon name="trash" :size="14" /></button>
          </div>
        </div>

        <div v-if="!filtered.length" class="empty">
          <Icon name="nodes" :size="40" :stroke="1.5" />
          <div v-if="query">{{ t('没有匹配“{0}”的节点', query) }}</div>
          <template v-else>
            <div>{{ t('这个分组还没有节点') }}</div>
            <div class="row">
              <button class="btn" @click="importClipboard"><Icon name="clipboard" /> {{ t('从剪贴板导入') }}</button>
              <button class="btn primary" @click="addSubscription"><Icon name="rss" /> {{ t('添加订阅') }}</button>
            </div>
          </template>
        </div>
      </div>
    </main>

    <NodeEditor v-model="editorOpen" :profile="editing" :group-id="groupId" />
    <NicDialog v-model="nicOpen" :ids="pickedIds" @done="stopPicking" />
    <ChainEditor v-model="chainOpen" :profile="editingChain" :group-id="groupId" />
    <DupDialog v-model="dupOpen" />
    <ContextMenu v-if="groupMenu" :items="groupMenuItems" :x="groupMenu.x" :y="groupMenu.y" @close="groupMenu = null" />
    <ContextMenu v-if="nodeMenu" :items="nodeMenuItems" :x="nodeMenu.x" :y="nodeMenu.y" @close="nodeMenu = null" />
    <ContextMenu v-if="sortCtx" :items="sortCtxItems" :x="sortCtx.x" :y="sortCtx.y" @close="sortCtx = null" />
    <PolicyEditor v-model="policyEditorOpen" :policy="null" />
  </div>
</template>

<style scoped>
.policy-title {
  margin-top: 14px;
}
.nav-item .dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--good);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--good) 22%, transparent);
  flex-shrink: 0;
}
.groups-wrap {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.groups {
  flex: 1;
  min-height: 0;
}
/* side by side when both labels fit, otherwise one button per row */
.side-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.side-actions .btn {
  flex: 1 1 auto;
  padding: 0 10px;
}
.usage {
  padding: 12px;
  border-radius: var(--radius);
  background: var(--card);
  border: 1px solid var(--card-border);
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12px;
}
.bar {
  height: 6px;
  border-radius: 3px;
  background: var(--accent-soft-2);
  overflow: hidden;
}
.bar span {
  display: block;
  height: 100%;
  border-radius: 3px;
  background: var(--accent);
  transition: width 0.4s;
}

.content {
  padding-bottom: 12px;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.title {
  flex: 1;
  min-width: 128px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.title b {
  font-size: 16px;
}
.title b,
.title span {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.title span {
  font-size: 11px;
}
/* a narrow window: the open search box takes the title's place */
.toolbar.searching .title {
  display: none;
}
/* the search box gives way first when the window is narrow */
.toolbar .search {
  flex: 0 1 240px;
  min-width: 110px;
}
.toolbar .search:has(.kept) .input {
  padding-right: 78px;
}
.toolbar .search:has(.clear) .input {
  padding-right: 30px;
}
.toolbar .search .kept {
  position: absolute;
  right: 30px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 11px;
  font-weight: 700;
  line-height: 18px;
  padding: 0 7px;
  border-radius: 999px;
  background: var(--accent-soft);
  color: var(--accent-text, var(--btn-accent));
  pointer-events: auto;
  white-space: nowrap;
}
.toolbar .search .clear {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  width: 20px;
  height: 20px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-3);
  display: grid;
  place-items: center;
  cursor: pointer;
}
.toolbar .search .clear svg {
  position: static;
}
.toolbar .search .clear:hover {
  background: var(--hover);
  color: var(--text);
}
.toolbar > :not(.title):not(.search) {
  flex-shrink: 0;
}
/* narrow window: these two keep only their icons */
@media (max-width: 1040px) {
  .toolbar .lbl {
    display: none;
  }
  .toolbar .btn:has(.lbl) {
    width: 32px;
    padding: 0;
  }
}

/* The header sits in a box with exactly the same horizontal geometry as the
   list, including an always-present (empty) scrollbar, so both get the same
   width whatever the WebView's scrollbar width or DPI is, and the columns
   line up. */
.list,
.list-head-wrap {
  margin: 0 -6px;
  padding-left: 6px;
  padding-right: 6px;
  overflow-x: hidden;
  overflow-y: scroll;
}
.list-head-wrap {
  flex-shrink: 0;
  padding-top: 2px;
  margin-bottom: -6px;
}
.list {
  flex: 1;
  min-height: 0;
  padding-top: 2px;
  padding-bottom: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
/* name | protocol | server | latency | actions, shared by the header row */
.list-head,
.node {
  display: grid;
  grid-template-columns: 16px minmax(0, 2fr) 104px minmax(0, 1.3fr) 92px 122px;
  align-items: center;
  gap: 14px;
  padding: 0 10px 0 14px;
}
.list-head {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-3);
  /* same side borders as a row */
  border-left: 1px solid transparent;
  border-right: 1px solid transparent;
}
/* protocol pills and latencies vary in width, so those columns are centred,
   header included: they line up on the column's centre line */
.list-head .center,
.node-type,
.lat {
  text-align: center;
}
.node {
  flex-shrink: 0;
  height: 52px;
  background: var(--card);
  border: 1px solid var(--card-border);
  border-radius: var(--radius);
  box-shadow: var(--shadow);
  cursor: default;
  position: relative;
  transition: border-color 0.15s, background 0.15s, box-shadow 0.15s;
  animation: card-in 0.28s cubic-bezier(0.2, 0.8, 0.3, 1) both;
  animation-delay: calc(var(--i) * 18ms);
}
.node:hover {
  border-color: var(--accent-line);
  box-shadow: var(--shadow-hover);
}
.node.selected {
  background: var(--accent-soft);
  border-color: var(--accent-line);
}
.radio {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  border-radius: 50%;
  border: 2px solid var(--input-border);
  transition: border 0.15s;
}
/* the node in use; while picking every row has a plain tick box */
.node.selected .radio:not(.pick) {
  border: 5px solid var(--accent);
}
/* multi-select: the circle becomes a tick box (the header's ticks all) */
.radio.pick {
  border: 2px solid var(--input-border);
  background: transparent;
  padding: 0;
  display: grid;
  place-items: center;
}
button.radio.pick {
  cursor: default;
}
.radio.pick.on {
  border-color: var(--accent);
  background: var(--accent);
}
.radio.pick.on::after {
  content: '';
  width: 6px;
  height: 3px;
  border: 2px solid #fff;
  border-top: 0;
  border-right: 0;
  transform: translate(0, -1px) rotate(-45deg);
}
.radio.pick.some {
  border-color: var(--accent);
}
.radio.pick.some::after {
  content: '';
  width: 6px;
  height: 2px;
  border-radius: 1px;
  background: var(--accent);
}
.node.picked {
  background: var(--accent-soft);
  border-color: var(--accent-line);
}
.list.picking .node.running .radio {
  box-shadow: none;
}
.pick-count {
  color: var(--accent);
}
.btn.danger-text {
  color: var(--bad);
}
.head-col {
  display: inline-flex;
  align-items: center;
  min-width: 0;
}
.head-col.center {
  justify-content: center;
}
.head-label {
  cursor: default;
  white-space: nowrap;
}
.head-label:hover {
  color: var(--text-2);
}
:deep(.btn.sort-on) {
  background: var(--accent-soft);
  border-color: var(--accent-line);
  color: var(--accent);
}
.node.running .radio {
  box-shadow: 0 0 0 4px var(--accent-soft-2);
}
.node-name {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
}
.node-name .ellipsis {
  min-width: 0;
}
.node.selected .node-name {
  color: var(--accent);
}
.traffic {
  flex-shrink: 0;
  font-size: 11px;
  font-weight: 400;
}
.node-type .badge {
  min-width: 0;
  max-width: 100%;
}
.node-server {
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}
/* transport and encryption beyond the protocol's defaults ("WS · TLS") */
.transport {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--text-2);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 0 5px;
  margin-right: 5px;
  white-space: nowrap;
}
.transport.nic {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--accent-text, var(--btn-accent));
  border-color: var(--accent-line);
}
.copy-ip {
  flex-shrink: 0;
  width: 22px;
  height: 22px;
  padding: 0;
  color: var(--text-3);
  opacity: 0.45;
  transition: opacity 0.15s, color 0.15s;
}
.node:hover .copy-ip,
.copy-ip:focus-visible {
  opacity: 1;
}
.copy-ip:hover {
  color: var(--accent);
}
.copy-ip.done {
  opacity: 1;
  color: var(--good);
}
.node-route {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-2);
}
.node-route .sep {
  margin: 0 5px;
  color: var(--accent);
  font-weight: 700;
}
.node-route.bad {
  color: var(--bad);
}
.badge.chain {
  gap: 3px;
  background: var(--accent);
  color: #fff;
}
.badge.bad {
  gap: 3px;
  background: color-mix(in srgb, var(--bad) 14%, var(--card));
  color: var(--bad);
}
.node.broken {
  border-color: color-mix(in srgb, var(--bad) 35%, var(--card));
}
.node.broken .node-name {
  color: var(--text-2);
}
/* rows can be dragged to reorder (drag.ts) */
.list.sortable .node {
  touch-action: none;
}
/* the download speed, under the latency */
.speed {
  font: 600 10.5px var(--mono);
  color: var(--text-2);
  white-space: nowrap;
  text-align: center;
}
.speed.live {
  color: var(--accent);
}
.speed.bad {
  color: var(--bad);
}
.list:not(.grid) .node.has-speed .lat {
  grid-column: 5;
  grid-row: 1;
  align-self: start;
  margin-top: 8px;
}
.list:not(.grid) .node.has-speed .speed {
  grid-column: 5;
  grid-row: 1;
  align-self: end;
  margin-bottom: 7px;
}
.list:not(.grid) .node-actions {
  grid-column: 6;
  grid-row: 1;
}

/* ---- grid: cards of name, protocol and latency; the server shows on hover */
.list.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(196px, 1fr));
  align-content: start;
  gap: 8px;
}
.list.grid .node {
  /* one height for every card, whatever it shows and however many there are */
  height: 86px;
  min-height: 86px;
  flex-shrink: 0;
  /* the bottom row: protocol · download speed · latency, the speed in the
     middle of the card (equal side columns: it lines up from card to card) */
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  grid-template-rows: 20px 16px 20px;
  gap: 6px 8px;
  padding: 10px 12px;
  align-content: center;
}
.list.grid .node > .radio,
.list.grid .traffic,
.list.grid .copy-ip,
.list.grid .node-actions {
  display: none;
}
.list.grid .node-name {
  grid-column: 1 / 4;
}
.list.grid .node-type {
  grid-column: 1;
  justify-self: start;
}
.list.grid .lat {
  grid-column: 3;
  justify-self: end;
}
.list.grid .node-server,
.list.grid .node-route {
  grid-column: 1 / 4;
  grid-row: 2;
  min-width: 0;
  font-size: 11px;
}
.list.grid .node-type {
  grid-row: 3;
}
.list.grid .lat {
  grid-row: 3;
}
.list.grid .speed {
  grid-column: 2;
  grid-row: 3;
  justify-self: center;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.list.grid .empty {
  grid-column: 1 / -1;
}

/* ---- toolbar: test button with its menu, list / grid */
.split {
  display: flex;
}
.split > .btn {
  border-top-right-radius: 0;
  border-bottom-right-radius: 0;
}
.split :deep(.menu-wrap > .btn) {
  border-top-left-radius: 0;
  border-bottom-left-radius: 0;
  border-left-color: color-mix(in srgb, #fff 40%, var(--accent));
  width: 28px;
}
.split :deep(.chev-down svg) {
  transform: rotate(90deg);
}
.node-actions {
  display: flex;
  justify-content: flex-end;
  gap: 2px;
  opacity: 0;
  transition: opacity 0.15s;
}
.node:hover .node-actions {
  opacity: 1;
}
/* ---- latency test progress ---- */
/* a light sweeping across the node being tested */
.node.probing {
  overflow: hidden;
  border-color: var(--accent-line);
}
.node.probing::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: linear-gradient(100deg, transparent 20%, color-mix(in srgb, var(--accent) 14%, transparent) 50%, transparent 80%);
  animation: sweep 1.3s ease-in-out infinite;
}
@keyframes sweep {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(100%);
  }
}
/* signal bars rising one after another */
.probe-bars {
  display: inline-flex;
  align-items: flex-end;
  gap: 2px;
  height: 14px;
  vertical-align: middle;
}
.probe-bars i {
  width: 3px;
  height: 100%;
  border-radius: 2px;
  background: var(--accent);
  transform-origin: bottom;
  animation: bars 0.9s ease-in-out infinite;
}
.probe-bars i:nth-child(2) {
  animation-delay: 0.15s;
}
.probe-bars i:nth-child(3) {
  animation-delay: 0.3s;
}
.probe-bars i:nth-child(4) {
  animation-delay: 0.45s;
}
@keyframes bars {
  0%,
  100% {
    transform: scaleY(0.25);
    opacity: 0.5;
  }
  50% {
    transform: scaleY(1);
    opacity: 1;
  }
}
.lat.waiting {
  font-family: var(--font);
  font-size: 11px;
  animation: blink 1.6s ease-in-out infinite;
}
@keyframes blink {
  50% {
    opacity: 0.45;
  }
}

.lat {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
}
.lat-kind {
  font-size: 9px;
  font-weight: 700;
  letter-spacing: 0.3px;
  padding: 0 4px;
  border-radius: 3px;
  line-height: 14px;
  color: var(--text-3);
  background: var(--hover);
  box-shadow: inset 0 0 0 1px var(--line);
}
.bolt:hover {
  color: var(--mid);
}
.bolt.busy :deep(svg) {
  color: var(--mid);
  animation: zap 0.6s ease-in-out infinite;
}
@keyframes zap {
  50% {
    transform: scale(0.75);
    opacity: 0.5;
  }
}
/* clearing results: the figures fade out before they change (state.clearing) */
.node .lat,
.node .speed {
  transition: opacity var(--t-fast) ease, transform var(--t-fast) ease;
}
.node.clearing .lat,
.node.clearing .speed {
  opacity: 0;
  transform: scale(0.9);
}
/* an information entry of the subscription ("剩余流量…"): shown, not usable */
/* (its contents: the card's entrance animation owns its own opacity) */
.node.info > * {
  opacity: 0.5;
}
.node.info .lat,
.node.info .node-actions {
  visibility: hidden;
}
</style>
