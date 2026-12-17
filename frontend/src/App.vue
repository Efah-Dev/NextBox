<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch, watchEffect } from 'vue'
import TitleBar from './components/TitleBar.vue'
import Notices from './components/Notices.vue'
import DropZone from './components/DropZone.vue'
import { importText } from './importer'
import DialogHost from './components/DialogHost.vue'
import ClashImportDialog from './components/ClashImportDialog.vue'
import UpdateDialog from './components/UpdateDialog.vue'
import SkippedDialog from './components/SkippedDialog.vue'
import { initUpdate } from './appUpdate'
import UnlockDialog from './components/UnlockDialog.vue'
import { initUnlock } from './unlock'
import CountryNotice from './components/CountryNotice.vue'
import LockScreen from './components/LockScreen.vue'
import Home from './views/Home.vue'
import Nodes from './views/Nodes.vue'
import Connections from './views/Connections.vue'
import Logs from './views/Logs.vue'
import Settings from './views/Settings.vue'
import { init, settings, state } from './state'
import { setLang, t } from './i18n'
import { api, rt } from './api'
import { groupName, toast } from './util'
import { editGroupDialog } from './groupEdit'
import { applyLevel } from './theme'

const pages = { home: Home, nodes: Nodes, connections: Connections, logs: Logs, settings: Settings }
const ready = ref(false)

// Switching pages: both pages move at once along the tab bar, the new one in
// from the side of its tab (--dir), with no gap between them. A page's cards
// come in with their entrance animation only the first time it is opened.
const order = Object.keys(pages)
const dir = ref(1)
const again = ref(false)
const seen = new Set<string>()
watch(
  () => state.page,
  (to, from) => {
    dir.value = order.indexOf(to) >= order.indexOf(from) ? 1 : -1
    again.value = seen.has(to)
    seen.add(to)
  },
)
watch(ready, (r) => r && seen.add(state.page))

// With a background picture, the blur behind the side panel of 首页, 节点 and
// 设置 is a layer of its own under the pages: the browser drops a panel's own
// backdrop blur while its page moves, so it came in sharp and blurred late.
// The layer stays while a page with a panel leaves, until it is gone.
const SIDE_PAGES = new Set(['home', 'nodes', 'settings'])
const sideBlur = ref(SIDE_PAGES.has(state.page))
watch(
  () => state.page,
  (to) => {
    if (SIDE_PAGES.has(to)) sideBlur.value = true
  },
)
const afterLeave = () => (sideBlur.value = SIDE_PAGES.has(state.page))
const fatal = ref('')

const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')
const systemDark = ref(darkQuery.matches)
darkQuery.addEventListener('change', (e) => (systemDark.value = e.matches))

// Translations are not reactive: the whole UI is re-rendered (keyed by language)
// when the language changes.
const lang = ref('zh-CN')
watchEffect(() => {
  const l = settings.value?.language ?? 'zh-CN'
  setLang(l)
  lang.value = l
})

// the background picture that has loaded ("" while none has)
const bgLoaded = ref('')

