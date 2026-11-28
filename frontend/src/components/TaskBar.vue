<script setup lang="ts">
// A bar for work in progress above a list (latency test, download speed
// test, reading a subscription): an icon with a ring going out of it, what
// runs and on what, a second line, and a progress line along the bottom.
// Without percent the progress line keeps moving (the end is unknown).
import Icon from './Icon.vue'

defineProps<{ icon: string; title: string; count?: string; now?: string; note?: string; percent?: number }>()
</script>

<template>
  <div class="task-bar">
    <span class="task-ping"><Icon :name="icon" :size="14" /></span>
    <div class="task-info">
      <div class="task-line">
        <b>{{ title }}</b>
        <span v-if="count" class="mono task-count">{{ count }}</span>
        <span v-if="now" class="ellipsis task-now">{{ now }}</span>
      </div>
      <div v-if="note" class="faint ellipsis task-note">{{ note }}</div>
    </div>
    <slot />
    <div class="task-progress" :class="{ unknown: percent === undefined }">
      <span :style="percent === undefined ? undefined : { width: percent + '%' }" />
    </div>
  </div>
</template>

<style scoped>
.task-bar {
  position: relative;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 9px 10px 11px 14px;
  border-radius: var(--radius);
  background: var(--card);
  border: 1px solid var(--accent-line);
  box-shadow: var(--shadow);
  overflow: hidden;
  animation: card-in 0.25s cubic-bezier(0.2, 0.8, 0.3, 1) both;
}
/* icon with a radar-like ring going out of it */
.task-ping {
  position: relative;
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--accent-soft-2);
  color: var(--accent);
}
.task-ping::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 50%;
  border: 2px solid var(--accent);
  animation: ping 1.4s cubic-bezier(0, 0, 0.2, 1) infinite;
}
@keyframes ping {
  from {
    transform: scale(0.9);
    opacity: 0.7;
  }
  to {
    transform: scale(1.9);
    opacity: 0;
  }
}
.task-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.task-line {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.task-line b {
  flex-shrink: 0;
}
.task-count {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--accent);
  font-weight: 600;
}
.task-now {
  min-width: 0;
  color: var(--text-2);
}
.task-note {
  font-size: 11px;
}
.task-progress {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 3px;
  background: var(--accent-soft);
  overflow: hidden;
}
.task-progress span {
  display: block;
  height: 100%;
  background: linear-gradient(90deg, var(--accent), color-mix(in srgb, var(--accent) 60%, #ffffff), var(--accent));
  background-size: 200% 100%;
  animation: flow 1.2s linear infinite;
  transition: width 0.3s ease;
}
@keyframes flow {
  to {
    background-position: -200% 0;
  }
}
/* no known end: a part of the line runs across again and again */
.task-progress.unknown span {
  width: 35%;
  animation:
    flow 1.2s linear infinite,
    sweep 1.3s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}
@keyframes sweep {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(290%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .task-ping::after,
  .task-progress span {
    animation: none;
  }
}
</style>
