<script setup lang="ts">
// 主题色: one colour (preset swatches, recent custom colours, our own colour
// panel), or two colours (duo: preset pairs, or a main and a second colour
// of one's own, which can be swapped). The colour panel is ColorPanel.vue.
import { t } from '../../i18n'
import { onBeforeUnmount, ref, watch } from 'vue'
import ColorPanel from './ColorPanel.vue'

const color = defineModel<string>({ required: true })
const second = defineModel<string>('second', { default: '#60A5FA' })
const duo = defineModel<boolean>('duo', { default: false })
const recent = defineModel<string[]>('recent', { default: () => [] })

const presets = ['#F472B6', '#1370F3', '#0EA5E9', '#10B981', '#8B5CF6', '#F97316', '#E5484D', '#475569']
// two-colour presets: main, second
const pairs: [string, string][] = [
  ['#F472B6', '#60A5FA'],
  ['#8B5CF6', '#34D399'],
  ['#F97316', '#6366F1'],
  ['#F43F5E', '#22D3EE'],
  ['#0EA5E9', '#A3E635'],
  ['#EC4899', '#FACC15'],
]
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
const isPreset = (c: string) => presets.some((p) => same(p, c))
const isPair = (a: string, b: string) => pairs.some(([x, y]) => same(x, a) && same(y, b))

// the colour being edited in the panel: the one colour, the main or the second
const editing = ref<'' | 'main' | 'second'>('')
// the settings row aligns to its top only while the colour panel is open below the swatches
const panelOpen = defineModel<boolean>('panelOpen', { default: false })
watch(editing, (e) => (panelOpen.value = !!e))
const customOpen = ref(false) // duo: the main / second chips are shown
const root = ref<HTMLElement>()

function pick(c: string) {
  color.value = c
}
function pickPair([a, b]: [string, string]) {
  color.value = a
  second.value = b
  customOpen.value = false
  editing.value = ''
}
function swap() {
  ;[color.value, second.value] = [second.value, color.value]
}

function close() {
  if (!editing.value) return
  if (!duo.value) {
    const c = color.value.toUpperCase()
    if (!isPreset(c)) recent.value = [c, ...(recent.value ?? []).filter((x) => x.toUpperCase() !== c)].slice(0, 4)
  }
  editing.value = ''
}
function onDocDown(e: MouseEvent) {
  if (editing.value && root.value && !root.value.contains(e.target as Node)) close()
}
watch(editing, (o) => (o ? document.addEventListener('mousedown', onDocDown) : document.removeEventListener('mousedown', onDocDown)))
watch(duo, () => {
  editing.value = ''
  customOpen.value = duo.value && !isPair(color.value, second.value)
})
customOpen.value = duo.value && !isPair(color.value, second.value)
onBeforeUnmount(() => document.removeEventListener('mousedown', onDocDown))
</script>

<template>
  <div ref="root" class="picker-root">
    <div v-if="!duo" class="swatches">
      <button v-for="c in presets" :key="c" class="swatch" :class="{ on: same(color, c) }" :style="{ background: c }" :title="c" @click="pick(c)" />
      <template v-if="recent?.length">
        <span class="sep" />
        <button
          v-for="c in recent"
          :key="'r' + c"
          class="swatch"
          :class="{ on: same(color, c) }"
          :style="{ background: c }"
          :title="t('最近使用') + ' ' + c"
          @click="pick(c)"
        />
      </template>
      <button
        class="custom"
        :class="{ on: editing === 'main' || (!isPreset(color) && !recent?.some((r) => same(r, color))) }"
        :title="t('自定义颜色')"
        @click="editing ? close() : (editing = 'main')"
      >
        <span class="wheel" />
        {{ t('自定义') }}
      </button>
    </div>

    <template v-else>
      <div class="swatches">
        <button
          v-for="p in pairs"
          :key="p.join()"
          class="swatch pair"
          :class="{ on: !customOpen && same(color, p[0]) && same(second, p[1]) }"
          :style="{ '--c1': p[0], '--c2': p[1] }"
          :title="p.join(' × ')"
          @click="pickPair(p)"
        />
        <button class="custom" :class="{ on: customOpen }" :title="t('自定义双色')" @click="customOpen = !customOpen">
          <span class="wheel" />
          {{ t('自定义') }}
        </button>
      </div>
      <div v-if="customOpen" class="duo-custom">
        <button class="chip" :class="{ on: editing === 'main' }" @click="editing = editing === 'main' ? '' : 'main'">
          <i :style="{ background: color }" />{{ t('主色') }}
        </button>
        <button class="btn ghost small icon" :title="t('对调主色和副色')" @click="swap">⇄</button>
        <button class="chip" :class="{ on: editing === 'second' }" @click="editing = editing === 'second' ? '' : 'second'">
          <i :style="{ background: second }" />{{ t('副色') }}
        </button>
      </div>
    </template>

    <Transition name="nb-pop">
      <ColorPanel v-if="editing === 'main'" v-model="color" @done="close" />
      <ColorPanel v-else-if="editing === 'second'" v-model="second" @done="close" />
    </Transition>
  </div>
</template>

<style scoped>
.picker-root {
  position: relative;
  flex: 1;
  min-width: 0;
}
/* the first line (the swatches) is as tall as the label beside it is centred on (.form-row.lead) */
.picker-root > :first-child {
  min-height: 28px;
}
.swatches {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;
}
.swatch {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  border: 2px solid var(--card);
  box-shadow: 0 0 0 1px var(--line);
  cursor: default;
  transition:
    transform var(--t-spring) var(--ease-bounce),
    box-shadow var(--t-fast);
}
.swatch:hover {
  transform: scale(1.12);
}
.swatch.on {
  box-shadow: 0 0 0 2px var(--accent);
}
/* a pair: the main colour top left, the second bottom right */
.swatch.pair {
  background: linear-gradient(135deg, var(--c1) 0 50%, var(--c2) 50% 100%);
}
.sep {
  width: 1px;
  height: 18px;
  background: var(--line);
  margin: 0 2px;
}
.custom {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 10px 0 4px;
  border-radius: 13px;
  border: 0;
  background: var(--fill);
  box-shadow: inset 0 0 0 1px var(--stroke);
  color: var(--text-2);
  font: inherit;
  font-size: 12px;
  cursor: default;
}
.custom:hover {
  background: var(--fill-hover);
}
.custom.on {
  box-shadow: inset 0 0 0 1px var(--accent);
  color: var(--accent);
}
.wheel {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: conic-gradient(#f00, #ff0, #0f0, #0ff, #00f, #f0f, #f00);
  box-shadow: inset 0 0 0 2px var(--card);
}
.duo-custom {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 28px;
  padding: 0 10px 0 5px;
  border-radius: 8px;
  border: 0;
  background: var(--fill);
  box-shadow: inset 0 0 0 1px var(--stroke);
  color: var(--text);
  font: inherit;
  font-size: 12px;
  cursor: default;
}
.chip:hover {
  background: var(--fill-hover);
}
.chip.on {
  box-shadow: inset 0 0 0 1px var(--accent);
}
.chip i {
  width: 18px;
  height: 18px;
  border-radius: 5px;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.1);
}
</style>
