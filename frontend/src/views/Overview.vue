<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import {
  ArrowDown, ArrowUp, ArrowUpDown, ArrowUpRight, Box, ChevronLeft, ChevronRight, Cpu, Download,
  Flask, Gpu, ListFilter, MemoryStick, VideoMemory, Search, X,
} from '@/icons'
import { Button } from '@/components/ui/button'
import HostTrend from '@/components/HostTrend.vue'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import {
  clock, duration, go, gpuProcesses, gpus, gpuStatus, hostStatus, jobs, loading, navigation,
  now, refreshError, running as runningJobs, target, toast,
} from '@/lib/lab'

const gib = 1024 ** 3
const memoryLineId = useId()
const formatNumber = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 })
const isKnown = Number.isFinite
const percentText = value => isKnown(value) ? `${formatNumber.format(value)}%` : '—'
const barSize = percent => `${Math.min(100, Math.max(0, percent))}%`
const rankedGpus = computed(() => [...gpus.value].sort((a, b) =>
  (b.util ?? -Infinity) - (a.util ?? -Infinity) || a.index - b.index,
))
const gpuMessage = computed(() => {
  if (refreshError.value.includes('显卡')) return '显卡数据读取失败'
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
const linkedJob = computed(() => jobs.value.find(job => job.id === target.value))
const search = ref('')
const searchField = ref(null)
const selectedGpu = ref('all')
const gpuOptions = computed(() => [
  { label:'全部 GPU', value:'all' },
  ...gpus.value.map(gpu => ({ label:'GPU ' + gpu.index, value:gpu.index })),
])
watch(gpuOptions, options => {
  if (!options.some(option => option.value === selectedGpu.value)) selectedGpu.value = 'all'
})

const mode = ref('')
const showHost = computed(() => {
  if (mode.value) return mode.value === 'host'
  if (target.value) return !gpuProcesses.value.some(row => row.job?.id === target.value)
  return gpuStatus.value.available === false || (!gpus.value.length && !!gpuMessage.value)
})
const processes = computed(() => showHost.value ? hostProcesses.value : gpuProcesses.value)
const sorting = ref('')
const sortKey = computed(() => sorting.value || (showHost.value ? 'cpu' : 'gpu'))
const reversed = ref(false)
const descending = computed(() => sorting.value ? reversed.value : showHost.value)
const sortable = computed(() => showHost.value ? [
  { key: 'cpu', label: 'CPU' },
  { key: 'memory', label: '内存占用' },
] : [
  { key: 'gpu', label: 'GPU' },
  { key: 'memory', label: '显存占用' },
  { key: 'duration', label: '实验时长' },
])

const pageSize = 20
const pageNumber = ref(1)
watch([search, selectedGpu, showHost, target, sortKey, descending], () => { pageNumber.value = 1 })
watch(showHost, () => {
  sorting.value = ''
  selectedGpu.value = 'all'
})
watch([target, navigation], async ([id]) => {
  search.value = ''
  mode.value = ''
  selectedGpu.value = 'all'
  if (!id) return
  await nextTick()
  processPanel.value?.focus({ preventScroll: true })
  processPanel.value?.scrollIntoView({ block: 'nearest' })
}, { immediate: true })

function sortBy(key) {
  reversed.value = sortKey.value === key ? !descending.value : key !== 'gpu'
  sorting.value = key
}

function clearSearch() {
  search.value = ''
  searchField.value?.focus()
}

function clearFilters() {
  if (target.value) {
    go('overview')
    processPanel.value?.focus({ preventScroll: true })
  } else {
    selectedGpu.value = 'all'
    clearSearch()
  }
}

function sortValue(row) {
  if (sortKey.value === 'duration') return row.job?.startedAt > 0 ? -row.job.startedAt : null
  return row[sortKey.value]
}

const visibleProcesses = computed(() => {
  const query = search.value.trim().toLowerCase()
  const result = processes.value.filter(row => {
    if (target.value && row.job?.id !== target.value) return false
    if (!showHost.value && selectedGpu.value !== 'all' && row.gpu !== selectedGpu.value) return false
    if (!query) return true
    const fields = [row.job?.name, row.owner, row.user, row.group, row.name, row.pid, row.hostPid]
    if (row.gpu != null) fields.push(`GPU ${row.gpu}`)
    return fields.some(value => value != null && String(value).toLowerCase().includes(query))
  })
  return result.sort((a, b) => {
    const left = sortValue(a)
    const right = sortValue(b)
    if (isKnown(left) !== isKnown(right)) return isKnown(left) ? -1 : 1
    const delta = isKnown(left) ? left - right : 0
    return (descending.value ? -delta : delta) || a.hostPid - b.hostPid
  })
})
const pageCount = computed(() => Math.max(1, Math.ceil(visibleProcesses.value.length / pageSize)))
watch(pageCount, count => { pageNumber.value = Math.min(pageNumber.value, count) })
const rows = computed(() => visibleProcesses.value.slice((pageNumber.value - 1) * pageSize, pageNumber.value * pageSize))
function changePage(offset) {
  pageNumber.value += offset
  processPanel.value?.scrollIntoView({ block: 'start' })
}

function elapsed(job) {
  if (!(job?.startedAt > 0)) return ''
  const end = job.endedAt ?? (job.serverTime > 0 ? job.serverTime * 1000 : now.value)
  return end >= job.startedAt ? duration(end - job.startedAt) : ''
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
        <i aria-hidden="true"></i>
        <span v-for="item in updates" :key="item.label">
          {{ item.label }} <time :datetime="new Date(item.time).toISOString()">{{ clock(item.time, true) }}</time>
        </span>
      </span>
    </header>

    <section class="panel metrics" aria-label="整机资源">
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
          <svg v-else-if="metric.line" class="microline" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            <use :href="'#' + memoryLineId" />
          </svg>
          <div v-else-if="isKnown(metric.percent)" class="meter" aria-hidden="true">
            <i :style="{ width: barSize(metric.percent) }"></i>
          </div>
        </div>
      </div>
    </section>

    <div class="analytics">
      <HostTrend :line-id="memoryLineId" />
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
          <span class="count" aria-live="polite">{{ visibleProcesses.length }}<template v-if="visibleProcesses.length !== processes.length"> / {{ processes.length }}</template></span>
          <Tip v-if="target" :text="linkedJob?.name">
            <Button type="button" size="sm" variant="ghost" class="job-filter"
              :aria-label="`清除实验筛选 #${target}，显示全部进程`" @click="clearFilters">
              <span class="truncate">#{{ target }} {{ linkedJob?.name }}</span>
              <X :size="14" aria-hidden="true" />
            </Button>
          </Tip>
        </div>
        <div class="filters">
          <div class="field search">
            <Search :size="15" aria-hidden="true" />
            <input
              ref="searchField" v-model="search" type="search"
              placeholder="搜索实验、容器或 PID" aria-label="搜索实验、容器、进程名、用户、分组或 PID"
            />
            <button v-if="search" type="button" aria-label="清空搜索" @click="clearSearch">
              <X :size="14" aria-hidden="true" />
            </button>
          </div>
          <Choice v-if="!showHost" v-model="selectedGpu" class="gpu-filter" label="按 GPU 筛选" :options="gpuOptions" small>
            <ListFilter :size="15" aria-hidden="true" />
          </Choice>
          <Button size="sm" variant="outline" :disabled="!visibleProcesses.length" @click="exportProcesses">
            <Download :size="14" aria-hidden="true" />导出 CSV
          </Button>
        </div>
      </div>

      <table aria-labelledby="process-heading" :class="{ 'host-table': showHost }">
        <thead>
          <tr>
            <th scope="col">实验名称</th>
            <th scope="col">归属</th>
            <th scope="col">进程名</th>
            <th scope="col">容器 PID / 母机 PID</th>
            <th v-if="showHost" scope="col">用户</th>
            <th
              v-for="column in sortable" :key="column.key" scope="col"
              :aria-sort="sortKey === column.key ? (descending ? 'descending' : 'ascending') : undefined"
            >
              <button type="button" class="sort" @click="sortBy(column.key)">
                {{ column.label }}
                <component
                  :is="sortKey === column.key ? (descending ? ArrowDown : ArrowUp) : ArrowUpDown"
                  :size="13" aria-hidden="true"
                />
              </button>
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
            </td>
            <td class="process-name truncate">
              <Tip :text="[row.name, row.user].filter(Boolean).join(' · ')"><span>{{ row.name || '—' }}</span></Tip>
            </td>
            <td class="pids">{{ row.pid ?? '—' }} <span>/</span> {{ row.hostPid ?? '—' }}</td>
            <template v-if="showHost">
              <td class="user truncate"><Tip :text="row.user"><span>{{ row.user || '—' }}</span></Tip></td>
              <td class="cpu">{{ percentText(row.cpu) }}</td>
              <td class="memory">
                <Tip :text="isKnown(row.memoryPercent) ? '内存占比 ' + percentText(row.memoryPercent) : ''">
                  <span>{{ formatMemory(row.memory) }}</span>
                </Tip>
              </td>
            </template>
            <template v-else>
              <td class="gpu">
              <button v-if="row.gpu != null" type="button" class="gpu-tag" @click="go('gpu', String(row.gpu) + (row.job ? '?run=' + row.job.id : ''))">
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
      <div v-if="!visibleProcesses.length" class="empty">
        <template v-if="loading">正在读取进程…</template>
        <template v-else-if="target && refreshError.includes('实验')">实验数据读取失败</template>
        <template v-else-if="target && !linkedJob">未找到该实验</template>
        <template v-else-if="showHost && refreshError.includes('主机')">主机进程读取失败</template>
        <template v-else-if="!showHost && gpuMessage">GPU 监控不可用</template>
        <template v-else-if="target && !search && selectedGpu === 'all'">该实验暂无{{ showHost ? '主机' : 'GPU' }}进程</template>
        <template v-else-if="processes.length">没有匹配的进程</template>
        <template v-else>暂无{{ showHost ? '主机' : 'GPU' }}进程</template>
        <Button v-if="target || search || selectedGpu !== 'all'" size="sm" variant="outline" @click="clearFilters">
          清除筛选
        </Button>
      </div>
      <div v-if="pageCount > 1" class="pagination">
        <span>第 {{ pageNumber }} / {{ pageCount }} 页</span>
        <Button type="button" variant="outline" size="icon-sm" aria-label="上一页"
          :disabled="pageNumber <= 1" @click="changePage(-1)"><ChevronLeft /></Button>
        <Button type="button" variant="outline" size="icon-sm" aria-label="下一页"
          :disabled="pageNumber >= pageCount" @click="changePage(1)"><ChevronRight /></Button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.overview {
  container-type: inline-size;
  --gutter: clamp(16px, 2cqi, 24px);
}
.updated, .metric h2, .section-heading, .filters, .field, .entry, .sort, .empty {
  display: flex;
  align-items: center;
}
.updated {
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
.process-panel { overflow: hidden; scroll-margin-block: 12px; }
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
.field {
  position: relative;
  height: 31px;
  border: 1px solid var(--line);
  border-radius: 8px;
  font-size: 13px;
  box-shadow: 0 1px 2px #191b2006;
  transition: border-color 180ms, box-shadow 180ms;
}
.field:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px #087f9614;
}
.field > svg {
  position: absolute;
  left: 10px;
  color: var(--muted);
  pointer-events: none;
}
.field input {
  width: 100%;
  height: 100%;
  min-width: 0;
  padding: 0 27px 0 31px;
  font: inherit;
  background: transparent;
  border: none;
  outline: none;
  appearance: none;
}
.filters :deep(.gpu-filter) { min-width:122px; font-size:13px; height:31px; padding-inline:10px; border-radius:9px; }
.search { width: clamp(204px, 21cqi, 268px); }
.search input::placeholder { color: var(--muted); }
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
th:first-child { width: 20%; }
th:nth-child(2) { width: 14%; }
th:nth-child(3) { width: 14%; }
th:nth-child(4) { width: 18%; }
th:nth-child(5) { width: 10%; }
th:first-child, td:first-child { padding-left: var(--gutter); }
th:last-child, td:last-child { padding-right: var(--gutter); }
th:nth-last-child(-n + 2), td:nth-last-child(-n + 2) { text-align: right; }
.sort {
  font: inherit;
  gap: 4px;
  min-height: 32px;
}
th:nth-last-child(-n + 2) .sort { margin-left: auto; }
.sort:is(:hover, :focus-visible), th[aria-sort] .sort { color: var(--text); }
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
  th:first-child { width: 18%; }
  th:nth-child(4) { width: 19%; }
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
  .process-tools { padding-block: 14px; }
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
  .host-table tr { grid-template-areas: "name cpu" "container memory" "job user" "pids pids"; }
  .host-table .process-name { color: var(--text); font-weight: 550; font-size: 14px; }
  .host-table .job { font-size: 12px; }
  .user { grid-area: user; max-width: 100px; text-align: right; color: var(--muted); font-size: 12px; }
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
  .filters { width: 100%; flex-wrap: wrap; }
  .process-title { flex-wrap: wrap; }
  .search { flex: 1 1 145px; min-width: 0; }
  .search:has(+ .gpu-filter) { flex-basis: 100%; }
  .field input { font-size: 16px; }
  .field input::placeholder { font-size: 13px; }
  .filters :deep(.gpu-filter) { flex: 1; height:36px; }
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
  .microbars, .microline, .meter { display: none; }
  .pids { white-space: normal; }
}
</style>
