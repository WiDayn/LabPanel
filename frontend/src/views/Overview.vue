<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import {
  ArrowDown, ArrowUp, ArrowUpDown, ArrowUpRight, Box, Check, ChevronDown, ChevronLeft, ChevronRight, Cpu, Download,
  Flask, Gpu, ListFilter, MemoryStick, Refresh, VideoMemory, Search, Sliders, X,
} from '@/icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import HostDetails from '@/components/monitor/HostDetails.vue'
import ProcessSort from '@/components/monitor/ProcessSort.vue'
import { useProcessTable, verifiedProcesses } from '@/components/monitor/useProcessTable'
import { makeHostHistory, trace } from '@/lib/telemetry'
import HostTrend from '@/components/HostTrend.vue'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import {
  clock, duration, go, gpuProcesses, gpus, gpuStatus, hostRange, hostStatus, jobs, linkedRun, loading, navigation,
  now, refresh, refreshError, running as runningJobs, target, toast,
} from '@/lib/lab'

const gib = 1024 ** 3
const hostHistory = computed(() => makeHostHistory(hostStatus.value, hostRange.value))
const memoryPath = computed(() => {
  const { times, points } = hostHistory.value
  const values = points.map(point => point.memory)
  return trace(times, values, Math.max(1, ...values), hostHistory.value).path
})
const showSummary = ref(true)
const showCharts = ref(true)
const refreshing = ref(false)
async function reload() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await refresh(false)
  } catch (error) {
    toast(error.message || '监控数据刷新失败', true)
  } finally {
    refreshing.value = false
  }
}

const formatNumber = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 })
const isKnown = Number.isFinite
const percentText = value => isKnown(value) ? `${formatNumber.format(value)}%` : '—'
const barSize = percent => `${Math.min(100, Math.max(0, percent))}%`
const rankedGpus = computed(() => [...gpus.value].sort((a, b) =>
  (b.util ?? -Infinity) - (a.util ?? -Infinity) || a.index - b.index,
))
const gpuMessage = computed(() => {
  if (refreshError.value.includes('显卡')) return '显卡数据读取失败'
  if (gpuStatus.value.processQueryFailed) return '显卡进程采集失败'
  if (gpuStatus.value.available === false) return gpuStatus.value.message || 'GPU 监控不可用'
  return ''
})
const updates = computed(() => [
  { label: '主机', time: Date.parse(hostStatus.value.updatedAt) },
  { label: 'GPU', time: Date.parse(gpuStatus.value.updatedAt) },
].filter(item => item.time > 0))

function formatMemory(value) {
  if (!isKnown(value)) return '—'
  if (value === 0) return '0 B'
  if (value < 1 / 1024) return `${formatNumber.format(value * 1024 ** 2)} KiB`
  if (value < 1) return `${formatNumber.format(value * 1024)} MiB`
  return `${formatNumber.format(value)} GiB`
}

function memoryUsage(used, total) {
  const hasTotal = isKnown(total) && total > 0
  const amount = used >= 1 && total >= 1 ? formatNumber.format(used) : formatMemory(used)
  return {
    percent: isKnown(used) && hasTotal ? used / total * 100 : null,
    detail: hasTotal ? `${amount} / ${formatMemory(total)}` : formatMemory(used),
  }
}

function gpuSum(field) {
  const readings = gpus.value.map(gpu => gpu[field])
  if (!readings.length || !readings.every(isKnown)) return null
  return readings.reduce((sum, value) => sum + value, 0)
}

const metrics = computed(() => {
  const host = hostStatus.value.summary ?? {}
  const loads = gpus.value.map(gpu => gpu.util).filter(isKnown)
  const gpuCount = gpus.value.length
  const active = new Set(gpuProcesses.value.map(process => process.gpu).filter(isKnown))
  const cpuDetail = []
  if (host.cpuMhz > 0) cpuDetail.push(`${formatNumber.format(host.cpuMhz / 1000)} GHz`)
  if (host.temperatureC > 0) cpuDetail.push(`${formatNumber.format(host.temperatureC)} °C`)
  return [
    {
      label: 'GPU 平均负载', icon: Gpu,
      percent: loads.length ? loads.reduce((sum, value) => sum + value, 0) / loads.length : null,
      detail: !gpuCount ? (gpuMessage.value ? '监控不可用' : loading.value ? '读取中…' : '暂无 GPU')
        : gpuStatus.value.processQueryFailed ? '进程采集失败'
        : loads.length !== gpuCount ? `${loads.length} / ${gpuCount} 张有读数`
        : `${active.size} / ${gpuCount} 张有进程`,
      bars: loads,
    },
    {
      label: '显存占用', icon: VideoMemory,
      ...memoryUsage(gpuSum('memory'), gpuSum('total')),
    },
    {
      label: 'CPU 使用率', icon: Cpu, percent: host.cpuPercent,
      detail: cpuDetail.join(' · ') || hostStatus.value.system?.cpuModel || '—',
    },
    {
      label: '内存占用', icon: MemoryStick, line: true,
      ...memoryUsage(isKnown(host.memoryUsedBytes) ? host.memoryUsedBytes / gib : null, host.memoryTotalBytes / gib),
    },
  ]
})

