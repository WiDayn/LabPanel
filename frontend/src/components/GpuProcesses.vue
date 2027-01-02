<script setup>
import { computed, ref, useId, watch } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpDown, ArrowUpRight, Box, ChevronDown, Search, Terminal, X } from '@/icons'
import { Button } from '@/components/ui/button'
import Tip from './Tip.vue'
import ProcessSort from './monitor/ProcessSort.vue'
import { useProcessTable, verifiedProcesses } from './monitor/useProcessTable'
import { Input } from '@/components/ui/input'
import { go, gpuProcesses, gpuStatus, refreshError } from '@/lib/lab'
import { formatMemory } from '@/lib/telemetry'

const props = defineProps({
  selected: { type: Object, default: null },
  jobId: { type: String, default: '' },
  hostPid: { type: Number, default: null },
  active: Boolean,
})
const id = useId()
const open = ref(true)
const frame = ref(null)
const panel = ref(null)
const searchField = ref(null)
const includeOthers = ref(false)
const columns = {
  gpu: 'GPU', name: '进程', pid: '容器 PID', hostPid: '母机 PID',
  user: '用户', group: '分组', owner: '归属', memory: '显存',
}
const filtered = computed(() => props.selected && !includeOthers.value)
const scoped = computed(() => {
  const source = verifiedProcesses(gpuProcesses.value)
  return filtered.value ? source.filter(row => row.gpu === props.selected.index) : source
})
const { query, sortKey, descending, sortBy, rows } = useProcessTable(scoped, 'memory')
const direction = computed(() => descending.value ? 'descending' : 'ascending')
const arrow = computed(() => descending.value ? ArrowDown : ArrowUp)
const link = computed(() => {
  if (props.jobId) return '实验 #' + props.jobId
  return props.hostPid ? '母机 PID ' + props.hostPid : ''
})
function isLinked(row) {
  if (props.jobId) return row.job?.id === props.jobId
  return props.hostPid != null && props.hostPid === row.hostPid && props.selected?.index === row.gpu
}
const linked = computed(() => Boolean(link.value && rows.value.some(isLinked)))

function clearSearch() {
  query.value = ''
  searchField.value?.querySelector('input')?.focus()
}

watch(() => props.selected?.index, () => { includeOthers.value = false })
watch(link, value => {
  if (value) {
    query.value = ''
    open.value = true
  }
})
watch([panel, link, () => props.selected?.index], () => {
  if (!link.value || !props.active || !panel.value) return
  panel.value.focus({ preventScroll: true })
  panel.value.scrollIntoView({ block: 'start', container: 'nearest' })
}, { flush: 'post' })
watch([frame, open, linked, query, sortKey, descending, filtered, link, () => props.selected?.index], () => {
  if (!open.value || !frame.value) return
  const match = frame.value.querySelector('tr[aria-current]')
  frame.value.scrollTop = match ? match.offsetTop - frame.value.clientHeight / 2 : 0
}, { flush: 'post' })
</script>

