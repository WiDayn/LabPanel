<script setup>
import { computed, ref, watch } from 'vue'
import { SliderRoot, SliderTrack, SliderRange, SliderThumb } from 'reka-ui'
import { trace } from '@/lib/telemetry'
import { clock } from '@/lib/lab'

const props = defineProps({
  metric: { type: Object, required: true },
  points: { type: Array, required: true },
})
const cursor = ref(null)
const zoom = ref(null)
const last = computed(() => props.points.length - 1)
const times = computed(() => props.points.map(point => point.time))
const values = computed(() => props.points.map(point => {
  const value = point[props.metric.key]
  return Number.isFinite(value) && value >= 0 ? value : null
}))
const hasData = computed(() => values.value.some(Number.isFinite))
const nearest = time => times.value.reduce((best, sample, index) =>
  Math.abs(sample - time) < Math.abs(times.value[best] - time) ? index : best, 0)

// Anchor zoom to sample times as new samples arrive and old buckets expire.
const bounds = computed(() => {
  if (zoom.value) {
    const [left, right] = zoom.value.map(nearest)
    if (left < right) return [left, right]
  }
  return [0, last.value]
})
const zoomed = computed(() => bounds.value[0] > 0 || bounds.value[1] < last.value)
function setBounds([left, right]) {
  cursor.value = null
  zoom.value = left === 0 && right === last.value ? null : [times.value[left], times.value[right]]
}
watch(times, () => {
  cursor.value = null
  if (!zoomed.value) zoom.value = null
})

const chart = computed(() => {
  const [left, right] = bounds.value
  const end = times.value[right]
  const start = left === right ? end - 60000 : times.value[left]
  const visible = values.value.slice(left, right + 1)
  const maximum = Math.max(0, ...visible.filter(Number.isFinite))
  return {
    start, end, maximum,
    ...trace(times.value, values.value, maximum || 1, { start, end, maxGap: Infinity }),
  }
})
const index = computed(() => cursor.value ?? bounds.value[1])
const value = computed(() => values.value[index.value])
const x = computed(() => (times.value[index.value] - chart.value.start) / (chart.value.end - chart.value.start) * 100)
const y = computed(() => 100 - 100 * value.value / (chart.value.maximum || 1))
function stamp(time, detailed = false) {
  const date = new Date(time)
  const day = (date.getMonth() + 1) + '/' + date.getDate()
  if (detailed) return day + ' ' + clock(time, true)
  return chart.value.end - chart.value.start >= 86400000 ? day + ' ' + clock(time) : clock(time)
}

function inspect(event) {
  const rect = event.currentTarget.getBoundingClientRect()
  const fraction = Math.max(0, Math.min(1, (event.clientX - rect.left) / rect.width))
  cursor.value = nearest(chart.value.start + fraction * (chart.value.end - chart.value.start))
}

function move(event) {
  const [left, right] = bounds.value
  const keys = {
    Home: left, End: right, ArrowLeft: index.value - 1, ArrowDown: index.value - 1,
    ArrowRight: index.value + 1, ArrowUp: index.value + 1,
  }
  if (event.key === 'Escape') cursor.value = null
  if (!Object.hasOwn(keys, event.key)) return
  event.preventDefault()
  cursor.value = Math.min(right, Math.max(left, keys[event.key]))
}

function wheel(event) {
  if (!event.ctrlKey || last.value < 2) return
  event.preventDefault()
  inspect(event)
  const [left, right] = bounds.value
  const width = right - left
  const size = Math.max(1, Math.min(last.value, width + Math.sign(event.deltaY) * Math.ceil(width / 4)))
  const start = Math.round(index.value - (index.value - left) * size / width)
  const next = Math.max(0, Math.min(start, last.value - size))
  setBounds([next, next + size])
}
</script>

