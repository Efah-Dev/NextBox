<script setup lang="ts">
// The core's log. Text can be selected and copied: while the mouse selects
// (or a selection is kept) the list stands still, new lines wait, and a bar
// says how many. A right click copies the selection, the line under the
// mouse or every line shown; Ctrl+A selects the log only.
import { t } from '../i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import ContextMenu, { type CtxItem } from '../components/ContextMenu.vue'
import Switch from '../components/Switch.vue'
import Segmented from '../components/Segmented.vue'
import { api, rt } from '../api'
import { patchSettings, state, trimLogs } from '../state'
import { run, toast } from '../util'

const level = ref('all')
const query = ref('')
const follow = ref(true)
const box = ref<HTMLElement>()

function levelOf(line: string): string {
  if (/\b(FATAL|ERROR|PANIC)\b/.test(line)) return 'error'
  if (/\bWARN(ING)?\b/.test(line)) return 'warn'
  if (/\bDEBUG|TRACE\b/.test(line)) return 'debug'
  if (line.includes('[GUI]')) return 'gui'
  return 'info'
}

// how many lines the page keeps (also caps memory, see trimLogs)
const limit = computed({
  get: () => state.app?.settings.logViewLimit || 500,
  set: (v: number) =>
    run(async () => {
      await patchSettings({ logViewLimit: v })
      trimLogs()
    }),
})

const lines = computed(() => {
  const q = query.value.trim().toLowerCase()
  return state.logs
    .map((text, i) => ({ text, i, lv: levelOf(text) }))
    .filter((l) => {
      if (level.value === 'warn' && l.lv !== 'warn' && l.lv !== 'error') return false
      if (level.value === 'error' && l.lv !== 'error') return false
      return !q || l.text.toLowerCase().includes(q)
    })
})

type Line = (typeof lines.value)[number]
// the lines as they were when a selection started (null: live)
const frozen = ref<Line[] | null>(null)
const shown = computed(() => frozen.value ?? lines.value)
const waiting = computed(() => (frozen.value ? Math.max(0, lines.value.length - frozen.value.length) : 0))
let pressing = false

const selectionInLog = () => {
  const sel = window.getSelection()
  if (!sel || sel.isCollapsed || !box.value) return ''
  return box.value.contains(sel.anchorNode) || box.value.contains(sel.focusNode) ? sel.toString() : ''
}
function freeze() {
  if (!frozen.value) frozen.value = [...lines.value]
}
function thaw() {
  if (!frozen.value) return
  frozen.value = null
  nextTick(scrollToEnd)
}
function onPress(e: PointerEvent) {
  if (e.button !== 0) return
  pressing = true
  freeze()
}
function onRelease() {
  if (!pressing) return
  pressing = false
  if (!selectionInLog() && !menu.value) thaw()
}
// a selection cleared elsewhere (a click outside, Esc) lets the log go on
function onSelection() {
  if (frozen.value && !pressing && !menu.value && !selectionInLog()) thaw()
}
function resume() {
  window.getSelection()?.removeAllRanges()
  thaw()
}
function selectAll(e: KeyboardEvent) {
  if (!(e.ctrlKey && e.key.toLowerCase() === 'a') || !box.value) return
  e.preventDefault()
  freeze()
  const r = document.createRange()
  r.selectNodeContents(box.value)
  const sel = window.getSelection()
  sel?.removeAllRanges()
  sel?.addRange(r)
}

// ---- right click
const menu = ref<{ x: number; y: number; items: CtxItem[] } | null>(null)
async function copyText(text: string, done: string) {
  if (!text) return
  ;(await rt.clipboardSet(text)) ? toast(done, 'success') : toast(t('复制失败'), 'error')
}
function openMenu(e: MouseEvent) {
  freeze()
  const selected = selectionInLog()
  const el = (e.target as HTMLElement).closest<HTMLElement>('.line')
  const line = el ? shown.value.find((l) => String(l.i) === el.dataset.i) : undefined
  menu.value = {
    x: e.clientX,
    y: e.clientY,
    items: [
      { label: t('复制选中内容'), icon: 'copy', hint: 'Ctrl+C', disabled: !selected, action: () => copyText(selected, t('已复制')) },
      { label: t('复制这一行'), icon: 'copy', disabled: !line, action: () => copyText(line?.text ?? '', t('已复制这一行')) },
      { label: t('复制显示的全部日志'), icon: 'copy', action: () => copy() },
      { sep: true },
      { label: t('全选'), hint: 'Ctrl+A', action: () => selectAll(new KeyboardEvent('keydown', { key: 'a', ctrlKey: true })) },
    ],
  }
}
function closeMenu() {
  menu.value = null
  if (!selectionInLog()) thaw()
}

