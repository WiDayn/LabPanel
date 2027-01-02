<script setup>
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  Activity, ArrowDown, ArrowLeft, ArrowUp, ArrowUpRight, Box, ChevronRight, Copy, Cpu, Gpu, HardDrive,
  Lock, MemoryStick, Play, Power, Refresh, Search, Settings, Sliders, Terminal, X,
} from '@/icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import ContainerActions from '@/components/lxc/ContainerActions.vue'
import GroupTag from '@/components/lxc/GroupTag.vue'
import HostInfo from '@/components/lxc/HostInfo.vue'
import { useResource } from '@/components/lxc/useResource'
import {
  containers, go, gpuProcesses, gpuStatus, gpus, jobs, loading, lxc, refresh, refreshError, routeQuery,
  running as activeJobs, statusLabel, target, toast,
} from '@/lib/lab'
import { copyText } from '@/lib/copy'

const ContainerDialog = defineAsyncComponent(() => import('@/components/lxc/ContainerDialog.vue'))
const ContainerMonitor = defineAsyncComponent(() => import('@/components/lxc/ContainerMonitor.vue'))
const monitoring = computed(() => routeQuery.value.get('monitor') === '1')
const check = useResource('/check')
const groups = useResource('/lxc/groups')
const refreshing = ref(false)
const pending = ref(null)
const warnings = ref([])
const groupOpen = ref(false)
const groupIds = ref([])
const sort = ref('default')
const descending = ref(false)
const sortOptions = [
  { value: 'default', label: '默认排序' }, { value: 'name', label: '名称' }, { value: 'group', label: '分组' },
  { value: 'state', label: '状态' }, { value: 'ipv4', label: 'IPv4' }, { value: 'ipv6', label: 'IPv6' },
  { value: 'cpu', label: 'CPU' }, { value: 'memory', label: '内存' }, { value: 'disk', label: '磁盘' },
]
const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })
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

const allGroups = computed(() => groups.data?.groups || [])
watch(allGroups, list => {
  const retained = groupIds.value.filter(id => id === '*' || list.some(group => group.id === id))
  if (retained.length !== groupIds.value.length) groupIds.value = retained
})
const matches = computed(() => {
  const term = query.value.trim().toLowerCase()
  return containers.value.filter(item => {
    const assigned = item.groups || []
    if (groupIds.value.includes('*') && assigned.length) return false
    if (!groupIds.value.every(id => id === '*' || assigned.some(group => group.id === id))) return false
    return !term || [item.name, item.ip, item.ipv6, item.image, item.storagePool, ...assigned.map(group => group.name)]
      .some(field => field?.toLowerCase().includes(term))
  })
})

const filters = computed(() => {
  return [
    { value: 'all', label: '全部', count: matches.value.length },
    ...Object.entries(stateLabels).map(([value, label]) => ({
      value, label, count: matches.value.filter(item => item.status === value).length,
    })).filter(item => item.value !== 'unknown' || item.count || status.value === item.value),
  ]
})

function orderBy(key) {
  descending.value = sort.value === key && !descending.value
  sort.value = key
}

const visible = computed(() => {
  const rows = matches.value.filter(item => status.value === 'all' || item.status === status.value)
  if (sort.value === 'default') return rows
  const field = item => sort.value === 'group' ? item.groups?.[0]?.name : item[sort.value]
  const missing = value => value == null || value === '' || (typeof value === 'number' && !Number.isFinite(value))
  return rows.sort((a, b) => {
    const left = field(a)
    const right = field(b)
    if (missing(left) || missing(right)) return Number(missing(left)) - Number(missing(right))
    const delta = typeof left === 'number' ? left - right : collator.compare(left, right)
    return descending.value ? -delta : delta
  })
})
const inventoryFailed = computed(() => refreshError.value.split('、').includes('容器'))
const missingTarget = computed(() => target.value && !containers.value.some(item => item.name === target.value))
const selected = computed(() => missingTarget.value ? null
  : visible.value.find(item => item.name === target.value) || visible.value[0])
const running = computed(() => selected.value?.status === 'running')
const ssh = computed(() => {
  const address = selected.value?.ip || selected.value?.ipv6
  return running.value && address && address !== '::1' ? 'ssh root@' + address : ''
})

