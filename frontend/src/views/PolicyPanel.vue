<script setup lang="ts">
// 分组代理 on the node page: use a policy group for the connection instead
// of one node. An automatic group switches to its fastest member by itself;
// in a manual group a member is picked here. Picking a node in any group
// goes back to that node.
import { t } from '../i18n'
import { computed, onMounted, onUnmounted } from 'vue'
import Icon from '../components/Icon.vue'
import ListMotion from '../motion/ListMotion.vue'
import { api, rt, type PolicyView } from '../api'
import { countryName } from '../country'
import { deletePolicies, policies, policyHow, refreshPolicies, testPolicies } from '../policies'
import { useSelection } from '../selection'
import SelectionBar from '../components/SelectionBar.vue'
import TickBox from '../components/TickBox.vue'
import PolicyMembers from '../components/PolicyMembers.vue'
import { state } from '../state'
import { groupName, run } from '../util'

const emit = defineEmits<{ edit: [] }>()

let off: (() => void) | undefined
onMounted(() => {
  refreshPolicies()
  off = rt.on('state', () => refreshPolicies())
})
onUnmounted(() => off?.())

const used = computed(() => state.app?.selectedPolicy ?? 0)

function describe(p: PolicyView) {
  const scope = p.groupId ? groupName(state.app?.groups.find((g) => g.id === p.groupId)) + ' · ' : ''
  const from = p.match === 'country' ? t('地区：{0}', countryName(p.country ?? '')) : p.match === 'keyword' ? t('名称包含：{0}', p.keyword ?? '') : t('手动挑选')
  const how = policyHow(p)
  return `${scope}${from} · ${how}`
}
const pinnedHere = (p: PolicyView) => p.mode !== 'select' && !!p.pinned && p.nodes.some((n) => n.id === p.pinned)
const inUse = (p: PolicyView) =>
  p.nodes.find((n) => n.id === (pinnedHere(p) ? p.pinned : p.now || p.selected)) ?? (p.mode === 'select' ? p.nodes[0] : undefined)

async function use(p: PolicyView) {
  if (!p.nodes.length) return
  await run(() => api.usePolicy(used.value === p.id ? 0 : p.id), used.value === p.id ? t('已改回单个节点') : t('已改用分组代理“{0}”', p.name))
  refreshPolicies()
}
// a manual group uses the member clicked; an automatic one keeps it (固定)
// while its tests go on, until 恢复自动 or two failed tests in a row
async function pick(p: PolicyView, id: number) {
  if (p.mode === 'select') await run(() => api.selectPolicyNode(p.id, id))
  else if (p.pinned !== id) await run(() => api.pinPolicyNode(p.id, id), t('已固定，测试照常进行但不会自动切换'))
  refreshPolicies()
}
async function unpin(p: PolicyView) {
  await run(() => api.pinPolicyNode(p.id, 0), t('已恢复自动选择'))
  refreshPolicies()
}
// 多选 (selection.ts): tick groups to test or delete them together; a
// click on a card ticks it instead of connecting through it
const sel = useSelection(() => policies.list)
function onHead(p: PolicyView, i: number, e: MouseEvent) {
  if (sel.active.value) sel.toggle(p, i, e)
  else use(p)
}
async function deletePicked() {
  if (await deletePolicies(sel.ids.value)) sel.clear()
}

function manage() {
  state.settingsSection = 'policy'
  state.page = 'settings'
}
</script>

