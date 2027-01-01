<script setup>
import { computed, ref, useId } from 'vue'
import { Button } from '@/components/ui/button'
import { clock, hostRange, hostStatus, loading, refreshError } from '@/lib/lab'

defineProps({ lineId: String })
const id = useId()
const ranges = [
  { key: '1h', label: '1 小时', hours: 1 },
  { key: '24h', label: '24 小时', hours: 24 },
  { key: '7d', label: '7 天', hours: 168 },
  { key: '30d', label: '30 天', hours: 720 },
]
const range = computed(() => ranges.find(item => item.key === hostRange.value) ?? ranges[0])
const span = computed(() => range.value.hours * 3600000)
const cursor = ref(100)
const inspecting = ref(false)
const waiting = computed(() => !!hostStatus.value.range && hostStatus.value.range !== range.value.key)
const gib = 1024 ** 3
const current = computed(() => {
  const used = hostStatus.value.summary?.memoryUsedBytes
  return Number.isFinite(used) && used >= 0 ? used / gib : null
})

// The server returns time buckets and a final point at the end of the query window.
// Leave the beginning blank when the host has less history than the requested range.
const trend = computed(() => {
  if (waiting.value) return null
  const samples = (hostStatus.value.points ?? [])
    .map(point => ({ time: Date.parse(point.timestamp), used: point.memoryUsedBytes, cpu: point.cpuPercent }))
    .filter(point => point.time > 0 && Number.isFinite(point.used) && point.used >= 0)
    .sort((a, b) => a.time - b.time)
  if (!samples.length) return null
  const end = samples.at(-1).time
  const start = end - span.value
  const points = samples.filter(point => point.time >= start).map(point => ({
    time: point.time, x: (point.time - start) / span.value * 100,
    memory: point.used / gib, cpu: point.cpu,
  }))
  const average = points.reduce((sum, point) => sum + point.memory, 0) / points.length
  const peak = Math.max(...points.map(point => point.memory))
  const tickSize = peak >= 40 ? 5 : peak >= 4 ? 1 : 0.1
  const step = Math.max(tickSize, Math.ceil(peak / (4 * tickSize)) * tickSize)
  const line = points.map((point, i) =>
    `${i ? 'L' : 'M'} ${point.x} ${100 - point.memory / (4 * step) * 100}`,
  ).join(' ')
  return { points, end, average, step, line, area: `${line} L 100 100 L ${points[0].x} 100 Z` }
})

const selectedIndex = computed(() => trend.value?.points.reduce((best, point, index, points) => (
  Math.abs(point.x - cursor.value) < Math.abs(points[best].x - cursor.value) ? index : best
), 0))
const selected = computed(() => trend.value?.points[selectedIndex.value])
const y = value => 100 - value / (4 * trend.value.step) * 100
const day = time => `${new Date(time).getMonth() + 1}/${new Date(time).getDate()}`
const tickLabel = time => range.value.hours > 24 ? day(time) : clock(time)
const timestamp = time => `${day(time)} ${clock(time, true)}`

function changeRange(value) {
  hostRange.value = value
  cursor.value = 100
  inspecting.value = false
}

function hover(event) {
  if (event.pointerType !== 'mouse' || event.buttons) return
  const { left, width } = event.currentTarget.getBoundingClientRect()
  cursor.value = Math.max(0, Math.min(100, (event.clientX - left) / width * 100))
  inspecting.value = true
}

function step(offset) {
  const points = trend.value.points
  const index = Math.max(0, Math.min(points.length - 1, selectedIndex.value + offset))
  cursor.value = points[index].x
  inspecting.value = true
}
</script>

