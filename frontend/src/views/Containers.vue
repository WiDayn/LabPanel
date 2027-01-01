<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  ArrowLeft, ArrowUpRight, Box, ChevronRight, Copy, Cpu, HardDrive,
  LockKeyhole, MemoryStick, Microchip, Play, Power, Search, X,
} from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import Tip from '@/components/Tip.vue'
import { api } from '@/lib/api'
import {
  containers, go, gpuProcesses, gpus, jobs, loading, refresh, refreshError, running as activeJobs,
  statusLabel, target, toast,
} from '@/lib/lab'
import { copyText } from '@/lib/copy'

const query = ref('')
const status = ref('all')
const searchInput = ref(null)
const inventory = ref(null)
const detailTitle = ref(null)
let lastRow = null

const metrics = [
  { key: 'cpu', label: 'CPU', icon: Cpu },
  { key: 'memory', label: '内存', icon: MemoryStick, limit: 'total' },
  { key: 'disk', label: '磁盘', icon: HardDrive, limit: 'capacity' },
]
const percent = new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 1 })
const amount = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2 })
const stateLabels = { running: '运行中', stopped: '已停止', unknown: '未知' }

const matches = computed(() => {
  const term = query.value.trim().toLowerCase()
  return containers.value.filter(item =>
    [item.name, item.ip, item.image].some(field => field?.toLowerCase().includes(term)),
  )
})

const filters = computed(() => {
  return [
    { value: 'all', label: '全部', count: matches.value.length },
    ...Object.entries(stateLabels).map(([value, label]) => ({
      value, label, count: matches.value.filter(item => item.status === value).length,
    })).filter(item => item.value !== 'unknown' || item.count || status.value === item.value),
  ]
})

const visible = computed(() => matches.value.filter(item =>
  status.value === 'all' || item.status === status.value,
))
const inventoryFailed = computed(() => refreshError.value.split('、').includes('容器'))
const missingTarget = computed(() => target.value && !containers.value.some(item => item.name === target.value))
const selected = computed(() => missingTarget.value ? null
  : visible.value.find(item => item.name === target.value) || visible.value[0])
const running = computed(() => selected.value?.status === 'running')

const active = computed(() => activeJobs.value.filter(job => job.container === selected.value?.name))
const related = computed(() => jobs.value
  .filter(job => job.container === selected.value?.name)
  .sort((a, b) => Number(active.value.includes(b)) - Number(active.value.includes(a)) || b.startedAt - a.startedAt),
)
const stopReason = computed(() => {
  if (loading.value) return '正在核对容器状态'
  if (inventoryFailed.value) return '未能更新容器状态，暂时无法操作'
  if (!selected.value?.name || !['running', 'stopped'].includes(selected.value.status)) return '容器状态未知，暂时无法操作'
  if (running.value && refreshError.value.includes('实验')) return '未能核对运行中的实验，暂时无法停止容器'
  if (running.value && active.value.length) return `还有 ${active.value.length} 个实验运行中或上报中断，无法停止容器`
  return ''
})
const liveProcesses = computed(() => gpuProcesses.value.filter(p => p.container === selected.value?.name))
const gpuUsage = computed(() => {
  const memory = new Map()
  for (const process of liveProcesses.value) {
    if (process.gpu == null) continue
    const used = memory.get(process.gpu)
    memory.set(process.gpu, used === null || !Number.isFinite(process.memory)
      ? null : (used ?? 0) + process.memory)
  }
  return gpus.value
    .filter(gpu => memory.has(gpu.index))
    .map(gpu => ({ index: gpu.index, name: gpu.name, used: memory.get(gpu.index) }))
})

function formatSize(value) {
  if (!Number.isFinite(value)) return '—'
  if (value > 0 && value < 1) return `${amount.format(value * 1024)} MiB`
  return `${amount.format(value)} GiB`
}

