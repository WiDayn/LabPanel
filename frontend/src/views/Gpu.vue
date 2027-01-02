<script setup>
import { computed, ref, watch } from 'vue'
import { Activity, Cable, Check, ChevronLeft, ChevronRight, Copy, Fan, Gpu, MemoryStick, Refresh, Thermometer, Zap } from '@/icons'
import GpuChart from '@/components/GpuChart.vue'
import GpuInterconnect from '@/components/GpuInterconnect.vue'
import GpuStatus from '@/components/GpuStatus.vue'
import GpuProcesses from '@/components/GpuProcesses.vue'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { gpus, gpuStatus, gpuProcesses, gpuRange, clock, go, target, linkedRun, routeQuery, refresh, refreshError, loading, toast } from '@/lib/lab'
import { copyText } from '@/lib/copy'
import { makeHistory, metrics, ranges, trace, formatReading, formatMemory, percent, validLimit, withDeviceData } from '@/lib/telemetry'

const icons = {util:Activity, memory:MemoryStick, power:Zap, temp:Thermometer, fan:Fan}
const interconnect = computed(() => target.value === 'interconnect')
const linkedPid = computed(() => {
  const pid = Number(routeQuery.value.get('pid'))
  return !linkedRun.value && Number.isSafeInteger(pid) && pid > 0 ? pid : null
})
const devices = computed(() => withDeviceData(gpus.value, gpuStatus.value))
const gpuCount = computed(() => devices.value.length)
const lastCard = ref('')
const selectedPosition = computed(() => {
  const index = interconnect.value ? lastCard.value : target.value
  return devices.value.findIndex(gpu => String(gpu.index) === index)
})
const selected = computed(() => devices.value[selectedPosition.value] ?? null)
const metric = ref(metrics[0])
const range = computed(() => ranges.find(r => r.value === gpuRange.value) ?? ranges[0])
const group = ref(0)
const compareAll = ref(false)
const perGroup = 8
const groupCount = computed(() => Math.ceil(gpuCount.value / perGroup))
const inGroup = computed(() => devices.value.slice(group.value * perGroup, (group.value + 1) * perGroup))
const refreshing = ref(false)
const failed = computed(() => refreshError.value.split('、').includes('显卡'))
const stamp = computed(() => Date.parse(gpuStatus.value.updatedAt))
const showAll = computed(() => compareAll.value && !selected.value && groupCount.value > 1)
const data = computed(() => makeHistory(showAll.value ? devices.value : inGroup.value, gpuStatus.value, range.value))
const availableMetrics = computed(() => {
  const hasFan = data.value.cards.some(({ gpu, points }) =>
    (!selected.value || selected.value.index === gpu.index) &&
    (percent(gpu.fan) !== null || points.some(point => point.fan !== null)))
  const waitingForFan = data.value.pending && metric.value.id === 'fan'
  return hasFan || waitingForFan ? metrics : metrics.filter(item => item.id !== 'fan')
})
watch(availableMetrics, options => {
  if (!data.value.pending && !options.some(option => option.id === metric.value.id)) {
    metric.value = metrics.find(item => item.id === 'memory')
  }
})
const cardLines = computed(() => data.value.cards.filter(({gpu}) => inGroup.value.includes(gpu)).map(({gpu,points,color}) => ({
  gpu, color, ...trace(points.map(p => p.time), points.map(p => p.util), 100, data.value),
})))
const active = computed(() => {
  const used = new Set(gpuProcesses.value.map(p => p.gpu))
  return devices.value.filter(g => used.has(g.index)).length
})
const deviceSummary = computed(() => {
  const counts = new Map()
  for (const gpu of devices.value) {
    const name = gpu.name || '型号未知'
    counts.set(name, (counts.get(name) || 0) + 1)
  }
  return Array.from(counts, ([name, count]) => count + ' × ' + name).join(' · ')
})
watch([target, selectedPosition, gpuCount], () => {
  if (gpuCount.value <= perGroup) compareAll.value = false
  if (selected.value) {
    group.value = Math.floor(selectedPosition.value / perGroup)
    lastCard.value = String(selected.value.index)
  } else if (!interconnect.value) {
    lastCard.value = ''
  }
  if (group.value >= groupCount.value) group.value = 0
}, { immediate:true })

function changeTab(next) {
  if (next === interconnect.value) return
  const id = next ? 'interconnect' : lastCard.value
  const query = new URLSearchParams()
  if (linkedRun.value) query.set('run', linkedRun.value)
  if (linkedPid.value) query.set('pid', linkedPid.value)
  go('gpu', id + (query.size ? '?' + query : ''))
}

