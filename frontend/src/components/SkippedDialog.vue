<script setup lang="ts">
// Which nodes an import left out and why: the reasons with how many nodes
// each took, then the nodes one by one. Opened from the message of an
// import (查看) and from the mark on a subscription's row.
import { computed } from 'vue'
import Modal from './Modal.vue'
import { rt } from '../api'
import { t } from '../i18n'
import { skippedDialog } from '../skipped'
import { toast } from '../util'

const open = computed({ get: () => skippedDialog.open, set: (v) => (skippedDialog.open = v) })
const info = computed(() => skippedDialog.info)
const more = computed(() => (info.value ? info.value.count - info.value.items.length : 0))

async function copy() {
  if (!info.value) return
  await rt.clipboardSet(info.value.items.map((i) => (i.name ? i.name + '：' : '') + i.reason).join('\n'))
  toast(t('已复制'), 'success')
}
</script>

<template>
  <Modal v-model="open" :title="t('有 {0} 个节点没有导入', info?.count ?? 0)" :width="540">
    <p class="faint lead">{{ t('这些节点用到了内核不支持的协议或选项，其余节点已正常导入。') }}</p>
    <ul class="reasons">
      <li v-for="r in info?.reasons ?? []" :key="r.reason">
        <span class="n">{{ r.count }}</span>
        <span>{{ r.reason }}</span>
      </li>
    </ul>
    <div class="items">
      <div v-for="(i, k) in info?.items ?? []" :key="k" class="item">
        <b class="ellipsis">{{ i.name || '—' }}</b>
        <span class="ellipsis faint" :title="i.reason">{{ i.reason }}</span>
      </div>
    </div>
    <p v-if="more > 0" class="faint small">{{ t('……另有 {0} 个，见日志', more) }}</p>
    <template #footer>
      <button class="btn" @click="copy">{{ t('复制清单') }}</button>
      <button class="btn primary" @click="open = false">{{ t('知道了') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.lead {
  margin: 0 0 10px;
}
.reasons {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.reasons li {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  line-height: 1.5;
}
.n {
  flex: none;
  min-width: 24px;
  margin-top: 1px;
  padding: 0 6px;
  border-radius: 999px;
  text-align: center;
  font-size: 11px;
  font-weight: 700;
  line-height: 18px;
  color: var(--mid);
  background: color-mix(in srgb, var(--mid) 15%, transparent);
}
.items {
  margin-top: 12px;
  max-height: 190px;
  overflow-y: auto;
  padding: 8px 10px;
  border-radius: 8px;
  background: color-mix(in srgb, var(--text) 4%, transparent);
  font-size: 12px;
}
.item {
  display: flex;
  gap: 10px;
  padding: 2px 0;
}
.item b {
  flex: none;
  max-width: 42%;
  font-weight: 600;
}
.small {
  margin: 8px 0 0;
  font-size: 11.5px;
}
</style>
