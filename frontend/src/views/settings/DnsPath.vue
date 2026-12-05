<script setup lang="ts">
// 设置 → DNS, at the bottom: the DNS query path. The steps of the DNS rules
// in the order the core goes through them, each with the server that answers
// (api.dnsPath: made by the same code as the config, for the settings being
// edited). One row per step, read left to right: what it matches, a dashed
// wire, the server. Only the wire stretches with the window; when it gets
// narrow the texts are cut short first, nothing wraps. Routing steps next to
// each other that go to the same server are one row. The nodes' own
// addresses are the last line.
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import Card from '../../components/Card.vue'
import { api, type DNSStep, type Settings } from '../../api'
import { state } from '../../state'
import { ruleTitle, sceneInfo } from '../../policies'

const props = defineProps<{ form: Settings }>()

const steps = ref<DNSStep[]>([])
const error = ref('')
let timer = 0
let seq = 0
async function load() {
  const n = ++seq
  try {
    const r = await api.dnsPath(JSON.parse(JSON.stringify(props.form)))
    if (n !== seq) return
    steps.value = r ?? []
    error.value = ''
  } catch (e) {
    if (n === seq) error.value = String((e as Error)?.message ?? e)
  }
}
// the settings being edited (also before they are saved), and the node in use
watch(
  [() => props.form, () => state.app?.selectedId],
  () => {
    clearTimeout(timer)
    timer = window.setTimeout(load, 250)
  },
  { deep: true, immediate: true },
)

interface Row {
  key: string
  title: string
  sub: string
  server: DNSStep['server']
  label: string // the server
  addr: string
  note: string // 经代理, 订阅专属
}

const few = (v?: string[]) => {
  const list = v ?? []
  return list.slice(0, 2).join('、') + (list.length > 2 ? t(' 等 {0} 个', list.length) : '')
}
const sys = (a?: string) => (!a || a === 'local' ? t('系统 DNS') : a)

function entryName(s: DNSStep) {
  if (s.source === 'ads') return t('屏蔽广告')
  if (s.source === 'scene') return sceneInfo(s.scene ?? '').label
  const r = props.form.rules?.[s.index]
  if (!r) return t('规则')
  if (r.kind === 'scene') return sceneInfo(r.values?.[0] ?? '').label
  if (r.kind === 'ads') return t('屏蔽广告')
  return ruleTitle(r)
}

function serverOf(s: DNSStep): Pick<Row, 'label' | 'addr' | 'note'> {
  switch (s.server) {
    case 'direct':
      return { label: t('直连 DNS'), addr: sys(s.addr), note: '' }
    case 'remote':
      return { label: s.sub ? t('订阅专属 DNS') : t('远程 DNS'), addr: sys(s.addr), note: s.proxy ? t('经代理') : '' }
    case 'override':
      return { label: t('指定 DNS'), addr: sys(s.addr), note: s.proxy ? t('经代理') : '' }
    case 'fakeip':
      return { label: 'FakeIP', addr: '', note: '' }
    case 'block':
      return { label: t('拦截'), addr: '', note: '' }
    case 'hosts':
      return { label: t('固定地址'), addr: '', note: '' }
    case 'smart':
      return { label: t('直连 DNS 先试'), addr: '', note: t('不是国内地址就继续') }
  }
}

const routeTitle = (server: string) =>
  server === 'direct' ? t('走直连的分流步骤') : server === 'block' ? t('拦截的分流步骤') : t('走代理的分流步骤')

const rows = computed<Row[]>(() => {
  const out: Row[] = []
  const list = steps.value.filter((s) => s.kind !== 'node')
  for (let i = 0; i < list.length; i++) {
    const s = list[i]
    if (s.kind === 'entry') {
      // the routing steps next to each other that go to the same server
      const names = [entryName(s)]
      while (list[i + 1]?.kind === 'entry' && list[i + 1].server === s.server) names.push(entryName(list[++i]))
      out.push({ key: 'e' + i, title: routeTitle(s.server), sub: names.join(' · '), server: s.server, ...serverOf(s) })
      continue
    }
    const text: Record<string, [string, string]> = {
      hosts: [t('固定地址的域名'), few(s.values)],
      override: [t('DNS 复写'), few(s.values)],
      'fakeip-exclude': [t('FakeIP 排除'), few(s.values)],
      smart: [t('智能解析'), t('其余域名先问直连 DNS，国内地址就用它')],
      fakeip: [t('其余域名'), t('上面都没命中的，先给假 IP，连接时由代理解析')],
      final: s.otherTypes ? [t('其他类型的查询'), t('不是查地址的查询，如 HTTPS、TXT 记录')] : [t('其余域名'), t('上面都没命中的')],
    }
    const [title, sub] = text[s.kind] ?? [s.kind, '']
    out.push({ key: s.kind + i, title, sub, server: s.server, ...serverOf(s) })
  }
  return out
})

