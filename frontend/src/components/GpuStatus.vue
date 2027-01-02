<script setup>
import { computed, ref, useId, watch } from 'vue'
import { ChevronDown, ChevronRight, Copy } from '@/icons'
import { Button } from '@/components/ui/button'
import { go, gpus, gpuProcesses, gpuStatus } from '@/lib/lab'
import { formatMemory, validLimit, percent } from '@/lib/telemetry'
import { copyText } from '@/lib/copy'

const props = defineProps({ selected: { type: Object, default: null } })
const id = useId()
const open = ref(true)
const frame = ref(null)
const expanded = ref(new Set())
const labels = { util: '负载', temp: '温度', power: '功率', memory: '显存' }
const deviceKey = gpu => gpu.uuid || gpu.index
const validFan = gpu => percent(gpu.fan) !== null
const showFan = computed(() => gpus.value.some(validFan))
const showLimit = computed(() => gpus.value.some(gpu => validLimit(gpu.maxPower)))
const counts = computed(() => {
  const result = {}
  for (const { gpu } of gpuProcesses.value) {
    if (gpu != null) result[gpu] = (result[gpu] || 0) + 1
  }
  return result
})

function toggle(gpu) {
  const key = deviceKey(gpu)
  if (expanded.value.has(key)) expanded.value.delete(key)
  else expanded.value.add(key)
}

function select(gpu) {
  if (props.selected?.index === gpu.index) go('gpu')
  else go('gpu', String(gpu.index))
}

// Reveal a selection made elsewhere without moving the surrounding page.
watch([frame, open, () => props.selected?.index], () => {
  const row = frame.value?.querySelector('.selected')
  if (!row) return
  const box = frame.value
  if (row.offsetTop < box.scrollTop + 36 || row.offsetTop + row.offsetHeight > box.scrollTop + box.clientHeight) {
    box.scrollTop = row.offsetTop - box.clientHeight / 2
  }
}, { flush: 'post' })

function meter(value, limit, text, tone) {
  const fill = Number.isFinite(value) && value >= 0 && validLimit(limit)
    ? Math.min(100, value / limit * 100) : null
  return { text, percent: fill, tone: tone ?? (fill >= 90 ? 'high' : '') }
}

const format = (value, unit = '') => Number.isFinite(value)
  ? (unit === ' W' ? Number(value.toFixed(1)) : Math.round(value)) + unit : '—'
function readings({ util, temp, targetTemp, maxTemp, power, maxPower, memory, total }) {
  let heat = ''
  if (Number.isFinite(temp)) {
    if (validLimit(maxTemp) && temp >= maxTemp) heat = 'critical'
    else if (validLimit(targetTemp) && temp >= targetTemp - 5) heat = 'warning'
  }
  const used = memory >= 1 && total >= 1 ? memory.toFixed(1) : formatMemory(memory)
  return {
    util: meter(percent(util), 100, format(percent(util), '%')),
    temp: meter(temp, maxTemp, format(temp, ' °C'), heat),
    power: meter(power, maxPower, format(power, ' W')),
    memory: meter(memory, total, validLimit(total) ? used + ' / ' + formatMemory(total) : formatMemory(memory), validLimit(total) && memory >= total * .9 ? 'warning' : ''),
  }
}
</script>

<template>
  <section class="panel gpu-status" aria-label="显卡状态">
    <header>
      <h2>显卡状态 <span>{{ gpus.length }} 张</span></h2>
      <Button type="button" variant="ghost" size="sm" class="toggle" :aria-expanded="open"
        :aria-label="open ? '收起显卡状态' : '展开显卡状态'" :aria-controls="id" @click="open = !open">
        {{ open ? '收起' : '展开' }} <ChevronDown aria-hidden="true" />
      </Button>
    </header>
    <div :id="id" ref="frame" class="frame">
      <table v-if="open && gpus.length" aria-label="全部显卡状态">
        <thead>
          <tr class="readings">
            <th scope="col">显卡</th>
            <th v-for="(label, key) in labels" :key="key" scope="col" :class="key">
              {{ label }}<span v-if="key === 'power' && showLimit" class="limit"> / 上限</span>
            </th>
            <th v-if="showFan" scope="col" class="extra">风扇</th>
            <th scope="col" class="extra">进程</th>
          </tr>
        </thead>
        <tbody v-for="gpu in gpus" :key="deviceKey(gpu)">
          <tr class="readings" :class="{ selected: selected?.index === gpu.index, expanded: expanded.has(deviceKey(gpu)) }">
            <th scope="row">
              <div class="device">
                <button type="button" class="icon-btn" :aria-expanded="expanded.has(deviceKey(gpu))"
                  :aria-controls="expanded.has(deviceKey(gpu)) ? id + '-' + gpu.index : undefined"
                  :aria-label="(expanded.has(deviceKey(gpu)) ? '收起' : '展开') + ' GPU ' + gpu.index + ' 详情'"
                  @click="toggle(gpu)">
                  <ChevronRight :size="15" aria-hidden="true" />
                </button>
                <button type="button" class="select-device" :aria-pressed="selected?.index === gpu.index" @click="select(gpu)">
                  GPU {{ gpu.index }} <span class="truncate">{{ gpu.name || '—' }}</span>
                </button>
              </div>
            </th>
            <td v-for="(reading, key) in readings(gpu)" :key="key" :class="[key, reading.tone]" :data-label="labels[key]">
              {{ reading.text }}<span v-if="key === 'power' && validLimit(gpu.maxPower)" class="limit"> / {{ format(gpu.maxPower, ' W') }}</span>
              <div v-if="reading.percent !== null" class="track" role="meter" :aria-label="labels[key]"
                :aria-valuenow="Math.round(reading.percent)" :aria-valuetext="reading.text" aria-valuemin="0" aria-valuemax="100">
                <i :style="{ width: reading.percent + '%' }"></i>
              </div>
            </td>
            <td v-if="showFan" class="extra" data-label="风扇">{{ validFan(gpu) ? format(gpu.fan, '%') : '—' }}</td>
            <td class="extra" data-label="进程">{{ gpuStatus.processQueryFailed ? '—' : counts[gpu.index] || 0 }}</td>
          </tr>
          <tr v-if="expanded.has(deviceKey(gpu))" :id="id + '-' + gpu.index" class="details">
            <td :colspan="showFan ? 7 : 6">
              <dl>
                <div><dt>型号</dt><dd>{{ gpu.name || '—' }}</dd></div>
                <div><dt>显存容量</dt><dd>{{ formatMemory(gpu.total) }}</dd></div>
                <div class="detail-limit"><dt>功率上限</dt><dd>{{ format(gpu.maxPower, ' W') }}</dd></div>
                <div><dt>温控目标</dt><dd>{{ validLimit(gpu.targetTemp) ? format(gpu.targetTemp, ' °C') : '—' }}</dd></div>
                <div><dt>温度上限</dt><dd>{{ validLimit(gpu.maxTemp) ? format(gpu.maxTemp, ' °C') : '—' }}</dd></div>
                <div><dt>UUID</dt><dd><code>{{ gpu.uuid || '—' }}</code></dd>
                  <button v-if="gpu.uuid" type="button" class="icon-btn" :aria-label="'复制 GPU ' + gpu.index + ' UUID'" @click="copyText(gpu.uuid,'UUID')"><Copy :size="13" /></button>
                </div>
              </dl>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.gpu-status { container: status / inline-size; overflow: hidden; }