<template>
  <section ref="panel" tabindex="-1" class="panel gpu-processes" aria-label="显卡进程">
    <header>
      <h2>{{ filtered ? 'GPU ' + selected.index + ' 进程' : '显卡进程' }}
        <span v-if="!gpuStatus.processQueryFailed">{{ rows.length }}<template v-if="query.trim()"> / {{ scoped.length }}</template> 个</span>
      </h2>
      <Button v-if="open && selected && (includeOthers || scoped.length !== gpuProcesses.length)"
        type="button" size="sm" variant="ghost" class="scope" @click="includeOthers = !includeOthers">
        {{ includeOthers ? '只看 GPU ' + selected.index : '查看全部 GPU' }}
      </Button>
      <div v-if="open && (scoped.length || query)" ref="searchField" class="filter-box">
        <Search :size="14" aria-hidden="true" />
        <Input v-model="query" aria-label="筛选显卡进程、PID、实验、用户、分组或归属" placeholder="筛选进程、PID 或归属" @keydown.esc.stop.prevent="clearSearch" />
        <Button v-if="query" type="button" size="icon-xs" variant="ghost" aria-label="清除进程筛选" @click="clearSearch"><X /></Button>
      </div>
      <ProcessSort v-if="open && rows.length" :columns="columns" :sort-key="sortKey" :descending="descending" @sort="sortBy" />
      <Button type="button" variant="ghost" size="sm" class="toggle" :aria-expanded="open"
        :aria-label="open ? '收起显卡进程' : '展开显卡进程'" :aria-controls="id" @click="open = !open">
        <span>{{ open ? '收起' : '展开' }}</span> <ChevronDown aria-hidden="true" />
      </Button>
    </header>
    <div v-if="open && link && !linked && !query.trim() && !gpuStatus.processQueryFailed" class="missing" role="status">
      {{ jobId && refreshError.includes('实验') ? '实验数据读取失败' : '当前列表未找到' + link + ' 对应的进程' }}
      <Button v-if="jobId" size="sm" variant="ghost" @click="go('overview', jobId)">查看实验进程 <ArrowUpRight /></Button>
    </div>
    <div v-show="open" :id="id" ref="frame" class="frame">
      <table v-if="rows.length" aria-label="显卡进程">
        <thead>
          <tr>
            <th v-for="(label, key) in columns" :key="key" scope="col" :class="key"
              :aria-sort="sortKey === key ? direction : undefined">
              <button type="button" @click="sortBy(key)">
                {{ label }} <component :is="sortKey === key ? arrow : ArrowUpDown" :size="13" aria-hidden="true" />
              </button>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rows" :key="row.gpu + '-' + row.hostPid"
            :aria-current="isLinked(row) ? 'true' : undefined">
            <td class="gpu">
              <button v-if="row.gpu != null" type="button" class="text-link" :aria-pressed="selected?.index === row.gpu"
                @click="go('gpu', selected?.index === row.gpu ? '' : String(row.gpu))">GPU {{ row.gpu }}</button>
              <template v-else>—</template>
            </td>
            <td class="name">
              <Tip :text="row.name"><div class="truncate">{{ row.name || '—' }}</div></Tip>
              <Tip v-if="row.job" :text="row.job.name">
                <button type="button" class="text-link experiment" @click="go('experiments', row.job.id)">
                  <span class="truncate">#{{ row.job.id }} {{ row.job.name }}</span><ArrowUpRight :size="13" aria-hidden="true" />
                </button>
              </Tip>
            </td>
            <td data-label="容器 PID">{{ row.pid ?? '—' }}</td>
            <td data-label="母机 PID">{{ row.hostPid ?? '—' }}</td>
            <td data-label="用户">{{ row.user || '—' }}</td>
            <td data-label="分组">{{ row.group || '未分组' }}</td>
            <td class="owner" data-label="归属">
              <button v-if="row.container" type="button" class="text-link" @click="go('containers', row.container)">
                <Box :size="14" aria-hidden="true" /> <span>{{ row.container }}</span>
              </button>
              <template v-else>{{ row.owner || '—' }}</template>
            </td>
            <td class="memory">
              <Tip :text="row.memory >= 1 ? Math.round(row.memory * 1024) + ' MiB' : ''">
                <span :tabindex="row.memory >= 1 ? 0 : undefined">{{ formatMemory(row.memory) }}</span>
              </Tip>
            </td>
          </tr>
        </tbody>
      </table>
      <div v-else-if="gpuStatus.processQueryFailed" role="status" class="empty">显卡进程采集失败</div>
      <div v-else class="empty"><Terminal :size="17" aria-hidden="true" />{{ query.trim() ? '没有匹配的进程' : '暂无显卡计算进程' }}</div>
    </div>
  </section>
</template>

