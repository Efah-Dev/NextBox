<script setup lang="ts">
// A tick box of multi-select (selection.ts): ticked, partly (some of a list)
// or not. It is only drawn; the row or bar around it takes the click.
defineProps<{ on?: boolean; some?: boolean }>()
</script>

<template>
  <span class="tick" :class="{ on, some: some && !on }" aria-hidden="true" />
</template>

<style scoped>
.tick {
  position: relative;
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  border-radius: 5px;
  box-shadow: inset 0 0 0 2px var(--input-border);
  background: var(--card);
  transition:
    background var(--t-fast),
    box-shadow var(--t-fast),
    transform var(--t-spring) var(--ease-bounce);
}
.tick.on {
  background: var(--accent);
  box-shadow: none;
}
.tick.on::after {
  content: '';
  position: absolute;
  left: 5px;
  top: 2px;
  width: 4px;
  height: 8px;
  border: 2px solid #fff;
  border-top: 0;
  border-left: 0;
  transform: rotate(45deg);
}
.tick.some {
  box-shadow: inset 0 0 0 2px var(--accent);
}
.tick.some::after {
  content: '';
  position: absolute;
  left: 4px;
  top: 7px;
  width: 8px;
  height: 2px;
  border-radius: 1px;
  background: var(--accent);
}
</style>
