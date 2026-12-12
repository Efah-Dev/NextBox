<script setup lang="ts">
// WebDAV backups (设置 → 数据与备份): the server, automatic backups and an
// optional password for the files (they hold the subscription links).
import { reactive, ref, watch } from 'vue'
import { t } from '../i18n'
import { api, type WebDAVConfig } from '../api'
import { run, toast } from '../util'
import Modal from './Modal.vue'
import Segmented from './Segmented.vue'
import Icon from './Icon.vue'

const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ saved: [] }>()
const c = reactive<WebDAVConfig>({ url: '', user: '', password: '', dir: 'NextBox', auto: '', backupPassword: '' })
const testing = ref(false)
watch(open, async (v) => {
  if (!v) return
  Object.assign(c, { url: '', user: '', password: '', dir: 'NextBox', auto: '', backupPassword: '' }, await api.getWebDAV())
})

async function test() {
  testing.value = true
  const ok = await run(async () => {
    await api.testWebDAV({ ...c })
    return true
  }, t('连接成功'))
  testing.value = false
  return !!ok
}
async function save() {
  if (!c.url.trim()) {
    toast(t('请先填写 WebDAV 地址'), 'error')
    return
  }
  if (!(await test())) return
  const ok = await run(async () => {
    await api.saveWebDAV({ ...c })
    return true
  })
  if (!ok) return
  open.value = false
  emit('saved')
}
</script>

<template>
  <Modal v-model="open" :title="t('WebDAV 备份')" :width="500">
    <label class="field"><span>{{ t('服务器地址') }}</span><input v-model="c.url" class="input mono" placeholder="https://dav.jianguoyun.com/dav/" /></label>
    <div class="two">
      <label class="field"><span>{{ t('用户名') }}</span><input v-model="c.user" class="input" autocomplete="off" /></label>
      <label class="field"><span>{{ t('密码') }}</span><input v-model="c.password" class="input" type="password" autocomplete="new-password" :placeholder="t('坚果云等请用「应用密码」')" /></label>
    </div>
    <label class="field"><span>{{ t('目录') }}</span><input v-model="c.dir" class="input mono" placeholder="NextBox" /></label>
    <div class="field">
      <span>{{ t('自动备份') }}</span>
      <Segmented
        :model-value="c.auto ?? ''"
        @update:model-value="c.auto = $event as WebDAVConfig['auto']"
        :options="[
          { value: '', label: t('关闭') },
          { value: 'change', label: t('改动后') },
          { value: 'daily', label: t('每天') },
        ]"
      />
      <span class="faint small">{{ c.auto === 'change' ? t('节点、规则或设置有改动时，5 分钟内上传一次') : c.auto === 'daily' ? t('每天第一次运行时上传一次') : t('只在你点「立即备份」时上传') }}</span>
    </div>
    <label class="field">
      <span>{{ t('备份密码（可选）') }}</span>
      <input v-model="c.backupPassword" class="input" type="password" autocomplete="new-password" :placeholder="t('留空则不加密')" />
      <span class="faint small"><Icon name="lock" :size="11" /> {{ t('备份里有订阅链接，建议加密。恢复时需要这个密码，Android 版也能打开。') }}</span>
    </label>
    <template #footer>
      <button class="btn" :disabled="testing || !c.url" @click="test">{{ testing ? t('正在连接…') : t('测试连接') }}</button>
      <span class="spacer" />
      <button class="btn" @click="open = false">{{ t('取消') }}</button>
      <button class="btn primary" :disabled="testing" @click="save">{{ t('保存') }}</button>
    </template>
  </Modal>
</template>

<style scoped>
.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
  margin-bottom: 12px;
  font-size: 13px;
}
.two {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}
.small {
  font-size: 11.5px;
  display: flex;
  align-items: center;
  gap: 4px;
}
.spacer {
  flex: 1;
}
</style>
