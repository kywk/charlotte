<script setup lang="ts">
import { t } from './i18n'
import { computed, onMounted, onScopeDispose, shallowRef, useTemplateRef } from 'vue'

const props = defineProps<{
  title: string
  labels: string[]
  series: { name: string; color: string; values: (number | undefined)[] }[]
  format: (value: number) => string
  max?: number
}>()
const box = useTemplateRef('box')
const width = shallowRef(480)
const active = shallowRef<number>()
const height = 200, left = 58, right = 14, top = 12, bottom = 28
let observer: ResizeObserver
onMounted(() => {
  observer = new ResizeObserver(([entry]) => { width.value = Math.max(240, entry!.contentRect.width) })
  observer.observe(box.value!)
})
onScopeDispose(() => observer?.disconnect())

// A whole-number axis with at most four steps.
const step = computed(() => {
  if (props.max) return props.max / 4
  const high = Math.max(1, ...props.series.flatMap(line => line.values.map(value => value ?? 0)))
  const size = 10 ** Math.floor(Math.log10(high / 4))
  return Math.max(1, [1, 2, 5, 10].map(n => n * size).find(n => n * 4 >= high)!)
})
const ticks = computed(() => [0, 1, 2, 3, 4].map(n => n * step.value))
const x = (i: number) => left + (props.labels.length > 1 ? i / (props.labels.length - 1) : .5) * (width.value - left - right)
const y = (value: number) => top + (1 - value / (step.value * 4)) * (height - top - bottom)

// A bucket without a value breaks the line. Its neighbours still show as points.
// Earlier series get larger points, so equal values stay visible behind each other.
const lines = computed(() => props.series.map((line, index) => ({ ...line, r: 4 + 4 * (props.series.length - 1 - index),
  path: line.values.map((value, i) => value === undefined ? ''
    : (line.values[i - 1] === undefined ? 'M' : 'L') + x(i) + ' ' + y(value)).join(''),
  dots: line.values.flatMap((value, i) => value !== undefined && (props.labels.length <= 14
    || line.values[i - 1] === undefined && line.values[i + 1] === undefined) ? [{ i, cy: y(value) }] : []),
})))
const marks = computed(() => {
  const every = Math.ceil(props.labels.length / Math.max(2, Math.floor((width.value - left) / 80)))
  return props.labels.flatMap((name, i) => i % every ? [] : [{ i, name }])
})
const shown = (value?: number) => value === undefined ? t('metrics.noData') : props.format(value)

function point(event: PointerEvent) {
  const at = (event.clientX - box.value!.getBoundingClientRect().left - left) / (width.value - left - right)
  active.value = Math.min(props.labels.length - 1, Math.max(0, Math.round(at * (props.labels.length - 1))))
}
function move(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    active.value = undefined
    return
  }
  const last = props.labels.length - 1, now = active.value ?? last
  const next = { ArrowLeft: now - 1, ArrowRight: now + 1, Home: 0, End: last }[event.key]
  if (next === undefined) return
  event.preventDefault()
  active.value = Math.min(last, Math.max(0, next))
}
</script>

<template>
  <figure>
    <figcaption>
      <h3>{{ title }}</h3>
      <span v-for="line in series.length > 1 ? series : []" :key="line.name" class="key">
        <i :style="{ background: line.color }" aria-hidden="true"></i>{{ line.name }}</span>
    </figcaption>
    <div ref="box" class="plot" tabindex="0" role="group" :aria-label="t('metrics.chartHint', { title })"
      @pointermove="point" @pointerdown="point" @pointerleave="active = undefined"
      @keydown="move" @focus="active ??= labels.length - 1" @blur="active = undefined">
      <svg :width="width" :height="height" aria-hidden="true">
        <g v-for="tick in ticks" :key="tick">
          <line :x1="left" :x2="width - right" :y1="y(tick)" :y2="y(tick)" :class="tick ? 'grid' : 'base'" />
          <text :x="left - 8" :y="y(tick) + 4" text-anchor="end">{{ format(tick) }}</text>
        </g>
        <text v-for="mark in marks" :key="mark.i" :x="x(mark.i)" :y="height - 8" text-anchor="middle">{{ mark.name }}</text>
        <line v-if="active !== undefined" :x1="x(active)" :x2="x(active)" :y1="top" :y2="height - bottom" class="cross" />
        <g v-for="line in lines" :key="line.name">
          <path :d="line.path" :stroke="line.color" />
          <circle v-for="dot in line.dots" :key="dot.i" :cx="x(dot.i)" :cy="dot.cy" :r="line.r" :fill="line.color" />
          <circle v-if="active !== undefined && line.values[active] !== undefined" :cx="x(active)" :cy="y(line.values[active]!)" :r="line.r + 1" :fill="line.color" />
        </g>
      </svg>
      <div v-if="active !== undefined" class="tip" aria-live="polite"
        :style="x(active) > width / 2 ? { right: width - x(active) + 10 + 'px' } : { left: x(active) + 10 + 'px' }">
        <div>{{ labels[active] }}</div>
        <div v-for="line in series" :key="line.name"><i :style="{ background: line.color }" aria-hidden="true"></i><b>{{ shown(line.values[active]) }}</b> {{ line.name }}</div>
      </div>
    </div>
  </figure>
</template>

<style scoped>
figure { margin: 0; min-width: 0; }
figcaption { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 16px; margin-bottom: 6px; }
h3 { margin: 0 auto 0 0; font-size: 15px; }
.key { color: var(--muted); font-size: 13px; }
i { display: inline-block; width: 14px; height: 3px; margin-right: 6px; border-radius: 2px; vertical-align: middle; }
.plot { position: relative; min-height: 200px; touch-action: pan-y; }
svg { display: block; max-width: 100%; }
text { fill: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.grid { stroke: var(--line); }
.base, .cross { stroke: var(--muted); }
path { fill: none; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
circle { stroke: var(--panel); stroke-width: 2; }
.tip { position: absolute; top: 4px; z-index: 1; max-width: calc(100% - 16px); padding: 8px 10px; border: 1px solid var(--line); border-radius: 6px; background: var(--panel); font-size: 13px; pointer-events: none; white-space: nowrap; }
@media (max-width: 480px) {
  .tip { white-space: normal; }
}
</style>