// Match only live workers in the same container. The host PID can be reused.
const hostProcesses = computed(() => {
  const workers = new Map()
  for (const job of runningJobs.value) {
    for (const process of job.processes) {
      if (process.hostPid > 0) workers.set(process.hostPid, { job, pid: process.pid })
    }
  }
  return (hostStatus.value.processes ?? []).map(process => {
    const worker = workers.get(process.pid)
    const link = process.containerName && process.containerName === worker?.job.container ? worker : null
    return {
      job: link?.job, pid: link?.pid || null, hostPid: process.pid, name: process.command,
      owner: process.containerName || (process.ownerType === 'host' ? '母机' : ''),
      container: process.containerName, user: process.user,
      group: process.groups?.map(group => group.name).join('、'),
      cpu: process.cpuPercent, memory: isKnown(process.memoryBytes) ? process.memoryBytes / gib : null,
      memoryPercent: process.memoryPercent,
    }
  })
})

const processPanel = ref(null)
const runId = computed(() => target.value || linkedRun.value)
const linkedJob = computed(() => jobs.value.find(job => job.id === runId.value))
const searchField = ref(null)
const selectedGpu = ref('all')
const gpuOptions = computed(() => [
  { label: '全部 GPU', value: 'all' },
  ...gpus.value.map(gpu => ({ label: 'GPU ' + gpu.index, value: gpu.index })),
])
watch(gpuOptions, options => {
  if (!options.some(option => option.value === selectedGpu.value)) selectedGpu.value = 'all'
})

const mode = ref('')
const showHost = computed(() => {
  if (mode.value) return mode.value === 'host'
  if (linkedRun.value) return true
  if (runId.value) return !gpuProcesses.value.some(row => row.job?.id === runId.value)
  return gpuStatus.value.available === false || (!gpus.value.length && !!gpuMessage.value)
})
const processes = computed(() => verifiedProcesses(showHost.value ? hostProcesses.value : gpuProcesses.value))
const scoped = computed(() => processes.value.filter(row => {
  if (runId.value && row.job?.id !== runId.value) return false
  return showHost.value || selectedGpu.value === 'all' || row.gpu === selectedGpu.value
}))
const columns = computed(() => ({
  job: '实验名称', owner: '归属', group: '分组', name: '进程名', user: '用户',
  pid: '容器 PID', hostPid: '母机 PID',
  ...(showHost.value ? { cpu: 'CPU', memory: '内存占用' } : { gpu: 'GPU', memory: '显存占用', duration: '实验时长' }),
}))
const headings = computed(() => [
  ['job'], ['owner', 'group'], ['name', 'user'], ['pid', 'hostPid'],
  ...(showHost.value ? [['cpu'], ['memory']] : [['gpu'], ['memory'], ['duration']]),
])
const { query: search, sortKey, descending, sortBy, rows: visibleProcesses } = useProcessTable(scoped, 'gpu', false)
const pageNumber = ref(1)
const showAll = ref(false)
const expanded = ref(true)
const processPages = computed(() => {
  const size = showHost.value ? 40 : 20
  const rows = visibleProcesses.value
  const pages = [rows.slice(0, size)]
  // In the default host view, show live workers even below the top 40 CPU users.
  const includeWorkers = showHost.value && !runId.value && !search.value.trim() && sortKey.value === 'cpu' && descending.value
  for (const row of rows.slice(size)) {
    if (includeWorkers && row.job) {
      pages[0].push(row)
      continue
    }
    if (pages.at(-1).length >= size) pages.push([])
    pages.at(-1).push(row)
  }
  return pages
})
const pageCount = computed(() => processPages.value.length)
const rows = computed(() => showAll.value ? visibleProcesses.value : processPages.value[pageNumber.value - 1])
const processCount = computed(() => {
  const total = processes.value.length
  const matched = visibleProcesses.value.length
  const shown = expanded.value && matched === total ? rows.value.length : matched
  return shown === total ? String(total) : shown + ' / ' + total
})