<template>
  <section class="chart" :style="{ '--tone': metric.color }">
    <header>
      <h3>{{ metric.label }}</h3>
      <button v-if="zoomed" type="button" class="text-link" @click="setBounds([0, last])">重置缩放</button>
      <strong>{{ metric.format(values.at(-1)) }}</strong>
    </header>
    <p v-if="!hasData" class="empty">暂无采样</p>
    <template v-else>
      <div class="plot" role="slider" tabindex="0" :aria-label="metric.label + '历史采样'"
        :aria-valuemin="bounds[0]" :aria-valuemax="bounds[1]" :aria-valuenow="index"
        :aria-valuetext="stamp(times[index], true) + ' ' + metric.format(value)"
        @pointermove="inspect" @pointerdown="inspect" @pointerleave="event => { if (event.pointerType !== 'touch') cursor = null }"
        @pointercancel="cursor = null" @blur="cursor = null" @keydown="move" @wheel="wheel">
        <div v-for="level in [0, 1, 2]" :key="level" class="grid-line" :style="{ bottom: level * 50 + '%' }">
          <span v-if="level === 0 || chart.maximum">{{ metric.format(chart.maximum * level / 2) }}</span>
        </div>
        <svg viewBox="0 0 1000 200" preserveAspectRatio="none" aria-hidden="true">
          <path :d="chart.area" fill="currentColor" fill-opacity=".08" />
          <path :d="chart.path" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"
            stroke-linecap="round" vector-effect="non-scaling-stroke" />
        </svg>
        <div class="axis">
          <time v-if="last">{{ stamp(chart.start) }}</time><time>{{ stamp(chart.end) }}</time>
        </div>
        <i v-if="Number.isFinite(value)" :style="{ left: x + '%', top: y + '%' }"></i>
        <template v-if="cursor !== null">
          <div class="hairline" :style="{ left: x + '%' }"></div>
          <div class="reading" :style="{ left: 'clamp(64px, ' + x + '%, 100% - 64px)' }">
            <time>{{ stamp(times[index], true) }}</time><b>{{ metric.format(value) }}</b>
          </div>
        </template>
      </div>
      <SliderRoot v-if="last > 0" class="window" :model-value="bounds" :max="last" :min-steps-between-thumbs="1"
        @update:model-value="setBounds">
        <SliderTrack class="track"><SliderRange class="range" /></SliderTrack>
        <SliderThumb v-for="(edge, i) in ['起点', '终点']" :key="edge" class="handle"
          :aria-label="metric.label + '缩放' + edge" :aria-valuetext="stamp(times[bounds[i]], true)" />
      </SliderRoot>
    </template>
  </section>
</template>

<style scoped>
.chart { min-width: 0; padding: 16px; border-top: 1px solid var(--line); color: var(--muted); font-size: 11px; }
header { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 12px; }
h3, strong { font-size: 13px; color: var(--text); }
h3 { margin-right: auto; }
.text-link { color: var(--accent); }
.empty { height: 164px; display: grid; place-items: center; font-size: 13px; }
.plot {
  position: relative;
  height: 116px;
  margin: 22px 6px 28px 82px;
  cursor: crosshair;
  touch-action: pan-y;
  user-select: none;
}
.plot > * { position: absolute; pointer-events: none; }
.grid-line { width: 100%; border-top: 1px dashed var(--line); }
.grid-line:first-child { border-top-style: solid; }
.grid-line span { position: absolute; right: calc(100% + 9px); transform: translateY(-50%); white-space: nowrap; }
.plot svg { width: 100%; height: 100%; overflow: visible; color: var(--tone); }
.axis { top: calc(100% + 7px); width: 100%; display: flex; justify-content: space-between; gap: 6px; }
.axis time:last-child { margin-left: auto; text-align: right; }
.plot i { width: 8px; height: 8px; transform: translate(-50%, -50%); background: var(--tone); border-radius: 50%; border: 1px solid white; }
.hairline { height: 100%; border-left: 1px dashed var(--muted); }
.reading {
  top: 50%;
  display: grid;
  gap: 4px;
  transform: translate(-50%, -50%);
  padding: 8px 10px;
  background: white;
  border-radius: 8px;
  box-shadow: 0 2px 14px #1822391a, 0 0 0 1px var(--line);
  white-space: nowrap;
}
.reading b { font-size: 13px; color: var(--text); }
.window { display: flex; align-items: center; position: relative; height: 22px; touch-action: none; user-select: none; }
.track { position: relative; flex: 1; height: 5px; border-radius: 8px; background: var(--soft); }
.range { position: absolute; height: 100%; background: var(--tone); opacity: .3; }
.handle { display: block; width: 12px; height: 16px; border: 1px solid var(--tone); border-radius: 5px; background: white; cursor: ew-resize; }
@container trends (max-width: 320px) {
  .chart { padding: 13px; font-size: 10px; }
  .plot { margin-left: 70px; margin-bottom: 36px; }
}
</style>
