<script setup lang="ts">
// Binds several nodes to one network adapter at once (multi-select).
import { ref, watch } from 'vue'
import { t } from '../i18n'
import { api } from '../api'
import { run } from '../util'
import Modal from './Modal.vue'
import NicSelect from './NicSelect.vue'

const open = defineModel<boolean>({ required: true })
const props = defineProps<{ ids: number[] }>()
const emit = defineEmits<{ done: [] }>()
const nic = ref('')
watch(open, (v) => v && (nic.value = ''))

async function apply() {
  const ok = await run(async () => {
    await api.setNodesInterface(props.ids, nic.value)
    return true
  }, nic.value ? t('已绑定到 {0}', nic.value) : t('已改回自动'))
  if (!ok) return
  open.value = false
  emit('done')
}
</script>

<template>
  <Modal v-model="open" :title="t('出站网卡')" :width="460">
    <p class="faint note">{{ t('选中的 {0} 个节点都从这块网卡连接。只在开着 TUN 时需要：系统代理模式下，连接本来就按系统路由表选网卡。', ids.length) }}</p>
    <NicSelect v-model="nic" />
    <template #footer>
      <button class="btn" @click="open = false">{{ t('取消') }}</button>
      <button class="btn primary" @click="apply">{{ t('应用') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.note {
  margin: 0 0 12px;
  font-size: 12.5px;
}
.select {
  width: 100%;
}
</style>