function readings(item) {
  return metrics.map(metric => {
    const used = item[metric.key]
    const limit = metric.limit ? item[metric.limit] : 100
    const hasLimit = Number.isFinite(limit) && limit > 0
    const ratio = hasLimit && Number.isFinite(used) ? used / limit : null
    return {
      ...metric,
      ratio: ratio == null ? null : Math.max(0, Math.min(ratio, 1)),
      value: ratio == null ? formatSize(used) : percent.format(ratio),
      capacity: metric.limit && hasLimit ? `${formatSize(used)} / ${formatSize(limit)}` : '',
    }
  })
}

function clearSearch() {
  query.value = ''
  searchInput.value?.focus()
}

function resetFilters() {
  status.value = 'all'
  query.value = ''
}

function selectContainer(name, event) {
  lastRow = event.currentTarget
  go('containers', name)
}

watch(target, async name => {
  if (name && !visible.value.some(item => item.name === name)) resetFilters()
  await nextTick()
  if (!name) lastRow?.focus()
  else if (!inventory.value?.offsetWidth) detailTitle.value?.focus()
})

const pending = ref(null)
const busy = ref(false)
onBeforeUnmount(() => { pending.value = null })
const blocked = computed(() => {
  if (!pending.value) return ''
  if (selected.value?.name !== pending.value.name || selected.value.status !== pending.value.status) {
    return '容器或状态已变化，请取消后重新选择'
  }
  return stopReason.value
})

function requestChange() {
  if (busy.value || pending.value || stopReason.value) return
  const { name, status } = selected.value
  pending.value = { name, status, label: running.value ? '停止' : '启动' }
}

function cancelChange() {
  if (!busy.value) pending.value = null
}

async function confirmChange() {
  if (!pending.value || busy.value || blocked.value) return
  // Keep the exact operation shown in the dialog even if polling replaces the inventory.
  const { name, status: previous, label } = pending.value
  busy.value = true
  try {
    await api(previous === 'running' ? '/lxc/stop' : '/lxc/start', { method: 'POST', body: { name } })
    try {
      await refresh()
    } catch {
      toast(`${name} 已${label}，刷新容器列表失败`, true)
      return
    }
    if (inventoryFailed.value) {
      toast(`${name} 已${label}，刷新容器列表失败`, true)
      return
    }
    if (pending.value) {
      status.value = 'all'
      if (!matches.value.some(item => item.name === name)) query.value = ''
      if (selected.value?.name !== name) go('containers', name)
    }
    toast(`${name} 已${label}`)
  } catch (error) {
    toast(error.message || `${label}容器失败`, true)
  } finally {
    busy.value = false
    pending.value = null
  }
}

</script>

