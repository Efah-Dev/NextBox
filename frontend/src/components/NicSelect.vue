<script setup lang="ts">
// The network adapter a node dials through (v2.7): the default one, or an
// adapter of this computer with its addresses, so that one can tell the two
// lines apart. An adapter that is not there now stays listed as such.
import { computed, onMounted, ref } from 'vue'
import { t } from '../i18n'
import { api, type NetInterface } from '../api'

const model = defineModel<string>({ required: true })
const list = ref<NetInterface[]>([])
onMounted(async () => {
  try {
    list.value = (await api.networkInterfaces()) ?? []
  } catch {
    list.value = []
  }
})
const missing = computed(() => !!model.value && !list.value.some((n) => n.name === model.value))
</script>

<template>
  <select v-model="model" class="select">
    <option value="">{{ t('自动（系统默认网卡）') }}</option>
    <option v-for="n in list" :key="n.name" :value="n.name">{{ n.name }}{{ n.addrs.length ? ' · ' + n.addrs.slice(0, 2).join(' · ') : '' }}</option>
    <option v-if="missing" :value="model">{{ t('{0}（现在不在线）', model) }}</option>
  </select>
</template>