const active = computed(() => activeJobs.value.filter(job => job.container === selected.value?.name))
const related = computed(() => jobs.value
  .filter(job => job.container === selected.value?.name)
  .sort((a, b) => Number(active.value.includes(b)) - Number(active.value.includes(a)) || b.startedAt - a.startedAt),
)
const inventoryReason = computed(() => {
  if (loading.value || refreshing.value || check.busy) return '正在核对容器状态'
  if (check.data?.lxc?.ready === false) return 'LXC 环境尚未就绪'
  if (inventoryFailed.value || !Array.isArray(lxc.value.containers)) return '未能更新容器状态，暂时无法操作'
  return ''
})

function reasonFor(item, kind) {
  if (inventoryReason.value) return inventoryReason.value
  if (!item?.name || !['running', 'stopped'].includes(item.status)) return '容器状态未知，暂时无法操作'
  if (['start', 'groups', 'config', 'password'].includes(kind)) return ''
  if (refreshError.value.split('、').includes('实验')) return '未能核对运行中的实验，暂时无法中断或删除容器'
  const count = activeJobs.value.filter(job => job.container === item.name).length
  return count ? '还有 ' + count + ' 个实验运行中或上报中断，无法中断或删除容器' : ''
}
const powerKind = computed(() => running.value ? 'stop' : 'start')
const stopReason = computed(() => reasonFor(selected.value, powerKind.value))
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
  searchInput.value?.$el.focus()
}

function toggleGroup(id) {
  if (groupIds.value.includes(id)) groupIds.value = groupIds.value.filter(value => value !== id)
  else if (id === '*') groupIds.value = ['*']
  else groupIds.value = [...groupIds.value.filter(value => value !== '*'), id]
}

function resetFilters() {
  status.value = 'all'
  query.value = ''
  groupIds.value = []
}

function selectContainer(name, event) {
  lastRow = event.currentTarget
  go('containers', name)
}

watch([query, status, groupIds], () => {
  if (target.value && !monitoring.value && !visible.value.some(item => item.name === target.value)) go('containers')
})

watch([target, monitoring], async ([name, monitor]) => {
  if (monitor) return
  if (name && !visible.value.some(item => item.name === name)) resetFilters()
  await nextTick()
  if (!name) lastRow?.focus()
  else if (!inventory.value?.offsetWidth) {
    detailTitle.value?.closest('main')?.scrollTo(0, 0)
    detailTitle.value?.focus({ preventScroll: true })
  } else inventory.value.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' })
})

let disposed = false
onBeforeUnmount(() => { disposed = true })
async function reload() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await Promise.all([refresh(), groups.load()])
    return !inventoryFailed.value
  } catch {
    return false
  } finally {
    refreshing.value = false
  }
}

async function recheck() {
  await check.load()
  if (check.data?.lxc?.ready && !disposed) await reload()
}

watch(monitoring, monitor => {
  if (!monitor) check.load()
  groups.load()
}, { immediate: true })

function request(kind, item) {
  if (pending.value || (item && reasonFor(item, kind))) return
  if ((kind === 'groups' || kind === 'create') && !groups.busy) groups.load()
  pending.value = {
    kind, name: item?.name, status: item?.status, groups: item?.groups || [],
    restore: routeQuery.value.get('restore'), fromSelection: item === selected.value,
  }
}

watch(routeQuery, query => {
  pending.value = null
  if (query.has('restore') && !monitoring.value) request('create')
}, { immediate: true })

const blocked = computed(() => {
  const action = pending.value
  if (!action || action.kind === 'defaults') return ''
  if (action.kind === 'create') {
    if (check.busy) return '正在检查 LXC 环境'
    return check.data?.lxc?.ready === false ? 'LXC 环境尚未就绪' : ''
  }
  const item = containers.value.find(row => row.name === action.name)
  if (!item || item.status !== action.status || (action.fromSelection && selected.value?.name !== action.name)) {
    return '容器或状态已变化，请取消后重新选择'
  }
  return reasonFor(item, action.kind)
})
const processCount = computed(() => gpuProcesses.value.filter(process => process.container === pending.value?.name).length)

function closeDialog() {
  pending.value = null
  if (routeQuery.value.has('restore')) go('containers', target.value)
}

function addGroup(group) {
  groups.data = { ...groups.data, groups: [...allGroups.value.filter(item => item.id !== group.id), group] }
}

