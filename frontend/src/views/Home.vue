<script setup lang="ts">
import { t } from '../i18n'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import Card from '../components/Card.vue'
import Icon from '../components/Icon.vue'
import Switch from '../components/Switch.vue'
import Segmented from '../components/Segmented.vue'
import Sparkline from '../components/Sparkline.vue'
import Flag from '../components/Flag.vue'
import ExitPill from '../components/ExitPill.vue'
import { bareName, countryTitle, nodeCountry } from '../country'
import { api, rt } from '../api'
import { askNewClash } from '../clashImport'
import { policies, refreshPolicies } from '../policies'
import { currentGroup, nodesAdded, patchSettings, selectedProfile, settings, sortChosen, state, testNodes } from '../state'
import { formatBytes, formatDuration, formatSpeed, groupName, latencyClass, latencyText, run, serverOf, toast, typeName } from '../util'

const busy = ref(false)
// a policy group used for the connection, and the member it uses
const policyInUse = computed(() => (state.app?.selectedPolicy ? policies.list.find((p) => p.id === state.app!.selectedPolicy) : undefined))
const policyMember = computed(() => {
  const p = policyInUse.value
  return p?.nodes.find((n) => n.id === (p.now || p.selected)) ?? (p?.mode === 'select' ? p.nodes[0] : undefined)
})
watch(
  () => [state.app?.selectedPolicy, state.app?.runningId, state.app?.running],
  () => state.app?.selectedPolicy && refreshPolicies(),
  { immediate: true },
)
const heroCountry = computed(() => (selectedProfile.value ? nodeCountry(selectedProfile.value, settings.value) : { code: '', how: '' as const }))
const now = ref(Date.now())
const session = ref({ up: 0, down: 0, count: 0 })

const running = computed(() => !!state.app?.running)
const uptime = computed(() => (running.value ? formatDuration(now.value - (state.app?.startedAt ?? now.value)) : '--:--'))

const routeMode = computed({
  get: () => settings.value?.routeMode ?? 'global',
  set: (v) => {
    // the first switch to rule mode explains what it does out of the box
    const tip = v === 'rule' && !settings.value?.ruleTipShown
    run(() => patchSettings(tip ? { routeMode: 'rule', ruleTipShown: true } : { routeMode: v as any }))
    ruleTip.value = tip
  },
})
const ruleTip = ref(false)
function openRules() {
  ruleTip.value = false
  state.settingsSection = 'route'
  state.page = 'settings'
}

// Results of the connect button, shown in the log card (bottom left) rather
// than as a toast over the button itself.
const message = ref<{ text: string; kind: 'ok' | 'bad' | 'plain'; seq: number } | null>(null)
let messageTimer = 0
function say(text: string, kind: 'ok' | 'bad' | 'plain') {
  clearTimeout(messageTimer)
  const seq = (message.value?.seq ?? 0) + 1
  message.value = { text, kind, seq }
  // failures stay until closed
  if (kind !== 'bad') messageTimer = window.setTimeout(() => (message.value = null), 3000)
}
const tun = computed({
  get: () => !!settings.value?.tunEnabled,
  set: (v) => {
    if (v && !state.app?.elevated && !state.app?.serviceReady) {
      // both ways to get the rights are explained there
      toast(t('TUN 模式需要管理员权限：请安装服务模式，或以管理员身份运行。'), 'info')
      state.settingsSection = 'tun'
      state.page = 'settings'
      return
    }
    run(() => patchSettings({ tunEnabled: v }))
  },
})

async function toggle() {
  if (busy.value) return
  busy.value = true
  const started = Date.now()
  try {
    if (running.value) {
      await api.disconnect()
      say(t('已断开'), 'plain')
    } else {
      await api.connect()
      say(t('已连接 · 用时 {0} 秒', ((Date.now() - started) / 1000).toFixed(1)), 'ok')
    }
  } catch (e) {
    say(t('连接失败：') + (e as Error).message.split('\n')[0], 'bad')
  } finally {
    busy.value = false
  }
}

async function importClipboard() {
  const text = await rt.clipboardGet()
  if (!text?.trim()) return toast(t('剪贴板是空的'), 'error')
  if (await run(() => api.importText(text, state.app!.currentGroupId), (m) => m)) nodesAdded()
}

// the nodes keep their order; new ones are added at the end
async function updateAll() {
  const ok = await run(() => api.updateAllSubscriptions(), (m) => m)
  if (ok !== undefined) askNewClash((state.app?.groups ?? []).map((g) => g.id))
}

