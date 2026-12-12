<script setup lang="ts">
// 从手机接收: the phones sharing on this network are listed (a broadcast);
// one is picked, or its address typed, and the code it shows entered. The
// backup then opens in the usual import dialog.
import { onMounted, ref, watch } from 'vue'
import { t } from '../i18n'
import { api, type ShareMeta } from '../api'
import Modal from './Modal.vue'
import Icon from './Icon.vue'

const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ pick: [path: string] }>()
const found = ref<ShareMeta[]>([])
const host = ref('')
const manual = ref(false)
const code = ref('')
const looking = ref(false)
const busy = ref(false)
const error = ref('')

async function look() {
  looking.value = true
  try {
    found.value = (await api.findShares()) ?? []
    if (found.value.length && !found.value.some((m) => m.host === host.value)) host.value = found.value[0].host
  } catch {
    found.value = []
  } finally {
    looking.value = false
  }
}
watch(open, (v) => {
  if (!v) return
  host.value = ''
  code.value = ''
  error.value = ''
  manual.value = false
  look()
})
onMounted(() => open.value && look())

const summary = (m: ShareMeta) =>
  t('{0} 个订阅 · {1} 个节点', m.summary.groups, m.summary.nodes) + (m.summary.policies ? t(' · {0} 个分组代理', m.summary.policies) : '')

async function receive() {
  error.value = ''
  busy.value = true
  try {
    const path = await api.receiveShare(host.value.trim(), code.value.replace(/\s/g, ''))
    open.value = false
    emit('pick', path)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal v-model="open" :title="t('从手机接收')" :width="440">
    <p class="faint note">{{ t('在手机 NextBox 的「设置 → 数据与备份 → 分享到电脑」打开分享，再在这里输入手机上显示的配对码。') }}</p>
    <div class="head">
      <span class="faint small">{{ t('附近正在分享的设备') }}</span>
      <button class="btn small" :disabled="looking" @click="look"><Icon name="refresh" :size="12" :class="{ spin: looking }" /> {{ t('刷新') }}</button>
    </div>
    <div class="devices">
      <button v-for="m in found" :key="m.id" class="dev" :class="{ on: host === m.host && !manual }" @click="(host = m.host), (manual = false)">
        <Icon :name="m.platform === 'android' ? 'phone' : 'home'" :size="16" />
        <span class="grow"><b>{{ m.device }}</b><span class="faint">{{ m.host }} · {{ summary(m) }}</span></span>
        <Icon v-if="host === m.host && !manual" name="check" :size="14" class="tick" />
      </button>
      <div v-if="!found.length" class="faint empty">{{ looking ? t('正在查找…') : t('没找到。请确认手机已打开分享，并且和电脑在同一个局域网') }}</div>
    </div>
    <a class="link small" @click="(manual = !manual), (host = manual ? '' : found[0]?.host ?? '')">{{ manual ? t('从列表里选') : t('手动输入地址') }}</a>
    <input v-if="manual" v-model="host" class="input mono full" :placeholder="t('手机上显示的地址，例如 192.168.1.8:47123')" />
    <label class="code-row">
      <span>{{ t('配对码') }}</span>
      <input v-model="code" class="input mono code" maxlength="7" placeholder="000 000" @keydown.enter="receive" />
    </label>
    <p v-if="error" class="danger-note small"><Icon name="warn" :size="13" /> {{ error }}</p>
    <template #footer>
      <button class="btn" @click="open = false">{{ t('取消') }}</button>
      <button class="btn primary" :disabled="busy || !host || code.replace(/\s/g, '').length !== 6" @click="receive">
        <Icon name="download" :size="14" /> {{ busy ? t('正在接收…') : t('接收') }}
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
</style>
