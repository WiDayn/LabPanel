<script setup>
import { computed, ref, useId, watch } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpDown, ArrowUpRight, Box, ChevronDown, Search, SquareTerminal, X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import Tip from './Tip.vue'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Input } from '@/components/ui/input'
import { go, gpuProcesses } from '@/lib/lab'
import { formatMemory } from '@/lib/telemetry'

const props = defineProps({
  selected: { type: Object, default: null },
  jobId: { type: String, default: '' },
})
const id = useId()
const open = ref(true)
const frame = ref(null)
const sortOpen = ref(false)
const query = ref('')
const columns = {
  gpu: 'GPU', name: '进程', pid: '容器 PID', hostPid: '母机 PID',
  user: '用户', group: '分组', owner: '归属', memory: '显存',
}
const sortKey = ref('memory')
const descending = ref(true)
const direction = computed(() => descending.value ? 'descending' : 'ascending')
const arrow = computed(() => descending.value ? ArrowDown : ArrowUp)
const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })

function sortBy(key) {
  descending.value = sortKey.value === key && !descending.value
  sortKey.value = key
  sortOpen.value = false
  frame.value.scrollTop = 0
}

function compare(a, b) {
  const left = a[sortKey.value]
  const right = b[sortKey.value]
  const missingLeft = left == null || left === ''
  const missingRight = right == null || right === ''
  if (missingLeft || missingRight) return Number(missingLeft) - Number(missingRight)
  const delta = typeof left === 'number' ? left - right : collator.compare(left, right)
  return (descending.value ? -delta : delta) || a.gpu - b.gpu || a.hostPid - b.hostPid
}

const scoped = computed(() => gpuProcesses.value.filter(row => !props.selected || row.gpu === props.selected.index))
const rows = computed(() => {
  const term = query.value.trim().toLowerCase()
  return scoped.value.filter(row => {
    if (!term) return true
    const fields = [row.name, row.pid, row.hostPid, row.user, row.group, row.owner,
      row.job?.name, row.job && '#' + row.job.id, row.gpu != null ? 'GPU ' + row.gpu : null]
    return fields.some(field => field != null && String(field).toLowerCase().includes(term))
  }).sort(compare)
})
const linked = computed(() => Boolean(props.jobId && rows.value.some(row => row.job?.id === props.jobId)))
watch(() => props.jobId, job => {
  if (job) {
    query.value = ''
    open.value = true
  }
})
watch([frame, open, linked, query, () => props.jobId, () => props.selected?.index], () => {
  if (!open.value || !frame.value) return
  const match = frame.value.querySelector('tr[aria-current]')
  frame.value.scrollTop = match ? match.offsetTop - frame.value.clientHeight / 2 : 0
}, { flush: 'post' })
</script>

<template>
  <section class="panel gpu-processes" aria-label="显卡进程">
    <header>
      <h2>显卡进程 <span>{{ rows.length }}<template v-if="query.trim()"> / {{ scoped.length }}</template> 个</span></h2>
      <div v-if="open && (scoped.length || query)" class="filter-box">
        <Search :size="14" aria-hidden="true" />
        <Input v-model="query" aria-label="筛选显卡进程、PID、实验、用户、分组或归属" placeholder="筛选进程、PID 或归属" @keydown.esc.stop="query=''" />
        <Button v-if="query" type="button" size="icon-xs" variant="ghost" aria-label="清除进程筛选" @click="query=''"><X /></Button>
      </div>
      <Popover v-if="open && rows.length" v-model:open="sortOpen">
        <PopoverTrigger as-child>
          <Button type="button" class="compact-sort" variant="outline" size="sm"
            :aria-label="'排序，按' + columns[sortKey] + (descending ? '降序' : '升序')">
            {{ columns[sortKey] }} <component :is="arrow" aria-hidden="true" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" class="w-40 p-1" aria-label="进程排序">
          <button v-for="(label, key) in columns" :key="key" type="button" class="menu-option"
            :aria-pressed="sortKey === key" @click="sortBy(key)">
            {{ label }} <component v-if="sortKey === key" :is="arrow" class="end" aria-hidden="true" />
          </button>
        </PopoverContent>
      </Popover>
      <Button type="button" variant="ghost" size="sm" class="toggle" :aria-expanded="open"
        :aria-label="open ? '收起显卡进程' : '展开显卡进程'" :aria-controls="id" @click="open = !open">
        {{ open ? '收起' : '展开' }} <ChevronDown aria-hidden="true" />
      </Button>
    </header>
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
            :aria-current="jobId && row.job?.id === jobId ? 'true' : undefined">
            <td class="gpu">
              <button v-if="row.gpu != null" type="button" class="text-link" :aria-pressed="!!selected"
                @click="go('gpu', selected ? '' : String(row.gpu))">GPU {{ row.gpu }}</button>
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
            <td class="memory">{{ formatMemory(row.memory) }}</td>
          </tr>
        </tbody>
      </table>
      <div v-else class="empty"><SquareTerminal :size="17" aria-hidden="true" />{{ query.trim() ? '没有匹配的进程' : '暂无显卡计算进程' }}</div>
    </div>
  </section>
</template>

<style scoped>
.gpu-processes { container: processes / inline-size; overflow: hidden; }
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
h2 span, .empty, .toggle, .memory span { font-size: 12px; font-weight: 450; color: var(--muted); }
.toggle svg { transition: transform 180ms; }
.toggle[aria-expanded="false"] svg { transform: rotate(-90deg); }
.compact-sort { display: none; }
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
  .compact-sort { display: inline-flex; }
  .compact-sort, .toggle { padding-inline: 7px; gap: 3px; }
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
  .memory { grid-area: 1 / 2; }
  .gpu { font-weight: 550; }
}
@container processes (500px <= width <= 850px) {
  tbody tr { grid-template-columns: minmax(0, 1.6fr) 1fr 1fr; }
  .name { grid-area: 2 / 1 / 4 / 2; }
  .memory { grid-column: 3; }
  .owner { grid-area: 1 / 2; }
}
</style>