<style scoped>
.gpu-processes { container: processes / inline-size; overflow: hidden; scroll-margin-top: 12px; }
.missing { padding: 0 2cqi 8px; color: var(--muted); font-size: 12px; }
header, h2, .empty { display: flex; align-items: center; gap: 8px; }
header { padding: 11px clamp(10px, 2cqi, 20px); flex-wrap:wrap; }
.filter-box { width:clamp(190px,25cqi,260px); position:relative; }
.filter-box :deep(input) { padding-inline:30px; height:32px; font-size:12px; }
.filter-box > svg,.filter-box button { position:absolute; top:50%; transform:translateY(-50%); color:var(--muted); }
.filter-box > svg { left:10px; pointer-events:none; }
.filter-box button { right:4px; }
@container processes (width < 520px) {
  .filter-box { order:1; width:100%; }
  .filter-box :deep(input) { font-size:16px; height:36px; }
}
h2 { margin-right: auto; font-size: 15px; font-weight: 600; }
h2 span, .empty, .toggle { font-size: 12px; font-weight: 450; color: var(--muted); }
.toggle svg { transition: transform 180ms; }
.toggle[aria-expanded="false"] svg { transform: rotate(-90deg); }
:deep(.compact-sort) { display: none; }
.empty { justify-content: center; padding: 30px 12px; border-top: 1px solid var(--line); }
.frame { position: relative; max-height: clamp(260px, 60dvh, 550px); overflow: auto; scroll-padding-top: 38px; animation: enter-view 180ms var(--ease); }
table { width: 100%; table-layout: fixed; text-align: left; font-size: 13px; }
thead { position: sticky; top: 0; z-index: 1; background: var(--soft); }
th, td { padding: 8px; overflow-wrap: anywhere; vertical-align: middle; }
th { color: var(--muted); font-size: 12px; font-weight: 500; padding-block: 2px; }
th.gpu { width: 9%; }
th.name { width: 22%; }
th.owner { width: 15%; }
th:first-child, td:first-child { padding-left: 2cqi; }
th:last-child, td:last-child { padding-right: 2cqi; }
th button { display: inline-flex; gap: 4px; align-items: center; min-height: 33px; white-space: nowrap; }
th button:hover, th[aria-sort] { color: var(--accent); }
th:not([aria-sort]) svg { opacity: .64; }
tbody tr + tr { border-top: 1px solid var(--line); }
tbody tr[aria-current] { background: var(--mint); box-shadow: inset 3px 0 var(--accent); }
.text-link { max-width: 100%; min-height: 26px; text-align: left; vertical-align: middle; }
.experiment { color: var(--accent); font-size: 12px; }
.text-link:hover { text-decoration: underline; }
.owner svg { color:var(--muted); flex:none; }
.owner button span { min-width:0; }
.gpu [aria-pressed=true] { color:var(--accent); }
.memory { text-align: right; white-space: nowrap; }

@container processes (max-width: 850px) {
  .frame { scroll-padding-top: 0; }
  :deep(.compact-sort) { display: inline-flex; }
  :deep(.compact-sort), .toggle { padding-inline: 7px; gap: 3px; }
  thead { display: none; }
  table, tbody { display: block; }
  tbody tr {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: center;
    gap: 5px 10px;
    padding: 12px clamp(12px, 3cqi, 20px);
    border-top: 1px solid var(--line);
  }
  td, td:first-child, td:last-child { min-width: 0; padding: 0; }
  td[data-label] { font-size: 12px; }
  td[data-label]::before { content: attr(data-label); color: var(--muted); margin-right: 6px; }
  .name, .owner { grid-column: 1 / -1; }
  .name .truncate { white-space: normal; overflow-wrap: anywhere; }
  .memory { grid-area: 1 / 2; }
  .gpu { font-weight: 550; }
}
@container processes (500px <= width <= 850px) {
  tbody tr { grid-template-columns: minmax(0, 1.6fr) 1fr 1fr; }
  .name { grid-area: 2 / 1 / 4 / 2; }
  .memory { grid-column: 3; }
  .owner { grid-area: 1 / 2; }
}
@container processes (width < 450px) {
  .toggle span { display: none; }
  .scope { padding-inline: 4px; }
  header { gap: 5px; }
}
@container processes (width < 365px) {
  .filter-box { flex: 1 1 140px; min-width: 0; }
  :deep(.compact-sort) { order: 2; }
}
</style>