async function testCurrentGroup() {
  const ids = state.profiles.map((p) => p.id)
  if (!(await sortChosen(ids.length))) return
  run(() => testNodes(ids), t('开始测延迟：') + groupName(currentGroup.value))
  state.page = 'nodes'
}

// The log card shows exactly as many whole lines as fit its current height:
// a ResizeObserver recomputes the count whenever the window is resized.
const LOG_LINE_PX = 20 // keep in sync with .mini-log line-height
const logBox = ref<HTMLElement>()
const fitLines = ref(6)
const recentLogs = computed(() => state.logs.slice(-fitLines.value))
const resizeObserver = new ResizeObserver(() => {
  if (logBox.value) fitLines.value = Math.max(1, Math.floor(logBox.value.clientHeight / LOG_LINE_PX))
})

const quick = [
  { key: 'allowLan', label: t('允许局域网连接'), icon: 'nodes' },
  { key: 'blockAds', label: t('屏蔽广告'), icon: 'shield' },
  { key: 'autoStart', label: t('开机自启'), icon: 'power' },
  { key: 'logToFile', label: t('记录日志到文件'), icon: 'logs' },
] as const
const quickValue = (key: (typeof quick)[number]['key']) => !!settings.value?.[key]
const setQuick = (key: (typeof quick)[number]['key'], v: boolean) => run(() => patchSettings({ [key]: v }))
// '连 接' only differs from '连接' (the Connections page) to get its own
// translation; the space is not shown.
const connectLabel = t('连 接').replace(/\s+/g, '')
const modeText = computed(() => {
  if (settings.value?.tunEnabled) return t('TUN 模式')
  return settings.value?.systemProxy ? t('系统代理') : t('仅本地端口')
})

let timer = 0
async function poll() {
  now.value = Date.now()
  if (!running.value) return
  if (Math.floor(now.value / 1000) % 2 !== 0) return
  const c = await api.getConnections().catch(() => null)
  if (c) session.value = { up: c.uploadTotal, down: c.downloadTotal, count: c.connections.length }
}
onMounted(() => {
  timer = window.setInterval(poll, 1000)
  if (logBox.value) resizeObserver.observe(logBox.value)
})
onUnmounted(() => {
  clearInterval(timer)
  resizeObserver.disconnect()
})
</script>