function changeGroup(delta) {
  group.value += delta
  go('gpu')
}
async function reload() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await refresh(false)
  } catch (error) {
    toast(error.message || '显卡数据刷新失败', true)
  } finally {
    refreshing.value = false
  }
}
</script>

<template>
  <div class="gpu-view">
    <header class="page-head">
      <div class="heading">
        <h1>显卡监控</h1>
        <div class="tabs" role="group" aria-label="显卡监控视图">
          <Tip :text="gpuStatus.available ? '数据由主机 nvidia-smi 采集' : ''">
            <button :aria-pressed="!interconnect" @click="changeTab(false)"><Activity :size="14"/>监控</button>
          </Tip>
          <button :aria-pressed="interconnect" @click="changeTab(true)"><Cable :size="14"/>互连</button>
        </div>
      </div>
      <div class="refresh">
        <span v-if="stamp > 0"><i v-if="gpuStatus.available && !failed" class="live-dot"></i>采样于 {{ clock(stamp,true) }}</span>
        <Button variant="outline" size="sm" @click="reload" :disabled="refreshing" :aria-busy="refreshing"><Refresh :class="{spin:refreshing}"/>刷新</Button>
      </div>
    </header>
    <div v-if="gpuStatus.available === false || !gpuCount" class="panel empty" role="status">
      <Gpu :size="26" />
      <span v-if="failed">无法获取显卡数据，请重试</span>
      <span v-else-if="loading && !gpuStatus.updatedAt">正在获取显卡数据</span>
      <span v-else>{{ gpuStatus.message || (gpuStatus.available === false ? '未检测到可用显卡' : '暂无显卡数据') }}</span>
    </div>
    <template v-else>
      <div v-if="failed" role="status" class="error-line">显卡数据刷新失败，当前显示上次采样结果</div>
      <div class="device-line">
        <div>
          <strong>{{ deviceSummary }}</strong>
          <span>驱动 {{ gpuStatus.driverVersion || '—' }}</span>
          <span>CUDA 支持上限 {{ gpuStatus.cudaSupportedVersion || '—' }}</span>
        </div>
        <span v-if="!interconnect && gpuStatus.processQueryFailed">进程采集失败</span>
        <span v-else-if="!interconnect">{{ active }} / {{ gpuCount }} 张有计算进程</span>
      </div>
      <KeepAlive><GpuInterconnect v-if="interconnect" /></KeepAlive>
      <div v-show="!interconnect" class="monitor">
        <div v-if="!interconnect && target && !selected" class="missing" role="status">
          未找到所选显卡 <Button variant="ghost" size="sm" @click="go('gpu')">查看全部</Button>
        </div>
        <div class="device-row" role="group" aria-label="选择显卡">
          <div v-if="groupCount>1" class="pagination">
            <span>GPU {{ inGroup[0]?.index }} – {{ inGroup.at(-1)?.index }}</span>
            <button type="button" class="compare" :aria-pressed="showAll" @click="compareAll=!showAll;go('gpu')">全部对比</button>
            <button class="icon-btn" :disabled="group===0" aria-label="上一组显卡" @click="changeGroup(-1)"><ChevronLeft :size="15" /></button>
            {{ group+1 }} / {{ groupCount }}
            <button class="icon-btn" :disabled="group===groupCount-1" aria-label="下一组显卡" @click="changeGroup(1)"><ChevronRight :size="15" /></button>
          </div>
          <div class="picker" :style="{'--count':inGroup.length}">
            <button v-for="{gpu,color,path,area} of cardLines" :key="gpu.uuid || gpu.index" type="button" class="gpu-option"
              :style="{'--ink':color}" :aria-pressed="selected?.index===gpu.index"
              :aria-label="'GPU '+gpu.index+' 负载 '+formatReading(gpu.util,metrics[0])" @click="go('gpu',selected?.index===gpu.index ? '' : String(gpu.index))">
              <span class="identity"><i></i>GPU {{ gpu.index }}<Check v-if="selected?.index===gpu.index" :size="13"/></span>
              <span class="load"><strong><template v-if="percent(gpu.util) !== null">{{ Math.round(gpu.util) }}<small>%</small></template><template v-else>—</template></strong>
                <svg v-if="path" viewBox="0 0 1000 200" preserveAspectRatio="none" aria-hidden="true">
                  <path :d="area" opacity=".1" fill="currentColor"/>
                  <path :d="path" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round" fill="none" vector-effect="non-scaling-stroke"/>
                </svg>
              </span>
              <span class="meta">{{ formatMemory(gpu.memory) }} <span>{{ formatReading(gpu.temp,metrics[3]) }}</span></span>
            </button>
          </div>
        </div>

        <section class="panel trends">
          <div class="chart-head">
            <div class="scope">
              <button v-if="selected" class="crumb" @click="go('gpu')">{{ groupCount>1 && !compareAll?'本组显卡':'全部 GPU' }}</button>
              <h2 v-else>{{ groupCount>1 && !showAll?'本组显卡':'全部 GPU' }}</h2>
              <template v-if="selected">
                <ChevronRight :size="14" />
                <Tip :text="selected.name"><h2>GPU {{ selected.index }}</h2></Tip>
                <Popover v-if="selected.uuid">
                  <PopoverTrigger class="uuid">UUID</PopoverTrigger>
                  <PopoverContent align="start" class="w-[min(334px,90vw)]">
                    <div v-if="selected.name" class="mb-2 break-words text-sm font-medium">{{ selected.name }}</div>
                    <div class="flex items-center gap-2"><code class="break-all text-xs">{{ selected.uuid }}</code>
                      <button aria-label="复制 UUID" class="icon-btn shrink-0" @click="copyText(selected.uuid,'UUID')"><Copy :size="14" /></button>
                    </div>
                  </PopoverContent>
                </Popover>
              </template>
            </div>
            <div class="tabs time-tabs" role="group" aria-label="趋势时间范围">
              <button v-for="item in ranges" :key="item.value" :aria-pressed="item.value===gpuRange" @click="gpuRange=item.value">{{ item.label }}</button>
            </div>
            <div class="time-picker"><Choice v-model="gpuRange" :options="ranges" label="趋势时间范围" small /></div>
          </div>
          <div class="metrics" role="group" aria-label="趋势指标" :class="{expanded:selected}">
            <button v-for="item in availableMetrics" :key="item.id" :aria-pressed="metric.id===item.id" :aria-label="item.label" @click="metric=item">
              <span><component :is="icons[item.id]" :size="15" />{{ item.label }}</span>
              <b v-if="selected">{{ formatReading(selected[item.id],item) }}
                <small v-if="item.sum && validLimit(selected[item.capacity])"> / {{ formatReading(selected[item.capacity],item) }}</small>
              </b>
            </button>
          </div>
          <GpuChart :history="data" :failed="failed" :selected="selected" :metric="metric" :hours="range.hours" :grouped="groupCount>1 && !showAll" />
        </section>
        <GpuStatus :selected="selected" />
        <GpuProcesses :selected="selected" :job-id="linkedRun" :host-pid="linkedPid" :active="!interconnect" />
      </div>
    </template>
  </div>
