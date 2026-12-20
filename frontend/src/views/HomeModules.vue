<script setup lang="ts">
// The lower half of the home page, two cards side by side that fill the
// rest of it: the exit and what the node in use unlocks (every service, also
// before a check), and how the traffic of this connection was routed
// (through the proxy or direct, and the steps that carried the most; closed
// connections still count). Connected or not, a card shows the same parts,
// its content centred in the height it gets.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { t } from '../i18n'
import Card from '../components/Card.vue'
import Flag from '../components/Flag.vue'
import ExitPill from '../components/ExitPill.vue'
import { api, rt, type Profile } from '../api'
import { policyInUse, policyMember } from '../policies'
import { onScreen, selectedProfile, settings, state } from '../state'
import { bareName, countryName, nodeCountry } from '../country'
import { exitOf, matchLabel } from '../connRules'
import { agoText, formatBytes } from '../util'
import { checkUnlock, unlockDialog, unlockServices, unlockTest, unlockText } from '../unlock'

const running = computed(() => !!state.app?.running)

// ---- how the traffic of this connection was routed
interface Step {
  step: string // the step's label
  tag: string // its kind (规则集, 场景)
  exit: string // the node, or 直连
  code: string // the node's flag
  direct: boolean
  up: number
  down: number
}
const stepKey = (s: Step) => s.step + '\u0000' + s.exit
const closed = new Map<string, Step>()
const closedRoute = { proxy: 0, direct: 0 }
const seen = new Map<string, Step>()
const steps = ref<Step[]>([])
const route = ref({ proxy: 0, direct: 0 })
function add(m: Map<string, Step>, s: Step) {
  const o = m.get(stepKey(s))
  if (o) {
    o.up += s.up
    o.down += s.down
  } else m.set(stepKey(s), { ...s })
}
async function poll() {
  if (!running.value || !onScreen.value) return
  const res = await api.getConnections().catch(() => null)
  if (!res) return
  const now = new Set<string>()
  for (const c of res.connections) {
    now.add(c.id)
    const m = matchLabel(c)
    const x = exitOf(c)
    seen.set(c.id, { step: m.text, tag: m.tag ?? '', exit: x.text, code: x.code, direct: x.direct, up: c.upload, down: c.download })
  }
  for (const [id, s] of seen) {
    if (now.has(id)) continue
    add(closed, s)
    closedRoute[s.direct ? 'direct' : 'proxy'] += s.up + s.down
    seen.delete(id)
  }
  const all = new Map<string, Step>()
  for (const s of closed.values()) add(all, s)
  const r = { ...closedRoute }
  for (const s of seen.values()) {
    add(all, s)
    r[s.direct ? 'direct' : 'proxy'] += s.up + s.down
  }
  steps.value = [...all.values()].sort((a, b) => b.up + b.down - (a.up + a.down)).slice(0, 5)
  route.value = r
}
watch(running, (on) => {
  if (on) return
  closed.clear()
  closedRoute.proxy = closedRoute.direct = 0
  seen.clear()
  steps.value = []
  route.value = { proxy: 0, direct: 0 }
})
let timer = 0
onMounted(() => {
  poll()
  timer = window.setInterval(poll, 3000)
})
onUnmounted(() => clearInterval(timer))

// the ring: the part of the traffic that went through the proxy, of 100
const routeTotal = computed(() => route.value.proxy + route.value.direct)
const proxyPart = computed(() => (routeTotal.value ? Math.round((route.value.proxy / routeTotal.value) * 100) : 0))
function openRules() {
  state.settingsSection = 'route'
  state.page = 'settings'
}

