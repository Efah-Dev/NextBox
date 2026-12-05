<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import Icon from './Icon.vue'
import type { MenuItem } from '../util'

const props = withDefaults(
  defineProps<{
    items: MenuItem[]
    icon?: string
    label?: string
    btnClass?: string
    title?: string
    /** false: a left click is the button's own (the "click" event); the menu opens on a right click */
    clickOpens?: boolean
  }>(),
  { icon: undefined, label: undefined, btnClass: undefined, title: undefined, clickOpens: true },
)
const emit = defineEmits<{ click: [] }>()

const open = ref(false)
const root = ref<HTMLElement>()

function onDoc(e: MouseEvent) {
  if (root.value && !root.value.contains(e.target as Node)) open.value = false
}
function toggle() {
  open.value = !open.value
  if (open.value) document.addEventListener('mousedown', onDoc)
  else document.removeEventListener('mousedown', onDoc)
}
function onClick() {
  if (props.clickOpens) toggle()
  else emit('click')
}
function pick(item: MenuItem) {
  if (item.disabled) return
  toggle()
  item.action()
}
onBeforeUnmount(() => document.removeEventListener('mousedown', onDoc))
</script>

<template>
  <div ref="root" class="menu-wrap">
    <button class="btn" :class="[{ icon: !label }, btnClass]" :title="title" @click="onClick" @contextmenu.prevent="toggle">
      <Icon :name="icon ?? 'more'" :size="16" :stroke="label ? 2 : 3" />
      <span v-if="label">{{ label }}</span>
    </button>
    <Transition name="nb-pop">
      <div v-if="open" class="menu">
        <template v-for="(it, i) in items" :key="i">
        <div v-if="it.sep" class="menu-sep" />
        <button
          class="menu-item"
          :class="{ danger: it.danger, 'has-hint': it.hint }"
          :disabled="it.disabled"
          @click="pick(it)"
        >
          <Icon v-if="it.icon" :name="it.icon" :size="15" />
          <span v-if="it.hint" class="menu-text">
            <span>{{ it.label }}</span>
            <span class="menu-hint">{{ it.hint }}</span>
          </span>
          <span v-else>{{ it.label }}</span>
        </button>
        </template>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.menu-sep {
  height: 1px;
  margin: 4px 6px;
  background: var(--line);
}
.menu-wrap {
  position: relative;
}
.menu {
  position: absolute;
  right: 0;
  top: calc(100% + 6px);
  min-width: 168px;
  padding: 5px;
  background: var(--card);
  border: 1px solid var(--card-border);
  border-radius: 8px;
  box-shadow: 0 10px 30px rgba(10, 30, 70, 0.18);
  z-index: 40;
}
.menu-item {
  width: 100%;
  height: 32px;
  white-space: nowrap;
  border: none;
  background: transparent;
  border-radius: 5px;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 0 10px;
  font: inherit;
  color: var(--text);
  cursor: default;
  text-align: left;
}
.menu-item:hover {
  background: var(--hover);
}
.menu-item.has-hint {
  height: auto;
  padding: 7px 10px;
  align-items: flex-start;
}
.menu-item.has-hint svg {
  margin-top: 2px;
}
.menu-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.menu-hint {
  font-size: 11px;
  font-weight: 400;
  color: var(--text-3);
}
.menu-item.danger:hover {
  background: color-mix(in srgb, var(--bad) 10%, var(--card));
  color: var(--bad);
}
.menu-item:disabled {
  opacity: 0.45;
  pointer-events: none;
}
.nb-pop-enter-active,
.nb-pop-leave-active {
  transform-origin: top right;
}
</style>
