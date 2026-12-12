<script setup lang="ts">
// 订阅专属 DNS: the DNS a subscription names (found when it is added or
// updated) is used for its own nodes. Each subscription has a switch; a DNS
// of one's own can be typed in with 编辑, which few people need.
import HelpTip from '../../components/HelpTip.vue'
import { computed, ref } from 'vue'
import { t } from '../../i18n'
import { api, type Group, type GroupDNS } from '../../api'
import { state } from '../../state'
import { groupName, promptDialog, run } from '../../util'
import Switch from '../../components/Switch.vue'
import Icon from '../../components/Icon.vue'
import Reveal from '../../motion/Reveal.vue'

const subs = computed(() => (state.app?.groups ?? []).filter((g) => g.url))

// those with a DNS first: in use from the subscription, offered but unused,
// set by hand; then those without one, folded into one line (most people
// never give them a DNS of their own). Same rank: the subscriptions' order.
function rank(g: Group): number {
  if (filled(g.dns)) return g.clash?.subDns || g.clash?.subRemote ? 0 : 2
  if (auto(g)) return 0
  return filled(g.suggestedDns) ? 1 : 3
}
const sorted = computed(() => subs.value.map((g, i) => ({ g, i })).sort((a, b) => rank(a.g) - rank(b.g) || a.i - b.i).map((x) => x.g))
const withDns = computed(() => sorted.value.filter((g) => rank(g) < 3))
const without = computed(() => sorted.value.filter((g) => rank(g) === 3))
// a single one is shown as it is: a fold for one row saves nothing
const folds = computed(() => without.value.length > 1)
const unfolded = ref(false)

const filled = (d?: GroupDNS | null) => !!(d && (d.remote || d.resolver))
// nothing set and not turned off: the server it names resolves its node
// names by itself (store.Group.AutoResolver), as Clash clients do
const auto = (g: Group) => !filled(g.dns) && !g.noSubDns && filled(g.suggestedDns)
const autoResolver = (g: Group) => g.suggestedDns?.resolver || g.suggestedDns?.remote || ''
const addrs = (d: GroupDNS) => [d.remote && t('远程 {0}', d.remote), d.resolver && t('节点域名 {0}', d.resolver)].filter(Boolean) as string[]

function status(g: Group): { text: string; lines: string[] } {
  if (filled(g.dns)) {
    const lines = addrs(g.dns!)
    // the subscription's remote DNS is only taken when asked for
    if (g.suggestedDns?.remote && !g.dns?.remote) lines.push(t('订阅提供的远程 {0} 未使用', g.suggestedDns.remote))
    return { text: g.clash?.subDns || g.clash?.subRemote ? t('使用订阅自带的 DNS') : t('手动设置'), lines }
  }
  if (auto(g)) return { text: t('自动使用订阅自带的 DNS 解析节点'), lines: [t('节点域名 {0}', autoResolver(g))] }
  if (filled(g.suggestedDns)) return { text: t('订阅提供了 DNS，未使用'), lines: addrs(g.suggestedDns!) }
  return { text: t('订阅没有提供，使用全局 DNS'), lines: [] }
}

async function toggle(g: Group, on: boolean) {
  if (on && !filled(g.suggestedDns)) return edit(g)
  await run(() => api.useSubscriptionDNS(g.id, on))
}

async function edit(g: Group) {
  const r = await promptDialog(
    t('订阅专属 DNS：{0}', groupName(g)),
    [
      { label: t('专属远程 DNS（留空用全局的远程 DNS）'), value: g.dns?.remote ?? '', placeholder: 'https://dns.example.com/dns-query' },
      { label: t('节点域名解析 DNS（留空用直连 DNS）'), value: g.dns?.resolver ?? '', placeholder: '10.0.0.53' },
    ],
    t('只用于这个订阅的节点：连接它的节点时代替远程 DNS，并用来解析它的节点地址。手动设置后，更新订阅不会再覆盖。'),
  )
  if (r) run(() => api.setGroupDNS(g.id, r[0] ?? '', r[1] ?? ''), t('已保存'))
}
</script>

<template>
  <div class="form-row">
    <div class="label">
      <span>{{ t('订阅专属 DNS') }}<HelpTip :text="t('部分订阅在配置中指定了自己的 DNS 服务器。添加或更新订阅时自动读取，只用于解析该订阅的节点地址，不影响其他域名。机场要求使用私有 DNS 时，请填在这里，不要填在直连 DNS 里：直连 DNS 还负责国内网站和其他机场。')" /></span>
      <span class="hint">{{ t('订阅自带的 DNS，仅用于其节点；机场的私有 DNS 填这里') }}</span>
    </div>
    <div class="control">
      <span v-if="!subs.length" class="faint">{{ t('还没有添加订阅') }}</span>
    </div>
  </div>
  <div v-if="subs.length" class="sd-list">
    <template v-for="(list, part) in [withDns, without]" :key="part">
    <Reveal v-if="list.length" :open="part === 0 || !folds || unfolded">
    <div v-for="g in list" :key="g.id" class="sd">
      <span class="sd-name ellipsis" :title="groupName(g)">{{ groupName(g) }}</span>
      <span class="sd-info">
        <span :class="filled(g.dns) || auto(g) ? 'on' : 'faint'">{{ status(g).text }}</span>
        <span v-for="l in status(g).lines" :key="l" class="mono faint ellipsis" :title="l">{{ l }}</span>
      </span>
      <button class="btn ghost small" @click="edit(g)">{{ t('编辑') }}</button>
      <Switch v-if="filled(g.dns) || filled(g.suggestedDns)" :model-value="filled(g.dns) || auto(g)" @update:model-value="(v: boolean) => toggle(g, v)" />
      <span v-else />
    </div>
    </Reveal>
    </template>
    <button v-if="folds" class="sd-fold" @click="unfolded = !unfolded">
      <span class="faint">{{ withDns.length ? t('其余 {0} 个订阅没有提供 DNS，使用全局 DNS', without.length) : t('{0} 个订阅都没有提供 DNS，使用全局 DNS', without.length) }}</span>
      <span class="grow" />
      <span class="sd-more">{{ unfolded ? t('收起') : t('展开') }}<Icon name="chevron" :size="13" :class="{ up: unfolded }" /></span>
    </button>
  </div>
</template>

<style scoped>
.sd-list {
  margin: 0 0 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  overflow: hidden;
}
.sd {
  display: grid;
  grid-template-columns: minmax(0, 0.8fr) minmax(0, 2fr) auto 40px;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  border-top: 1px solid var(--line);
}
.sd-list > :first-child .sd:first-child {
  border-top: 0;
}
.sd-fold {
  border-top: 1px solid var(--line) !important;
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 9px 12px;
  border: 0;
  background: transparent;
  font: inherit;
  font-size: 12px;
  text-align: left;
  cursor: default;
}
.sd-list > .sd-fold:first-child {
  border-top: 0 !important;
}
.sd-fold:hover {
  background: var(--hover);
}
.sd-fold .grow {
  flex: 1;
}
.sd-more {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--accent);
  font-weight: 700;
  white-space: nowrap;
}
.sd-more :deep(svg) {
  transform: rotate(90deg);
  transition: transform var(--t-base);
}
.sd-more .up {
  transform: rotate(-90deg);
}
.sd-name {
  font-weight: 700;
}
.sd-info {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  font-size: 12px;
}
.sd-info .on {
  color: var(--accent);
  font-weight: 700;
}
.sd-info .mono {
  font-size: 11px;
}
</style>
