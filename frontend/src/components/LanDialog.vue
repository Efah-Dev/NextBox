<script setup lang="ts">
// 局域网分享 on the computer: it always connects out (its firewall never
// stands in the way). "receive" takes what a phone shares; "send" sends to a
// phone waiting to receive. The phones on the network are listed (a
// broadcast); one is picked, or its address typed, and the code it shows
// entered.
import { computed, ref, watch } from 'vue'
import { t } from '../i18n'
import { api, type ShareMeta } from '../api'
import { toast } from '../util'
import Modal from './Modal.vue'
import Icon from './Icon.vue'
import Segmented from './Segmented.vue'

const open = defineModel<boolean>({ required: true })
const props = defineProps<{ mode: 'receive' | 'send' }>()
const emit = defineEmits<{ pick: [path: string] }>()
const found = ref<ShareMeta[]>([])
const picked = ref<ShareMeta | null>(null)
const host = ref('')
const manual = ref(false)
const code = ref('')
const all = ref<'all' | 'nodes'>('all')
const looking = ref(false)
const busy = ref(false)
const error = ref('')

// a device that shares, for receiving; one that waits, for sending
const want = computed(() => (props.mode === 'receive' ? 'share' : 'receive'))
async function look() {
  looking.value = true
  try {
    found.value = ((await api.findShares()) ?? []).filter((m) => (m.mode || 'share') === want.value)
    if (!picked.value || !found.value.some((m) => m.id === picked.value!.id)) picked.value = found.value[0] ?? null
  } catch {
    found.value = []
  } finally {
    looking.value = false
  }
}
watch(open, (v) => {
  if (!v) return
  picked.value = null
  host.value = ''
  code.value = ''
  error.value = ''
  manual.value = false
  look()
})

const hostsOf = (m: ShareMeta) => [m.host, ...(m.addrs ?? []).map((a) => `${a}:${m.port}`).filter((h) => h !== m.host)]
const summary = (m: ShareMeta) =>
  t('{0} 个订阅 · {1} 个节点', m.summary.groups, m.summary.nodes) + (m.summary.policies ? t(' · {0} 个分组代理', m.summary.policies) : '')
const ready = computed(() => (manual.value ? !!host.value.trim() : !!picked.value) && code.value.replace(/\s/g, '').length === 6)

async function go() {
  error.value = ''
  busy.value = true
  const target = manual.value ? host.value.trim() : ''
  const hosts = manual.value || !picked.value ? [] : hostsOf(picked.value)
  const c = code.value.replace(/\s/g, '')
  try {
    if (props.mode === 'receive') {
      const path = await api.receiveShare(target, hosts, c)
      open.value = false
      emit('pick', path)
    } else {
      const msg = await api.sendToPhone(target, hosts, c, all.value === 'all')
      open.value = false
      toast(msg, 'success')
    }
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal v-model="open" :title="mode === 'receive' ? t('从手机接收') : t('发送到手机')" :width="440">
    <p class="faint note">
      {{ mode === 'receive'
        ? t('在手机 NextBox 的「设置 → 备份与恢复 → 分享到电脑」打开分享，再在这里输入手机上显示的配对码。')
        : t('在手机 NextBox 的「设置 → 备份与恢复 → 从电脑接收」，再在这里选中手机、输入它显示的配对码。') }}
    </p>
    <Segmented
      v-if="mode === 'send'"
      v-model="all"
      class="what"
      :options="[
        { value: 'all', label: t('全部配置') },
        { value: 'nodes', label: t('只要订阅和节点') },
      ]"
    />
    <div class="head">
      <span class="faint small">{{ mode === 'receive' ? t('附近正在分享的设备') : t('附近等待接收的手机') }}</span>
      <button class="btn small" :disabled="looking" @click="look"><Icon name="refresh" :size="12" :class="{ spin: looking }" /> {{ t('刷新') }}</button>
    </div>
    <div class="devices">
      <button v-for="m in found" :key="m.id" class="dev" :class="{ on: picked?.id === m.id && !manual }" @click="(picked = m), (manual = false)">
        <Icon :name="m.platform === 'android' ? 'phone' : 'home'" :size="16" />
        <span class="grow"><b>{{ m.device }}</b><span class="faint">{{ m.host }}<template v-if="mode === 'receive'"> · {{ summary(m) }}</template></span></span>
        <Icon v-if="picked?.id === m.id && !manual" name="check" :size="14" class="tick" />
      </button>
      <div v-if="!found.length" class="faint empty">{{ looking ? t('正在查找…') : mode === 'receive' ? t('没找到。请确认手机已打开分享，并且和电脑在同一个局域网') : t('没找到。请确认手机已打开「从电脑接收」，并且和电脑在同一个局域网') }}</div>
    </div>
    <a class="link small" @click="manual = !manual">{{ manual ? t('从列表里选') : t('手动输入地址') }}</a>
    <input v-if="manual" v-model="host" class="input mono full" :placeholder="t('手机上显示的地址，例如 192.168.1.8:47123')" />
    <label class="code-row">
      <span>{{ t('配对码') }}</span>
      <input v-model="code" class="input mono code" maxlength="7" placeholder="000 000" @keydown.enter="ready && go()" />
    </label>
    <p v-if="error" class="danger-note small"><Icon name="warn" :size="13" /> {{ error }}</p>
    <template #footer>
      <button class="btn" @click="open = false">{{ t('取消') }}</button>
      <button class="btn primary" :disabled="busy || !ready" @click="go">
        <Icon :name="mode === 'receive' ? 'download' : 'upload'" :size="14" />
        {{ busy ? (mode === 'receive' ? t('正在接收…') : t('正在发送…')) : mode === 'receive' ? t('接收') : t('发送') }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.note {
  margin: 0 0 12px;
  font-size: 12.5px;
  line-height: 1.6;
}
.what {
  margin-bottom: 12px;
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}
.devices {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 8px;
}
.dev {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--card);
  color: var(--text);
  font: inherit;
  text-align: left;
  cursor: default;
}
.dev.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.grow {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  font-size: 12.5px;
}
.tick {
  color: var(--accent);
}
.empty {
  padding: 12px 0;
  text-align: center;
  font-size: 12px;
}
.link {
  color: var(--accent);
  cursor: pointer;
}
.full {
  width: 100%;
  margin-top: 6px;
}
.code-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 12px;
  font-size: 13px;
}
.code {
  flex: 1;
  letter-spacing: 4px;
  font-size: 15px;
}
.small {
  font-size: 12px;
}
.danger-note {
  display: flex;
  gap: 6px;
  align-items: center;
}
</style>
