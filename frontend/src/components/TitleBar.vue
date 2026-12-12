<script setup lang="ts">
import { t } from '../i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import Icon from './Icon.vue'
import PawLogo from './PawLogo.vue'
import { state, type Page } from '../state'
import { appUpdate, offered, openUpdate, pillShown } from '../appUpdate'
import { api, rt } from '../api'

const tabs: { id: Page; label: string; icon: string }[] = [
  { id: 'home', label: t('启动'), icon: 'home' },
  { id: 'nodes', label: t('节点'), icon: 'nodes' },
  { id: 'connections', label: t('连接'), icon: 'connections' },
  { id: 'logs', label: t('日志'), icon: 'logs' },
  { id: 'settings', label: t('设置'), icon: 'settings' },
]

// Window dragging and double-click maximise are handled here instead of by
// Wails' built-in drag region. Wails starts a native move loop on the first
// tiny mouse movement after mousedown; on a maximised window that loop eats
// the second click, so "double-click to restore" never arrived. Here the drag
// only starts after the mouse really moves, so both clicks always reach us.
const w = window as any
let lastDown = { t: 0, x: 0, y: 0 }
let press: { x: number; y: number } | null = null

// A maximised window's edges lie on the screen edges, yet Wails still treats
// the outer 6px as resize borders. Double-clicking the title bar at the very
// top of the screen (where the mouse lands when thrown upwards) then started
// a resize that does nothing on a maximised window, instead of restoring it.
// So the resize borders are switched off while maximised.
let maximised = false
async function syncMaximised() {
  maximised = !!(await w.runtime?.WindowIsMaximised?.())
  const flags = w.wails?.flags
  if (!flags) return
  flags.enableResize = !maximised
  if (maximised && flags.resizeEdge) {
    flags.resizeEdge = undefined
    document.documentElement.style.cursor = ''
  }
}

function onMouseDown(e: MouseEvent) {
  if (e.button !== 0 || (e.target as HTMLElement).closest('.tabs, .win')) return
  if (!maximised && w.wails?.flags?.resizeEdge) return // let Wails resize from the top edge
  e.stopPropagation() // keep Wails' own drag handler out of it
  const now = performance.now()
  const near = Math.abs(e.screenX - lastDown.x) < 6 && Math.abs(e.screenY - lastDown.y) < 6
  if (now - lastDown.t < 450 && near) {
    lastDown.t = 0
    press = null
    rt.toggleMaximise()
    return
  }
  lastDown = { t: now, x: e.screenX, y: e.screenY }
  press = { x: e.screenX, y: e.screenY }
}

function onMouseMove(e: MouseEvent) {
  if (!press) return
  if (!(e.buttons & 1)) {
    press = null
    return
  }
  if (Math.abs(e.screenX - press.x) > 4 || Math.abs(e.screenY - press.y) > 4) {
    press = null
    w.WailsInvoke?.('drag')
  }
}

const release = () => (press = null)
onMounted(() => {
  window.addEventListener('mousemove', onMouseMove)
  window.addEventListener('mouseup', release)
  window.addEventListener('resize', syncMaximised)
  syncMaximised()
})
onUnmounted(() => {
  window.removeEventListener('mousemove', onMouseMove)
  window.removeEventListener('mouseup', release)
  window.removeEventListener('resize', syncMaximised)
})

// the white indicator slides to the open page's tab (it does not jump)
const navEl = ref<HTMLElement>()
const pill = ref({ x: 0, w: 0, still: true })
function placePill() {
  const el = navEl.value?.querySelector<HTMLElement>('.tab.active')
  if (!el) return
  pill.value = { x: el.offsetLeft, w: el.offsetWidth, still: pill.value.w === 0 }
}
watch(() => state.page, () => nextTick(placePill))
const navObserver = new ResizeObserver(() => {
  pill.value.still = true // a new language or font: no slide
  placePill()
})
onMounted(() => {
  placePill()
  if (navEl.value) navObserver.observe(navEl.value)
})
onUnmounted(() => navObserver.disconnect())

// W16: a pill that shows while a version is new to the user, downloading or ready (appUpdate.ts)
const updPill = computed(() => {
  if (!pillShown()) return null
  const s = appUpdate.state
  if (s.phase === 'downloading') {
    const p = s.total ? Math.round(((s.done ?? 0) / s.total) * 100) : 0
    return { text: s.total ? p + '%' : t('下载中'), icon: 'download', progress: p }
  }
  if (s.phase === 'ready') return { text: t('重启更新'), icon: 'refresh', progress: undefined as number | undefined }
  return { text: t('新版本 {0}', offered()), icon: 'download', progress: undefined as number | undefined }
})

const modeLabel = { system: t('系统代理'), tun: t('TUN 模式'), '': t('已连接') }
</script>

