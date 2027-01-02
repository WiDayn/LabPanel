<script setup>
import { computed, ref, useId } from 'vue'
import { Button } from '@/components/ui/button'
import Choice from '@/components/Choice.vue'
import HistoryZoom from './monitor/HistoryZoom.vue'
import { sampleTime, useHistoryWindow } from './monitor/useHistoryWindow'
import { hostRange, hostStatus, loading, refreshError } from '@/lib/lab'
import { byteScale, cardColor, formatBytes, formatFrequency, hostReadings, ranges, trace } from '@/lib/telemetry'

const props = defineProps({ history: { type: Object, required: true } })
const id = useId()
const metrics = [
  { value: 'memory', label: '主机内存趋势', name: '已用内存', format: formatBytes },
  { value: 'cpu', label: 'CPU 使用率', name: 'CPU', format: value => value.toFixed(1) + '%' },
  { value: 'frequency', label: 'CPU 主频', name: '主频', format: formatFrequency },
  { value: 'temp', label: '主机温度', name: '最高温度', format: value => value.toFixed(1) + ' °C' },
  { value: 'rx', label: '网络下行', name: '物理网口合计', bytes: 'networkRxBytes', format: value => formatBytes(value, true) },
  { value: 'tx', label: '网络上行', name: '物理网口合计', bytes: 'networkTxBytes', format: value => formatBytes(value, true) },
]
const metric = ref('memory')
const current = computed(() => metrics.find(item => item.value === metric.value))
const format = value => Number.isFinite(value) ? current.value.format(value) : '—'
const summary = computed(() => hostReadings(hostStatus.value.summary ?? {}))
const network = computed(() => Boolean(current.value.bytes))
const perPort = computed(() => network.value && hostStatus.value.summary?.networkPorts !== undefined)
const times = computed(() => props.history.times)
const { bounds, viewport, active, fraction, labels, cursor, inspect, move, wheel } = useHistoryWindow(
  computed(() => props.history), times, () => [metric.value, hostRange.value],
)
const series = computed(() => {
  const { points } = props.history
  const key = metric.value
  if (!perPort.value) return [{ name: current.value.name, values: points.map(point => point[key]) }]
  return Array.from(summary.value.ports, ([name, port], index) => ({
    name, color: cardColor(index), latest: port[key],
    values: points.map(point => point.ports.get(name)?.[key] ?? null),
  }))
})
const samples = computed(() => series.value.flatMap(row => row.values.filter(Number.isFinite)))
const windowSamples = computed(() => series.value.flatMap(row =>
  row.values.slice(bounds.value[0], bounds.value[1] + 1).filter(Number.isFinite),
))
const average = computed(() => {
  if (network.value || !windowSamples.value.length) return null
  return windowSamples.value.reduce((sum, value) => sum + value, 0) / windowSamples.value.length
})
const scale = computed(() => {
  const peak = Math.max(0, ...samples.value)
  let divisor = 1
  let unit = '°C'
  if (metric.value === 'cpu') return { maximum: 100, step: 25, unit: '%' }
  if (metric.value === 'frequency') {
    divisor = peak >= 1000 ? 1000 : 1
    unit = divisor === 1000 ? 'GHz' : 'MHz'
  }
  if (metric.value === 'memory' || network.value) {
    const bytes = byteScale(peak)
    divisor = bytes.divisor
    unit = bytes.unit + (network.value ? '/s' : '')
  }
  const value = peak / divisor
  const tick = value >= 40 ? 5 : value >= 4 ? 1 : 0.1
  const step = Math.max(tick, Math.ceil(value / (4 * tick)) * tick)
  return { maximum: 4 * step * divisor, step, unit }
})
const curves = computed(() => series.value.map(row => ({
  ...row, ...trace(times.value, row.values, scale.value.maximum, viewport.value),
})))
const y = value => 100 - 100 * value / scale.value.maximum
const readings = computed(() => curves.value.map(row => ({
  name: row.name, color: row.color, value: row.values[active.value],
})))
const markers = computed(() => readings.value.filter(item => Number.isFinite(item.value)))
const selected = computed(() => props.history.points[active.value])
const emptyText = computed(() => {
  if (refreshError.value.includes('主机')) return '主机数据读取失败'
  if (props.history.pending || loading.value) return '正在读取主机采样…'
  if (perPort.value && hostStatus.value.summary.networkPorts && !series.value.length) return '暂无已连接的物理网口'
  if (perPort.value) return '等待网口采样数据'
  return '该时段暂无' + current.value.name + '采样'
})
</script>

