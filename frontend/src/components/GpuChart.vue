<script setup>
import { computed, ref, useId, watch } from 'vue'
import { Eye, EyeOff } from '@/icons'
import { alignSeries, formatReading, ownerSeries, sumValues, trace, validLimit } from '@/lib/telemetry'
import { clock } from '@/lib/lab'

const props = defineProps({
  history:{ type:Object, required:true },
  selected:{ type:Object, default:null },
  metric:{ type:Object, required:true },
  hours:Number,
  grouped:Boolean,
  failed:Boolean,
})
const uid = useId()
const cursor = ref(null)
const emphasis = ref(null)
const hidden = ref(new Map())
const scope = computed(() => props.selected
  ? props.history.cards.filter(c => c.gpu.index === props.selected.index)
  : props.history.cards)
const memoryView = ref('device')
const breakdown = computed(() => !props.history.pending && props.selected && props.metric.id === 'memory'
  ? ownerSeries(props.selected) : [])
const owners = computed(() => memoryView.value === 'owners' && breakdown.value.length > 0)
const key = computed(() => [props.metric.id, owners.value, props.selected ? 'single' : 'group',
  ...scope.value.map(c => c.gpu.uuid || c.gpu.index)].join(':'))
const format = value => formatReading(value, props.metric)
const domain = computed(() => {
  if (!owners.value) return props.history
  const end = Math.max(...breakdown.value.map(row => row.points.at(-1).time))
  // Go creates the carry-in sample at request start and timestamps the final point
  // slightly later. Keep both endpoints even when they straddle the window by a few ms.
  const start = Math.min(end - props.history.span, ...breakdown.value.map(row => row.points[0].time))
  return { start, end, span: end - start, maxGap: Infinity }
})

function timeLabel(time, detailed=false) {
  if (props.hours <= 1) return clock(time, detailed)
  const d = new Date(time)
  const date = (d.getMonth()+1) + '/' + d.getDate()
  if (detailed) return date + ' ' + clock(time, true)
  if (props.hours === 24) return time === domain.value.start || time === domain.value.end ? date : clock(time)
  return date
}

const aligned = computed(() => {
  const rows = owners.value ? breakdown.value : scope.value.map(({gpu, color, points}) => ({
    id: gpu.uuid || 'gpu-' + gpu.index, name: 'GPU ' + gpu.index, color, points, current:gpu[props.metric.id],
  }))
  const { start, end } = domain.value
  const { times, lines } = alignSeries(rows, props.metric, start, end)
  if (!owners.value && props.metric.sum && lines.length > 1) {
    lines.push({
      id: 'sum', name: props.grouped ? '本组合计' : '整机合计', color: '#303842',
      values: sumValues(lines, times), sum: true,
    })
  }
  return { times, lines }
})
const times = computed(() => aligned.value.times)
const series = computed(() => aligned.value.lines)
function latestReading(row) {
  if (owners.value) return row.values.at(-1)
  if (!row.sum) return row.current
  const values = scope.value.map(({gpu}) => gpu[props.metric.id])
  return values.every(Number.isFinite) ? values.reduce((a,b)=>a+b,0) : null
}
const visible = computed(() => series.value.filter(row => !hidden.value.get(key.value)?.has(row.id)))
const hasSamples = computed(() => visible.value.some(row => row.values.some(Number.isFinite)))
const hasScale = computed(() => visible.value.some(row => row.sum && row.values.some(Number.isFinite)))
const temperatureTargets = computed(() => {
  if (props.metric.id !== 'temp') return []
  const targets = new Map()
  for (const {gpu} of scope.value) {
    if (!validLimit(gpu.targetTemp) || !visible.value.some(row =>
      row.id === (gpu.uuid || 'gpu-' + gpu.index) && row.values.some(Number.isFinite))) continue
    if (!targets.has(gpu.targetTemp)) targets.set(gpu.targetTemp, [])
    targets.get(gpu.targetTemp).push(gpu.index)
  }
  return Array.from(targets, ([value, indices]) => ({ value, indices }))
})