<template>
  <div class="container-view" :class="{ 'has-target': selected && selected.name === target }">
    <header class="page-head">
      <h1>LXC 容器</h1>
      <div class="tools">
        <div class="search">
          <Search :size="16" aria-hidden="true" />
          <input
            ref="searchInput"
            v-model="query"
            type="search"
            placeholder="搜索名称、IP 或镜像"
            aria-label="搜索容器名称、IP 或镜像"
          />
          <Button v-if="query" type="button" variant="ghost" size="icon" aria-label="清空搜索" @click="clearSearch">
            <X aria-hidden="true" />
          </Button>
        </div>
        <div class="filters" role="group" aria-label="容器状态">
          <button
            v-for="filter in filters"
            :key="filter.value"
            type="button"
            :aria-pressed="status === filter.value"
            @click="status = filter.value"
          >
            {{ filter.label }} <span>{{ filter.count }}</span>
          </button>
        </div>
      </div>
      <Button type="button" class="back" size="sm" variant="outline" @click="go('containers')">
        <ArrowLeft aria-hidden="true" />返回列表
      </Button>
    </header>

    <div v-if="selected" class="workspace">
      <section ref="inventory" class="panel inventory" aria-label="容器列表">
        <div class="columns list-head" aria-hidden="true">
          <span>容器名称</span>
          <span>状态</span>
          <span class="measurements">
            <span v-for="metric in metrics" :key="metric.key">{{ metric.label }}</span>
          </span>
        </div>
        <button
          v-for="item in visible"
          :key="item.name"
          type="button"
          class="columns container-row"
          :aria-current="item === selected ? 'true' : undefined"
          aria-controls="container-details"
          @click="selectContainer(item.name, $event)"
        >
          <span class="identity">
            <span class="box-icon"><Box :size="18" aria-hidden="true" /></span>
            <span class="identity-text">
              <strong class="truncate">{{ item.name }}</strong>
              <span class="truncate muted">{{ item.ip || '—' }}</span>
            </span>
          </span>
          <span class="state" :class="item.status">
            {{ stateLabels[item.status] }}
          </span>
          <span class="measurements">
            <Tip v-for="metric in readings(item)" :key="metric.key" :text="metric.capacity">
              <span :class="metric.key">
                <span class="reading"><span class="metric-name">{{ metric.label }}</span>{{ metric.value }}</span>
                <span v-if="metric.ratio != null" class="meter"><span :style="{ '--ratio': metric.ratio }"></span></span>
              </span>
            </Tip>
          </span>
          <ChevronRight class="chevron" :size="15" aria-hidden="true" />
        </button>
      </section>

      <section id="container-details" :key="selected.name" class="panel detail" aria-labelledby="container-name">
        <div class="detail-section">
          <div class="detail-head">
            <span class="box-icon"><Box :size="22" aria-hidden="true" /></span>
            <div class="identity-text">
              <h2 id="container-name" ref="detailTitle" tabindex="-1">{{ selected.name }}</h2>
              <span class="state" :class="selected.status">{{ stateLabels[selected.status] }}</span>
            </div>
            <Button type="button" size="sm" :variant="running || stopReason ? 'outline' : 'default'"
              :disabled="!!stopReason || busy" :aria-describedby="stopReason ? 'action-reason' : undefined"
              aria-haspopup="dialog" @click="requestChange">
              <LockKeyhole v-if="stopReason" aria-hidden="true" />
              <Power v-else-if="running" aria-hidden="true" />
              <Play v-else aria-hidden="true" />
              {{ running ? '停止' : selected.status === 'stopped' ? '启动' : '不可操作' }}
            </Button>
          </div>
          <p v-if="stopReason" id="action-reason" class="muted">{{ stopReason }}</p>
          <dl class="metadata">
            <dt>IP 地址</dt>
            <dd class="ip">
              <span>{{ selected.ip || '—' }}</span>
              <Tip v-if="selected.ip" text="复制 IP 地址">
                <Button type="button" variant="ghost" size="icon" aria-label="复制 IP 地址" @click="copyText(selected.ip, 'IP 地址')">
                  <Copy aria-hidden="true" />
                </Button>
              </Tip>
            </dd>
            <template v-if="selected.image"><dt>系统镜像</dt><dd>{{ selected.image }}</dd></template>
            <template v-if="selected.arch"><dt>架构</dt><dd>{{ selected.arch }}</dd></template>
            <template v-if="selected.storagePool"><dt>存储池</dt><dd>{{ selected.storagePool }}</dd></template>
          </dl>
        </div>

        <div class="detail-section resources">
          <div class="section-head">
            <h3>资源使用</h3>
            <Button type="button" size="sm" variant="ghost" @click="go('gpu', String(gpuUsage[0]?.index ?? ''))">
              显卡监控 <ArrowUpRight aria-hidden="true" />
            </Button>
          </div>
          <div v-for="metric in readings(selected)" :key="metric.key" :class="metric.key">
            <div class="resource-line">
              <component :is="metric.icon" :size="15" aria-hidden="true" />
              {{ metric.label }}
              <span class="capacity">{{ metric.capacity }}</span>
              <strong>{{ metric.value }}</strong>
            </div>
            <span v-if="metric.ratio != null" class="meter"><span :style="{ '--ratio': metric.ratio }"></span></span>
          </div>
          <div v-if="gpuUsage.length" class="gpu-list">
            <button
              v-for="gpu in gpuUsage"
              :key="gpu.index"
              class="link-row"
              type="button"
              @click="go('gpu', String(gpu.index))"
            >
              <Microchip :size="16" aria-hidden="true" />
              GPU {{ gpu.index }}
              <span class="truncate muted">{{ gpu.name }}</span>
              <span class="gpu-memory"><span class="sr-only">显存</span>{{ formatSize(gpu.used) }}</span>
              <ArrowUpRight :size="15" aria-hidden="true" />
            </button>
          </div>
        </div>

        <div class="detail-section experiments">
          <h3>关联实验 <span class="muted">{{ related.length }}</span></h3>
          <button
            v-for="job in related"
            :key="job.id"
            type="button"
            class="link-row"
            @click="go('experiments', job.id)"
          >
            <span class="identity-text">
              <Tip :text="job.name"><strong class="truncate">{{ job.name }}</strong></Tip>
              <span class="truncate muted">
                {{ job.stage }}<template v-if="job.total">{{ job.stage ? ' · ' : '' }}{{ job.step }} / {{ job.total }}</template>
              </span>
            </span>
            <span class="state" :class="job.status">{{ statusLabel[job.status] || job.status }}</span>
            <ChevronRight :size="15" aria-hidden="true" />
          </button>
          <p v-if="!related.length" class="muted">暂无关联实验</p>
        </div>
      </section>
    </div>

    <div v-else class="panel empty">
      <Box :size="25" aria-hidden="true" />
      <p v-if="loading" role="status">正在读取容器列表…</p>
      <p v-else-if="inventoryFailed" role="status">容器列表读取失败</p>
      <p v-else-if="missingTarget" role="status">未找到该容器</p>
      <p v-else role="status">{{ containers.length ? '没有符合条件的容器' : '暂无容器' }}</p>
      <Button v-if="!loading && inventoryFailed" type="button" size="sm" variant="outline" @click="refresh()">
        重新读取
      </Button>
      <Button v-else-if="!loading && (containers.length || missingTarget)" type="button" size="sm" variant="outline"
        @click="missingTarget ? go('containers') : resetFilters()">
        {{ missingTarget ? '返回列表' : '清除筛选' }}
      </Button>
    </div>

    <Dialog :open="!!pending" @update:open="open => { if (!open) cancelChange() }">
      <DialogContent v-if="pending" :show-close-button="false" class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>确认{{ pending.label }}容器？</DialogTitle>
          <DialogDescription class="leading-relaxed [overflow-wrap:anywhere]">
            即将{{ pending.label }}容器 <strong class="text-foreground">{{ pending.name }}</strong>。
            <template v-if="pending.status === 'running'">
              停止后，容器内的进程将结束，未保存的工作可能丢失。
              <span v-if="!busy && !blocked && liveProcesses.length" class="mt-2 block text-destructive">
                当前检测到 {{ liveProcesses.length }} 条 GPU 进程记录。
              </span>
            </template>
          </DialogDescription>
        </DialogHeader>
        <p v-if="!busy && blocked" class="text-sm text-destructive" role="alert">{{ blocked }}</p>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="busy" @click="cancelChange">取消</Button>
          <Button type="button" :variant="pending.status === 'running' ? 'destructive' : 'default'"
            :disabled="busy || !!blocked" @click="confirmChange">
            {{ busy ? `正在${pending.label}…` : `确认${pending.label}` }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.container-view {
  container: containers / inline-size;
  color: var(--text);
}

.tools, .search, .filters, .identity, .state, .detail-head, .section-head,
.ip, .resource-line, .link-row {
  display: flex;
  align-items: center;
}

.tools { gap: 12px; }
.page-head .back { display: none; }

.search {
  width: 236px;
  height: 36px;
  gap: 8px;
  padding-left: 11px;
  color: var(--muted);
  border: 1px solid var(--line);
  background: white;
  border-radius: 9px;
  box-shadow: 0 1px 2px #191b2006;
  transition: border-color 180ms, box-shadow 180ms;
}

.search:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px #087f9614;
}