<template>
  <section class="panel trend" :aria-labelledby="id">
    <div class="heading">
      <h2 :id="id" class="sr-only">{{ current.label }}</h2>
      <Choice v-model="metric" class="metric" label="主机趋势指标" :options="metrics" small />
      <div class="ranges" role="group" aria-label="主机趋势时间范围">
        <Button v-for="option in ranges" :key="option.value" type="button" variant="ghost" size="sm"
          :aria-pressed="hostRange === option.value" @click="hostRange = option.value">
          {{ option.label }}
        </Button>
      </div>
    </div>
    <div class="legend">
      <span>{{ network ? '物理网口合计' : '当前' }} <b>{{ format(summary[metric]) }}</b></span>
      <span v-if="network">累计 <b>{{ formatBytes(hostStatus.summary?.[current.bytes]) }}</b></span>
      <span v-else-if="average != null" class="mean">采样均值 <b>{{ format(average) }}</b></span>
      <small v-if="times.length">{{ bounds[1] - bounds[0] + 1 }} 个采样点</small>
    </div>
    <div v-if="perPort && series.length" class="ports" aria-label="已连接网口">
      <span v-for="row in series" :key="row.name">
        <i :style="{ background: row.color }"></i>{{ row.name }} <b>{{ format(row.latest) }}</b>
      </span>
    </div>
    <template v-if="samples.length">
      <div class="plot" tabindex="0" role="slider" :aria-label="current.label + '历史采样'"
        :aria-valuemin="bounds[0]" :aria-valuemax="bounds[1]" :aria-valuenow="active"
        :aria-valuetext="sampleTime(selected.time) + ' ' + readings.map(row => row.name + ' ' + format(row.value)).join('，')"
        @pointermove="inspect" @pointerdown="inspect" @pointercancel="cursor = null"
        @pointerleave="event => { if (event.pointerType !== 'touch') cursor = null }"
        @keydown="move" @blur="cursor = null" @wheel="wheel">
        <div v-for="level in [0, 1, 2, 3, 4]" :key="level" class="level" :style="{ bottom: level * 25 + '%' }">
          <span>{{ Number((scale.step * level).toFixed(1)) }}<small v-if="level === 4">{{ scale.unit }}</small></span>
        </div>
        <div class="times" aria-hidden="true">
          <span v-for="(label, i) in labels" :key="i" :style="{ left: i / 6 * 100 + '%' }">{{ label }}</span>
        </div>
        <svg :key="metric + hostRange" class="curve" viewBox="0 0 1000 200" preserveAspectRatio="none" aria-hidden="true">
          <defs>
            <linearGradient :id="id + '-colors'">
              <stop stop-color="#b7a5fb" />
              <stop offset=".36" stop-color="#d6baf7" />
              <stop offset=".68" stop-color="#f3c3cf" />
              <stop offset="1" stop-color="#ffc28e" />
            </linearGradient>
            <linearGradient :id="id + '-fade'" x2="0" y2="1">
              <stop stop-color="white" stop-opacity=".55" />
              <stop offset="1" stop-color="white" stop-opacity=".08" />
            </linearGradient>
            <mask :id="id + '-mask'">
              <rect width="1000" height="200" :fill="`url(#${id}-fade)`" />
            </mask>
          </defs>
          <path v-if="!perPort" :d="curves[0].area" :fill="`url(#${id}-colors)`" :mask="`url(#${id}-mask)`" />
          <path v-for="row in curves" :key="row.name" :d="row.path" fill="none" stroke-linecap="round"
            :stroke="row.color || 'currentColor'" vector-effect="non-scaling-stroke" />
        </svg>
        <p v-if="!windowSamples.length" class="gap" role="status">所选时段暂无读数</p>
        <div v-if="average != null" class="average" :style="{ top: y(average) + '%' }"></div>
        <div class="inspection" aria-hidden="true" :style="{ '--x': fraction + '%' }">
          <div v-for="row in markers" :key="row.name" class="marker" :style="{ top: y(row.value) + '%', background: row.color }"></div>
          <template v-if="cursor !== null">
            <div class="vertical"></div>
            <div v-if="!perPort && markers.length" class="horizontal" :style="{ top: y(markers[0].value) + '%' }"></div>
            <div class="reading" :class="{ below: markers.length && y(markers[0].value) < 50 }">
              <time>{{ sampleTime(selected.time) }}</time>
              <div v-for="row in readings" :key="row.name">
                <i v-if="row.color" :style="{ background: row.color }"></i>
                <span class="truncate">{{ row.name }}</span><b>{{ format(row.value) }}</b>
              </div>
              <div v-if="metric === 'memory' && selected.cpu != null">CPU <b>{{ selected.cpu.toFixed(1) }}%</b></div>
            </div>
          </template>
        </div>
      </div>
      <HistoryZoom v-model="bounds" :times="times" class="zoom-bar" />
    </template>
    <p v-else class="empty" role="status">{{ emptyText }}</p>
  </section>
</template>