function scrollToEnd() {
  if (follow.value && !frozen.value && box.value) box.value.scrollTop = box.value.scrollHeight
}

watch(() => lines.value.length, () => nextTick(scrollToEnd))
document.addEventListener('pointerup', onRelease)
document.addEventListener('selectionchange', onSelection)
onUnmounted(() => {
  document.removeEventListener('pointerup', onRelease)
  document.removeEventListener('selectionchange', onSelection)
})
onMounted(() => nextTick(scrollToEnd))

async function copy() {
  await copyText(shown.value.map((l) => l.text).join('\n'), t('日志已复制'))
}

async function clear() {
  await api.clearLogs()
  state.logs = []
}
</script>

<template>
  <div class="page">
    <main class="content">
      <div class="toolbar">
        <Segmented
          v-model="level"
          class="levels"
          :options="[
            { value: 'all', label: t('全部') },
            { value: 'warn', label: t('警告') },
            { value: 'error', label: t('错误') },
          ]"
        />
        <div class="search">
          <Icon name="search" :size="14" />
          <input v-model="query" class="input" :placeholder="t('搜索日志')" />
        </div>
        <span class="spacer" />
        <select v-model.number="limit" class="select limit" :title="t('日志页最多显示的条数')">
          <option v-for="n in [200, 500, 1000, 2000]" :key="n" :value="n">{{ t('最多 {0} 条', n) }}</option>
        </select>
        <label class="row follow"><span class="muted">{{ t('自动滚动') }}</span><Switch v-model="follow" /></label>
        <button class="btn" @click="copy"><Icon name="copy" /> {{ t('复制') }}</button>
        <button class="btn danger" @click="clear"><Icon name="trash" /> {{ t('清空') }}</button>
      </div>

      <div class="log-wrap">
        <div ref="box" class="card log scroll mono" tabindex="0" @pointerdown="onPress" @contextmenu.prevent="openMenu" @keydown="selectAll">
          <div v-for="l in shown" :key="l.i" class="line" :class="l.lv" :data-i="l.i">{{ l.text }}</div>
          <div v-if="!shown.length" class="empty"><Icon name="logs" :size="40" :stroke="1.5" />{{ t('暂无日志') }}</div>
        </div>
        <Transition name="nb-pop">
          <button v-if="frozen" class="paused" @click="resume">
            <Icon name="pause" :size="13" />
            {{ waiting ? t('选择时暂停刷新，{0} 条新日志', waiting) : t('选择时暂停刷新') }}
            <b>{{ t('继续') }}</b>
          </button>
        </Transition>
      </div>
      <ContextMenu v-if="menu" :items="menu.items" :x="menu.x" :y="menu.y" @close="closeMenu" />
    </main>
  </div>
</template>

<style scoped>
.toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
}
.limit {
  width: 118px;
}
.levels {
  width: 210px;
}
.toolbar .search {
  width: 240px;
}
.follow {
  cursor: default;
  margin-right: 6px;
}
.log-wrap {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.log {
  flex: 1;
  min-height: 0;
  outline: none;
  padding: 12px 14px;
  font-size: 12px;
  line-height: 1.7;
  user-select: text;
  animation: none;
}
.line {
  white-space: pre-wrap;
  word-break: break-all;
  padding: 0 6px;
  border-radius: 3px;
}
.line:hover {
  background: var(--hover);
}
.paused {
  position: absolute;
  left: 50%;
  bottom: 14px;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 7px;
  height: 30px;
  padding: 0 14px;
  border: 1px solid var(--card-border);
  border-radius: 15px;
  background: var(--card);
  box-shadow: 0 6px 20px rgba(10, 30, 70, 0.16);
  color: var(--text-2);
  font: inherit;
  font-size: 12px;
  cursor: default;
  white-space: nowrap;
}
.paused b {
  color: var(--accent);
}
.line.error {
  color: var(--bad);
}
.line.warn {
  color: var(--mid);
}
.line.debug {
  color: var(--text-3);
}
.line.gui {
  color: var(--accent);
}
</style>
