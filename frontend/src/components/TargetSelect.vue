<script setup lang="ts">
// Where a rule (or a scene, or the last step) sends its traffic: the node in
// use, direct, blocked, a policy group, or one node picked from any group
// (NodePicker). NextBox's own list that always opens below the box
// (dropList.ts). A rule with a node shows that node (flag, name cut short)
// and changes it with 更换 on its row. noPick leaves out 指定节点… (the last
// step: the rest of the traffic follows the node in use or a group).
import { computed, ref } from 'vue'
import { t } from '../i18n'
import NodePicker from './NodePicker.vue'
import Flag from './Flag.vue'
import Icon from './Icon.vue'
import type { Target } from '../api'
import { settings } from '../state'
import { bareName, nodeCountry } from '../country'
import { loadNodeNames, nodeById, nodeId, nodeTarget, targetClass, targetLabel, targetOptions } from '../policies'
import { dropKey, useDropList } from '../dropList'

defineOptions({ inheritAttrs: false }) // class and the like go to the box
const model = defineModel<Target>({ required: true })
const props = withDefaults(defineProps<{ withBlock?: boolean; noPick?: boolean; disabled?: boolean; title?: string }>(), {
  withBlock: true,
  noPick: false,
  disabled: false,
  title: '',
})

const picking = ref(false)
const box = ref<HTMLButtonElement>()
const listEl = ref<HTMLElement>()
const { open, at, show, close } = useDropList(box, listEl, 320, 220)
const active = ref(-1) // the row the keyboard is on

const options = computed(() => targetOptions(props.withBlock))
const basic = computed(() => options.value.filter((o) => o.group === 'basic'))
const groups = computed(() => options.value.filter((o) => o.group === 'policy'))
const pinned = computed(() => nodeId(model.value))
const pinnedNode = computed(() => (pinned.value ? nodeById.get(pinned.value) : undefined))
const flagOf = (id: number) => {
  const p = nodeById.get(id)
  return p ? nodeCountry(p, settings.value).code : ''
}
// the rows in order, for the keyboard: values, and "@node" for the node row
const nodeRow = computed(() => (pinned.value ? model.value : props.noPick ? '' : '@pick'))
const rows = computed(() => [...basic.value.map((o) => o.value), ...groups.value.map((o) => o.value), ...(nodeRow.value ? [nodeRow.value] : [])])

async function toggle() {
  if (props.disabled) return
  if (open.value) return close()
  loadNodeNames()
  await show()
  active.value = rows.value.indexOf(model.value)
}
function choose(v: string) {
  close()
  if (v === '@pick') {
    picking.value = true
    return
  }
  model.value = v
}
function change() {
  close()
  picking.value = true
}
function onKey(e: KeyboardEvent) {
  active.value = dropKey(e, open.value, active.value, rows.value.length, toggle, close, (i) => choose(rows.value[i]))
}
const rowIndex = (v: string) => rows.value.indexOf(v)

function onPick(ids: number[]) {
  model.value = nodeTarget(ids[0])
}
</script>

<template>
  <button
    ref="box"
    type="button"
    v-bind="$attrs"
    class="select drop target"
    :class="[targetClass(model), { open }]"
    :disabled="disabled"
    :title="title || (pinnedNode ? pinnedNode.name : undefined)"
    @click="toggle"
    @keydown="onKey"
  >
    <Flag v-if="pinned && flagOf(pinned)" :code="flagOf(pinned)" :size="12" />
    <span class="val">{{ pinnedNode ? bareName(pinnedNode.name) : targetLabel(model) }}</span>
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
        <button v-for="o in basic" :key="o.value" class="opt" :class="{ sel: o.value === model, kb: rowIndex(o.value) === active }" @click="choose(o.value)">
          <span class="mark"><Icon v-if="o.value === model" name="check" :size="13" /></span>
          <span class="ellipsis">{{ o.label }}</span>
        </button>
        <template v-if="groups.length">
          <div class="head">{{ t('分组代理') }}</div>
          <button v-for="o in groups" :key="o.value" class="opt" :class="{ sel: o.value === model, kb: rowIndex(o.value) === active }" @click="choose(o.value)">
            <span class="mark"><Icon v-if="o.value === model" name="check" :size="13" /></span>
            <span class="ellipsis">{{ o.label }}</span>
          </button>
        </template>
        <div v-if="nodeRow" class="head">{{ t('节点') }}</div>
        <div v-if="pinned" class="opt sel" :class="{ kb: rowIndex(model) === active }" :title="pinnedNode?.name" @click="choose(model)">
          <span class="mark"><Icon name="check" :size="13" /></span>
          <Flag v-if="flagOf(pinned)" :code="flagOf(pinned)" :size="12" />
          <span class="ellipsis grow">{{ pinnedNode ? bareName(pinnedNode.name) : targetLabel(model) }}</span>
          <button class="change" @click.stop="change">{{ t('更换') }}</button>
        </div>
        <button v-else-if="nodeRow" class="opt pick" :class="{ kb: rowIndex('@pick') === active }" @click="choose('@pick')">
          <span class="mark" />
          <span>{{ t('指定节点…') }}</span>
        </button>
      </div>
    </Transition>
  </Teleport>
  <NodePicker v-model="picking" :title="t('这条规则走哪个节点')" :chains="true" :note="t('不受当前节点影响，固定走选中的节点')" @pick="onPick" />
</template>

<style scoped>
.opt.pick {
  color: var(--text-2);
}
.grow {
  flex: 1;
}
.change {
  flex-shrink: 0;
  height: 22px;
  padding: 0 8px;
  border: 1px solid var(--accent-line);
  border-radius: 6px;
  background: var(--card);
  color: var(--accent);
  font: inherit;
  font-size: 11.5px;
  font-weight: 700;
  cursor: default;
  white-space: nowrap;
}
.change:hover {
  background: var(--accent-soft);
}
</style>
