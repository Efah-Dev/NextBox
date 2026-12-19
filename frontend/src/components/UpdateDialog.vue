<script setup lang="ts">
// The steps of updating NextBox (appUpdate.ts): a new version on offer, the
// warning when not connected, the download with its progress, ready to
// restart, and the first start after the update.
import { computed } from 'vue'
import { currentLang, t } from '../i18n'
import Modal from './Modal.vue'
import Icon from './Icon.vue'
import { api } from '../api'
import { appUpdate, manualOnly, offered, parseNotes, skipVersion, startDownload } from '../appUpdate'
import { formatBytes, run } from '../util'

const open = computed({
  get: () => appUpdate.step !== '',
  set: (v) => {
    if (!v) appUpdate.step = ''
  },
})
const zh = computed(() => currentLang() !== 'en')
// the whole of the release notes, in the language of the page (W3)
const notes = computed(() => parseNotes(appUpdate.step === 'updated' ? (appUpdate.updated?.notes ?? '') : (appUpdate.info?.app.notes ?? ''), zh.value))
const hasNotes = computed(() => notes.value.intro.length > 0 || notes.value.parts.length > 0)
const st = computed(() => appUpdate.state)
const percent = computed(() => (st.value.total ? Math.min(100, ((st.value.done ?? 0) / st.value.total) * 100) : 0))
const title = computed(() => {
  switch (appUpdate.step) {
    case 'offer':
      return manualOnly() ? t('NextBox {0} 需要手动更新', offered()) : t('发现新版本 NextBox {0}', offered())
    case 'unconnected':
      return t('未连接代理')
    case 'downloading':
      return t('正在下载 NextBox {0}', st.value.version ?? '')
    case 'ready':
      return t('NextBox {0} 已下载好', st.value.version ?? '')
    case 'updated':
      return appUpdate.updated?.failed ? t('更新没有完成') : t('已更新到 NextBox {0}', appUpdate.updated?.to ?? '')
  }
  return ''
})
</script>