// ---- the exit, and what the node in use unlocks: the selected node, or the
// member a policy group uses when the connection goes through one
const memberNode = ref<Profile>()
let memberLoad = 0
async function loadMember() {
  const id = policyMember.value?.id
  const mine = ++memberLoad
  const p = id ? await api.getProfile(id).catch(() => undefined) : undefined
  if (mine === memberLoad) memberNode.value = p
}
watch(() => policyMember.value?.id, loadMember, { immediate: true })
// its test and unlock results change with the node lists
let offProfiles: (() => void) | undefined
onMounted(() => (offProfiles = rt.on('profiles', loadMember)))
onUnmounted(() => offProfiles?.())
const node = computed(() => (policyInUse.value ? memberNode.value : selectedProfile.value))
const nodeTitle = computed(() => {
  const n = node.value ? bareName(node.value.name) : ''
  if (policyInUse.value) return n ? `${policyInUse.value.name} → ${n}` : policyInUse.value.name
  return n || t('未选择节点')
})

/** "Cloudflare, Inc." → "Cloudflare": the company forms are left out. */
function shortOrg(org: string) {
  return org
    .replace(/[,.]?\s+(inc|llc|ltd|limited|co|corp|corporation|gmbh|s\.?a|b\.?v|pte|plc|ag|oy|ab|srl|sas|kk)\b\.?/gi, '')
    .replace(/[,.\s]+$/, '')
    .trim()
}
// the exit's network (ASN), on the card's last line next to the check time
const network = computed(() => {
  const e = state.exit
  if (!e?.asn || e.checking) return null
  const org = shortOrg(e.org ?? '')
  return { text: org ? `AS${e.asn} ${org}` : `AS${e.asn}`, full: `AS${e.asn} ${e.org ?? ''}`.trim() }
})
// the exit's country and network, a line of its own on a tall card
const where = computed(() => {
  const e = state.exit
  if (!e?.country || e.checking) return ''
  return [countryName(e.country), network.value?.full].filter(Boolean).join(' · ')
})
// every service, checked or not: the card keeps its shape before a check
const services = computed(() =>
  unlockServices.list.map((sv) => {
    const r = node.value?.unlock?.find((x) => x.service === sv.id)
    return { id: sv.id, name: sv.name, ...(r ? unlockText(r) : { text: t('未检测'), kind: 'u' }) }
  }),
)
</script>

<template>
  <div class="mods">
    <Card :title="t('落地与解锁')" :index="5">
      <template #actions>
        <button v-if="node" class="btn ghost small" :disabled="unlockTest.running" @click="node.unlockAt ? (unlockDialog.node = node.id) : checkUnlock([node.id], node.id)">
          {{ node.unlockAt ? t('详情') : t('检测解锁') }}
        </button>
      </template>
      <ExitPill v-if="running" />
      <!-- a taller card: where the exit is, so the card has no empty middle -->
      <div v-if="running && where" class="where faint ellipsis" :title="where">{{ where }}</div>
      <div v-else class="offline">
        <Flag v-if="node" :code="nodeCountry(node, settings).code" :size="13" />
        <b class="ellipsis" :title="nodeTitle">{{ nodeTitle }}</b>
        <span class="faint">{{ t('连接后检测落地 IP 和地区') }}</span>
      </div>
      <div class="svc">
        <div v-for="x in services" :key="x.id" class="svc-row" :title="x.text">
          <span class="ellipsis">{{ x.name }}</span>
          <span class="state" :class="x.kind">{{ x.text }}</span>
        </div>
      </div>
      <!-- a shorter card: the services as one line of marks -->
      <div class="svc-mini">
        <span v-for="x in services" :key="x.id" class="mini" :class="x.kind" :title="x.name + ' · ' + x.text">{{ x.name }}</span>
      </div>
      <div class="faint foot">
        <span class="ellipsis">{{ node?.unlockAt ? t('{0}检测', agoText(node.unlockAt)) : t('还没有检测过这个节点能解锁哪些服务') }}</span>
        <span v-if="running && network" class="ellipsis asn" :title="t('落地 IP 所属网络：{0}', network.full)">{{ network.text }}</span>
      </div>
    </Card>

    <Card :title="t('分流去向')" :index="6">
      <template #actions><span class="faint small">{{ t('本次连接') }}</span></template>
      <div class="ring-row">
        <svg class="ring" :class="{ idle: !routeTotal }" viewBox="0 0 42 42" role="img" :aria-label="t('走代理 {0}%', proxyPart)">
          <circle cx="21" cy="21" r="15.915" class="ring-direct" />
          <circle v-if="routeTotal" cx="21" cy="21" r="15.915" class="ring-proxy" :stroke-dasharray="proxyPart + ' ' + (100 - proxyPart)" stroke-dashoffset="25" />
          <text x="21" y="21" class="ring-num">{{ routeTotal ? proxyPart + '%' : '—' }}</text>
          <text x="21" y="27.5" class="ring-cap">{{ t('走代理') }}</text>
        </svg>
        <div class="legend">
          <span><i class="dot proxy" />{{ t('代理') }} <b class="mono">{{ routeTotal ? formatBytes(route.proxy) : '—' }}</b></span>
          <span><i class="dot direct" />{{ t('直连') }} <b class="mono">{{ routeTotal ? formatBytes(route.direct) : '—' }}</b></span>
        </div>
      </div>
      <div class="steps">
        <button v-for="x in steps" :key="x.step + x.exit" class="step" :title="t('打开分流规则')" @click="openRules">
          <span v-if="x.tag" class="tag">{{ x.tag }}</span>
          <span class="ellipsis grow">{{ x.step }}</span>
          <span class="to" :class="{ direct: x.direct }">
            <Flag v-if="!x.direct && x.code" :code="x.code" :size="11" inline />{{ x.exit }}
          </span>
          <b class="mono">{{ formatBytes(x.up + x.down) }}</b>
        </button>
        <div v-if="!steps.length" class="no-steps">
          <span class="faint">{{ running ? t('还没有流量') : t('连接后显示用得最多的分流步骤') }}</span>
          <button class="btn ghost small" @click="openRules">{{ t('打开分流规则') }}</button>
        </div>
      </div>
    </Card>
  </div>