async function completed(result, name) {
  const { kind } = pending.value
  const route = routeQuery.value
  pending.value = null
  if (kind === 'create' && result?.restore) {
    toast(name + ' 的创建任务已提交')
    go('storage', 'backups')
    return
  }
  if (kind === 'defaults' || kind === 'password') {
    toast(result?.message || '已保存')
    return
  }
  const success = result?.message || '操作成功'
  if (kind === 'create') warnings.value = result?.warnings || []
  const updated = await reload()
  if (disposed) return
  if (!updated) {
    toast(success + '，刷新容器列表失败', true)
    return
  }
  if (routeQuery.value === route && !pending.value) {
    if (kind === 'delete' && target.value === name) go('containers')
    else if (name && containers.value.some(item => item.name === name)) {
      if (!visible.value.some(item => item.name === name)) resetFilters()
      go('containers', name)
    }
  }
  toast(success)
}
</script>

<template>
  <div class="container-view"
    :class="{ 'has-target': !monitoring && check.data?.lxc?.ready !== false && selected?.name === target }">
    <header class="page-head">
      <div class="title">
        <h1>LXC 容器</h1>
        <div class="filters modes" role="group" aria-label="容器视图">
          <button type="button" :aria-pressed="!monitoring" @click="monitoring && go('containers', target)">管理</button>
          <button type="button" :aria-pressed="monitoring" @click="!monitoring && go('containers', target + '?monitor=1')">监控</button>
        </div>
      </div>
      <div v-if="!monitoring" class="page-actions">
        <Button type="button" variant="outline" @click="request('defaults')"><Settings />默认设置</Button>
        <Button type="button" variant="outline" :disabled="refreshing || loading" @click="reload">
          <Refresh :class="{ 'animate-spin': refreshing }" />{{ refreshing ? '刷新中…' : '刷新' }}
        </Button>
        <Button type="button" :disabled="check.busy || check.data?.lxc?.ready === false" @click="request('create')">
          新增容器
        </Button>
      </div>
      <Button type="button" class="back" size="sm" variant="outline" @click="go('containers')">
        <ArrowLeft />返回列表
      </Button>
    </header>

    <ContainerMonitor v-if="monitoring" :key="target" :name="target" :groups="groups" />
    <template v-else>
      <div class="host-info"><HostInfo :check="check" @retry="recheck" /></div>
      <div v-if="warnings.length" role="status" class="mb-4 flex items-start justify-between gap-2 rounded-lg bg-amber-50 p-3 text-amber-900">
        <div><p v-for="message in warnings" :key="message">{{ message }}</p></div>
        <Button type="button" size="icon-xs" variant="ghost" aria-label="关闭提示" @click="warnings = []"><X /></Button>
      </div>
      <template v-if="check.data?.lxc?.ready !== false">
        <div class="tools">
          <div class="search">
            <Search :size="16" />
            <Input ref="searchInput" v-model="query" type="search" placeholder="搜索名称、IP 或分组"
              aria-label="搜索容器名称、IP 或分组" @keydown.esc="clearSearch" />
            <Button v-if="query" type="button" variant="ghost" size="icon-sm" aria-label="清空搜索" @click="clearSearch">
              <X />
            </Button>
          </div>
          <div class="filters states" role="group" aria-label="容器状态">
            <button v-for="filter in filters" :key="filter.value" type="button"
              :aria-pressed="status === filter.value" @click="status = filter.value">
              {{ filter.label }} <span>{{ filter.count }}</span>
            </button>
          </div>
          <div class="sort-tools">
            <Popover v-model:open="groupOpen">
              <PopoverTrigger as-child>
                <Button type="button" variant="outline" :class="{ filtered: groupIds.length }">
                  <Sliders />分组筛选 <span v-if="groupIds.length">{{ groupIds.length }}</span>
                </Button>
              </PopoverTrigger>
              <PopoverContent align="end" class="grid w-72 gap-3" :collision-padding="8">
                <div class="flex items-center justify-between gap-2">
                  <h3>分组筛选</h3>
                  <Button type="button" variant="ghost" size="sm" @click="groupIds = []">重置</Button>
                </div>
                <div v-if="groups.error" role="alert" class="flex items-center justify-between gap-2 text-destructive">
                  <span>{{ groups.error }}</span>
                  <Button type="button" size="sm" variant="outline" @click="groups.load()">重试</Button>
                </div>
                <div class="group-filters" role="group" aria-label="容器分组">
                  <button type="button" :aria-pressed="groupIds.includes('*')" @click="toggleGroup('*')">
                    <GroupTag :group="{ name: '未分组' }" />
                  </button>
                  <button v-for="group in allGroups" :key="group.id" type="button"
                    :aria-pressed="groupIds.includes(group.id)" @click="toggleGroup(group.id)">
                    <GroupTag :group="group" />
                  </button>
                </div>
                <Button type="button" size="sm" @click="groupOpen = false">查看 {{ visible.length }} 个容器</Button>
              </PopoverContent>
            </Popover>
            <Choice :model-value="sort" :options="sortOptions" label="排序字段" @update:model-value="orderBy" />
            <Tip v-if="sort !== 'default'" :text="descending ? '改为升序' : '改为降序'">
              <Button type="button" variant="outline" size="icon" :aria-label="descending ? '改为升序' : '改为降序'"
                @click="orderBy(sort)">
                <ArrowDown v-if="descending" /><ArrowUp v-else />
              </Button>
            </Tip>
          </div>
        </div>

        <div v-if="selected" class="workspace">
          <section ref="inventory" class="panel inventory" aria-label="容器列表">
            <div class="columns list-head">
              <button type="button" @click="orderBy('name')">容器名称</button>
              <button type="button" @click="orderBy('state')">状态</button>
              <div class="measurements">
                <button v-for="metric in metrics" :key="metric.key" type="button" @click="orderBy(metric.key)">
                  {{ metric.label }}
                </button>
              </div>
            </div>
            <div v-for="item in visible" :key="item.name" class="row">
              <button type="button" class="columns container-row" :aria-current="item === selected ? 'true' : undefined"
                aria-controls="container-details" @click="selectContainer(item.name, $event)">
                <span class="identity">
                  <span class="box-icon"><Box :size="18" /></span>
                  <span class="identity-text">
                    <Tip :text="item.name"><strong class="truncate">{{ item.name }}</strong></Tip>
                    <Tip :text="[item.ip, item.ipv6].filter(Boolean).join(' · ')">
                      <span class="truncate muted">{{ [item.ip, item.ipv6].filter(Boolean).join(' · ') || '—' }}</span>
                    </Tip>
                    <span v-if="item.storagePool || item.groups?.length" class="group-summary">
                      <span v-if="item.storagePool" class="truncate muted">{{ item.storagePool }}</span>
                      <GroupTag v-for="group in item.groups?.slice(0, 2)" :key="group.id" :group="group" />
                      <Tip v-if="item.groups?.length > 2" :text="item.groups.map(group => group.name).join('、')">
                        <span class="muted">+{{ item.groups.length - 2 }}</span>
                      </Tip>
                    </span>
                  </span>
                </span>
                <span class="state" :class="item.status">{{ stateLabels[item.status] }}</span>
                <span class="measurements">
                  <Tip v-for="metric in readings(item)" :key="metric.key" :text="metric.capacity">
                    <span :class="metric.key">
                      <span class="reading"><span class="metric-name">{{ metric.label }}</span>{{ metric.value }}</span>
                      <span v-if="metric.ratio != null" class="meter"><span :style="{ '--ratio': metric.ratio }"></span></span>
                    </span>
                  </Tip>
                </span>
              </button>
              <ContainerActions compact :item="item" :disabled="!!inventoryReason || item.status === 'unknown'"
                :reason="reasonFor(item, 'delete')" @request="request($event, item)" />
            </div>
          </section>

          <section id="container-details" :key="selected.name" class="panel detail" aria-labelledby="container-name">
            <div class="detail-section">
              <div class="detail-head">
                <span class="box-icon"><Box :size="22" /></span>
                <div class="identity-text">
                  <h2 id="container-name" ref="detailTitle" tabindex="-1">{{ selected.name }}</h2>
                  <span class="state" :class="selected.status">
                    {{ selected.status === 'unknown' ? selected.state || '未知' : stateLabels[selected.status] }}
                  </span>
                </div>
                <Button type="button" size="sm" :variant="running || stopReason ? 'outline' : 'default'"
                  :disabled="!!stopReason" :aria-describedby="stopReason ? 'action-reason' : undefined"
                  aria-haspopup="dialog" @click="request(powerKind, selected)">
                  <Lock v-if="stopReason" />
                  <Power v-else-if="running" />
                  <Play v-else />
                  {{ running ? '停止' : selected.status === 'stopped' ? '启动' : '不可操作' }}
                </Button>
              </div>
              <p v-if="stopReason" id="action-reason" class="muted">{{ stopReason }}</p>
              <div class="detail-actions">
                <Button type="button" size="sm" variant="outline" :disabled="!!reasonFor(selected, 'config')"
                  @click="request('config', selected)">配置</Button>
                <Button type="button" size="sm" variant="outline" :disabled="!!reasonFor(selected, 'groups')"
                  @click="request('groups', selected)">分配分组</Button>
                <ContainerActions :item="selected" :disabled="!!inventoryReason || selected.status === 'unknown'"
                  :reason="reasonFor(selected, 'delete')" @request="request($event, selected)" />
              </div>
              <dl class="metadata">
                <dt>分组</dt>
                <dd class="group-list">
                  <GroupTag v-for="group in selected.groups" :key="group.id" :group="group" />
                  <span v-if="!selected.groups?.length" class="muted">未分组</span>
                </dd>
                <template v-for="field in ['ipv4', 'ipv6']" :key="field">
                  <dt>{{ field === 'ipv4' ? 'IPv4' : 'IPv6' }}</dt>
                  <dd class="ip">
                    <span>{{ selected[field] || '—' }}</span>
                    <Tip v-if="selected[field]" :text="'复制 ' + selected[field]">
                      <Button type="button" variant="ghost" size="icon-xs" :aria-label="field === 'ipv4' ? '复制 IPv4 地址' : '复制 IPv6 地址'"
                        @click="copyText(selected[field], 'IP 地址')"><Copy /></Button>
                    </Tip>
                  </dd>
                </template>
                <template v-if="ssh">
                  <dt>SSH</dt>
                  <dd>
                    <Tip :text="ssh">
                      <button class="ssh" type="button" aria-label="复制 SSH 命令" @click="copyText(ssh, 'SSH 命令')">
                        <Terminal :size="14" /><span class="truncate">{{ ssh }}</span><Copy :size="13" />
                      </button>
                    </Tip>
                  </dd>
                </template>
                <template v-if="selected.image"><dt>系统镜像</dt><dd>{{ selected.image }}</dd></template>
                <template v-if="selected.arch"><dt>架构</dt><dd>{{ selected.arch }}</dd></template>
                <template v-if="selected.profiles"><dt>配置集</dt><dd>{{ selected.profiles }}</dd></template>
                <template v-if="selected.storagePool"><dt>存储池</dt><dd>{{ selected.storagePool }}</dd></template>
              </dl>
            </div>

            <div class="detail-section resources">
              <div class="section-head">
                <h3>资源使用</h3>
                <Button type="button" size="sm" variant="ghost" @click="go('containers', selected.name + '?monitor=1')">
                  <Activity />历史趋势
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
              <div class="section-head">
                <h3>GPU 进程 <span class="muted">{{ gpuStatus.processQueryFailed ? '采集失败' : liveProcesses.length }}</span></h3>
                <Button type="button" size="sm" variant="ghost" @click="go('gpu', String(gpuUsage[0]?.index ?? ''))">
                  显卡监控 <ArrowUpRight />
                </Button>
              </div>
              <div v-if="gpuUsage.length" class="gpu-list">
                <button
                  v-for="gpu in gpuUsage"
                  :key="gpu.index"
                  class="link-row"
                  type="button"
                  @click="go('gpu', String(gpu.index))"
                >
                  <Gpu :size="16" aria-hidden="true" />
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
          <Button v-if="!loading && inventoryFailed" type="button" size="sm" variant="outline" :disabled="refreshing" @click="reload">
            重新读取
          </Button>
          <Button v-else-if="!loading && (containers.length || missingTarget)" type="button" size="sm" variant="outline"
            @click="missingTarget ? go('containers') : resetFilters()">
            {{ missingTarget ? '返回列表' : '清除筛选' }}
          </Button>
        </div>
      </template>
    </template>

    <ContainerDialog v-if="pending" :key="pending.restore || pending.kind" :request="pending" :groups="groups"
      :blocked="blocked" :process-count="processCount"
      @created="addGroup" @close="closeDialog" @done="completed" />
  </div>