watchEffect(() => {
  // while the appearance is being edited it follows the sliders at once,
  // ahead of the (debounced) save
  const s = settings.value && { ...settings.value, ...(state.look ?? {}) }
  const root = document.documentElement
  const dark = s?.theme === 'dark' || (s?.theme !== 'light' && systemDark.value)
  root.classList.toggle('dark', dark)
  // a background picture (shown once it has loaded: a backup from another
  // computer names one that is not here); it takes the place of Mica
  const bg = !!bgLoaded.value && s?.background === bgLoaded.value
  root.classList.toggle('has-bg', bg)
  if (bg) {
    root.style.setProperty('--bg-image', `url("/nb-background/${s!.background}")`)
    root.style.setProperty('--glass', `${Math.min(100, Math.max(30, s!.backgroundOpacity || 78))}%`)
    root.style.setProperty('--bg-blur', s!.backgroundBlur === 'none' ? '0px' : s!.backgroundBlur === 'strong' ? '24px' : '8px')
  }
  // Mica: the page lets the desktop show through; its tint follows the theme
  root.classList.toggle('mica', !bg && !!(s?.mica && state.app?.micaSupported))
  rt.windowTheme(dark)
  if (s?.accentColor) root.style.setProperty('--accent', s.accentColor)
  // a two-colour theme: --accent-2 is the second colour; with one colour it
  // falls back to a lighter version of the first (style.css)
  const duo = s?.themeStyle === 'duo' && !!s.accentColor2
  root.classList.toggle('duo', duo)
  if (duo) root.style.setProperty('--accent-2', s!.accentColor2!)
  else root.style.removeProperty('--accent-2')
  applyLevel(root, dark, dark ? s?.darkLevel ?? 60 : s?.lightLevel ?? 20)
})

// the background picture as it has loaded (see bgLoaded)
watch(
  () => (state.look?.background ?? settings.value?.background) || '',
  (name) => {
    if (!name) return void (bgLoaded.value = '')
    const img = new Image()
    img.onload = () => (bgLoaded.value = name)
    img.onerror = () => (bgLoaded.value = '')
    img.src = `/nb-background/${name}`
  },
  { immediate: true },
)

onMounted(async () => {
  try {
    await init()
    initUpdate()
    initUnlock()
    rt.on('error', (msg: string) => toast(msg, 'error'))
    rt.on('notice', (n: { text: string; kind: 'info' | 'success' | 'error' }) => toast(n.text, n.kind))
    // a node's server name could not be looked up with the direct DNS: the
    // subscription may need its own (once per subscription and connection)
    rt.on('node-dns-failed', (e: { groupId: number; host: string }) => {
      const g = state.app?.groups.find((x) => x.id === e.groupId)
      if (!g) return
      toast(
        t('无法解析节点地址 {0}。有的机场要求用它自己的 DNS 解析节点，可以给“{1}”单独设置节点域名 DNS，不影响其他订阅。', e.host, groupName(g)),
        'error',
        { label: t('设置'), run: () => editGroupDialog(g) },
      )
    })
    ready.value = true
  } catch (e) {
    fatal.value = (e as Error).message
  }
  // the window shows once this first screen is drawn (it starts hidden)
  await nextTick()
  requestAnimationFrame(() => requestAnimationFrame(() => api.uiReady().catch(() => {})))
})

// Ctrl+V on the home and node pages imports what the clipboard holds; in a
// text field, or with a dialog open, it is an ordinary paste.
async function onKey(e: KeyboardEvent) {
  if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'v') return
  if (!ready.value || state.app?.locked || (state.page !== 'home' && state.page !== 'nodes')) return
  const el = document.activeElement as HTMLElement | null
  if (el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return
  if (document.querySelector('.mask')) return
  e.preventDefault()
  importText(await rt.clipboardGet())
}
onMounted(() => window.addEventListener('keydown', onKey))

onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div :key="lang" class="shell">
    <TitleBar />
    <div class="pages" :class="{ again, 'side-blur': sideBlur }" :style="{ '--dir': dir }">
      <Transition name="page" @after-leave="afterLeave">
        <component :is="pages[state.page]" v-if="ready" :key="state.page" />
        <div v-else-if="fatal" class="page boot">
          <div class="empty"><div class="muted">{{ fatal }}</div></div>
        </div>
      </Transition>
    </div>
    <Notices />
    <DropZone v-if="ready" />
    <DialogHost />
    <UpdateDialog />
    <SkippedDialog />
    <UnlockDialog />
    <ClashImportDialog />
    <CountryNotice />
    <LockScreen v-if="ready && state.app?.locked" />
  </div>
</template>

<style scoped>
.boot {
  align-items: center;
  justify-content: center;
}
</style>