const nodeStep = computed(() => steps.value.find((s) => s.kind === 'node'))
const nodeRow = computed(() => {
  const s = nodeStep.value
  if (!s) return null
  return { ...serverOf(s), sub: s.sub ? t('有的订阅或 DNS 复写为节点指定了自己的 DNS') : t('连节点前先解析节点的域名') }
})
</script>

<template>
  <Card :title="t('DNS 查询路径')">
    <template #actions><span class="faint small">{{ t('从上到下，命中就停') }}</span></template>
    <p class="faint hint">{{ t('一个域名按这个顺序找 DNS：左边是它匹配的条件，右边是解析它的 DNS。随上面的设置实时变化。') }}</p>
    <p v-if="error" class="err">{{ error }}</p>
    <div v-else class="path">
      <div v-for="(r, i) in rows" :key="r.key" class="drow">
        <span class="n">{{ i + 1 }}</span>
        <div class="what">
          <b class="ellipsis">{{ r.title }}</b>
          <span v-if="r.sub" class="ellipsis" :title="r.sub">{{ r.sub }}</span>
        </div>
        <span class="wire" />
        <span class="srv" :class="r.server" :title="[r.label, r.addr, r.note].filter(Boolean).join(' · ')">
          <b>{{ r.label }}</b>
          <small v-if="r.addr" class="mono ellipsis">{{ r.addr }}</small>
          <small v-if="r.note" class="note">{{ r.note }}</small>
        </span>
      </div>
      <div v-if="nodeRow" class="drow node">
        <span class="n dot" />
        <div class="what">
          <b class="ellipsis">{{ t('节点地址') }}</b>
          <span class="ellipsis" :title="nodeRow.sub">{{ nodeRow.sub }}</span>
        </div>
        <span class="wire" />
        <span class="srv direct" :title="[nodeRow.label, nodeRow.addr].join(' · ')">
          <b>{{ nodeRow.label }}</b>
          <small v-if="nodeRow.addr" class="mono ellipsis">{{ nodeRow.addr }}</small>
        </span>
      </div>
    </div>
  </Card>
</template>

<style scoped>
.hint {
  margin: 0 0 8px;
  font-size: 12px;
}
.small {
  font-size: 11.5px;
}
.err {
  margin: 0;
  font-size: 12px;
  color: var(--bad);
}
/* a row: number | what it matches | wire | server. The wire takes what is
   left (at least 24 px); the two texts are cut short before it does */
.drow {
  display: grid;
  grid-template-columns: 22px minmax(0, max-content) minmax(24px, 1fr) minmax(0, max-content);
  align-items: center;
  column-gap: 10px;
  min-height: 44px;
  padding: 5px 0;
}
.drow + .drow {
  border-top: 1px dashed var(--line);
}
.drow.node {
  margin-top: 6px;
  padding: 6px 10px;
  border: 0;
  border-radius: var(--radius-sm);
  background: var(--hover);
}
.n {
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: 2px solid var(--line);
  display: grid;
  place-items: center;
  font-size: 11px;
  font-weight: 700;
  color: var(--text-3);
  background: var(--card);
}
.n.dot {
  width: 10px;
  height: 10px;
  margin-left: 6px;
  border: 0;
  background: var(--text-3);
}
.what {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.what b {
  font-size: 12.5px;
}
.what span {
  font-size: 11.5px;
  color: var(--text-3);
}
.wire {
  position: relative;
  height: 2px;
  background: repeating-linear-gradient(90deg, var(--line) 0 6px, transparent 6px 10px);
}
.wire::after {
  content: '';
  position: absolute;
  right: -1px;
  top: -4px;
  border: 5px solid transparent;
  border-left: 7px solid var(--line);
  border-right: 0;
}
.srv {
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 12px;
  white-space: nowrap;
  background: var(--hover);
  color: var(--text-2);
}
.srv b {
  flex-shrink: 0;
}
.srv small {
  font-size: 11px;
  opacity: 0.85;
}
.srv .mono {
  min-width: 0;
}
.srv .note {
  flex-shrink: 0;
}
.srv.direct,
.srv.hosts {
  color: var(--good);
  background: color-mix(in srgb, var(--good) 12%, var(--card));
}
.srv.remote,
.srv.override {
  color: var(--accent);
  background: var(--accent-soft);
}
.srv.fakeip {
  color: var(--accent-2);
  background: color-mix(in srgb, var(--accent-2) 12%, var(--card));
}
.srv.block {
  color: var(--bad);
  background: color-mix(in srgb, var(--bad) 10%, var(--card));
}
.srv.smart {
  color: var(--text);
  background: linear-gradient(90deg, color-mix(in srgb, var(--good) 14%, var(--card)), var(--accent-soft));
}
</style>
