<script setup lang="ts">
// A select whose list always opens below the box (dropList.ts), for the
// lists WebView2 would otherwise open upwards. Options may start a titled
// part (head). Looks like TargetSelect.
import { computed, ref } from 'vue'
import Icon from './Icon.vue'
import { dropKey, useDropList } from '../dropList'

export interface DropOption {
  value: string | number
  label: string
  head?: string // a title above this option, starting a part of the list
}

defineOptions({ inheritAttrs: false }) // class and the like go to the box
const model = defineModel<string | number | undefined>({ required: true })
const props = withDefaults(defineProps<{ options: DropOption[]; disabled?: boolean; title?: string }>(), { disabled: false, title: '' })

const box = ref<HTMLButtonElement>()
const listEl = ref<HTMLElement>()
// the list is at least 180 px wide, so a narrow box still shows whole names
const { open, at, show, close } = useDropList(box, listEl, 320, 180)
const active = ref(-1) // the row the keyboard is on
const current = computed(() => props.options.find((o) => o.value === model.value))

async function toggle() {
  if (props.disabled) return
  if (open.value) return close()
  await show()
  active.value = props.options.findIndex((o) => o.value === model.value)
}
function choose(i: number) {
  close()
  const v = props.options[i]?.value
  if (v !== undefined) model.value = v
}
function onKey(e: KeyboardEvent) {
  active.value = dropKey(e, open.value, active.value, props.options.length, toggle, close, choose)
}
</script>

<template>
  <button ref="box" type="button" v-bind="$attrs" class="select drop" :class="{ open }" :disabled="disabled" :title="title || current?.label" @click="toggle" @keydown="onKey">
    <span class="val">{{ current?.label ?? '' }}</span>
  </button>
  <Teleport to="body">
    <Transition name="nb-pop">
      <div
        v-if="open"
        ref="listEl"
        class="drop-list scroll"
        :style="{ left: at.left + 'px', top: at.top + 'px', width: at.width + 'px', maxHeight: at.height + 'px' }"
        @mousedown.prevent
      >
        <template v-for="(o, i) in options" :key="String(o.value)">
          <div v-if="o.head" class="head">{{ o.head }}</div>
          <button class="opt" :class="{ sel: o.value === model, kb: i === active }" @click="choose(i)">
            <span class="mark"><Icon v-if="o.value === model" name="check" :size="13" /></span>
            <span class="ellipsis">{{ o.label }}</span>
          </button>
        </template>
      </div>
    </Transition>
  </Teleport>
</template>