</template>

<style scoped>
.ring-row {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-top: 2px;
}
/* the ring takes a share of the card's height (cqh: the card body) */
.ring {
  width: clamp(56px, 42cqh, 132px);
  height: clamp(56px, 42cqh, 132px);
  flex-shrink: 0;
}
.ring circle {
  fill: none;
  stroke-width: 5.5;
  transition: stroke-dasharray var(--t-slow) var(--ease-out);
}
.ring-direct {
  stroke: color-mix(in srgb, var(--good) 70%, var(--card));
}
.ring-proxy {
  stroke: var(--accent);
  stroke-linecap: round;
}
.ring-num {
  font-size: 8px;
  font-weight: 800;
  fill: var(--text);
  text-anchor: middle;
}
.ring-cap {
  font-size: 4.2px;
  fill: var(--text-3);
  text-anchor: middle;
}
.legend {
  display: grid;
  gap: 4px;
  font-size: 12px;
  min-width: 0;
}
.legend b {
  margin-left: 4px;
  font-weight: 700;
}
.dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-right: 6px;
}
.dot.proxy {
  background: var(--accent);
}
.dot.direct {
  background: color-mix(in srgb, var(--good) 70%, var(--card));
}
/* the steps that fit: the rows that do not fit wrap into a second column,
   which is cut off, so no row shows half */
.steps {
  flex: 0 1 auto;
  min-height: 39px;
  display: flex;
  flex-direction: column;
  flex-wrap: wrap;
  align-content: flex-start;
  gap: 2px;
  overflow: hidden;
  padding-top: 8px;
  border-top: 1px solid var(--line);
}
.step {
  width: 100%;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  height: clamp(28px, 3.6vh, 36px);
  padding: 0 6px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text);
  font: inherit;
  font-size: 12px;
  text-align: left;
  cursor: default;
}
.step:hover {
  background: var(--hover);
}
.step .tag {
  flex-shrink: 0;
  font-size: 10.5px;
  font-weight: 700;
  padding: 0 6px;
  border-radius: 5px;
  background: var(--hover);
  color: var(--text-2);
}
.step .to {
  flex-shrink: 0;
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--accent);
  font-weight: 600;
}
.step .to.direct {
  color: var(--good);
}
.step b {
  flex-shrink: 0;
  min-width: 58px;
  text-align: right;
  color: var(--text-2);
  font-weight: 600;
}
/* the rest of the page, whatever its height: the cards adapt (below) */
.mods {
  flex: 1 1 0;
  min-height: 0;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  grid-auto-rows: minmax(0, 1fr);
  gap: 14px;
}
.mods > :deep(.card) {
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.mods :deep(.card-body) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  justify-content: center;
  /* a taller card spreads its rows instead of leaving an empty middle */
  gap: clamp(10px, 5cqh, 22px);
  overflow: hidden;
  container-type: size;
}
/* A shorter card shows less, never cut (.mods in the rules below: they
   must win over the full layout): the services as one line, then
   without the time of the check; the routing card drops its steps. */