<template>
  <header class="titlebar" @mousedown.capture="onMouseDown">
    <div class="brand">
      <span class="logo"><PawLogo :size="22" /></span>
      <span class="name">NextBox</span>
      <span
        class="dot"
        :class="state.app?.running ? 'on ' + state.app.proxyMode : ''"
        :title="state.app?.running ? t('已连接 · {0}（绿色：系统代理，红色：TUN 模式）', modeLabel[state.app.proxyMode]) : t('未连接')"
      />
    </div>

    <nav ref="navEl" class="tabs" style="--wails-draggable: no-drag">
      <span class="pill" :class="{ still: pill.still }" :style="{ width: pill.w + 'px', transform: `translateX(${pill.x}px)` }" />
      <button
        v-for="t in tabs"
        :key="t.id"
        class="tab"
        :class="{ active: state.page === t.id }"
        @click="state.page = t.id"
      >
        <Icon :name="t.icon" :size="16" />
        <span>{{ t.label }}</span>

      </button>
    </nav>

    <!-- the update pill shares the third column with the window buttons (as a
         grid item of its own it took the column and pushed them to a new row) -->
    <div class="right">
      <Transition name="nb-swap">
        <button v-if="updPill" class="upd-pill" style="--wails-draggable: no-drag" :title="t('更新 NextBox')" @click="openUpdate">
          <Icon :name="updPill.icon" :size="13" /> {{ updPill.text }}
          <i v-if="updPill.progress !== undefined" class="upd-bar" :style="{ width: updPill.progress + '%' }" />
        </button>
      </Transition>
      <div class="win" style="--wails-draggable: no-drag">
        <button class="win-btn" :title="t('最小化')" @click="rt.minimise()"><Icon name="minus" :size="16" /></button>
        <button class="win-btn" :title="t('最大化')" @click="rt.toggleMaximise()"><Icon name="maximize" :size="14" /></button>
        <button class="win-btn close" :title="t('关闭')" @click="api.closeWindow()"><Icon name="close" :size="16" /></button>
      </div>
    </div>
  </header>
</template>

<style scoped>
.titlebar {
  height: var(--titlebar);
  flex-shrink: 0;
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  padding: 0 6px 0 12px;
  background: linear-gradient(90deg, var(--accent), var(--accent-2));
  color: #fff;
  box-shadow: 0 2px 10px color-mix(in srgb, var(--accent) 30%, transparent);
  z-index: 10;
}

.brand {
  display: flex;
  align-items: center;
  gap: 9px;
  pointer-events: none;
}
.logo {
  width: 30px;
  height: 30px;
  border-radius: 9px;
  background: #fff;
  display: grid;
  place-items: center;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.12);
}
.name {
  font-size: 16px;
  font-weight: 800;
  letter-spacing: 0.02em;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.35);
  transition: background 0.3s, box-shadow 0.3s;
}
.dot.on {
  background: #6dffb0;
  box-shadow: 0 0 0 3px rgba(109, 255, 176, 0.25);
}
.dot.on.tun {
  background: #ff6b6b;
  box-shadow: 0 0 0 3px rgba(255, 107, 107, 0.3);
}

:global(html.mica) .titlebar {
  background: linear-gradient(
    90deg,
    color-mix(in srgb, var(--accent) 88%, transparent),
    color-mix(in srgb, var(--accent-2) 74%, transparent)
  );
}
.tabs {
  position: relative;
  display: flex;
  gap: 4px;
}
.pill {
  position: absolute;
  top: 0;
  left: 0;
  height: 32px;
  border-radius: 16px;
  background: #fff;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.12);
  transition:
    transform var(--t-spring) var(--ease-bounce),
    width var(--t-spring) var(--ease-bounce);
}
.pill.still {
  transition: none;
}
.tab {
  height: 32px;
  padding: 0 16px;
  border-radius: 16px;
  border: none;
  background: transparent;
  color: rgba(255, 255, 255, 0.92);
  font: inherit;
  font-size: 13px;
  font-weight: 700;
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: default;
  position: relative;
  transition:
    background var(--t-fast),
    color var(--t-base),
    transform var(--t-spring) var(--ease-bounce);
}
.tab:hover:not(.active) {
  background: rgba(255, 255, 255, 0.16);
}
.tab:active {
  transform: scale(0.95);
  transition: transform var(--t-press) ease-out;
}
.tab.active {
  color: color-mix(in srgb, var(--accent) 80%, #000);
}

.right {
  justify-self: end;
  display: flex;
  align-items: center;
  min-width: 0;
}
.win {
  display: flex;
  flex: none;
}
.win-btn {
  width: 40px;
  height: 34px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: #fff;
  display: grid;
  place-items: center;
  cursor: default;
  transition: background 0.15s;
}
.win-btn:hover {
  background: rgba(255, 255, 255, 0.18);
}
.win-btn.close:hover {
  background: #e5484d;
}
.upd-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  margin-right: 8px;
  padding: 0 10px;
  border: 0;
  border-radius: 12px;
  font: inherit;
  font-size: 12px;
  font-weight: 700;
  color: var(--accent);
  background: #fff;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.12);
  cursor: default;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  flex: none;
  position: relative;
  overflow: hidden;
}
/* the download's progress, a thin line along the pill's foot */
.upd-bar {
  position: absolute;
  left: 0;
  bottom: 0;
  height: 2px;
  background: var(--accent);
  transition: width 0.25s linear;
}
.upd-pill:hover {
  filter: brightness(0.97);
}
</style>
