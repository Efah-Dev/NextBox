<script setup lang="ts">
// A dialog. The keyboard works as in any program: Enter is the main button
// of its footer (the primary or the red one), Esc closes it; with several
// dialogs open, only the top one listens. On opening, the first text field
// gets the focus, or else the main button.
import { nextTick, onUnmounted, ref, watch } from 'vue'

const open = defineModel<boolean>({ required: true })
withDefaults(defineProps<{ title: string; width?: number }>(), { width: 440 })

const box = ref<HTMLElement>()
const mainButton = () => box.value?.querySelector<HTMLButtonElement>('.modal-foot .btn.primary:not(:disabled), .modal-foot .btn.solid:not(:disabled)')

// popups mark themselves data-esc (MultiPick, ContextMenu); an open drop-down list is select:open
function popupOpen() {
  if (document.querySelector('[data-esc]')) return true
  try {
    return !!document.querySelector('select:open')
  } catch {
    return false
  }
}

function onKey(e: KeyboardEvent) {
  if (stack[stack.length - 1] !== onKey || e.isComposing) return
  const el = e.target as HTMLElement | null
  if (e.key === 'Escape') {
    // a list or menu open in the dialog closes first (it listens for Esc itself)
    if (popupOpen()) return
    open.value = false
  } else if (e.key === 'Enter' && !e.shiftKey && !e.ctrlKey && !e.altKey) {
    // a text area takes its own line breaks, a button its own Enter
    if (el && (el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable || (el.tagName === 'BUTTON' && el !== mainButton()))) return
    const b = mainButton()
    if (!b) return
    b.click()
  } else {
    return
  }
  e.preventDefault()
  e.stopImmediatePropagation()
}

watch(
  open,
  async (v) => {
    const at = stack.indexOf(onKey)
    if (at >= 0) stack.splice(at, 1)
    if (!v) return
    stack.push(onKey)
    await nextTick()
    const field = box.value?.querySelector<HTMLElement>('.modal-body input:not([type=checkbox]):not([type=radio]):not([disabled]), .modal-body textarea')
    ;(field ?? mainButton())?.focus()
  },
  { immediate: true },
)
onUnmounted(() => {
  const at = stack.indexOf(onKey)
  if (at >= 0) stack.splice(at, 1)
})
</script>

<script lang="ts">
// the open dialogs, the newest last; one key listener for all of them,
// ahead of the pages' own (capture), so Esc in a dialog only closes it
const stack: ((e: KeyboardEvent) => void)[] = []
window.addEventListener('keydown', (e) => stack[stack.length - 1]?.(e), true)
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="open" class="mask" @mousedown.self="open = false">
        <div ref="box" class="modal" :style="{ width: width + 'px' }">
          <div class="modal-head">
            <span class="modal-title">{{ title }}</span>
            <button class="btn ghost small icon" @click="open = false">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M6 6l12 12M18 6 6 18" /></svg>
            </button>
          </div>
          <div class="modal-body scroll">
            <slot />
          </div>
          <div v-if="$slots.footer" class="modal-foot">
            <slot name="footer" />
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* Every secondary dialog uses this frame: the same card, title and button bar
   as the pages (style.css .card, .card-title), so they look alike. */
.mask {
  position: fixed;
  inset: var(--titlebar) 0 0 0;
  background: rgba(16, 28, 48, 0.3);
  backdrop-filter: blur(4px);
  display: grid;
  place-items: center;
  z-index: 50;
}
.modal {
  max-width: calc(100vw - 48px);
  max-height: calc(100vh - var(--titlebar) - 48px);
  display: flex;
  flex-direction: column;
  background: var(--card);
  border: 1px solid var(--stroke);
  border-radius: var(--radius);
  box-shadow:
    0 24px 64px rgba(10, 30, 70, 0.24),
    0 2px 8px rgba(10, 30, 70, 0.08);
  overflow: hidden;
}
.modal-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 14px 12px 8px 20px;
}
.modal-title {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 700;
}
/* the accent mark of the cards' titles */
.modal-title::before {
  content: '';
  flex-shrink: 0;
  width: 3px;
  height: 15px;
  border-radius: 2px;
  background: var(--accent);
}
.modal-body {
  padding: 8px 20px 14px;
  min-height: 0;
}
/* the buttons on a band of their own */
.modal-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--line);
  background: color-mix(in srgb, var(--text) 2.5%, var(--card));
}
.modal-enter-active {
  transition: opacity var(--t-base) var(--ease-decel);
}
.modal-leave-active {
  transition: opacity var(--t-fast) var(--ease-accel);
}
.modal-enter-active .modal {
  transition: transform var(--t-spring) var(--ease-spring);
}
.modal-leave-active .modal {
  transition: transform var(--t-fast) var(--ease-accel);
}
.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}
.modal-enter-from .modal {
  transform: scale(0.94) translateY(10px);
}
.modal-leave-to .modal {
  transform: scale(0.97);
}
</style>
