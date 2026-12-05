<script setup lang="ts">
// The unlock results of one node (unlock.ts): one row per service.
import { computed } from 'vue'
import { t } from '../i18n'
import Modal from './Modal.vue'
import Icon from './Icon.vue'
import { state } from '../state'
import { checkUnlock, serviceName, unlockDialog, unlockServices, unlockTest, unlockText } from '../unlock'
import { agoText } from '../util'
import { bareName } from '../country'

const open = computed({
  get: () => unlockDialog.node !== 0,
  set: (v) => {
    if (!v) unlockDialog.node = 0
  },
})
const node = computed(() => state.profiles.find((p) => p.id === unlockDialog.node))
const checking = computed(() => unlockTest.running && (unlockTest.current === unlockDialog.node || unlockTest.names.has(unlockDialog.node)))
const rows = computed(() => {
  const res = node.value?.unlock ?? []
  return unlockServices.list.map((s) => {
    const r = res.find((x) => x.service === s.id)
    return { id: s.id, name: serviceName(s.id), ...(r ? unlockText(r) : { text: '—', kind: '' }) }
  })
})
</script>

<template>
  <Modal v-model="open" :title="t('{0} · 解锁检测', node ? bareName(node.name) : '')" :width="420">
    <div class="rows">
      <div v-for="r in rows" :key="r.id" class="row">
        <span class="name">{{ r.name }}</span>
        <Transition name="nb-swap" mode="out-in">
          <span v-if="checking && !node?.unlockAt" key="wait" class="chipx"><Icon name="refresh" :size="11" class="spin" /> {{ t('检测中') }}</span>
          <span v-else :key="r.text" class="chipx" :class="r.kind">{{ r.text }}</span>
        </Transition>
      </div>
    </div>
    <p class="faint small">
      {{ node?.unlockAt ? t('{0}检测 · 结果仅供参考，服务会调整检测方式', agoText(node.unlockAt)) : t('还没有检测过') }}
    </p>
    <template #footer>
      <button class="btn" :disabled="unlockTest.running" @click="node && checkUnlock([node.id], node.id)">
        <Icon name="refresh" :size="14" :class="{ spin: checking }" /> {{ checking ? t('检测中…') : t('重新检测') }}
      </button>
      <button class="btn primary" @click="open = false">{{ t('好的') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.rows {
  display: grid;
  gap: 2px;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 7px 4px;
  border-bottom: 1px dashed var(--line);
}
.name {
  font-weight: 600;
}
.chipx {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 9px;
  border-radius: 11px;
  font-size: 11.5px;
  font-weight: 700;
  background: var(--hover);
  color: var(--text-2);
  white-space: nowrap;
}
.chipx.y {
  color: var(--good);
  background: color-mix(in srgb, var(--good) 13%, var(--card));
}
.chipx.p {
  color: var(--mid);
  background: color-mix(in srgb, var(--mid) 14%, var(--card));
}
.chipx.n {
  color: var(--bad);
  background: color-mix(in srgb, var(--bad) 11%, var(--card));
}
.small {
  margin: 10px 0 0;
  font-size: 11.5px;
}
</style>