<template>
  <section class="panel trend" :aria-labelledby="id">
    <div class="heading">
      <h2 :id="id">主机内存趋势</h2>
      <div class="ranges" role="group" aria-label="趋势时间范围">
        <Button
          v-for="option in ranges" :key="option.key" type="button" variant="ghost" size="sm"
          :aria-pressed="range.key === option.key" @click="changeRange(option.key)"
        >
          {{ option.label }}
        </Button>
      </div>
    </div>
    <div class="legend">
      <span>当前 <b>{{ current == null ? '—' : `${current.toFixed(1)} GiB` }}</b></span>
      <span v-if="trend">采样均值 <b>{{ trend.average.toFixed(1) }} GiB</b></span>
    </div>
    <div
      v-if="trend" class="plot"
      @pointermove="hover"
      @pointerleave="event => { if (event.pointerType === 'mouse') inspecting = false }"
    >
      <div v-for="level in [0, 1, 2, 3, 4]" :key="level" class="level" :style="{ bottom: level * 25 + '%' }">
        <span>{{ Number((trend.step * level).toFixed(1)) }}</span>
      </div>
      <div class="times" aria-hidden="true">
        <span v-for="tick in [0, 1, 2, 3, 4, 5, 6]" :key="tick" :style="{ left: tick / 6 * 100 + '%' }">
          {{ tickLabel(trend.end - span * (1 - tick / 6)) }}
        </span>
      </div>
      <svg :key="range.key" class="curve" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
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
            <rect width="100" height="100" :fill="`url(#${id}-fade)`" />
          </mask>
        </defs>
        <path
          :d="trend.area" :fill="`url(#${id}-colors)`"
          :mask="`url(#${id}-mask)`"
        />
        <path :id="lineId" :d="trend.line" fill="none" stroke="currentColor" vector-effect="non-scaling-stroke" />
      </svg>
      <div class="average" :style="{ top: y(trend.average) + '%' }"></div>
      <div class="latest" :style="{ top: y(trend.points.at(-1).memory) + '%' }"></div>
      <div
        v-if="inspecting"
        class="inspection" aria-hidden="true"
        :style="{ '--x': selected.x + '%', '--y': y(selected.memory) + '%' }"
      >
        <div class="vertical"></div>
        <div class="horizontal"></div>
        <div class="marker"></div>
        <div class="reading" :class="{ below: y(selected.memory) < 50 }">
          <time>{{ timestamp(selected.time) }}</time>
          <div>已用内存 <b>{{ selected.memory.toFixed(2) }} GiB</b></div>
          <div v-if="Number.isFinite(selected.cpu)">CPU <b>{{ selected.cpu.toFixed(1) }}%</b></div>
        </div>
      </div>
      <input
        v-model.number="cursor" type="range" min="0" max="100" step="any"
        aria-label="查看各时刻的主机内存占用"
        :aria-valuetext="`${timestamp(selected.time)}，已用内存 ${selected.memory.toFixed(2)} GiB`"
        @focus="inspecting = true" @input="inspecting = true" @pointerdown="inspecting = true"
        @keydown.left.down.prevent="step(-1)" @keydown.right.up.prevent="step(1)"
        @blur="inspecting = false" @keydown.esc="inspecting = false"
      />
    </div>
    <p v-else class="empty" role="status">
      <template v-if="refreshError.includes('主机')">主机数据读取失败</template>
      <template v-else-if="waiting || loading">正在读取内存采样…</template>
      <template v-else>暂无主机内存采样</template>
    </p>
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
h2 {
  margin: 0;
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
.legend span::before {
  content: '';
  width: 14px;
  border-top: 2px solid var(--text);
}
.legend span + span::before { border-top: 1.5px dashed #898b93; }
.empty {
  margin: auto;
  color: var(--muted);
  font-size: 13px;
}
.plot {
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
.curve { stroke-width: 2.1px; animation: reveal 180ms ease-out; }
@keyframes reveal {
  from { opacity: .42; transform: translateY(3px); }
}
.curve path { transition: d 180ms ease-out; }
.average { border-top: 1px dashed #676b748c; }
.latest, .marker {
  position: absolute;
  left: 100%;
  transform: translate(-50%, -50%);
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--text);
  border: 2px solid white;
  box-shadow: 0 0 0 2px #191b2010;
}
.latest, .average { transition: top 180ms ease-out; }
.vertical {
  position: absolute;
  height: 100%;
  left: var(--x);
  border-left: 1px dashed #474c55b3;
}
.horizontal { top: var(--y); border-top: 1px dashed #474c555c; }
.marker { top: var(--y); left: var(--x); }
.reading {
  position: absolute;
  top: calc(var(--y) - 13px);
  left: clamp(86px, var(--x), 100% - 86px);
  transform: translate(-50%, -100%);
  min-width: 172px;
  white-space: nowrap;
  padding: 10px 12px;
  border-radius: 10px;
  background: #fff;
  box-shadow: 0 4px 18px #17181c14, 0 0 0 1px #17181c0a;
  font-size: 12px;
  color: var(--muted);
}
.reading.below { top: calc(var(--y) + 13px); transform: translateX(-50%); }
.reading div {
  margin-top: 5px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.reading time { color: var(--text); font-weight: 550; }
.plot input {
  position: absolute;
  top: 0;
  left: -8px;
  width: calc(100% + 16px);
  height: 100%;
  margin: 0;
  opacity: 0;
  cursor: crosshair;
  touch-action: pan-y;
}
.plot:has(input:focus-visible) { outline: 2px solid var(--accent); outline-offset: 6px; }
@container (max-width: 420px) {
  .times span:nth-child(even) { display: none; }
  .legend { gap: 12px; }
  .legend span { gap: 4px; }
  .plot { margin-left: 34px; }
  .level span { right: calc(100% + 8px); }
}
@container (max-width: 380px) {
  .ranges { width: 100%; }
  .ranges button { flex: 1; height: 30px; padding-inline: 3px; }
  .legend { justify-content: space-between; }
}
</style>
