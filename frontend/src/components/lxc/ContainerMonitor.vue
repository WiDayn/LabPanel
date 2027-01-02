<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ArrowUpRight, Refresh } from '@/icons'
import { Button } from '@/components/ui/button'
import { go, lxcMetrics } from '@/lib/lab'
import { ranges } from '@/lib/telemetry'
import GroupTag from './GroupTag.vue'
import MetricChart from './MetricChart.vue'
import { useResource } from './useResource'

const props = defineProps({ name: String, groups: { type: Object, required: true } })
const metrics = useResource('/lxc/metrics')
const monitor = ref(null)
const range = ref('1h')
const selectedKey = ref(props.name ? 'lxc:' + props.name : '')
const filters = ref(new Set(['runtime:lxc']))
const groupList = computed(() => props.groups.data?.groups || [])
const byId = computed(() => new Map(groupList.value.map(group => [group.id, group])))
const keyOf = item => item.key || (item.runtimeType || 'lxc') + ':' + item.name
const runtimeLabels = { lxc: 'LXC', docker: 'Docker' }
const stateLabels = { running: '运行中', stopped: '已停止', paused: '已暂停', frozen: '已冻结', unknown: '未知' }

function stateOf(item) {
  const state = item.state?.trim().toLowerCase() || 'unknown'
  return ['exited', 'dead', 'created'].includes(state) ? 'stopped' : state
}

const rows = computed(() => {
  const assignments = props.groups.data?.containerGroups || {}
  const summaries = metrics.data?.containers || lxcMetrics.value.containers || []
  return summaries.map(item => {
    const runtime = item.runtimeType || 'lxc'
    const state = stateOf(item)
    const ids = runtime === 'lxc' ? assignments[item.name] : null
    const groups = Array.isArray(ids) ? ids.map(id => byId.value.get(id)).filter(Boolean) : []
    return {
      ...item, key: keyOf(item), state, runtime, groups,
      tags: ['runtime:' + runtime, 'state:' + state, ...groups.map(group => 'group:' + group.id)],
    }
  })
})
const states = computed(() => {
  const active = [...filters.value].filter(id => id.startsWith('state:')).map(id => id.slice(6))
  return new Set(['running', 'stopped', ...rows.value.map(row => row.state), ...active])
})
const visible = computed(() => rows.value.filter(row => [...filters.value].every(tag => row.tags.includes(tag))))
const current = computed(() => visible.value.find(row => row.key === selectedKey.value))
const series = computed(() => {
  const data = metrics.data
  if (!current.value || !data?.selected || data.range !== range.value) return null
  return keyOf(data.selected) === current.value.key ? data.selected : null
})
const points = computed(() => {
  const samples = new Map()
  for (const point of series.value?.points || []) {
    const time = Date.parse(point.timestamp)
    if (Number.isFinite(time)) samples.set(time, { ...point, time })
  }
  return [...samples.values()].sort((a, b) => a.time - b.time)
})

function toggle(type, value) {
  const tag = type + ':' + value
  if (filters.value.delete(tag)) return
  if (type !== 'group') {
    for (const previous of filters.value) {
      if (previous.startsWith(type + ':')) filters.value.delete(previous)
    }
  }
  filters.value.add(tag)
}

watch(byId, groups => {
  for (const id of filters.value) {
    if (id.startsWith('group:') && !groups.has(id.slice(6))) filters.value.delete(id)
  }
})

// A deep link may refer to a new container that hasn't reported its first sample.
watch(visible, list => {
  if (current.value) return
  if (props.name && selectedKey.value === 'lxc:' + props.name && !rows.value.some(item => item.key === selectedKey.value)
    && filters.value.size === 1 && filters.value.has('runtime:lxc')) return
  selectedKey.value = list[0]?.key || ''
}, { immediate: true })

function loadMetrics() {
  const query = new URLSearchParams({ range: range.value, name: selectedKey.value })
  return metrics.load('/lxc/metrics?' + query, 45000)
}

watch([selectedKey, range], () => {
  if (!metrics.data || (selectedKey.value && (!series.value || metrics.busy))) loadMetrics()
}, { immediate: true })

function refresh() {
  if (!metrics.busy) loadMetrics()
  if (!props.groups.busy) props.groups.load()
}

const timer = setInterval(() => {
  if (!document.hidden) refresh()
}, 60000)
onMounted(() => {
  monitor.value.closest('main')?.scrollTo(0, 0)
  monitor.value.querySelector('.entry[aria-pressed=true]')?.scrollIntoView({ block: 'nearest' })
})
onBeforeUnmount(() => clearInterval(timer))