header, h2, .device, .select-device, dl, dl div { display: flex; align-items: center; gap: 8px; }
header { padding: 11px clamp(10px, 2cqi, 20px); justify-content: space-between; }
h2 { font-size: 15px; font-weight: 600; }
h2 span, .toggle, dt, .select-device span { color: var(--muted); font-size: 12px; font-weight: 450; }
button svg { transition: transform 180ms; }
.toggle[aria-expanded="false"] svg { transform: rotate(-90deg); }
.expanded .icon-btn svg { transform: rotate(90deg); }
.frame { position: relative; max-height: clamp(260px, 60dvh, 550px); overflow: auto; scroll-padding-top: 38px; }
table { width: 100%; text-align: left; table-layout: fixed; font-size: 13px; animation: enter-view 180ms var(--ease); }
thead { position: sticky; top: 0; z-index: 1; background: var(--soft); color: var(--muted); font-size: 12px; }
th, td { padding: 9px clamp(7px, 1.3cqi, 20px); font-weight: 500; }
thead th:first-child { width: 24%; padding-left: 2cqi; }
thead .util, thead .temp { width:11%; }
thead .memory { width:19%; }
.extra { width: 8%; text-align: center; }
tbody + tbody { border-top: 1px solid var(--line); }
.device { gap: 4px; }
.icon-btn { width: 30px; height: 32px; flex: none; }
.select-device { min-width: 0; min-height: 32px; white-space: nowrap; font-weight: 580; }
.selected { background: var(--mint); box-shadow: inset 3px 0 var(--accent); }
.selected .select-device, .select-device:hover { color: var(--accent); }
.track { height: 4px; margin-top: 5px; border-radius: 5px; background: #e8ebee; }
.track i { display: block; height: 100%; border-radius: inherit; background: var(--fill, var(--teal)); transition: width 180ms; }
.high { --fill: var(--accent); }
.warning { --fill: #c08129; color: #925811; }
.critical { --fill: var(--danger); color: var(--danger); }
.details { font-size: 12px; background: var(--soft); }
dl { flex-wrap: wrap; gap: 8px 24px; animation: enter-view 180ms var(--ease); }
dl div { min-width: 0; align-items: baseline; }
dt { flex: none; }
dd { min-width:0; overflow-wrap:anywhere; }
dl .icon-btn { align-self:center; }
code { user-select: all; overflow-wrap: anywhere; }
@container status (min-width: 1080px) {
  dl .detail-limit { display: none; }
}
@container status (width < 1080px) {
  .limit { display: none; }
}
@container status (width < 690px) {
  table, thead, tbody, .details, .details td { display: block; }
  .readings { display: grid; grid-template-columns: 1.7fr repeat(3, 1fr); align-items: center; }
  .readings > *, thead .readings th { min-width: 0; width: auto; font-size: 12px; text-align: left; }
  .readings:not(.expanded) :is(.extra, .memory) { display: none; }
  .expanded .memory { grid-column: 2; }
  .expanded :is(.extra, .memory)::before { display: block; content: attr(data-label); color: var(--muted); }
}
@container status (width < 510px) {
  thead { display: none; }
  .readings { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; padding: 8px 12px 12px; }
  .readings th { grid-column: 1 / -1; }
  .readings > * { padding: 0; }
  .expanded .memory { grid-column: 1; }
  .readings td::before { display: block; content: attr(data-label); color: var(--muted); }
  .details td { padding-inline: 12px; }
}
</style>
