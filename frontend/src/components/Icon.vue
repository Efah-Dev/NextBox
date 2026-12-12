<script setup lang="ts">
const props = withDefaults(defineProps<{ name: string; size?: number; stroke?: number }>(), {
  size: 16,
  stroke: 2,
})

const p = (d: string) => `<path d="${d}"/>`
const c = (cx: number, cy: number, r: number) => `<circle cx="${cx}" cy="${cy}" r="${r}"/>`

const icons: Record<string, string> = {
  home: p('M3 11.5 12 4l9 7.5') + p('M5.5 10v10h5v-6h3v6h5V10'),
  nodes: c(12, 12, 9) + p('M3 12h18') + p('M12 3c3 3.5 3 14.5 0 18') + p('M12 3c-3 3.5-3 14.5 0 18'),
  // services reachable through a node (the unlock check): a screen with a play mark
  globe: p('M3 6.5A1.5 1.5 0 0 1 4.5 5h15A1.5 1.5 0 0 1 21 6.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 15.5z') + p('M10 8.5v5l4-2.5z') + p('M8 20h8'),
  connections: p('M4 8h14l-3.5-3.5') + p('M20 16H6l3.5 3.5'),
  logs: p('M6 3h9l4 4v14H6z') + p('M14 3v5h5') + p('M9 12.5h7') + p('M9 16.5h5'),
  settings: p('M4 7h9') + p('M18 7h2') + c(15.5, 7, 2.5) + p('M4 17h3') + p('M12 17h8') + c(9.5, 17, 2.5),
  minus: p('M6 12h12'),
  close: p('M6 6l12 12') + p('M18 6 6 18'),
  maximize: '<rect x="5.5" y="5.5" width="13" height="13" rx="1.5"/>',
  plus: p('M12 5v14') + p('M5 12h14'),
  refresh: p('M20 12a8 8 0 1 1-2.34-5.66') + p('M20 4v5h-5'),
  zap: p('M13 3 5 14h6l-1 7 8-11h-6z'),
  trash: p('M4 7h16') + p('M10 11v6') + p('M14 11v6') + p('M6 7l1 13h10l1-13') + p('M9 7V4h6v3'),
  edit: p('M4 20h4L19 9l-4-4L4 16z') + p('M13.5 6.5l4 4'),
  link: p('M10 14a4 4 0 0 0 5.66 0l3-3a4 4 0 0 0-5.66-5.66l-1 1') + p('M14 10a4 4 0 0 0-5.66 0l-3 3a4 4 0 0 0 5.66 5.66l1-1'),
  clipboard: '<rect x="8.5" y="3" width="7" height="4" rx="1"/>' + p('M8.5 5H6v16h12V5h-2.5'),
  search: c(11, 11, 6.5) + p('M20 20l-4.3-4.3'),
  power: p('M12 3v8') + p('M7 6.3a7.5 7.5 0 1 0 10 0'),
  shield: p('M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z'),
  sort: p('M7 4v16') + p('M4 17l3 3 3-3') + p('M17 20V4') + p('M14 7l3-3 3 3'),
  // sorted from low to high / high to low: an arrow and lines growing or shrinking
  'sort-asc': p('M7 4v16') + p('M3.5 16.5 7 20l3.5-3.5') + p('M13 6h4') + p('M13 11h6') + p('M13 16h8'),
  'sort-desc': p('M7 4v16') + p('M3.5 16.5 7 20l3.5-3.5') + p('M13 6h8') + p('M13 11h6') + p('M13 16h4'),
  folder: p('M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2h8.5A1.5 1.5 0 0 1 21 8.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5z'),
  download: p('M12 4v11') + p('M7 10l5 5 5-5') + p('M5 20h14'),
  // clearing results: an eraser on a line
  eraser: p('M7 20h13') + p('M4.6 13.4 13.4 4.6a2 2 0 0 1 2.8 0l3.2 3.2a2 2 0 0 1 0 2.8L11 19H8.2l-3.6-3.6a1.4 1.4 0 0 1 0-2z') + p('M9 9l6 6'),
  check: p('M5 12.5l4.5 4.5L19 7'),
  chevron: p('M9 6l6 6-6 6'),
  up: p('M12 19V5') + p('M6 11l6-6 6 6'),
  down: p('M12 5v14') + p('M6 13l6 6 6-6'),
  rss: p('M5 5a14 14 0 0 1 14 14') + p('M5 11a8 8 0 0 1 8 8') + c(6, 18, 1.2),
  more: p('M5 12h.01') + p('M12 12h.01') + p('M19 12h.01'),
  list: p('M4 6h16') + p('M4 12h16') + p('M4 18h16'),
  // a menu opening above the taskbar
  tray: '<rect x="7" y="3.5" width="11" height="8" rx="1.5"/><rect x="3" y="15" width="18" height="5.5" rx="1.5"/>' + p('M15 17.75h.01') + p('M18 17.75h.01') + p('M12.5 11.5v3.5'),
  send: p('M21 3 3 10.2l7 2.8 2.8 7z') + p('M21 3 10 13'),
  grid: '<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>',
  pause: p('M9 5v14') + p('M15 5v14'),
  copy: '<rect x="8" y="8" width="12" height="12" rx="1.5"/>' + p('M16 8V5.5A1.5 1.5 0 0 0 14.5 4h-9A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8'),
  info: c(12, 12, 9) + p('M12 11v6') + p('M12 7.5h.01'),
  warn: p('M12 4 2.5 20h19z') + p('M12 10v4.5') + p('M12 17.5h.01'),
  route: c(6, 6, 2.5) + c(18, 18, 2.5) + p('M8.5 6H15a3 3 0 0 1 0 6H9a3 3 0 0 0 0 6h6.5'),
  dns: '<rect x="3.5" y="4" width="17" height="6" rx="1.5"/><rect x="3.5" y="14" width="17" height="6" rx="1.5"/>' + p('M7 7h.01') + p('M7 17h.01'),
  tun: p('M4 12a8 8 0 0 1 16 0') + p('M7.5 12a4.5 4.5 0 0 1 9 0') + c(12, 12, 1.2) + p('M12 13.5V20'),
  gauge: p('M4.5 17a8.5 8.5 0 1 1 15 0') + p('M12 13l4-4.5'),
  palette: p('M12 3a9 9 0 1 0 0 18c1.5 0 2-1 2-2s-1-1.5-1-2.5 1-1.5 2-1.5h2a4 4 0 0 0 4-4c0-4.5-4-8-9-8z') + c(7.5, 11, 1) + c(10, 7, 1) + c(15, 7.5, 1),
  inbound: p('M3 12h11') + p('M10 8l4 4-4 4') + p('M15 4h4.5A1.5 1.5 0 0 1 21 5.5v13a1.5 1.5 0 0 1-1.5 1.5H15'),
  admin: p('M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z') + p('M9 12l2 2 4-4'),
  phone: '<rect x="7" y="3" width="10" height="18" rx="2"/>' + p('M11 18h2'),
  clock: c(12, 12, 9) + p('M12 7v5l3 2'),
  pin: p('M9 4h6') + p('M10 4v5l-3 4h10l-3-4V4') + p('M12 13v7'),
  cloud: p('M7 18h10.5a4 4 0 0 0 .6-7.95A6 6 0 0 0 6.4 9.1 4.5 4.5 0 0 0 7 18z'),
  qr: '<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/>' + p('M14 14h2v2h-2z') + p('M18 18h2v2h-2z') + p('M18 14h2') + p('M14 19v1'),
  ethernet: '<rect x="4" y="5" width="16" height="11" rx="1.5"/>' + p('M8 16v3h8v-3') + p('M8 9v2') + p('M11 9v2') + p('M14 9v2') + p('M17 9v2') + p('M7 9v2'),
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/>' + p('M8 11V7.5a4 4 0 0 1 8 0V11'),
  unlock: '<rect x="5" y="11" width="14" height="10" rx="2"/>' + p('M8 11V7.5a4 4 0 0 1 7.5-2'),
  eye: p('M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z') + c(12, 12, 3),
  'eye-off': p('M3 3l18 18') + p('M10.6 6.1A9.6 9.6 0 0 1 12 6c6 0 9.5 6 9.5 6a17 17 0 0 1-2.6 3.3') + p('M6.4 7.4C3.9 9.1 2.5 12 2.5 12S6 18 12 18c1.6 0 3-.4 4.2-1') + p('M9.9 9.9a3 3 0 0 0 4.2 4.2'),
  upload: p('M12 16V4') + p('M7 9l5-5 5 5') + p('M4 16v4h16v-4'),
  sun: c(12, 12, 4) + p('M12 2.5v2') + p('M12 19.5v2') + p('M2.5 12h2') + p('M19.5 12h2') + p('M5.3 5.3l1.4 1.4') + p('M17.3 17.3l1.4 1.4') + p('M5.3 18.7l1.4-1.4') + p('M17.3 6.7l1.4-1.4'),
  moon: p('M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z'),
  grip: c(9, 6, 0.6) + c(15, 6, 0.6) + c(9, 12, 0.6) + c(15, 12, 0.6) + c(9, 18, 0.6) + c(15, 18, 0.6),
  key: c(8, 15, 4) + p('M11 12l9-9') + p('M17 6l3 3') + p('M15 8l2 2'),
  backup: p('M4 7c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3z') + p('M4 7v10c0 1.7 3.6 3 8 3s8-1.3 8-3V7') + p('M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3'),
  layers: p('M12 3 3 8l9 5 9-5z') + p('M3 13l9 5 9-5'),
}
</script>

<template>
  <svg
    class="icon"
    :width="props.size"
    :height="props.size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    :stroke-width="props.stroke"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    v-html="icons[props.name] ?? ''"
  />
</template>

<style scoped>
.icon {
  flex-shrink: 0;
  display: block;
}
</style>