.svc-mini {
  display: none;
  flex-wrap: wrap;
  gap: 5px;
  height: 22px;
  overflow: hidden;
}
.mini {
  height: 22px;
  line-height: 22px;
  padding: 0 8px;
  border-radius: 11px;
  font-size: 11px;
  font-weight: 700;
  white-space: nowrap;
  background: var(--hover);
  color: var(--text-3);
}
.mini.y {
  color: var(--good);
  background: color-mix(in srgb, var(--good) 13%, var(--card));
}
.mini.p {
  color: var(--mid);
  background: color-mix(in srgb, var(--mid) 14%, var(--card));
}
.mini.n {
  color: var(--bad);
  background: color-mix(in srgb, var(--bad) 10%, var(--card));
  text-decoration: line-through;
}
/* the heights below are what each layout needs: the node row 36, the six
   services in three rows of 26 (gaps 6), the time line 17, gaps 12. A little
   shorter: no time line and rows of 22; shorter still: one line of marks. */
@container (max-height: 168px) {
  .mods .foot {
    display: none;
  }
  .mods .svc-row {
    height: 22px;
  }
}
@container (max-height: 126px) {
  .mods .svc {
    display: none;
  }
  .mods .svc-mini {
    display: flex;
  }
}
@container (max-height: 70px) {
  .mods .svc-mini {
    display: none;
  }
}
@container (max-height: 150px) {
  .mods .steps {
    display: none;
  }
}
.small {
  font-size: 12px;
}
.offline {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  padding: 0 12px;
  border: 1px dashed var(--line);
  border-radius: var(--radius-sm);
  font-size: 12.5px;
}
.offline b {
  min-width: 0;
}
.offline .faint {
  margin-left: auto;
  flex-shrink: 0;
  font-size: 11.5px;
}
.svc {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: clamp(4px, 2cqh, 10px) 16px;
}
.where {
  display: none;
  font-size: 12px;
  margin-top: -4px;
}
/* tall enough: the exit's place on a line of its own, not in the footer */
@container (min-height: 250px) {
  .mods .where {
    display: block;
  }
  .mods .foot .asn {
    display: none;
  }
}
.svc-row {
  display: flex;
  align-items: center;
  gap: 8px;
  height: clamp(26px, 9cqh, 42px);
  font-size: 12.5px;
}
.svc-row > .ellipsis {
  flex: 1;
}
.state {
  flex-shrink: 0;
  max-width: 60%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  height: 20px;
  line-height: 20px;
  padding: 0 8px;
  border-radius: 10px;
  font-size: 11px;
  font-weight: 700;
  background: var(--hover);
  color: var(--text-3);
}
.state.y {
  color: var(--good);
  background: color-mix(in srgb, var(--good) 13%, var(--card));
}
.state.p {
  color: var(--mid);
  background: color-mix(in srgb, var(--mid) 14%, var(--card));
}
.state.n {
  color: var(--bad);
  background: color-mix(in srgb, var(--bad) 10%, var(--card));
}
.foot {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin: 0;
  font-size: 11.5px;
}
.foot .asn {
  flex-shrink: 1;
  max-width: 55%;
}
.ring.idle .ring-direct {
  stroke: var(--line);
}
.no-steps {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 32px;
  padding: 0 6px;
  font-size: 12px;
}
@media (max-width: 760px) {
  .mods {
    grid-template-columns: minmax(0, 1fr);
  }
}
.grow {
  flex: 1;
}
</style>