// Use reported hardware limits when present. Expand for excursions above a limit.
const scales = computed(() => {
  const limits = props.metric.capacity ? scope.value.map(({gpu}) => gpu[props.metric.capacity]).filter(validLimit) : []
  let device = Math.max(props.metric.limit ?? 0, ...limits, ...temperatureTargets.value.map(t => t.value))
  let sum = limits.length === scope.value.length ? limits.reduce((a,b) => a+b, 0) : 0
  for (const row of series.value) {
    const peak = Math.max(0, ...row.values.filter(Number.isFinite))
    if (row.sum) sum = Math.max(sum, peak)
    else device = Math.max(device, peak)
  }
  return { device, sum }
})
const curves = computed(() => visible.value.map(row => {
  // A zero-only series without a reported maximum has just the baseline tick.
  const limit = (row.sum ? scales.value.sum : scales.value.device) || 1
  return { ...row, limit, ...trace(times.value, row.values, limit, domain.value) }
}))
const active = computed(() => Math.max(0, Math.min(cursor.value ?? Infinity, times.value.length - 1)))
const fraction = computed(() => 100 * (times.value[active.value] - domain.value.start) / domain.value.span)
const points = computed(() => curves.value.map(row => {
  const value = row.values[active.value]
  return { ...row, value, y: Number.isFinite(value) ? 100 - 100 * value / row.limit : null }
}))
const markers = computed(() => points.value.filter(row => row.y !== null))
const readings = computed(() => {
  if (points.value.length <= 9) return points.value
  return [...points.value].sort((a,b) => (b.value ?? -Infinity) - (a.value ?? -Infinity)).slice(0,8)
})
const xLabels = computed(() => Number.isFinite(domain.value.start)
  ? Array.from({length:7}, (_,i) => timeLabel(domain.value.start + i * domain.value.span / 6)) : [])
const average = values => values.length ? values.reduce((a,b) => a+b, 0) / values.length : null
const summary = computed(() => {
  const primary = visible.value.filter(row => !row.sum)
  const rows = props.selected ? primary.slice(0,1) : (primary.length ? primary : visible.value)
  const values = rows.flatMap(row => row.values.filter(Number.isFinite))
  return {
    name: rows.length === 1 ? rows[0].name : (props.grouped ? '本组当前均值' : '当前均值'),
    average: average(values), peak: values.length ? Math.max(...values) : null,
    latest: average(rows.map(latestReading).filter(Number.isFinite)),
  }
})
watch([key, () => props.hours], () => {
  cursor.value = null
  emphasis.value = null
})
function toggle(id) {
  if (!hidden.value.has(key.value)) hidden.value.set(key.value, new Set())
  const muted = hidden.value.get(key.value)
  if (muted.has(id)) muted.delete(id)
  else muted.add(id)
  emphasis.value = null
}
function inspect(event) {
  const rect = event.currentTarget.getBoundingClientRect()
  const ratio = Math.max(0, Math.min(1, (event.clientX - rect.left) / rect.width))
  const time = domain.value.start + ratio * domain.value.span
  cursor.value = times.value.reduce((nearest, sample, i) =>
    Math.abs(sample - time) < Math.abs(times.value[nearest] - time) ? i : nearest, 0)
}
function move(event) {
  const last = times.value.length-1
  const indices = { ArrowLeft:active.value-1, ArrowRight:active.value+1, Home:0, End:last }
  if (event.key === 'Escape') cursor.value = null
  if (Object.hasOwn(indices,event.key)) {
    event.preventDefault()
    cursor.value = Math.max(0,Math.min(last,indices[event.key]))
  }
}
</script>

