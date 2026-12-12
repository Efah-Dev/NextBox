<script setup lang="ts">
// Picks a backup to restore: the daily ones of this computer, or those on
// the WebDAV server. The chosen one opens in the usual import dialog.
import { ref, watch } from 'vue'
import { t } from '../i18n'
import { api, type LocalBackup, type WebDAVFile } from '../api'
import { confirmDialog, formatBytes, run } from '../util'
import Modal from './Modal.vue'
import Icon from './Icon.vue'

const open = defineModel<boolean>({ required: true })
const props = defineProps<{ source: 'local' | 'webdav' }>()
const emit = defineEmits<{ pick: [path: string, password: string] }>()
const local = ref<LocalBackup[]>([])
const remote = ref<WebDAVFile[]>([])
const loading = ref(false)
const error = ref('')
const busy = ref('')

watch(open, async (v) => {
  if (!v) return
  error.value = ''
  loading.value = true
  try {
    if (props.source === 'local') local.value = (await api.localBackups()) ?? []
    else remote.value = (await api.webDAVList()) ?? []
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
})

const day = (unix: number) => new Date(unix * 1000).toLocaleString()
async function pickLocal(b: LocalBackup) {
  busy.value = b.name
  const path = await run(() => api.openLocalBackup(b.name))
  busy.value = ''
  if (path) {
    open.value = false
    emit('pick', path, '')
  }
}
// a backup of this computer, or all of them, deleted (asked first)
async function remove(b?: LocalBackup) {
  const ok = await confirmDialog(
    b ? t('删除这份备份') : t('删除全部本机备份'),
    b ? t('删除 {0} 的备份？删除后无法恢复。', day(b.time)) : t('删除全部 {0} 份本机备份？删除后无法恢复。', local.value.length),
    true,
    t('删除'),
  )
  if (!ok) return
  await run(() => api.deleteLocalBackup(b?.name ?? ''), t('已删除'))
  local.value = (await api.localBackups()) ?? []
}
async function pickRemote(f: WebDAVFile) {
  busy.value = f.name
  const r = await run(() => api.webDAVRestore(f.name))
  busy.value = ''
  if (r) {
    open.value = false
    emit('pick', r.path, r.password)
  }
}
</script>

<template>
  <Modal v-model="open" :title="source === 'local' ? t('从本机备份恢复') : t('从 WebDAV 恢复')" :width="480">
    <p class="faint note">{{ source === 'local' ? t('每天第一次运行时自动保存一份，保留最近 7 份。选一份后可以挑要恢复的内容。') : t('选一份后可以挑要恢复的内容，合并或替换现有节点。') }}</p>
    <div v-if="loading" class="faint empty">{{ t('正在读取…') }}</div>
    <div v-else-if="error" class="danger-note small"><Icon name="warn" :size="13" /> {{ error }}</div>
    <div v-else class="list">
      <template v-if="source === 'local'">
        <button v-for="b in local" :key="b.name" class="item" :disabled="!!busy" @click="pickLocal(b)">
          <Icon name="backup" :size="15" />
          <span class="grow"><b>{{ day(b.time) }}</b><span class="faint">{{ formatBytes(b.size) }}</span></span>
          <span class="go">{{ busy === b.name ? t('正在打开…') : t('恢复') }}</span>
          <span class="del" :title="t('删除')" @click.stop="remove(b)"><Icon name="trash" :size="13" /></span>
        </button>
        <div v-if="!local.length" class="faint empty">{{ t('还没有本机备份') }}</div>
      </template>
      <template v-else>
        <button v-for="f in remote" :key="f.name" class="item" :disabled="!!busy" @click="pickRemote(f)">
          <Icon name="cloud" :size="15" />
          <span class="grow"><b>{{ new Date(f.modified).toLocaleString() }}</b><span class="faint">{{ f.device }} · {{ formatBytes(f.size) }}</span></span>
          <span class="go">{{ busy === f.name ? t('正在下载…') : t('恢复') }}</span>
        </button>
        <div v-if="!remote.length" class="faint empty">{{ t('服务器上还没有备份') }}</div>
      </template>
    </div>
    <template #footer>
      <button v-if="source === 'local'" class="btn" @click="run(() => api.openLocalBackupDir())"><Icon name="folder" :size="13" /> {{ t('打开文件夹') }}</button>
      <button v-if="source === 'local' && local.length" class="btn danger-text" @click="remove()"><Icon name="trash" :size="13" /> {{ t('全部删除') }}</button>
      <span class="spacer" />
      <button class="btn" @click="open = false">{{ t('关闭') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.note {
  margin: 0 0 10px;
  font-size: 12.5px;
}
.list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 340px;
  overflow: auto;
}
.item {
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
.item:hover:not(:disabled) {
  border-color: var(--accent-line);
}
.grow {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  font-size: 12.5px;
}
.go {
  font-size: 12px;
  color: var(--accent);
}
.del {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 7px;
  color: var(--text-3);
}
.del:hover {
  background: color-mix(in srgb, var(--bad) 12%, transparent);
  color: var(--bad);
}
.empty {
  padding: 18px 0;
  text-align: center;
  font-size: 12.5px;
}
.spacer {
  flex: 1;
}
</style>