</template>

<style scoped>
.container-view {
  container: containers / inline-size;
  color: var(--text);
}

.title, .page-actions, .sort-tools, .detail-actions, .group-summary, .group-list,
.tools, .search, .filters, .identity, .state, .detail-head, .section-head,
.ip, .resource-line, .link-row {
  display: flex;
  align-items: center;
}

.title { gap: 16px; }
.tools { flex-wrap: wrap; gap: 10px; margin-bottom: 14px; }
.sort-tools { gap: 7px; margin-left: auto; }
.sort-tools :deep([data-slot=select-trigger]) { min-width: 108px; font-size: 13px; }
.sort-tools .filtered { color: var(--accent); border-color: #93cbd4; }
.page-actions, .detail-actions { flex-wrap: wrap; gap: 8px; }
.detail-actions { margin-top: 14px; }
.detail-actions :deep([data-slot=button]) { flex: 1; }
.group-filters { display: flex; gap: 6px; flex-wrap: wrap; max-height: min(32dvh, 220px); overflow: auto; margin: -3px; padding: 3px; }
.group-filters button { display: flex; max-width: 100%; border-radius: 6px; }
.group-summary, .group-list { gap: 4px; min-width: 0; }
.group-summary > * { min-width: 0; }
.group-list { flex-wrap: wrap; justify-content: flex-end; }
.group-list :deep(.truncate) { white-space: normal; overflow-wrap: anywhere; }
.ssh { display: inline-flex; max-width: 100%; align-items: center; gap: 6px; color: var(--accent); }
.ssh:hover { color: var(--text); }
.page-head .back { display: none; }

.search {
  flex: 1 1 195px;
  max-width: 330px;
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
  box-shadow: none;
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
  grid-template-columns: minmax(0, 1fr) 61px minmax(0, 1.2fr);
  align-items: center;
  gap: clamp(12px, 2.6cqi, 24px);
  padding-inline: clamp(14px, 3cqi, 22px) 48px;
}

.list-head {
  min-height: 42px;
  background: #fafafb;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}

.list-head button { text-align: left; }
.list-head button:hover { color: var(--text); }
.row { position: relative; border-top: 1px solid var(--line); }
.row :deep([data-slot=button]) { position: absolute; right: 9px; top: 50%; translate: 0 -50%; color: var(--muted); }
.container-row { width: 100%; min-height: 70px; padding-block: 12px; }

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
  .container-row[aria-current] .box-icon { color: var(--accent); background: #e2f1f3; }
}

.detail {
  position: sticky;
  top: 10px;
  max-height: calc(100dvh - 44px);
  overflow: auto;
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
.ip button { color: var(--muted); margin-block:-4px; }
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
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 13px 8px;
    padding: 14px;
  }
  .list-head + .row { border-top: 0; }
  .row :deep([data-slot=button]) { top: 14px; translate: none; }
  .row .state { margin-right: 35px; }
  .measurements { grid-column: 1 / -1; grid-row: 2; }
  .reading { font-size: 12px; }
}

@container containers (max-width: 739px) {
  .tools { width: 100%; }
  .search { min-width: 0; max-width: none; }
  .search input { font-size: 16px; }
  .search input::placeholder { font-size: 13px; }
  .workspace { grid-template-columns: minmax(0, 1fr); }
  .detail { position: static; display: none; overflow: visible; max-height: none; }
  .has-target .detail { display: block; }
  .has-target .page-actions, .has-target .tools, .has-target .inventory, .has-target .host-info { display: none; }
  .has-target .page-head .back { display: inline-flex; }
}

@container containers (max-width: 505px) {
  .title { gap: 10px; }
  .title .modes button { padding-inline: 9px; }
  .tools { gap: 8px; }
  .page-actions, .sort-tools { width: 100%; gap: 6px; }
  .page-actions > button { flex: 1; padding-inline: 7px; gap: 5px; }
  .sort-tools :deep([data-slot=select-trigger]) { flex: 1; }
  .search { width: 100%; flex: none; }
  .states { width: 100%; }
  .states button { flex: 1; padding-inline: 4px; }
  .states:has(button:nth-child(4)) button { font-size: 12px; padding-inline: 2px; }
  .has-target .modes { display: none; }
  .detail-section { padding: 16px; }
}

@container inventory (max-width: 399px) {
  .reading { flex-direction: column; }
  .measurements { align-items: start; }
}

@container containers (max-width: 330px) {
  .detail-head .box-icon, .page-actions svg { display: none; }
  .detail-actions { gap: 5px; }
  .detail-actions :deep([data-slot=button]) { padding-inline: 7px; }
  .detail-head { gap: 6px; }
  .detail h2 { font-size: 16px; }
  .resource-line { gap: 4px; }
  .resource-line strong { min-width: 40px; }
  .capacity { font-size: 11px; }
}
</style>