<style scoped>
.trend {
  min-width: 0;
  min-height: 316px;
  display: flex;
  flex-direction: column;
  padding: 16px var(--gutter, 20px) 18px;
  container-type: inline-size;
}
.heading, .ranges, .legend, .legend span {
  display: flex;
  align-items: center;
}
.heading {
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.heading :deep(.metric:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
.heading :deep(.metric) {
  padding-inline: 3px;
  border: 0;
  box-shadow: none;
  color: var(--text);
  font-weight: 600;
  font-size: 16px;
  line-height: 24px;
  letter-spacing: -.02em;
}
.ranges {
  padding: 3px;
  border-radius: 9px;
  background: var(--soft);
}
.ranges button {
  height: 26px;
  padding: 0 9px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
  transition: color 180ms, background-color 180ms, box-shadow 180ms;
}
.ranges button:hover { color: var(--text); background: #ebedf1; }
.ranges button[aria-pressed="true"] {
  background: white;
  color: var(--text);
  box-shadow: 0 1px 3px #17181c14, 0 0 0 1px #17181c08;
}
.legend {
  flex-wrap: wrap;
  gap: 18px;
  margin-top: 10px;
  color: var(--muted);
  font-size: 12px;
}
.legend span { gap: 6px; }
.legend b, .reading b { color: var(--text); font-weight: 550; }
.legend small { margin-left: auto; font-size: 11px; }
.ports, .ports span { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 14px; }
.ports { max-height: 68px; overflow: auto; font-size: 12px; margin-top: 8px; }
.ports span { gap: 5px; overflow-wrap: anywhere; }
.ports b { font-weight: 450; color: var(--muted); }
.ports i, .reading i { width: 7px; height: 7px; border-radius: 50%; flex: none; }
.legend:has(.mean) span::before {
  content: '';
  width: 14px;
  border-top: 2px solid var(--text);
}
.legend:has(.mean) .mean::before { border-top: 1.5px dashed #898b93; }
.empty {
  margin: auto;
  color: var(--muted);
  font-size: 13px;
}
.zoom-bar { margin-inline: 42px 8px; }
.gap { position: absolute; inset: 0; display: grid; place-items: center; font-size: 13px; }
.plot {
  cursor: crosshair;
  touch-action: pan-y;
  flex: 1;
  min-height: 164px;
  margin: 24px 8px 28px 42px;
  position: relative;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.3;
  user-select: none;
}
.level, .times, .average, .horizontal {
  position: absolute;
  width: 100%;
}
.level { border-top: 1px dashed var(--line); }
.level:first-child { border-top-style: solid; }
.level span {
  position: absolute;
  right: calc(100% + 12px);
  transform: translateY(-50%);
}
.level small { display: block; font-size: 10px; text-align: right; white-space: nowrap; }
.times { top: calc(100% + 12px); }
.times span { position: absolute; transform: translateX(-50%); white-space: nowrap; }
.times span:first-child { transform: none; }
.times span:last-child { transform: translateX(-100%); }
.curve, .inspection {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  color: var(--text);
  overflow: visible;
}
.curve, .inspection { pointer-events: none; }
.curve { stroke-width: 2.1px; animation: reveal 180ms ease-out; }
@keyframes reveal {
  from { opacity: .42; transform: translateY(3px); }
}
.curve path { transition: d 180ms ease-out; }
.average { border-top: 1px dashed #676b748c; }
.marker {
  position: absolute;
  left: var(--x);
  transform: translate(-50%, -50%);
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--text);
  border: 2px solid white;
  box-shadow: 0 0 0 2px #191b2010;
}
.average { transition: top 180ms ease-out; }
.vertical {
  position: absolute;
  height: 100%;
  left: var(--x);
  border-left: 1px dashed #474c55b3;
}
.horizontal { border-top: 1px dashed #474c555c; }
.reading {
  position: absolute;
  bottom: 53%;
  left: clamp(min(50%, 98px), var(--x), max(50%, 100% - 98px));
  transform: translateX(-50%);
  width: min(195px, 100% + 12px);
  max-height: 100%;
  overflow: auto;
  white-space: nowrap;
  padding: 10px 12px;
  border-radius: 10px;
  background: #fff;
  box-shadow: 0 4px 18px #17181c14, 0 0 0 1px #17181c0a;
  font-size: 12px;
  color: var(--muted);
}
.reading.below { top: 53%; bottom: auto; }
.reading:has(i) { top: 50%; bottom: auto; transform: translate(-50%,-50%); pointer-events: auto; }
.reading b { margin-left: auto; }
.reading div {
  margin-top: 5px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}
.reading time { color: var(--text); font-weight: 550; }
@container (max-width: 445px) {
  .times span:nth-child(even) { display: none; }
  .legend { gap: 12px; }
  .legend span { gap: 4px; }
  .plot, .zoom-bar { margin-left: 34px; }
  .level span { right: calc(100% + 8px); }
}
@container (max-width: 400px) {
  .ranges { width: 100%; }
  .ranges button { flex: 1; height: 30px; padding-inline: 3px; }
  .legend { gap: 4px 12px; }
  .legend small { margin-left: 0; }
}
@container (max-width: 315px) {
  .times span:not(:first-child, :last-child) { display: none; }
}
</style>