<template>
  <div class="page">
    <aside class="side">
      <div>
        <div class="side-title">{{ t('当前节点') }}</div>
        <div class="hero" @click="state.page = 'nodes'">
          <template v-if="policyInUse">
            <div class="row">
              <span class="badge"><Icon name="layers" :size="11" />{{ t('分组代理') }}</span>
              <span class="faint small">{{ policyInUse.mode === 'auto' ? t('自动选最快') : t('手动选择') }}</span>
            </div>
            <div class="hero-name">
              <span class="ellipsis" :title="policyInUse.name">{{ policyInUse.name }}</span>
            </div>
            <div class="hero-server faint ellipsis">
              <template v-if="policyMember">→ {{ bareName(policyMember.name) }} · <span :class="latencyClass(policyMember.latency)">{{ latencyText(policyMember.latency) }}</span></template>
              <template v-else>{{ t('{0} 个节点', policyInUse.nodes.length) }}</template>
            </div>
          </template>
          <template v-else-if="selectedProfile">
            <div class="row">
              <span v-if="selectedProfile.type === 'chain'" class="badge chain"><Icon name="route" :size="11" />{{ t('链式') }}</span>
              <span v-else class="badge">{{ typeName(selectedProfile.type) }}</span>
              <span class="lat" :class="latencyClass(selectedProfile.latency)">{{ latencyText(selectedProfile.latency) }}</span>
            </div>
            <div class="hero-name">
              <Flag :code="heroCountry.code" :title="countryTitle(heroCountry, settings)" :size="18" />
              <span class="ellipsis" :title="selectedProfile.name">{{ bareName(selectedProfile.name) }}</span>
            </div>
            <div v-if="selectedProfile.type === 'chain'" class="hero-server faint ellipsis">
              {{ selectedProfile.members?.map((m) => (m.name ? bareName(m.name) : t('已失效'))).join(' → ') }}
            </div>
            <div v-else class="hero-server faint mono ellipsis">{{ serverOf(selectedProfile.outbound) }}</div>
          </template>
          <template v-else>
            <div class="hero-name muted">{{ t('尚未选择节点') }}</div>
            <div class="faint">{{ t('点击这里去选择一个节点') }}</div>
          </template>
          <Icon class="hero-go" name="chevron" :size="16" />
        </div>
      </div>

      <div>
        <div class="side-title">{{ t('路由模式') }}</div>
        <div class="mode-wrap">
          <Segmented
            v-model="routeMode"
            :options="[
              { value: 'global', label: t('全局代理') },
              { value: 'rule', label: t('规则分流') },
              { value: 'direct', label: t('全部直连') },
            ]"
          />
          <Transition name="nb-pop">
            <div v-if="ruleTip" class="rule-tip">
              <b>{{ t('已切换到规则分流') }}</b>
              <p>{{ t('默认绕过中国大陆的网站和 IP，其余走代理，无需配置。有其他需求可以自己添加规则。') }}</p>
              <div class="rule-tip-actions">
                <button class="btn ghost small" @click="ruleTip = false">{{ t('知道了') }}</button>
                <button class="btn primary small" @click="openRules">{{ t('添加规则') }}</button>
              </div>
            </div>
          </Transition>
        </div>
        <button v-if="routeMode === 'rule'" class="mode-hint link" :title="t('打开分流规则')" @click="openRules">
          {{ t('按自定义规则分流') }}<Icon name="chevron" :size="11" />
        </button>
        <p v-else class="mode-hint faint">{{ routeMode === 'global' ? t('全部流量走代理') : t('不使用代理') }}</p>
      </div>

      <div>
        <div class="side-title">{{ t('快捷设置') }}</div>
        <div class="toggles">
          <div class="toggle" @click="tun = !tun">
            <Icon name="tun" :size="16" />
            <span class="toggle-label">{{ t('TUN 模式') }}</span>
            <button v-if="!state.app?.elevated && !state.app?.serviceReady" class="admin-link" :title="t('TUN 模式需要管理员权限')" @click.stop="run(() => api.restartAsAdmin())">
              <Icon name="admin" :size="13" /> {{ t('提权') }}
            </button>
            <Switch v-model="tun" @click.stop />
          </div>
          <div v-for="q in quick" :key="q.key" class="toggle" @click="setQuick(q.key, !quickValue(q.key))">
            <Icon :name="q.icon" :size="16" />
            <span class="toggle-label">{{ q.label }}</span>
            <Switch :model-value="quickValue(q.key)" @update:model-value="setQuick(q.key, $event)" @click.stop />
          </div>
        </div>
      </div>

      <div class="spacer" />

      <button class="launch" :class="{ on: running }" :disabled="busy" @click="toggle">
        <span class="launch-main">{{ busy ? t('请稍候') : running ? t('断开连接') : connectLabel }}</span>
        <span class="launch-sub ellipsis">
          {{ running ? t('{0} · 已运行 {1}', modeText, uptime) : selectedProfile?.name ?? (routeMode === 'direct' ? t('直连模式') : t('请先选择节点')) }}
        </span>
      </button>
    </aside>

    <main class="content home-content">
      <Card v-if="state.app && !state.app.coreFound" :title="t('未找到 sing-box 内核')" :index="0">
        <p class="muted" style="margin: 0 0 12px; line-height: 1.7">
          {{ t('请把 sing-box 1.12 或更新版本的可执行文件放到：') }}<br />
          <span class="mono">{{ state.app.corePath }}</span>
        </p>
        <button class="btn primary" @click="run(() => api.openCoreDir())"><Icon name="folder" /> {{ t('打开内核目录') }}</button>
      </Card>

      <div class="grid-2">
        <Card :title="t('实时速度')" :index="1">
          <div class="speeds">
            <div class="speed">
              <span class="speed-label"><Icon name="down" :size="14" /> {{ t('下载') }}</span>
              <span class="speed-value">{{ formatSpeed(state.traffic.down) }}</span>
            </div>
            <div class="speed up">
              <span class="speed-label"><Icon name="up" :size="14" /> {{ t('上传') }}</span>
              <span class="speed-value">{{ formatSpeed(state.traffic.up) }}</span>
            </div>
          </div>
          <Sparkline :up="state.traffic.history.map((h) => h.up)" :down="state.traffic.history.map((h) => h.down)" />
        </Card>

        <Card :title="t('本次会话')" :index="2">
          <div class="stats">
            <div class="stat"><span class="faint">{{ t('状态') }}</span><b :class="running ? 'ok' : ''">{{ running ? t('已连接') : t('未连接') }}</b></div>
            <div class="stat"><span class="faint">{{ t('运行时长') }}</span><b class="mono">{{ uptime }}</b></div>
            <div class="stat"><span class="faint">{{ t('总下载') }}</span><b>{{ formatBytes(session.down) }}</b></div>
            <div class="stat"><span class="faint">{{ t('总上传') }}</span><b>{{ formatBytes(session.up) }}</b></div>
            <div class="stat"><span class="faint">{{ t('活动连接') }}</span><b>{{ running ? session.count : 0 }}</b></div>
            <div class="stat">
              <span class="faint">{{ t('代理端口') }}</span>
              <b class="mono">{{ settings?.listenAddress }}:{{ settings?.mixedPort }}</b>
            </div>
          </div>
        </Card>
      </div>

      <Card :title="t('快捷操作')" :index="3">
        <div class="actions">
          <button class="action" @click="importClipboard">
            <Icon name="clipboard" :size="17" /><span>{{ t('从剪贴板导入') }}</span>
          </button>
          <button class="action" @click="updateAll">
            <Icon name="refresh" :size="17" /><span>{{ t('更新全部订阅') }}</span>
          </button>
          <button class="action" :disabled="!state.profiles.length" @click="testCurrentGroup">
            <Icon name="zap" :size="17" /><span>{{ t('测试当前分组') }}</span>
          </button>
          <button class="action" @click="run(() => api.openDataDir())">
            <Icon name="folder" :size="17" /><span>{{ t('打开数据目录') }}</span>
          </button>
        </div>
      </Card>

      <Card :title="t('最近日志')" :index="4" class="grow">
        <template #actions>
          <button class="btn ghost small" @click="state.page = 'logs'">{{ t('查看全部') }} <Icon name="chevron" :size="12" /></button>
        </template>
        <div ref="logBox" class="mini-log mono">
          <div v-for="(l, i) in recentLogs" :key="i" class="ellipsis">{{ l }}</div>
          <div v-if="!recentLogs.length" class="faint">{{ t('暂无日志') }}</div>
        </div>
        <div class="log-foot">
          <Transition name="msg">
            <span v-if="message" :key="message.seq" class="msg" :class="message.kind" role="status" :title="message.text">
              <Icon v-if="message.kind === 'ok'" name="check" :size="13" :stroke="2.6" />
              <Icon v-else-if="message.kind === 'bad'" name="warn" :size="13" />
              <span class="ellipsis">{{ message.text }}</span>
              <template v-if="message.kind === 'bad'">
                <button class="msg-link" @click="state.page = 'logs'">{{ t('查看日志') }}</button>
                <button class="msg-x" :title="t('关闭')" @click="message = null"><Icon name="close" :size="12" /></button>
              </template>
            </span>
          </Transition>
          <span class="spacer" />
          <ExitPill v-if="running" />
        </div>
      </Card>
    </main>
  </div>
