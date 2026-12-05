<script setup lang="ts">
// Which list blocks the ads (B11): the built-in one or a well-known
// open-source one, downloaded through the proxy and refreshed daily. The
// list opens below the box (DropSelect).
import { computed, onMounted } from 'vue'
import { t } from '../i18n'
import { adSources, loadAdSources } from '../policies'
import DropSelect from './DropSelect.vue'

defineOptions({ inheritAttrs: false })
const model = defineModel<string | undefined>({ required: true })
onMounted(loadAdSources)
const options = computed(() => adSources.list.map((s) => ({ value: s.id, label: s.id ? s.name : t('内置规则') })))
const value = computed({
  get: () => model.value ?? '',
  set: (v) => (model.value = String(v)),
})
</script>

<template>
  <DropSelect v-model="value" v-bind="$attrs" :options="options" :title="t('广告规则来源')" />
</template>