const valid = value => Number.isFinite(value) && value >= 0
const percent = value => valid(value) ? value.toFixed(1) + '%' : '—'
const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
function bytes(value) {
  if (!valid(value)) return '—'
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return Number(value.toFixed(value >= 10 ? 1 : 2)) + ' ' + units[unit]
}
const rate = value => valid(value) ? bytes(value) + '/s' : '—'
const charts = [
  { key: 'cpuPercent', label: 'CPU 使用率', color: '#12899d', format: percent },
  { key: 'memoryBytes', label: '内存使用', color: '#8775c4', format: bytes },
  { key: 'diskUsageBytes', label: '磁盘占用', color: '#bc812f', format: bytes },
  { key: 'networkRxBps', label: '网络下行', color: '#5381cb', format: rate },
  { key: 'networkTxBps', label: '网络上行', color: '#49a37b', format: rate },
  { key: 'diskReadBps', label: '磁盘读取', color: '#cd7546', format: rate },
  { key: 'diskWriteBps', label: '磁盘写入', color: '#c46282', format: rate },
]
const summary = [
  ...charts.slice(0, 3),
  { key: 'processes', label: '进程', format: value => valid(value) ? value : '—' },
  ...charts.slice(3, 5),
]
const stamp = computed(() => {
  const time = Date.parse(current.value?.updatedAt)
  return Number.isFinite(time) ? new Date(time).toLocaleString('zh-CN', { hour12: false }) : ''
})
</script>

<template>
  <div ref="monitor" class="monitor">
    <section class="panel browser" aria-label="容器监控列表">
      <header>
        <h2>容器列表 <small>{{ visible.length }} / {{ rows.length }}</small></h2>
        <button v-if="filters.size" type="button" class="text-link" @click="filters.clear()">清除筛选</button>
      </header>
      <div class="tags" role="group" aria-label="容器标签筛选">
        <button v-for="(label, runtime) in runtimeLabels" :key="runtime" type="button"
          :aria-pressed="filters.has('runtime:' + runtime)" @click="toggle('runtime', runtime)">{{ label }}</button>
        <button v-for="state in states" :key="state" type="button"
          :aria-pressed="filters.has('state:' + state)" @click="toggle('state', state)">
          {{ stateLabels[state] || state }}
        </button>
        <button v-for="group in groupList" :key="group.id" type="button" class="tag"
          :aria-pressed="filters.has('group:' + group.id)" @click="toggle('group', group.id)">
          <GroupTag :group="group" />
        </button>
      </div>
      <p v-if="groups.error" role="alert" class="px-4 pb-3 text-xs text-amber-800">
        分组读取失败，{{ groups.error }}
        <button type="button" class="text-link" @click="groups.load()">重试</button>
      </p>
      <div class="list">
        <button v-for="row in visible" :key="row.key" type="button" class="entry"
          :aria-pressed="row.key === selectedKey" @click="selectedKey = row.key">
          <span class="entry-title"><strong>{{ row.name }}</strong><span :class="row.state">{{ stateLabels[row.state] || row.state }}</span></span>
          <span class="entry-info">
            <span>{{ runtimeLabels[row.runtime] }}</span>
            <GroupTag v-for="group in row.groups" :key="group.id" :group="group" />
          </span>
          <span class="entry-info"><span>CPU {{ percent(row.cpuPercent) }}</span><span>内存 {{ bytes(row.memoryBytes) }}</span></span>
        </button>
        <p v-if="!visible.length" class="empty" role="status">
          {{ metrics.busy ? '正在读取容器…' : rows.length ? '没有同时匹配这些标签的容器' : '暂无容器监控数据' }}
        </p>
      </div>
    </section>
    <section class="panel trends" aria-label="容器指标">
      <header>
        <div v-if="current" class="min-w-0">
          <div class="flex flex-wrap items-center gap-x-3">
            <h2>{{ current.name }}</h2>
            <button v-if="current.runtime === 'lxc'" type="button" class="text-link" @click="go('containers', current.name)">
              管理容器 <ArrowUpRight :size="13" />
            </button>
          </div>
          <div class="entry-info mt-1">
            <span>{{ runtimeLabels[current.runtime] }} · {{ stateLabels[current.state] || current.state }}</span>
            <time v-if="stamp">{{ stamp }}</time>
          </div>
        </div>
        <h2 v-else>容器指标</h2>
        <div class="controls">
          <div v-if="current" class="ranges" role="group" aria-label="监控时间范围">
            <button v-for="option in ranges" :key="option.value" type="button" :aria-pressed="range === option.value"
              @click="range = option.value">{{ option.label }}</button>
          </div>
          <Button variant="outline" size="sm" type="button" :disabled="metrics.busy" @click="refresh">
            <Refresh :class="{ 'animate-spin': metrics.busy }" />刷新
          </Button>
        </div>
      </header>
      <p v-if="metrics.error" class="mx-4 mb-3 text-sm text-destructive" role="alert">
        监控刷新失败，{{ metrics.error }}
      </p>
      <template v-if="current">
        <dl class="summary">
          <div v-for="item in summary" :key="item.key">
            <dt>{{ item.label }}</dt><dd>{{ item.format(current[item.key]) }}</dd>
          </div>
        </dl>
        <div v-if="points.length" :key="current.key + range" class="charts">
          <p class="count">{{ points.length }} 个采样点</p>
          <MetricChart v-for="metric in charts" :key="metric.key" :metric="metric" :points="points" />
        </div>
        <p v-else-if="!metrics.error" role="status" class="empty">{{ metrics.busy ? '正在读取采样…' : '该时段暂无采样' }}</p>
      </template>
      <p v-else-if="!metrics.error" role="status" class="empty">
        {{ metrics.busy ? '正在读取监控数据…' : selectedKey ? name + ' 暂无监控数据' : '请选择容器' }}
      </p>
    </section>
  </div>
