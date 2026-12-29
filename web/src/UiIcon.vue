<script setup lang="ts">
const paths = {
  bolt: 'M14 2L4 14h7l-1 8 10-13h-7z',
  time: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l4 2',
  reply: 'M4 4h16v12h-9l-6 5v-5H4zM8 9h8m-8 4h5',
  menu: 'M3 6h18M3 12h18M3 18h18',
  'panel-close': 'M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM9 3v18m6-12-3 3 3 3',
  'panel-open': 'M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM9 3v18m4-12 3 3-3 3',
  close: 'M5 5l14 14M19 5 5 19',
  logout: 'M10 3H4v18h6M9 12h12m-5-5 5 5-5 5',
  more: 'M4 12h.1M12 12h.1M20 12h.1',
  network: 'M9 3h6v6H9zM3 16h6v5H3zM15 16h6v5h-6zM12 9v4M6 16v-3h12v3',
  audit: 'M4 3h14v7M4 3v18h6M8 7h6M8 11h2M19 15a4 4 0 1 1-8 0 4 4 0 1 1 8 0m-1 3 3 3',
  add: 'M12 5v14M5 12h14',
  home: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
  cases: 'M3 6h6l2 2h10v12H3zM3 6V4h6l2 2h8v2',
  incidents: 'M2 12h5l3-8 4 16 3-8h5',
  book: 'M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5Q17 3 12 6v14',
  chart: 'M4 4v16h17M9 15v-5m5 5V5m5 10V8',
  users: 'M3 20v-2a5 5 0 0 1 5-5h3a5 5 0 0 1 5 5v2M13 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0M17 5q5 3 0 6m1 3q4 1 3 6',
  settings: 'M3 7h6m4 0h8M3 17h10m4 0h4M9 4h4v6H9zM13 14h4v6h-4z',
  logs: 'M5 3h14v18H5zM9 8h6m-6 4h6m-6 4h4',
  bell: 'M5 15V9a7 7 0 0 1 14 0v6l2 2H3zM10 20q2 3 4 0',
  refresh: 'M20 10a8 8 0 1 0-1 7M20 4v6h-6',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0m-2 5 6 6',
  back: 'M10 5l-7 7 7 7M3 12h18',
  alert: 'M12 3 2 20h20zM12 9v4m0 3v.2',
  target: 'M20 12a8 8 0 1 1-16 0 8 8 0 1 1 16 0M12 1v5m0 12v5M1 12h5m12 0h5',
  check: 'M4 12l5 5L20 6',
}
defineProps<{ name: keyof typeof paths }>()
</script>

<template>
  <svg class="ui-icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true">
    <path :d="paths[name]" />
  </svg>
</template>