</template>

<style scoped>
.gpu-view { container:gpu-view / inline-size; --gutter:clamp(14px,1.7vw,24px); }
.page-head { margin-bottom:10px; }
.heading,.refresh,.refresh span,.device-line,.device-line div,.chart-head,.tabs,.tabs button,.metrics,.metrics span,.scope,.identity,.load,.meta,.pagination {
  display:flex; align-items:center;
}
.heading,.refresh { gap:16px; }
.refresh span { gap:8px; color:var(--muted); font-size:12px; }
.spin { animation:spin-once .85s linear infinite; }
@keyframes spin-once { from { transform:rotate(-360deg); } }
.tabs { background:var(--soft); padding:3px; border-radius:8px; gap:2px; }
.tabs button { height:28px; gap:5px; padding:0 12px; font-size:12px; border-radius:6px; color:var(--muted); font-weight:500; }
.tabs button:hover { color:var(--text); }
.tabs button[aria-pressed=true] { background:#fff; color:var(--text); box-shadow:var(--shadow); }
.device-line,.device-line div { justify-content:space-between; font-size:12px; color:var(--muted); gap:10px; flex-wrap:wrap; }
.device-line { margin-bottom:18px; }
.device-line div { justify-content:flex-start; }
.device-line strong { color:#4d5661; font-weight:530; }
.device-line div span { border-left:1px solid var(--line); padding-left:10px; line-height:1.1; }
.monitor { display:grid; grid-template-columns:minmax(0,1fr); gap:15px; }
.pagination { justify-content:flex-end; gap:9px; font-size:12px; color:var(--muted); margin-bottom:8px; }
.pagination span { margin-right:auto; }
.pagination .compare { padding:4px 9px; border:1px solid var(--line); border-radius:15px; }
.pagination .compare[aria-pressed=true] { background:var(--mint); color:var(--accent); border-color:#b8dfe6; }
.pagination button:disabled { opacity:.35; }
.picker { display:grid; grid-template-columns:repeat(min(8,var(--count)),minmax(0,1fr)); gap:9px; }
.gpu-option { display:grid; text-align:left; gap:6px; padding:12px clamp(8px,1cqi,13px); border:1px solid var(--line); border-radius:9px; min-width:0; background:#fff; }
.gpu-option:hover { border-color:#9fb7c0; background:#fafcfc; }
.gpu-option[aria-pressed=true] { background:#f1fafb; border-color:#8ec6d1; box-shadow:inset 0 -2px var(--accent); }
.identity { gap:6px; font-size:12.5px; font-weight:540; }
.identity i { height:7px; width:7px; border-radius:50%; background:var(--ink); }
.identity svg { margin-left:auto; color:var(--accent); }
.load,.meta { justify-content:space-between; gap:6px; }
.load strong { font-size:22px; line-height:1.25; font-weight:530; letter-spacing:-.045em; }
.load small { font-size:14px; margin-left:1px; }
.load svg { width:calc(100% - 50px); max-width:145px; height:23px; overflow:visible; color:var(--ink); }
.meta { color:var(--muted); font-size:11.5px; flex-wrap:wrap; gap:2px 4px; }
.trends { padding:16px var(--gutter); }
.chart-head { justify-content:space-between; flex-wrap:wrap; gap:10px; }
.scope { gap:8px; font-size:15px; font-weight:590; color:var(--muted); }
h2 { color:var(--text); }
.scope .crumb { font-size:13px; font-weight:470; }
.scope .crumb:hover { color:var(--accent); }
.scope .uuid { font-size:11px; font-weight:470; background:var(--soft); border-radius:7px; padding:4px 7px; }
.time-picker { display:none; }
.metrics { margin-top:14px; border-bottom:1px solid var(--line); gap:22px; }
.metrics button { position:relative; padding:4px 0 11px; color:var(--muted); }
.metrics button::after { position:absolute; bottom:-1px; height:2px; left:0; right:0; content:''; background:var(--accent); transform:scaleX(0); transition:transform .18s; }
.metrics button[aria-pressed=true]::after { transform:scaleX(1); }
.metrics button:hover,.metrics button[aria-pressed=true] { color:var(--accent); }
.metrics span { gap:6px; font-size:13px; font-weight:510; }
.metrics.expanded { gap:0; }
.metrics.expanded button { flex:1; text-align:left; }
.metrics b { display:block; font-size:18px; font-weight:540; margin-top:5px; letter-spacing:-.03em; color:var(--text); }
.metrics small { font-size:11.5px; color:var(--muted); letter-spacing:0; font-weight:420; }
.error-line { color:var(--danger); font-size:12px; margin-bottom:10px; }
.missing { color:var(--muted); font-size:13px; }
.empty { display:grid; justify-items:center; text-align:center; overflow-wrap:anywhere; padding:60px 16px; gap:14px; color:var(--muted); }
@container gpu-view (width < 1040px) {
  .picker { grid-template-columns:repeat(min(4,var(--count)),minmax(0,1fr)); }
  .gpu-option { padding:10px 13px; grid-template-columns:1fr auto; gap:2px 12px; }
  .load { flex-direction:row-reverse; justify-content:end; }
  .load svg { width:46px; height:18px; }
  .meta { grid-column:1/-1; }
}
@container gpu-view (width < 810px) {
  .time-tabs { display:none; }
  .time-picker { display:block; }
  .metrics small { display:none; }
  .gpu-option { display:flex; flex-direction:column; gap:3px; padding:9px; }
  .load { flex-direction:row; justify-content:space-between; }
  .load strong { font-size:19px; }
  .load svg { width:calc(100% - 44px); min-width:0; }
}
@container gpu-view (width < 540px) {
  .picker { grid-template-columns:repeat(min(2,var(--count)),minmax(0,1fr)); gap:6px; }
  .gpu-option { display:grid; grid-template-columns:minmax(0,1fr) auto; gap:1px; }
  .load { flex-direction:row-reverse; }
  .identity svg { display:none; }
  .load svg { width:25px; }
  .refresh span,.device-line > span { display:none; }
  .device-line div { gap:6px; font-size:11px; }
  .device-line div span { padding-left:6px; }
  .metrics { justify-content:space-between; gap:4px; }
  .metrics span { font-size:12px; }
  .metrics svg { display:none; }
  .metrics b { font-size:13px; white-space:nowrap; }
  .metrics.expanded button { min-width:0; }
  .metrics.expanded button:first-child { flex:.85; }
  .metrics.expanded button:nth-child(2),.metrics.expanded button:nth-child(3) { flex:1.25; }
  .scope { gap:4px; }
  .time-picker :deep(button) { padding-inline:8px; font-size:12px; gap:4px; }
  .heading { gap:10px; }
  .tabs button { padding:0 8px; }
  .page-head { gap:5px; }
}
@container gpu-view (width < 400px) {
  .load svg { display:none; }
  .metrics b { font-size:11px; }
}
@container gpu-view (width < 340px) {
  .tabs svg,.identity svg { display:none; }
  .device-line div { font-size:10px; }
  .scope .crumb { font-size:12px; }
}
</style>