</template>

<style scoped>
.monitor {
  display: grid;
  grid-template-columns: clamp(242px, 25%, 320px) minmax(0, 1fr);
  gap: 16px;
  align-items: start;
  overflow-wrap: anywhere;
}
.browser { display: flex; flex-direction: column; position: sticky; top: 12px; max-height: calc(100dvh - 60px); }
header, .tags, .entry-title, .entry-info, .ranges, .controls { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
header { padding: 16px; justify-content: space-between; }
h2 small { margin-left: 4px; font-size: 12px; font-weight: 450; color: var(--muted); }
.text-link { color: var(--accent); font-size: 12px; }
.tags { padding: 3px 16px 13px; max-height: 154px; overflow: auto; gap: 6px; }
.tags button { display: flex; border-radius: 6px; max-width: 100%; }
.tags button:not(.tag) { font-size: 12px; background: var(--soft); padding: 4px 9px; color: var(--muted); }
.tags button[aria-pressed=true]:not(.tag) { background: var(--mint); color: var(--accent); font-weight: 560; }
.list { overflow: auto; border-top: 1px solid var(--line); border-radius: 0 0 var(--surface-radius) var(--surface-radius); }
.entry { display: grid; text-align: left; gap: 5px; padding: 12px 16px; width: 100%; font-size: 13px; }
.entry + .entry { border-top: 1px solid var(--line); }
.entry:hover { background: var(--soft); }
.entry[aria-pressed=true] { box-shadow: inset 3px 0 var(--accent); background: #f1f8f9; }
.entry:focus-visible { outline-offset: -2px; }
.entry-title { justify-content: space-between; }
.entry-title strong { font-size: 14px; }
.entry-title > span, .entry-info, .count, dt { font-size: 12px; color: var(--muted); }
.entry-title .running { color: var(--accent); }
.entry-info { gap: 4px 10px; }
.trends { container: trends / inline-size; }
.ranges { background: var(--soft); padding: 3px; border-radius: 9px; gap: 1px; }
.ranges button { font-size: 12px; border-radius: 6px; padding: 4px 9px; color: var(--muted); }
.ranges button[aria-pressed=true] { background: white; box-shadow: var(--shadow); color: var(--text); font-weight: 550; }
.summary { padding: 14px 16px; border-top: 1px solid var(--line); display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 12px 6px; }
dd { margin-top: 4px; font-weight: 560; }
.charts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
.count { padding: 0 16px 12px; grid-column: 1 / -1; }
.empty { padding: 42px 14px; text-align: center; color: var(--muted); font-size: 13px; }
@container containers (max-width: 760px) {
  .monitor { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .browser { position: static; max-height: none; }
  .list { max-height: 30dvh; }
  .entry { grid-template-columns: minmax(0, 1fr) auto; gap: 4px 8px; }
  .entry-title { grid-column: 1 / -1; }
}
@container trends (min-width: 680px) {
  .charts > section:nth-of-type(even) { border-left: 1px solid var(--line); }
}
@container trends (max-width: 679px) {
  .charts { grid-template-columns: minmax(0, 1fr); }
  .summary { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@container trends (max-width: 410px) {
  .summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .controls { width: 100%; justify-content: space-between; }
  .controls > button { padding-inline: 7px; }
  .ranges { flex: 1; }
  .ranges button { flex: 1; padding-inline: 3px; white-space: nowrap; }
}
</style>