watch([search, selectedGpu, showHost, runId, sortKey, descending, showAll], () => { pageNumber.value = 1 })
watch(pageCount, count => { pageNumber.value = Math.min(pageNumber.value, count) })
watch(showHost, host => {
  sortKey.value = host ? 'cpu' : 'gpu'
  descending.value = host
  selectedGpu.value = 'all'
  showAll.value = false
}, { immediate: true })
watch([runId, navigation], async ([id]) => {
  search.value = ''
  mode.value = ''
  selectedGpu.value = 'all'
  pageNumber.value = 1
  if (!id) return
  expanded.value = true
  await nextTick()
  processPanel.value?.focus({ preventScroll: true })
  processPanel.value?.scrollIntoView({ block: 'start', container: 'nearest' })
}, { immediate: true })

function clearSearch() {
  search.value = ''
  searchField.value?.querySelector('input')?.focus()
}

function clearFilters() {
  if (runId.value) {
    go('overview')
    processPanel.value?.focus({ preventScroll: true })
  } else {
    selectedGpu.value = 'all'
    clearSearch()
  }
}

function changePage(offset) {
  pageNumber.value += offset
  processPanel.value?.scrollIntoView({ block: 'start', container: 'nearest' })
}

function toggleFullList() {
  showAll.value = !showAll.value
  if (showAll.value) reload()
}

function elapsed(job) {
  if (!(job?.startedAt > 0)) return ''
  const end = job.endedAt ?? (job.serverTime > 0 ? job.serverTime * 1000 : now.value)
  return end >= job.startedAt ? duration(end - job.startedAt) : ''
}

function openGpuProcess(row) {
  const query = row.job ? 'run=' + row.job.id : 'pid=' + row.hostPid
  go('gpu', row.gpu + '?' + query)
}

function csvCell(value) {
  const text = String(value ?? '')
  const safe = /^\s*[=+@-]/.test(text) ? `'${text}` : text
  return `"${safe.replaceAll('"', '""')}"`
}

function exportProcesses() {
  const rows = visibleProcesses.value
  if (!rows.length) return
  const headings = ['实验名称', '归属', '进程名', '容器 PID', '母机 PID', '用户', '分组']
  const data = [
    [...headings, ...(showHost.value ? ['CPU (%)', '内存占用 (GiB)', '内存 (%)'] : ['GPU', '显存占用 (GiB)', '实验时长'])],
    ...rows.map(row => [
      row.job?.name, row.owner, row.name, row.pid, row.hostPid, row.user, row.group,
      ...(showHost.value ? [row.cpu, row.memory, row.memoryPercent] : [row.gpu, row.memory, elapsed(row.job)]),
    ]),
  ]
  const csv = data.map(row => row.map(csvCell).join(',')).join('\r\n')
  const file = new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(file)
  link.download = `LabPanel-${showHost.value ? '主机' : 'GPU'}进程-${now.value}.csv`
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
  toast(`已导出 ${rows.length} 条进程`)
}
</script>