.search input {
  min-width: 0;
  flex: 1;
  height: 100%;
  padding: 0;
  border: 0;
  outline: none;
  font: inherit;
  font-size: 13px;
  color: var(--text);
  background: transparent;
}

.search input::placeholder { color: var(--muted); }

.filters {
  padding: 3px;
  gap: 2px;
  border-radius: 10px;
  background: #ecedf0;
}

.filters button, .container-row, .link-row {
  font: inherit;
  color: inherit;
  text-align: left;
  border: 0;
  cursor: pointer;
  background: transparent;
  transition: background-color 180ms, color 180ms, box-shadow 180ms;
}

.filters button {
  height: 30px;
  padding: 0 11px;
  border-radius: 7px;
  font-size: 13px;
  color: var(--muted);
  white-space: nowrap;
  text-align: center;
}

.filters button span {
  margin-left: 3px;
  font-size: 12px;
  color: var(--muted);
}

.filters button:hover { color: var(--text); }
.filters button[aria-pressed="true"] {
  background: white;
  color: var(--text);
  font-weight: 550;
  box-shadow: 0 1px 3px #191b2014, 0 0 0 1px #191b2005;
}

.filters button:focus-visible, .container-row:focus-visible, .link-row:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}

.workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(320px, 37%, 424px);
  align-items: start;
  gap: 16px;
}