<template>
  <Modal v-model="open" :title="title" :width="460">
    <Transition name="nb-swap" mode="out-in">
      <div :key="appUpdate.step" class="body">
        <template v-if="appUpdate.step === 'offer' && manualOnly()">
          <p>{{ t('这是一次大版本更新，程序整体换了新的实现，不能在这里直接下载安装。') }}</p>
          <p class="faint">{{ t('当前 {0}。请到发布页下载新版本，按那里的说明手动安装。', 'v' + (appUpdate.info?.app.current ?? '')) }}</p>
        </template>
        <template v-else-if="appUpdate.step === 'offer'">
          <p class="faint">{{ t('当前 {0}。下载后重启即可完成更新，设置和节点都会保留。', 'v' + (appUpdate.info?.app.current ?? '')) }}</p>
          <p v-if="st.phase === 'error'" class="err"><Icon name="warn" :size="13" /> {{ t('上次下载失败：{0}', st.error ?? '') }}</p>
        </template>
        <template v-else-if="appUpdate.step === 'unconnected'">
          <p>{{ t('现在没有连接代理，从 GitHub 直接下载可能很慢或失败。') }}</p>
          <p class="faint">{{ t('连接后再下载会经过代理。') }}</p>
        </template>
        <template v-else-if="appUpdate.step === 'downloading'">
          <div class="bar"><i :style="{ width: percent + '%' }" /></div>
          <div class="row faint">
            <span class="mono">{{ formatBytes(st.done ?? 0) }} / {{ formatBytes(st.total ?? 0) }}</span>
            <span class="grow" />
            <span>{{ st.viaProxy ? t('经代理') : t('直接下载') }}</span>
          </div>
          <p class="faint small">{{ t('可以关掉这个窗口，下载在后台继续；下载好后会再提醒你。') }}</p>
        </template>
        <template v-else-if="appUpdate.step === 'ready'">
          <p>{{ t('重启 NextBox 即可完成更新。原来连着的会自动连回；装了服务的会弹一次管理员确认来更新服务。') }}</p>
        </template>
        <template v-else-if="appUpdate.step === 'updated'">
          <p v-if="appUpdate.updated?.failed" class="err">{{ t('新版本没能正常启动，已换回原来的版本。') }}</p>
          <p v-else class="faint">{{ t('从 v{0} 更新到 v{1}。', appUpdate.updated?.from ?? '', appUpdate.updated?.to ?? '') }}</p>
        </template>
        <div v-if="hasNotes && (appUpdate.step === 'offer' || appUpdate.step === 'updated')" class="notes">
          <p v-for="(l, i) in notes.intro" :key="'i' + i" class="intro">{{ l }}</p>
          <template v-for="(part, pi) in notes.parts" :key="pi">
            <h5 v-if="part.title">{{ part.title }}</h5>
            <ul>
              <li v-for="(item, ii) in part.items" :key="ii">
                <template v-for="(sp, si) in item" :key="si"><b v-if="sp.bold">{{ sp.text }}</b><code v-else-if="sp.code">{{ sp.text }}</code><template v-else>{{ sp.text }}</template></template>
              </li>
            </ul>
          </template>
        </div>
      </div>
    </Transition>
    <template #footer>
      <template v-if="appUpdate.step === 'offer'">
        <button class="btn ghost" @click="skipVersion">{{ t('忽略这个版本') }}</button>
        <span class="grow" />
        <button class="btn" @click="open = false">{{ t('稍后') }}</button>
        <button v-if="manualOnly()" class="btn primary" @click="api.openURL(appUpdate.info?.app.url ?? ''), (open = false)">{{ t('打开发布页') }}</button>
        <button v-else class="btn primary" @click="startDownload()"><Icon name="download" :size="14" /> {{ t('下载') }}</button>
      </template>
      <template v-else-if="appUpdate.step === 'unconnected'">
        <button class="btn" @click="(open = false), run(() => api.connect())">{{ t('先连接') }}</button>
        <button class="btn primary" @click="startDownload(true)">{{ t('直接下载') }}</button>
      </template>
      <template v-else-if="appUpdate.step === 'downloading'">
        <button class="btn" @click="run(() => api.cancelUpdate())">{{ t('取消下载') }}</button>
        <button class="btn primary" @click="open = false">{{ t('后台下载') }}</button>
      </template>
      <template v-else-if="appUpdate.step === 'ready'">
        <button class="btn" @click="open = false">{{ t('稍后') }}</button>
        <button class="btn primary" @click="run(() => api.applyUpdate())"><Icon name="refresh" :size="14" /> {{ t('现在重启') }}</button>
      </template>
      <template v-else>
        <button class="btn primary" @click="open = false">{{ t('好的') }}</button>
      </template>
    </template>
  </Modal>
</template>

<style scoped>
.body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
p {
  margin: 0;
}
.err {
  color: var(--bad);
  display: flex;
  align-items: center;
  gap: 6px;
}
.bar {
  height: 6px;
  border-radius: 3px;
  background: var(--accent-soft);
  overflow: hidden;
}
.bar i {
  display: block;
  height: 100%;
  border-radius: 3px;
  background: var(--accent);
  transition: width 0.25s linear;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}
.grow {
  flex: 1;
}
.small {
  font-size: 12px;
}
.notes {
  margin: 4px 0 0;
  padding: 8px 4px 0 0;
  border-top: 1px solid var(--line);
  font-size: 12.5px;
  max-height: 300px;
  overflow-y: auto;
}
.notes .intro {
  color: var(--text);
  margin-bottom: 6px;
}
.notes h5 {
  margin: 8px 0 3px;
  font-size: 12.5px;
  font-weight: 800;
}
.notes ul {
  margin: 0;
  padding-left: 18px;
  display: grid;
  gap: 4px;
}
.notes code {
  font-family: var(--mono, ui-monospace, Consolas, monospace);
  font-size: 11.5px;
  padding: 0 4px;
  border-radius: 4px;
  background: var(--accent-soft);
}
</style>
