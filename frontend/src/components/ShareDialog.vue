<script setup lang="ts">
// 分享到手机: this computer serves its configuration once, for five
// minutes, to the NextBox that scans the QR code (internal/lanshare).
import { computed, onUnmounted, ref, watch } from 'vue'
import { t } from '../i18n'
import { api, type ShareView } from '../api'
import Modal from './Modal.vue'
import Segmented from './Segmented.vue'
import Icon from './Icon.vue'

const open = defineModel<boolean>({ required: true })
const all = ref<'all' | 'nodes'>('all')
const share = ref<ShareView | null>(null)
const status = ref('')
const error = ref('')
const now = ref(Date.now())
let timer = 0

async function start() {
  error.value = ''
  status.value = 'waiting'
  try {
    share.value = await api.startShare(all.value === 'all')
  } catch (e) {
    share.value = null
    error.value = (e as Error).message
    return
  }
  clearInterval(timer)
  timer = window.setInterval(poll, 1000)
}
async function poll() {
  now.value = Date.now()
  try {
    const s = await api.shareStatus()
    status.value = s.status
    if (s.status && s.status !== 'waiting') clearInterval(timer)
  } catch {
    /* keep the last */
  }
}
function stop() {
  clearInterval(timer)
  api.stopShare()
  share.value = null
}
watch(open, (v) => (v ? start() : stop()))
watch(all, () => open.value && start())
onUnmounted(stop)

const left = computed(() => {
  if (!share.value) return ''
  const s = Math.max(0, Math.round(share.value.expires - now.value / 1000))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
})
const code = computed(() => (share.value ? share.value.code.slice(0, 3) + ' ' + share.value.code.slice(3) : ''))
</script>

<template>
  <Modal v-model="open" :title="t('分享到手机')" :width="420">
    <Segmented
      v-model="all"
      class="what"
      :options="[
        { value: 'all', label: t('全部配置') },
        { value: 'nodes', label: t('只要订阅和节点') },
      ]"
    />
    <p v-if="error" class="danger-note small"><Icon name="warn" :size="13" /> {{ error }}</p>
    <template v-else-if="share">
      <div v-if="status === 'waiting'" class="qr" v-html="share.qr" />
      <div v-else class="result" :class="status">
        <Icon :name="status === 'done' ? 'check' : 'warn'" :size="30" />
        <b>{{ status === 'done' ? t('已发送到手机') : status === 'failed' ? t('配对码输错太多次，这次分享已作废') : t('分享已结束') }}</b>
      </div>
      <p class="how">{{ t('用手机上的 NextBox 扫码（节点页右上角 → 扫码）') }}</p>
      <p class="addr mono faint">{{ share.addrs[0] }}:{{ share.port }} · {{ t('配对码') }} <b class="code">{{ code }}</b></p>
      <p v-if="status === 'waiting'" class="faint small center"><Icon name="clock" :size="12" /> {{ t('{0} 后失效 · 等待手机…', left) }}</p>
      <p class="faint small tip">{{ t('只在同一个局域网可用，传完一次就关闭。第一次分享时 Windows 可能询问防火墙，选「专用网络」允许即可。') }}</p>
    </template>
    <template #footer>
      <button v-if="status && status !== 'waiting'" class="btn" @click="start">{{ t('重新分享') }}</button>
      <span class="spacer" />
      <button class="btn" @click="open = false">{{ status === 'waiting' ? t('停止分享') : t('关闭') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.what {
  margin-bottom: 12px;
}
.qr {
  width: 200px;
  height: 200px;
  margin: 0 auto 8px;
  border-radius: 10px;
  overflow: hidden;
  box-shadow: 0 0 0 1px var(--line);
}
.qr :deep(svg) {
  width: 100%;
  height: 100%;
  display: block;
}
.result {
  height: 200px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--good);
}
.result.failed,
.result.expired,
.result.stopped {
  color: var(--text-2);
}
.how {
  text-align: center;
  margin: 0 0 4px;
  font-size: 13px;
}
.addr {
  text-align: center;
  margin: 0 0 6px;
  font-size: 12px;
}
.code {
  color: var(--accent);
  letter-spacing: 1px;
  font-size: 13px;
}
.center {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  margin: 0 0 8px;
}
.small {
  font-size: 11.5px;
}
.tip {
  margin: 8px 0 0;
  line-height: 1.6;
}
.spacer {
  flex: 1;
}
</style>