.inventory {
  container: inventory / inline-size;
  overflow: hidden;
}

.columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 72px minmax(0, 1.2fr) 15px;
  align-items: center;
  gap: clamp(12px, 2.6cqi, 24px);
  padding-inline: clamp(14px, 3cqi, 22px);
}

.list-head {
  min-height: 42px;
  background: #fafafb;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}

.container-row {
  width: 100%;
  min-height: 70px;
  padding-block: 12px;
  border-top: 1px solid var(--line);
}

.identity, .detail-head { gap: 11px; }
.identity, .identity-text, .detail { min-width: 0; }
.identity-text {
  display: grid;
  gap: 3px;
  flex: 1;
  line-height: 1.45;
}

.identity-text strong { font-weight: 550; }
.identity-text .muted { font-size: 12px; }

.box-icon {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  background: var(--soft);
  color: #616771;
  transition: background-color 180ms, color 180ms;
}

.state {
  gap: 7px;
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
}

.state::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 100%;
  background: #adb1ba;
}

.state.running { color: var(--accent); }
.state.running::before { background: var(--accent); }
.state.stale::before, .state.unknown::before { background: #cb8315; }
.state.failed::before { background: var(--danger, #b3343f); }

.measurements {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: clamp(8px, 2cqi, 24px);
  align-items: center;
}

.reading {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 5px;
  overflow-wrap: anywhere;
  justify-content: space-between;
  align-items: baseline;
  font-size: 13px;
  line-height: 1.3;
  font-weight: 500;
}

.metric-name { color: var(--muted); font-weight: 400; }
.cpu { --fill: #3b9aab; }
.memory { --fill: #ada0d7; }
.disk { --fill: #e7aa7f; }

.meter {
  display: block;
  height: 4px;
  margin-top: 7px;
  border-radius: 4px;
  overflow: hidden;
  background: #ebedf0;
}

.meter > span {
  display: block;
  height: 100%;
  background: var(--fill);
  transform-origin: left;
  transform: scaleX(var(--ratio));
  transition: transform 180ms ease-out;
}

.chevron { color: #9da2ab; }
.container-row:hover, .link-row:hover { background: var(--soft); }
.detail-head .box-icon {
  color: var(--accent);
  background: #e2f1f3;
}

@container containers (min-width: 740px) {
  .container-row[aria-current] {
    box-shadow: inset 3px 0 var(--accent);
    background: #f1f8f9;
  }
  .container-row[aria-current] .chevron { color: var(--accent); }
  .container-row[aria-current] .box-icon { color: var(--accent); background: #e2f1f3; }
}

.detail {
  position: sticky;
  top: 0;
  animation: detail-in 180ms ease-out;
}

@keyframes detail-in {
  from { opacity: .55; transform: translateY(4px); }
}

.detail-section { padding: 19px 20px; }
.detail-section + .detail-section { border-top: 1px solid var(--line); }
.detail-head .box-icon { width: 41px; height: 41px; border-radius: 12px; }
#action-reason { margin-top: 12px; font-size: 12px; }
.detail h2, .detail h3, .detail dl, .detail dd, .detail p, .empty p { margin: 0; }
.detail h2 {
  font-size: 17px;
  font-weight: 600;
  line-height: 1.35;
  letter-spacing: -.02em;
  overflow-wrap: anywhere;
}

.detail h3 {
  font-size: 14px;
  font-weight: 600;
  line-height: 22px;
}

.detail .metadata {
  margin-top: 16px;
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-items: center;
  gap: 7px 16px;
  font-size: 13px;
  line-height: 22px;
}

.metadata dt, .resource-line svg, .link-row svg { color: var(--muted); }
.metadata dd { text-align: right; overflow-wrap: anywhere; }
.ip { gap: 3px; justify-content: flex-end; }
.ip button { color: var(--muted); margin: -4px -8px -4px 0; }
.section-head { justify-content: space-between; }
.section-head button { margin: -5px -9px -5px 0; color: var(--muted); }
.section-head button:hover, .ip button:hover { color: var(--text); }

.resources { display: grid; grid-template-columns:minmax(0,1fr); gap: 16px; }
.resource-line {
  gap: 7px;
  font-size: 13px;
  line-height: 18px;
}

.capacity {
  margin-left: auto;
  color: var(--muted);
  font-size: 12px;
  text-align: right;
}

.resource-line strong {
  min-width: 48px;
  font-weight: 550;
  text-align: right;
}

.resources .meter {
  height: 6px;
  border-radius: 6px;
}

.resources .meter > span { animation: meter-in 180ms ease-out; }
@keyframes meter-in {
  from { transform: scaleX(0); }
}

.link-row {
  gap: 8px;
  padding: 8px;
  width: calc(100% + 16px);
  margin-inline: -8px;
  border-radius: 9px;
  font-size: 13px;
}

.link-row:hover svg:last-child { color: var(--accent); }
.gpu-list { margin-bottom: -5px; }
.gpu-list .link-row { white-space: nowrap; }
.gpu-list .muted { font-size: 12px; min-width: 0; }
.gpu-memory { margin-left: auto; }
.experiments h3 { margin-bottom: 9px; }
.experiments h3 span { margin-left: 4px; font-size: 12px; font-weight: 500; }
.experiments p { font-size: 13px; }
.experiments .link-row:last-child { margin-bottom: -7px; }

.empty {
  min-height: 236px;
  display: grid;
  place-items: center;
  align-content: center;
  gap: 12px;
  color: var(--muted);
}

@container inventory (min-width: 536px) {
  .metric-name {
    position: absolute;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
    overflow: hidden;
  }
}

@container inventory (max-width: 535px) {
  .list-head { display: none; }
  .container-row {
    grid-template-columns: minmax(0, 1fr) auto 15px;
    gap: 13px 8px;
    padding-block: 15px;
  }
  .list-head + .container-row { border-top: 0; }
  .measurements { grid-column: 1 / -1; grid-row: 2; }
  .reading { font-size: 12px; }
}

@container containers (max-width: 739px) {
  .tools { width: 100%; }
  .search { flex: 1; min-width: 0; }
  .search input { font-size: 16px; }
  .search input::placeholder { font-size: 13px; }
  .workspace { grid-template-columns: minmax(0, 1fr); }
  .detail { position: static; display: none; }
  .has-target .detail { display: block; }
  .has-target .tools, .has-target .inventory { display: none; }
  .has-target .page-head .back { display: inline-flex; }
}

@container containers (max-width: 505px) {
  .tools { flex-direction: column; gap: 10px; }
  .search { width: 100%; flex: none; }
  .filters { width: 100%; }
  .filters button { flex: 1; padding-inline: 4px; }
  .filters:has(button:nth-child(4)) button { font-size: 12px; padding-inline: 2px; }
  .detail-section { padding: 16px; }
}

@container inventory (max-width: 399px) {
  .reading { flex-direction: column; }
  .measurements { align-items: start; }
}

@container containers (max-width: 330px) {
  .detail-head .box-icon { display: none; }
  .detail-head { gap: 6px; }
  .detail h2 { font-size: 16px; }
  .resource-line { gap: 4px; }
  .resource-line strong { min-width: 40px; }
  .capacity { font-size: 11px; }
}
</style>