</template>

<style scoped>
.hero {
  position: relative;
  padding: 14px 34px 14px 14px;
  border-radius: var(--radius);
  background: var(--card);
  border: 1px solid var(--card-border);
  box-shadow: var(--shadow);
  cursor: default;
  display: flex;
  flex-direction: column;
  gap: 6px;
  transition: border-color 0.2s, box-shadow 0.2s;
}
.hero:hover {
  border-color: var(--accent-line);
  box-shadow: var(--shadow-hover);
}
.hero-name {
  font-size: 15px;
  font-weight: 700;
  line-height: 1.35;
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}
.hero-name .ellipsis {
  min-width: 0;
}
.badge.chain {
  gap: 3px;
  background: var(--accent);
  color: #fff;
}
.hero-server {
  font-size: 11px;
}
.hero-go {
  position: absolute;
  right: 12px;
  top: 50%;
  margin-top: -8px;
  color: var(--text-3);
}
.toggles {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.toggle {
  height: 34px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 6px 0 10px;
  border-radius: var(--radius-sm);
  color: var(--text-2);
  cursor: default;
}
.toggle:hover {
  background: var(--hover);
}
.toggle-label {
  flex: 1;
  min-width: 0;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.admin-link {
  flex-shrink: 0;
  white-space: nowrap;
  height: 22px;
  padding: 0 6px;
  border-radius: 11px;
  border: none;
  background: var(--accent-soft);
  color: var(--accent);
  font: inherit;
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 3px;
  cursor: default;
}
.admin-link:hover {
  text-decoration: underline;
}

.speeds {
  display: flex;
  gap: 24px;
  margin-bottom: 6px;
}
.speed {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.speed-label {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--accent);
}
.speed.up .speed-label {
  color: var(--chart-up);
}
.speed-value {
  font-size: 22px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.stats {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 9px 16px;
}
.stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.stat span {
  font-size: 12px;
}
.stat b {
  font-size: 15px;
  font-variant-numeric: tabular-nums;
}
.stat b.ok {
  color: var(--good);
}

.actions {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 10px;
}
/* the same control look as .btn (style.css), larger */
.action {
  height: 46px;
  border-radius: var(--radius);
  border: 0;
  background: var(--fill);
  box-shadow: inset 0 0 0 1px var(--stroke), inset 0 -1px 0 var(--stroke-bottom);
  color: var(--text-2);
  font: inherit;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  cursor: default;
  transition:
    background var(--t-fast),
    color var(--t-fast),
    transform var(--t-spring) var(--ease-bounce);
}
.action:hover {
  background: var(--fill-hover);
  color: var(--text);
}
.action:active {
  background: var(--fill-press);
  transform: scale(0.96);
  transition:
    background var(--t-press),
    transform var(--t-press) ease-out;
}
.action:disabled {
  opacity: 0.5;
  pointer-events: none;
}
.action span {
  color: var(--text);
  font-size: 12px;
}
.action:hover span {
  color: var(--accent);
}

/* the log card takes the remaining height; newest lines stay at the bottom */
/* Home never scrolls: every card fits the window and the log card takes the
   rest, its bottom edge lining up with the launch button on the left. */
.home-content {
  overflow: hidden;
  padding-bottom: 16px;
}
.grow {
  flex: 1 1 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.grow :deep(.card-body) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.mini-log {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  font-size: 11.5px;
  line-height: 20px;
  color: var(--text-2);
}
.mini-log > div {
  height: 20px;
}
/* connect results (left) and the exit pill (right) share one row, which is
   always there so the log above does not jump */
.log-foot {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 30px;
  margin-top: 6px;
}
.msg {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: 28px;
  padding: 0 11px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: color-mix(in srgb, var(--good) 13%, var(--card));
  color: var(--good);
}
.msg.bad {
  background: color-mix(in srgb, var(--bad) 12%, var(--card));
  color: var(--bad);
  padding-right: 5px;
}
.msg.plain {
  background: var(--hover);
  color: var(--text-2);
}
.msg-link,
.msg-x {
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  font-weight: 600;
  cursor: default;
  padding: 2px 4px;
  border-radius: 5px;
  white-space: nowrap;
}
.msg-link {
  text-decoration: underline;
}
.msg-x {
  display: grid;
  place-items: center;
}
.msg-x:hover {
  background: color-mix(in srgb, var(--bad) 14%, transparent);
}
.msg-enter-active,
.msg-leave-active {
  transition: opacity 0.22s, transform 0.22s;
}
.msg-leave-active {
  position: absolute;
  left: 0;
  max-width: 60%;
}
.msg-enter-from {
  opacity: 0;
  transform: translateY(6px);
}
.msg-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}
.mode-wrap {
  position: relative;
}
.mode-hint {
  margin: 6px 4px 0;
  font-size: 11.5px;
}
.mode-hint.link {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 1px 6px;
  margin-left: -2px;
  border: 0;
  border-radius: 6px;
  background: none;
  color: var(--text-3);
  font: inherit;
  font-size: 11.5px;
  cursor: default;
}
.mode-hint.link:hover {
  color: var(--accent);
  background: var(--hover);
}
.rule-tip {
  position: absolute;
  top: calc(100% + 10px);
  left: 0;
  right: 0;
  z-index: 5;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--card);
  border: 1px solid var(--accent-line);
  box-shadow: var(--shadow-hover);
  font-size: 12.5px;
}
.rule-tip::before {
  content: '';
  position: absolute;
  top: -6px;
  left: 50%;
  width: 10px;
  height: 10px;
  background: var(--card);
  border-left: 1px solid var(--accent-line);
  border-top: 1px solid var(--accent-line);
  transform: translateX(-50%) rotate(45deg);
}
.rule-tip p {
  margin: 4px 0 0;
  color: var(--text-2);
  line-height: 1.6;
}
.rule-tip-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
  margin-top: 10px;
}
</style>