<template>
  <div class="overview">
    <header class="page-head">
      <h1>整机概览</h1>
      <span v-if="updates.length" class="updated">
        <i v-if="!refreshError.includes('主机') && !refreshError.includes('显卡')" aria-hidden="true"></i>
        <span v-for="item in updates" :key="item.label">
          {{ item.label }} <time :datetime="new Date(item.time).toISOString()">{{ clock(item.time, true) }}</time>
        </span>
      </span>
      <div class="actions">
        <HostDetails />
        <Button type="button" size="sm" variant="outline" :disabled="refreshing" :aria-busy="refreshing" @click="reload">
          <Refresh :class="{ 'animate-spin': refreshing }" aria-hidden="true" />刷新
        </Button>
        <Popover>
          <PopoverTrigger as-child>
            <Button type="button" size="icon-sm" variant="outline" aria-label="显示区域"><Sliders /></Button>
          </PopoverTrigger>
          <PopoverContent class="w-40 p-1" align="end" aria-label="显示区域">
            <button type="button" class="menu-option" :aria-pressed="showSummary" @click="showSummary = !showSummary">
              资源概览 <Check v-if="showSummary" class="end" aria-hidden="true" />
            </button>
            <button type="button" class="menu-option" :aria-pressed="showCharts" @click="showCharts = !showCharts">
              趋势与排行 <Check v-if="showCharts" class="end" aria-hidden="true" />
            </button>
          </PopoverContent>
        </Popover>
      </div>
    </header>

    <section v-show="showSummary" class="panel metrics" aria-label="整机资源">
      <div v-for="metric in metrics" :key="metric.label" class="metric">
        <h2><component :is="metric.icon" :size="16" aria-hidden="true" />{{ metric.label }}</h2>
        <div class="metric-body">
          <div class="metric-text">
            <strong v-if="isKnown(metric.percent)">{{ formatNumber.format(metric.percent) }}<span>%</span></strong>
            <strong v-else>—</strong>
            <Tip :text="metric.detail">
              <div class="metric-detail truncate">{{ metric.detail }}</div>
            </Tip>
          </div>
          <div v-if="metric.bars?.length" class="microbars" aria-hidden="true">
            <i
              v-for="(value, index) in metric.bars"
              :key="index"
              :style="{ height: barSize(value) }"
            ></i>
          </div>
          <svg v-else-if="metric.line && memoryPath" class="microline" viewBox="0 0 1000 200" preserveAspectRatio="none" aria-hidden="true">
            <path :d="memoryPath" fill="none" stroke="currentColor" vector-effect="non-scaling-stroke" />
          </svg>
          <div v-else-if="isKnown(metric.percent)" class="meter" aria-hidden="true">
            <i :style="{ width: barSize(metric.percent) }"></i>
          </div>
        </div>
      </div>
    </section>

    <div v-show="showCharts" class="analytics">
      <HostTrend :history="hostHistory" />
      <section class="panel ranking" aria-labelledby="gpu-heading">
        <div class="section-heading">
          <h2 id="gpu-heading">GPU 利用率排行</h2>
          <Button variant="ghost" size="sm" class="all-gpus" @click="go('gpu')">
            查看全部 <ArrowUpRight :size="14" aria-hidden="true" />
          </Button>
        </div>
        <TransitionGroup v-if="rankedGpus.length" name="rank" tag="div" class="gpu-list">
          <button
            v-for="gpu in rankedGpus" :key="gpu.uuid || gpu.index"
            type="button" class="gpu-row"
            :aria-label="`查看 GPU ${gpu.index}，${gpu.name ?? ''}，利用率 ${percentText(gpu.util)}`"
            @click="go('gpu', String(gpu.index))"
          >
            <span>GPU {{ gpu.index }}</span>
            <span class="rank-track" aria-hidden="true">
              <i v-if="isKnown(gpu.util)" :style="{ width: barSize(gpu.util) }"></i>
            </span>
            <span class="rank-value">{{ percentText(gpu.util) }}</span>
          </button>
        </TransitionGroup>
        <p v-else class="empty">{{ gpuMessage || (loading ? '正在读取显卡数据…' : '暂无 GPU') }}</p>
      </section>
    </div>

    <section ref="processPanel" class="panel process-panel" tabindex="-1" aria-labelledby="process-heading">
      <div class="section-heading process-tools">
        <div class="process-title">
          <h2 id="process-heading" class="sr-only">{{ showHost ? '主机' : 'GPU' }}进程</h2>
          <div class="modes" role="group" aria-label="进程类型">
            <Button type="button" size="sm" variant="ghost" :aria-pressed="!showHost" @click="mode = 'gpu'">
              GPU 进程
            </Button>
            <Button type="button" size="sm" variant="ghost" :aria-pressed="showHost" @click="mode = 'host'">
              主机进程
            </Button>
          </div>
          <span class="count" aria-live="polite">{{ processCount }}</span>
          <Tip v-if="runId" :text="linkedJob?.name">
            <Button type="button" size="sm" variant="ghost" class="job-filter"
              :aria-label="`清除实验筛选 #${runId}，显示全部进程`" @click="clearFilters">
              <span class="truncate">#{{ runId }} {{ linkedJob?.name }}</span>
              <X :size="14" aria-hidden="true" />
            </Button>
          </Tip>
        </div>
        <div v-if="expanded" class="filters">
          <div ref="searchField" class="field search">
            <Search :size="15" aria-hidden="true" />
            <Input v-model="search" type="search" placeholder="搜索实验、容器或 PID"
              aria-label="搜索实验、容器、进程名、用户、分组或 PID" @keydown.esc.stop.prevent="clearSearch" />
            <button v-if="search" type="button" aria-label="清空搜索" @click="clearSearch">
              <X :size="14" aria-hidden="true" />
            </button>
          </div>
          <Choice v-if="!showHost" v-model="selectedGpu" class="gpu-filter" label="按 GPU 筛选" :options="gpuOptions" small>
            <ListFilter :size="15" aria-hidden="true" />
          </Choice>
          <ProcessSort v-if="visibleProcesses.length" :columns="columns" :sort-key="sortKey" :descending="descending" @sort="sortBy" />
          <Button size="sm" variant="outline" :disabled="!visibleProcesses.length" @click="exportProcesses">
            <Download :size="14" aria-hidden="true" />导出 CSV
          </Button>
          <Button v-if="pageCount > 1" type="button" size="sm" variant="ghost" @click="toggleFullList">
            {{ showAll ? '分页显示' : '显示全部进程' }}
          </Button>
        </div>
        <Button type="button" size="icon-sm" variant="ghost" class="toggle" :aria-expanded="expanded"
          :aria-label="expanded ? '收起进程列表' : '展开进程列表'" aria-controls="process-list" @click="expanded = !expanded">
          <ChevronDown aria-hidden="true" />
        </Button>
      </div>

      <div v-show="expanded" id="process-list">
        <table aria-labelledby="process-heading" :class="{ 'host-table': showHost }">
          <thead>
            <tr>
              <th v-for="keys in headings" :key="keys[0]" scope="col"
                :aria-sort="keys.includes(sortKey) ? (descending ? 'descending' : 'ascending') : undefined">
                <div class="sort-group">
                  <template v-for="(key, index) in keys" :key="key">
                    <span v-if="index" aria-hidden="true">/</span>
                    <button type="button" class="sort" :class="{ active: sortKey === key }" @click="sortBy(key)">
                      {{ columns[key] }}
                      <component :is="sortKey === key ? (descending ? ArrowDown : ArrowUp) : ArrowUpDown"
                        :size="12" aria-hidden="true" />
                    </button>
                  </template>
                </div>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="`${row.gpu ?? 'host'}-${row.hostPid}`">
              <td class="job">
                <Tip v-if="row.job" :text="row.job.name">
                  <button type="button" class="entry" @click="go('experiments', row.job.id)">
                    <Flask :size="15" aria-hidden="true" />
                    <span class="truncate">{{ row.job.name || '#' + row.job.id }}</span>
                  </button>
                </Tip>
                <span v-else class="muted">未关联实验</span>
              </td>
              <td class="container-name">
                <Tip v-if="row.container" :text="[row.container, row.group].filter(Boolean).join(' · ')">
                  <button type="button" class="entry" @click="go('containers', row.container)">
                    <Box :size="15" aria-hidden="true" />
                    <span class="truncate">{{ row.container }}</span>
                  </button>
                </Tip>
                <span v-else>{{ row.owner || '—' }}</span>
                <Tip :text="row.group"><span class="secondary truncate" :class="{ grouped: row.group }">{{ row.group || '未分组' }}</span></Tip>
              </td>
              <td class="process-name truncate">
                <Tip :text="row.name"><span class="block truncate">{{ row.name || '—' }}</span></Tip>
                <Tip :text="row.user"><span class="secondary truncate">{{ row.user || '—' }}</span></Tip>
              </td>
              <td class="pids">{{ row.pid ?? '—' }} <span>/</span> {{ row.hostPid ?? '—' }}</td>
              <template v-if="showHost">
                <td class="cpu">{{ percentText(row.cpu) }}</td>
                <td class="memory">
                  {{ formatMemory(row.memory) }}
                  <span class="secondary">{{ percentText(row.memoryPercent) }}</span>
                </td>
              </template>
              <template v-else>
                <td class="gpu">
                  <button v-if="row.gpu != null" type="button" class="gpu-tag" @click="openGpuProcess(row)">
                    GPU {{ row.gpu }}
                  </button>
                  <span v-else>—</span>
                </td>
                <td class="memory">{{ formatMemory(row.memory) }}</td>
                <td class="duration">{{ elapsed(row.job) || '—' }}</td>
              </template>
            </tr>
          </tbody>
        </table>
        <div v-if="!visibleProcesses.length" class="empty" role="status">
          <template v-if="loading">正在读取进程…</template>
          <template v-else-if="runId && refreshError.includes('实验')">实验数据读取失败</template>
          <template v-else-if="runId && !linkedJob">未找到该实验</template>
          <template v-else-if="showHost && refreshError.includes('主机')">主机进程读取失败</template>
          <template v-else-if="!showHost && gpuMessage">{{ gpuMessage }}</template>
          <template v-else-if="runId && !search && selectedGpu === 'all'">该实验暂无{{ showHost ? '主机' : 'GPU' }}进程</template>
          <template v-else-if="processes.length">没有匹配的进程</template>
          <template v-else>暂无{{ showHost ? '主机' : 'GPU' }}进程</template>
          <Button v-if="runId || search || selectedGpu !== 'all'" size="sm" variant="outline" @click="clearFilters">
            清除筛选
          </Button>
        </div>
        <div v-if="!showAll && pageCount > 1" class="pagination">
          <span>第 {{ pageNumber }} / {{ pageCount }} 页</span>
          <Button type="button" variant="outline" size="icon-sm" aria-label="上一页"
            :disabled="pageNumber <= 1" @click="changePage(-1)"><ChevronLeft /></Button>
          <Button type="button" variant="outline" size="icon-sm" aria-label="下一页"
            :disabled="pageNumber >= pageCount" @click="changePage(1)"><ChevronRight /></Button>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.overview {
  position: relative;
  container-type: inline-size;
  --gutter: clamp(16px, 2cqi, 24px);
}
.actions, .sort-group, .updated, .metric h2, .section-heading, .filters, .field, .entry, .sort, .empty {
  display: flex;
  align-items: center;
}
.actions { gap: 8px; }
.updated {
  margin-right: auto;
  gap: 8px;
  font-size: 12px;
  color: var(--muted);
}
.updated i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
  flex-shrink:0;
}
.metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  padding-block: 19px;
}
.metric {
  padding-inline: var(--gutter);
  min-width: 0;
}
.metric + .metric { border-left: 1px solid var(--line); }
.metric h2 {
  font-size: 13px;
  font-weight: 500;
  line-height: 20px;
  gap: 7px;
  color: #50555e;
}
.metric-body {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 10px;
}
.metric strong {
  display: block;
  font-size: clamp(26px, 2.9cqi, 32px);
  line-height: 1.08;
  font-weight: 580;
  letter-spacing: -.05em;
}
.metric strong span {
  margin-left: 2px;
  font-size: .68em;
  letter-spacing: -.02em;
}
.metric-text { min-width: 0; max-width: 100%; flex-shrink: 0; }
.metric-detail {
  margin-top: 6px;
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
}
.microbars, .microline, .meter {
  width: min(40%, 92px);
  height: 38px;
  min-width: 0;
  overflow: hidden;
}
.microline {
  color: var(--text);
  stroke-width: 1.7px;
  overflow: visible;
}
.microbars {
  display: flex;
  align-items: end;
  justify-content: flex-end;
  gap: 3px;
}
.microbars i {
  flex: 1;
  max-width: 10px;
  min-height: 2px;
  border-radius: 2px;
  background-color: var(--accent);
  transition: height 180ms ease-out;
}
.metric .meter {
  height: 6px;
  border-radius: 6px;
  background-color: var(--line);
}
.meter i {
  display: block;
  height: 100%;
  background: #313640;
  transition: width 180ms ease-out;
}
.analytics {
  display: grid;
  grid-template-columns: minmax(0, 2.05fr) minmax(266px, 1fr);
  gap: 16px;
  margin-block: 16px;
}
.ranking {
  min-width: 0;
  padding: 16px var(--gutter);
  display: flex;
  flex-direction: column;
}
.section-heading {
  justify-content: space-between;
  gap: 12px;
}
.section-heading h2 {
  margin: 0;
  font-size: 16px;
  line-height: 24px;
  font-weight: 600;
  letter-spacing: -.02em;
}
.all-gpus {
  margin-right: -8px;
  color: var(--muted);
  font-size: 12px;
  gap: 4px;
}
.gpu-list {
  display: grid;
  grid-auto-rows: minmax(32px, 52px);
  align-content:start;
  flex: 1;
  max-height: 302px;
  margin: 10px -8px -4px;
  overflow-y: auto;
}
.gpu-row {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr) 46px;
  gap: 10px;
  align-items: center;
  border-radius: 7px;
  padding-inline: 8px;
  text-align: left;
  font-size: 13px;
  font-weight: 500;
  transition: background-color 180ms;
}
.rank-move { transition: transform 180ms ease; }
.rank-value { text-align: right; }
.rank-track {
  height: 8px;
  border-radius: 3px;
  overflow: hidden;
  background: #f0f1f4;
}
.rank-track i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #333942;
  transition: width 180ms, background-color 180ms;
}
.gpu-row:is(:hover, :focus-visible) { background: var(--soft); }
.gpu-row:focus-visible { outline-offset: -2px; }
.gpu-row:is(:hover, :focus-visible) .rank-track i { background: var(--accent); }
.process-panel { margin-top: 16px; overflow: hidden; scroll-margin-block: 12px; }
.process-tools {
  flex-wrap: wrap;
  padding: 16px var(--gutter);
}
.process-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 216px;
  white-space: nowrap;
}
.process-title:has(.job-filter) { flex-basis: 360px; }
.modes {
  display: flex;
  padding: 3px;
  border-radius: 9px;
  background: var(--soft);
}
.modes button {
  height: 26px;
  border-radius: 6px;
  padding-inline: 10px;
  color: var(--muted);
}
.modes button[aria-pressed="true"] {
  background: white;
  color: var(--text);
  box-shadow: 0 1px 3px #17181c14, 0 0 0 1px #17181c08;
}
.job-filter {
  min-width: 0;
  max-width: 260px;
  flex-shrink: 1;
  color: var(--accent);
  background: #087f960d;
}
.job-filter:is(:hover, :focus-visible) { background: #087f961a; }
.count {
  display: inline-block;
  margin-left: 4px;
  padding: 0 7px;
  font-size: 12px;
  line-height: 20px;
  vertical-align: 1px;
  border-radius: 6px;
  color: var(--muted);
  background: var(--soft);
}
.filters { gap: 8px; }
.filters :deep(.compact-sort) { display:none; }
.toggle { color: var(--muted); }
.toggle[aria-expanded="false"] svg { transform: rotate(-90deg); }
.pagination {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px var(--gutter);
  border-top: 1px solid var(--line);
  color: var(--muted);
  font-size: 12px;
}
.pagination span { margin-right: 6px; }
.field { position: relative; height: 31px; }
.field > svg {
  position: absolute;
  left: 10px;
  color: var(--muted);
  pointer-events: none;
}
.field :deep(input) { height: 100%; padding-inline: 31px 27px; font-size: 13px; }
.filters :deep(.gpu-filter) { min-width:122px; font-size:13px; height:31px; padding-inline:10px; border-radius:9px; }
.search { width: clamp(204px, 21cqi, 268px); }
.search :deep(input::placeholder) { color: var(--muted); }
.search button {
  display: grid;
  place-items: center;
  position: absolute;
  right: 1px;
  width: 27px;
  height: 27px;
  color: var(--muted);
}
table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  white-space: nowrap;
  font-size: 13px;
  text-align: left;
}
tr { border-top: 1px solid var(--line); }
th, td { padding: 0 8px; }
th {
  color: var(--muted);
  background: #fafafb;
  height: 37px;
  font-size: 12px;
  font-weight: 500;
}
th:first-child { width: 18%; }
th:nth-child(2), th:nth-child(3) { width: 15%; }
th:nth-child(4) { width: 19%; }
table:not(.host-table) th:nth-child(5) { width: 9%; }
.host-table th:first-child { width: 21%; }
th:first-child, td:first-child { padding-left: var(--gutter); }
th:last-child, td:last-child { padding-right: var(--gutter); }
th:nth-last-child(-n + 2), td:nth-last-child(-n + 2) { text-align: right; }
.sort {
  font: inherit;
  gap: 2px;
  min-height: 32px;
}
.sort-group { gap: 4px; }
.sort-group span, .sort:not(.active) svg { opacity: .6; }
th:nth-last-child(-n + 2) .sort-group { justify-content: end; }
.sort:is(:hover, :focus-visible), .sort.active { color: var(--accent); }
.secondary { display: block; color: var(--muted); font-size: 11.5px; font-weight: 430; }
.container-name .entry { min-height: 20px; }
tbody tr { transition: background-color 180ms; }
tbody tr:is(:hover, :focus-within) { background: #fafafb; }
td { height: 49px; }
.entry {
  max-width: 100%;
  gap: 7px;
  min-height: 32px;
  transition: color 180ms;
}
.entry svg { flex-shrink: 0; color: var(--muted); }
.job .entry, .memory { font-weight: 530; }
.entry:is(:hover, :focus-visible), .entry:is(:hover, :focus-visible) svg { color: var(--accent); }
.gpu-tag {
  background-color: #087f960d;
  color: #076c80;
  border-radius: 5px;
  padding: 3px 7px;
  font-size: 12px;
  line-height: 18px;
  font-weight: 500;
  transition: background-color 180ms;
}
.gpu-tag:is(:hover, :focus-visible) { background-color: #087f9620; }
.pids span { color: var(--muted); font-weight: 400; }
.pids span { margin-inline: 2px; }
.empty {
  flex: 1;
  min-height: 128px;
  padding: 14px;
  text-align: center;
  overflow-wrap: anywhere;
  flex-wrap: wrap;
  justify-content: center;
  color: var(--muted);
  font-size: 13px;
  gap: 10px;
}
@container (min-width: 760px) and (max-width: 959px) {
  th, td { padding-inline: 5px; }
  th:first-child { width: 16%; }
  th:nth-child(4) { width: 21%; }
  .sort-group { gap: 2px; }
  .sort { gap: 0; }
  table { font-size: 12px; }
  th { font-size: 11.5px; }
}
@container (max-width: 759px) {
  .metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); padding-block: 0; }
  .metric { padding-block: 15px; }
  .metric:nth-child(3) { border-left: none; }
  .metric:nth-child(n + 3) { border-top: 1px solid var(--line); }
  .analytics { grid-template-columns: minmax(0, 1fr); }
  .gpu-list { grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 12px; }
  .process-tools { padding-block: 14px; gap: 10px; }
  .process-title, .process-title:has(.job-filter) { flex-basis: 0; flex-wrap: wrap; }
  .toggle { align-self: flex-start; }
  .filters { order: 1; width: 100%; flex-wrap: wrap; }
  .filters :deep(.compact-sort) { display: inline-flex; }
  .search { flex: 1; min-width: 160px; }
  thead { display: none; }
  table, tbody { display: block; }
  tbody tr {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: "job gpu" "container memory" "name time" "pids pids";
    align-items: center;
    padding: 12px var(--gutter);
    gap: 3px 12px;
  }
  td, td:first-child, td:last-child { padding: 0; height: auto; min-width: 0; }
  .job { grid-area: job; font-size: 14px; }
  .container-name { grid-area: container; }
  .gpu { grid-area: gpu; justify-self: end; }
  .host-table tr { grid-template-areas: "name cpu" "container memory" "job job" "pids pids"; }
  .host-table .process-name { color: var(--text); font-weight: 550; font-size: 14px; }
  .host-table .job { font-size: 12px; }
  .secondary { white-space: normal; overflow-wrap: anywhere; }
  .process-name { white-space: normal; overflow-wrap: anywhere; }
  .process-name > span { white-space: normal; }
  .process-name .secondary::before { content: "用户 "; }
  .container-name .grouped::before { content: "分组 "; }
  .cpu { grid-area: cpu; }
  .cpu::before { content: "CPU "; color: var(--muted); font-size: 12px; }
  .memory { grid-area: memory; }
  .duration { grid-area: time; }
  .process-name { grid-area: name; }
  .pids { grid-area: pids; }
  .pids::before { content: "容器 PID / 母机 PID　"; }
  .pids, .process-name, .duration { color: var(--muted); font-size: 12px; }
  .entry { min-height: 26px; }
}
@container (min-width: 560px) and (max-width: 759px) {
  tbody { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  tbody tr:nth-child(even) { border-left: 1px solid var(--line); }
}
@container (max-width: 605px) {
  .updated { order: 1; flex-basis: 100%; }
  .process-panel { margin-top: 12px; }
  .search { flex: 1 1 100%; min-width: 0; }
  .field :deep(input) { font-size: 16px; }
  .field :deep(input::placeholder) { font-size: 13px; }
  .filters :deep(.gpu-filter) { flex: 1; min-width: 98px; height: 36px; }
  .filters > button { padding-inline: 7px; gap: 4px; }
  .filters > button, .field { height: 36px; }
  .analytics { margin-block: 12px; gap: 12px; }
  .gpu-list { grid-template-columns: minmax(0, 1fr); grid-auto-rows: 36px; }
  .metric { padding-inline: 12px; }
  .microbars, .microline, .meter { height: 26px; }
  .microbars { gap: 2px; }
}
@container (max-width: 409px) {
  .metric { position: relative; }
  .metric-body { margin-top: 8px; }
  .metric strong { font-size: 24px; }
  .microbars, .microline, .meter { position: absolute; right: 12px; top: 48px; height: 18px; width: 24%; }
  .metric-detail { font-size: 11px; }
  .updated { font-size: 11px; }
}
@container (max-width: 335px) {
  .filters { gap: 5px; }
  .filters > button { padding-inline: 5px; }
  .modes button { padding-inline: 7px; }
  .microbars, .microline, .meter { display: none; }
  .pids { white-space: normal; }
}
</style>