<template>
  <div class="toolbar">
    <div class="title">
      <b>{{ t('分组代理') }}</b>
      <span class="faint">{{ t('用一组节点连接，自动或手动选择其中的节点') }}</span>
    </div>
    <button v-if="policies.list.length > 1 && !sel.active.value" class="btn" @click="sel.start()"><Icon name="check" /> {{ t('多选') }}</button>
    <button class="btn" @click="manage"><Icon name="settings" /> {{ t('管理分组代理') }}</button>
    <button class="btn primary" @click="emit('edit')"><Icon name="plus" /> {{ t('新建') }}</button>
  </div>
  <SelectionBar v-if="sel.active.value" :count="sel.ids.value.length" :all="sel.all.value" @toggle-all="sel.toggleAll()" @close="sel.stop()">
    <button class="btn small" :disabled="!sel.ids.value.length" @click="testPolicies(sel.ids.value)"><Icon name="zap" :size="13" /> {{ t('测速') }}</button>
    <button class="btn small danger" :disabled="!sel.ids.value.length" @click="deletePicked"><Icon name="trash" :size="13" /> {{ t('删除') }}</button>
  </SelectionBar>
  <ListMotion class="cards scroll">
    <div v-for="(p, i) in policies.list" :key="p.id" class="pcard" :class="{ on: used === p.id && !sel.active.value, empty: !p.nodes.length, picked: sel.has(p.id) }">
      <div class="pc-head" @click="onHead(p, i, $event)">
        <TickBox v-if="sel.active.value" :on="sel.has(p.id)" />
        <span v-else class="radio" />
        <div class="pc-title">
          <b class="ellipsis">{{ p.name }}</b>
          <span class="faint ellipsis">{{ describe(p) }}</span>
        </div>
        <template v-if="sel.active.value" />
        <template v-else-if="pinnedHere(p)">
          <span class="badge pin" :title="t('固定的节点连续两次测试失败时，自动恢复')"><Icon name="pin" :size="11" /> {{ t('已固定') }}</span>
          <button class="btn small" @click.stop="unpin(p)">{{ t('恢复自动') }}</button>
        </template>
        <span v-if="!sel.active.value && !p.nodes.length" class="badge bad">{{ t('没有可用节点') }}</span>
        <span v-else-if="!sel.active.value && used === p.id" class="badge">{{ t('正在使用') }}</span>
        <span v-else-if="!sel.active.value" class="use">{{ t('用它连接') }}</span>
      </div>
      <PolicyMembers v-if="p.nodes.length" :p="p" :now="inUse(p)?.id" @pick="(id) => pick(p, id)" />
    </div>
    <div v-if="!policies.list.length" key="empty" class="empty">
      <Icon name="layers" :size="40" :stroke="1.5" />
      <div>{{ t('还没有分组代理') }}</div>
      <button class="btn primary" @click="emit('edit')"><Icon name="plus" /> {{ t('新建分组代理') }}</button>
    </div>
  </ListMotion>
  <p v-if="used" class="faint back-note">{{ t('在任意分组里选择一个节点，即可改回单个节点。') }}</p>
</template>

<style scoped>
.pcard.picked {
  background: var(--accent-soft);
  border-color: var(--accent-line);
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.title {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.title b {
  font-size: 16px;
}
.title span {
  font-size: 11px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cards {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0 -6px;
  padding: 2px 6px 8px;
}
.pcard {
  flex-shrink: 0;
  background: var(--card);
  border: 1px solid var(--card-border);
  border-radius: var(--radius);
  box-shadow: var(--shadow);
  transition: border-color var(--t-fast), background var(--t-fast);
}
.pcard.on {
  border-color: var(--accent-line);
  background: var(--accent-soft);
}
.pcard.empty {
  opacity: 0.7;
}
.pc-head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px 8px;
  cursor: default;
}
.radio {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  border-radius: 50%;
  border: 2px solid var(--input-border);
  transition: border var(--t-fast);
}
.on .radio {
  border: 5px solid var(--accent);
}
.pc-title {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.on .pc-title b {
  color: var(--accent);
}
.pc-title .faint {
  font-size: 12px;
}
.use {
  font-size: 12px;
  color: var(--accent);
  opacity: 0;
  transition: opacity var(--t-fast);
}
.pc-head:hover .use {
  opacity: 1;
}
.badge.pin {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.badge.bad {
  background: color-mix(in srgb, var(--bad) 12%, var(--card));
  color: var(--bad);
}
.back-note {
  margin: 0;
  font-size: 12px;
  text-align: center;
}
</style>