<template>
  <div class="graph" :class="{single:selected}">
    <div class="summary">
      <div v-if="!selected" class="latest"><strong>{{ format(summary.latest) }}</strong>
        <span>{{ summary.name }} · {{ metric.label }}</span>
      </div>
      <div v-else-if="breakdown.length" class="memory-mode" role="group" aria-label="显存统计来源">
        <button :aria-pressed="!owners" @click="memoryView='device'">设备显存</button>
        <button :aria-pressed="owners" @click="memoryView='owners'">进程归属</button>
      </div>
      <span v-else class="measure-title">{{ metric.label }}趋势</span>
      <div class="stats">
        <span v-for="t in temperatureTargets" :key="t.value" class="target">
          <template v-if="t.indices.length < scope.length">GPU {{ t.indices.join('、') }} </template>温控目标 {{ t.value }} °C
        </span>
        <span v-if="owners && hasSamples" class="owner-title">{{ summary.name }}</span>
        <span>采样平均 <b>{{ format(summary?.average) }}</b></span>
        <span>峰值 <b>{{ format(summary?.peak) }}</b></span>
      </div>
    </div>
    <div class="stage" :class="{dual:hasScale}">
      <div v-for="n in [0,1,2,3,4]" class="guide" :key="n" :style="{bottom:n*25+'%'}">
        <span v-if="hasSamples && (scales.device || n === 0)">{{ format(n*scales.device/4) }}</span>
        <span v-if="hasScale && (scales.sum || n === 0)" class="sum-label">{{ format(n*scales.sum/4) }}</span>
      </div>
      <div v-for="t in temperatureTargets" :key="t.value" class="target-rule" :style="{bottom:100*t.value/scales.device+'%'}"></div>
      <div v-if="history.pending" role="status" class="empty">{{ failed ? '未能获取该时段的采样' : '正在获取该时段的采样' }}</div>
      <div v-else-if="!visible.length" class="empty">
        当前未选择曲线 <button @click="hidden.delete(key)">显示全部</button>
      </div>
      <div v-else-if="!hasSamples" role="status" class="empty">该时段暂无{{ metric.label }}数据</div>
      <div v-else class="plot" tabindex="0" role="slider" :aria-label="metric.label+'历史采样'"
        aria-valuemin="0" :aria-valuemax="times.length-1" :aria-valuenow="active"
        :aria-valuetext="timeLabel(times[active],true)+' '+points.map(p=>p.name+' '+format(p.value)).join('，')"
        @pointerdown="inspect" @pointermove="inspect" @pointerleave="e=>{ if(e.pointerType!=='touch') cursor=null }"
        @keydown="move" @blur="cursor=null" @pointercancel="cursor=null">
        <svg :key="key+hours" viewBox="0 0 1000 200" preserveAspectRatio="none" aria-hidden="true">
          <defs>
            <linearGradient :id="uid+'-wash'" x1="0" y1="0" x2="0" y2="1">
              <stop :stop-color="visible[0].color" stop-opacity=".22" />
              <stop offset="1" :stop-color="visible[0].color" stop-opacity=".012" />
            </linearGradient>
          </defs>
          <path v-if="selected || visible.length===1" :d="curves[0].area" :fill="'url(#'+uid+'-wash)'" />
          <path v-for="row in curves" :key="row.id" :d="row.path" fill="none" stroke-linejoin="round" stroke-linecap="round"
            :stroke="row.color" :stroke-width="selected || emphasis===row.id ? 2.3 : 1.85"
            :stroke-dasharray="row.sum || row.aggregate ? '5 4' : undefined"
            :opacity="emphasis && emphasis!==row.id ? .16 : 1" vector-effect="non-scaling-stroke" />
        </svg>
        <div class="track" :class="{inspecting:cursor!==null}" :style="{left:fraction+'%'}">
          <i v-for="p in markers" :key="p.id" :style="{top:p.y+'%',background:p.color,opacity:emphasis && emphasis!==p.id ? .2 : 1}"></i>
        </div>
        <div v-if="cursor!==null" class="reading" :style="{left:'clamp(81px,' + fraction + '%,100% - 81px)'}" :class="{left:fraction>50}">
          <time>{{ timeLabel(times[active],true) }}</time>
          <small v-if="points.length > 9">前 8 项 · 共 {{ points.length }} 项</small>
          <div v-for="row in readings" :key="row.id"><i :style="{background:row.color}"></i>
            <span class="truncate">{{ row.name }}</span><b>{{ format(row.value) }}</b>
          </div>
        </div>
      </div>
      <div class="axis"><span v-for="(label,i) in xLabels" :key="i" :style="{left:i*100/6+'%'}">{{ label }}</span></div>
    </div>
    <div v-if="series.length>1 || !selected" class="legend" role="group" aria-label="趋势曲线">
      <button v-for="row in series" :key="row.id" :aria-pressed="!hidden.get(key)?.has(row.id)"
        @click="toggle(row.id)" @pointerenter="emphasis=hidden.get(key)?.has(row.id)?null:row.id" @pointerleave="emphasis=null"
        @focus="emphasis=hidden.get(key)?.has(row.id)?null:row.id" @blur="emphasis=null">
        <i :style="{background:row.color}" :class="{sum:row.sum || row.aggregate}"></i>
        <span class="line-name">{{ row.name }}{{ row.sum && hasScale ? ' · 右轴' : '' }}</span><span>{{ format(latestReading(row)) }}</span>
      </button>
      <button v-if="series.length>1" class="toggle" @click="visible.length ? hidden.set(key,new Set(series.map(s=>s.id))) : hidden.delete(key)">
        <component :is="visible.length?EyeOff:Eye" :size="14" />{{ visible.length?'全部隐藏':'全部显示' }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.memory-mode { display:flex; background:var(--soft); padding:3px; gap:2px; border-radius:10px; }
.memory-mode button { padding:4px 10px; border-radius:7px; }
.memory-mode button[aria-pressed=true] { background:#fff; color:var(--text); box-shadow:var(--shadow); }
.owner-title,.legend .line-name { overflow-wrap:anywhere; color:var(--text); }
.legend span:last-child { white-space:nowrap; }
.graph { container-type:inline-size; min-width:0; }
.summary,.latest,.stats,.legend,.legend button,.reading div,.empty { display:flex; align-items:center; }
.summary { justify-content:space-between; flex-wrap:wrap; gap:10px; padding-top:16px; color:var(--muted); font-size:12px; }
.latest { align-items:baseline; gap:10px; }
.measure-title { font-size:13px; color:#4a535f; font-weight:540; }
.single .stage { height:clamp(210px,27vh,320px); }
.latest strong { font-size:33px; font-weight:530; color:var(--text); letter-spacing:-.045em; line-height:1.2; }
.stats { gap:18px; flex-wrap:wrap; }
.stats b { margin-left:3px; color:var(--text); font-weight:550; }
.target { color:#965d28; }
.stage { position:relative; margin:26px 14px 42px 67px; height:clamp(198px,24vh,300px); }
.stage.dual { margin-inline:67px 77px; }
.guide,.target-rule { position:absolute; width:100%; border-top:1px dashed #e9ebef; }
.guide:first-child { border-top-style:solid; }
.guide span,.axis span { white-space:nowrap; position:absolute; color:var(--muted); font-size:11px; }
.guide span { right:calc(100% + 11px); transform:translateY(-50%); }
.guide .sum-label { left:calc(100% + 11px); right:auto; }
.target-rule { border-color:#ce8d49; }
.plot,.empty { position:absolute; inset:0; }
.empty { justify-content:center; gap:10px; font-size:13px; color:var(--muted); }
.empty button { color:var(--accent); }
.plot { cursor:crosshair; touch-action:pan-y; user-select:none; }
.plot svg { width:100%; height:100%; overflow:visible; animation:reveal .28s var(--ease); }
.plot path { transition:opacity .14s; }
@keyframes reveal { from { opacity:.3; transform:translateY(4px); } }
.track { position:absolute; top:0; bottom:0; pointer-events:none; }
.track.inspecting { border-left:1px dashed #a6aeb7; }
.track i { position:absolute; width:8px; height:8px; border-radius:50%; border:1.5px solid #fff; transform:translate(-50%,-50%); }
.axis { position:absolute; top:calc(100% + 10px); width:100%; }
.axis span { transform:translateX(-50%); }
.axis span:first-child { transform:none; }
.axis span:last-child { transform:translateX(-100%); }
.legend { gap:6px 8px; flex-wrap:wrap; max-height:180px; overflow:auto; }
.legend button:focus-visible { outline-offset:-2px; }
.legend button { gap:6px; border-radius:5px; font-size:12px; padding:6px 8px; background:#f5f6f8; font-weight:490; }
.legend button:hover { background:#e9edf2; }
.legend button[aria-pressed=false] { text-decoration:line-through; color:var(--muted); background:white; }
.legend i,.reading i { display:inline-block; width:8px; height:8px; flex-shrink:0; border-radius:50%; }
.legend i.sum { width:12px; height:2px; border-radius:0; clip-path:polygon(0 0,40% 0,40% 100%,60% 100%,60% 0,100% 0,100% 100%,0 100%); }
.legend span { color:#59616b; font-weight:430; }
.legend .toggle { margin-left:auto; background:transparent; color:var(--muted); }
.reading { position:absolute; z-index:1; pointer-events:none; width:162px; top:48%; transform:translate(-50%,-50%); padding:10px 11px; border:1px solid var(--line); border-radius:9px; font-size:11.5px; background:white; box-shadow:0 3px 14px #26374a14; }
.reading time { display:block; color:var(--muted); margin-bottom:6px; }
.reading div { gap:6px; margin-top:2px; }
.reading b { margin-left:auto; font-weight:560; white-space:nowrap; }
@container(min-width:510px) {
  .reading { translate:91px; }
  .reading.left { translate:-91px; }
}
@container(max-width:550px) {
  .stage { margin-left:54px; height:225px; }
  .stage.dual { margin-inline:54px 62px; }
  .axis span:nth-child(even) { display:none; }
  .axis span { font-size:10px; }
  .latest strong { font-size:28px; }
  .stats { gap:5px 12px; }
  .guide span { font-size:10px; right:calc(100% + 5px); }
  .guide .sum-label { left:calc(100% + 5px); }
  .legend { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); }
  .legend button { justify-content:flex-start; font-size:11px; gap:4px; padding-inline:4px; }
  .legend .toggle { margin-left:0; }
  .legend button { min-width:0; flex-wrap:wrap; }
  .stage .reading { max-width:calc(100% + 54px); }
}
@container(max-width:360px) {
  .axis span:not(:first-child,:last-child) { display:none; }
}
</style>
