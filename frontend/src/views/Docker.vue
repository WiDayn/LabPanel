<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef } from 'vue'
import {
  ArrowDown, ArrowUp, ArrowUpDown, Box, ChevronDown, CircleAlert, Copy,
  Layers, Refresh, Search, Spinner, X,
} from '@/icons'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'
import { toast } from '@/lib/lab'

const inventory = shallowRef(null)
const check = computed(() => inventory.value?.check || {})
const guidesOpen = ref(false)
const loading = ref(false)
const loadError = ref('')
const pendingDelete = ref(null)
const deletingImage = computed(() => pendingDelete.value?.kind === 'images')
const actionError = ref('')
const busy = ref(false)
const blocked = computed(() => busy.value || loading.value || Boolean(loadError.value))
const controller = new AbortController()
const { signal } = controller

async function loadDocker() {
  if (loading.value || signal.aborted) return
  loading.value = true
  loadError.value = ''
  try {
    const data = await api('/docker/list', { signal })
    if (typeof data?.ready !== 'boolean') throw new Error('未收到 Docker 状态')
    inventory.value = data
    if (data.ready) guidesOpen.value = false
  } catch (error) {
    if (!signal.aborted) loadError.value = error.message || '读取 Docker 信息失败'
  } finally {
    loading.value = false
  }
}

onMounted(loadDocker)
onBeforeUnmount(() => controller.abort())

const tabs = [
  { key: 'containers', label: '容器', icon: Box },
  { key: 'images', label: '镜像', icon: Layers },
]
const columns = {
  containers: { name: '名称', image: '镜像', state: '状态', ports: '端口', status: '运行信息' },
  images: { repository: '仓库', tag: '标签', id: '镜像 ID', size: '大小', createdAt: '创建时间' },
}
const states = {
  Running: '运行中', Exited: '已退出', Created: '已创建', Paused: '已暂停',
  Restarting: '重启中', Removing: '删除中', Dead: '已失效', Unknown: '未知',
}
const tab = ref('containers')
const isContainer = computed(() => tab.value === 'containers')
const filters = reactive({
  containers: { query: '', key: '', descending: false },
  images: { query: '', key: '', descending: false },
})
const filter = computed(() => filters[tab.value])
const sortOptions = computed(() => Object.entries(columns[tab.value]).map(([value, label]) => ({ value, label })))
const direction = computed(() => filter.value.descending ? 'descending' : 'ascending')
const arrow = computed(() => filter.value.descending ? ArrowDown : ArrowUp)
const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })
const search = ref(null)
const frame = ref(null)

function sortBy(key) {
  const current = filter.value
  current.descending = key === current.key && !current.descending
  current.key = key
  if (frame.value) frame.value.scrollTop = 0
}

function sortValue(row, key) {
  const value = row[key]?.trim()
  if (!value) return null
  if (key === 'size') {
    const match = /^(\d+(?:\.\d+)?)\s*([KMGTPE]?)(i?)B$/i.exec(value)
    if (!match) return null
    const power = ' KMGTPE'.indexOf(match[2].toUpperCase() || ' ')
    return Number(match[1]) * (match[3] ? 1024 : 1000) ** power
  }
  if (key === 'createdAt') {
    // Docker appends a zone name to the numeric UTC offset.
    const time = Date.parse(value.replace(/ ([+-]\d{2})(\d{2})(?: \S+)?$/, '$1:$2').replace(' ', 'T'))
    return Number.isFinite(time) ? time : null
  }
  return value
}

const rows = computed(() => {
  const { query, key, descending } = filter.value
  const term = query.trim().toLowerCase()
  const data = inventory.value?.[tab.value] || []
  const matches = term ? data.filter(row =>
    [...Object.values(row), states[row.state]].some(value => value?.toLowerCase().includes(term)),
  ) : data
  if (!key) return matches
  return matches.map(row => ({ row, value: sortValue(row, key) })).sort((a, b) => {
    if (a.value == null || b.value == null) return Number(a.value == null) - Number(b.value == null)
    const comparison = typeof a.value === 'number' ? a.value - b.value : collator.compare(a.value, b.value)
    return descending ? -comparison : comparison
  }).map(item => item.row)
})

function clearSearch() {
  filter.value.query = ''
  search.value?.$el.focus()
}

function askDelete(row) {
  if (blocked.value || pendingDelete.value) return
  actionError.value = ''
  pendingDelete.value = { kind: tab.value, row }
}

function cancelDelete() {
  if (!busy.value) pendingDelete.value = null
}

const actions = { start: '启动', stop: '停止', restart: '重启', delete: '删除', images: '删除' }

async function perform(action, row) {
  if (blocked.value || !row) return
  const image = action === 'images'
  const removing = action === 'delete' || image
  busy.value = true
  actionError.value = ''
  try {
    await api('/docker/' + action, {
      method: removing ? 'DELETE' : 'POST',
      body: image ? { id: row.id } : { name: row.name },
      signal,
    })
    if (signal.aborted) return
    pendingDelete.value = null
    toast((image ? '镜像 ' + row.id : '容器 ' + row.name) + ' 已' + actions[action])
    await loadDocker()
  } catch (error) {
    if (signal.aborted) return
    actionError.value = error.message || actions[action] + '失败'
    if (!removing) toast(actionError.value, true)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="docker-view">
    <header class="page-head">
      <div class="heading">
        <h1>Docker</h1>
        <div v-if="inventory?.ready" class="tabs" role="group" aria-label="Docker 资源">
          <button v-for="item in tabs" :key="item.key" type="button"
            :aria-pressed="tab === item.key" @click="tab = item.key">
            <component :is="item.icon" :size="15" />{{ item.label }}
            <span>{{ inventory[item.key]?.length || 0 }}</span>
          </button>
        </div>
      </div>
      <div class="tools">
        <div v-if="inventory?.ready" class="search">
          <Search :size="15" />
          <Input ref="search" v-model="filter.query" type="search" @keydown.esc.stop="clearSearch"
            :placeholder="isContainer ? '搜索名称、镜像或端口' : '搜索仓库、标签或 ID'"
            :aria-label="isContainer ? '搜索 Docker 容器' : '搜索 Docker 镜像'" />
          <Button v-if="filter.query" type="button" variant="ghost" size="icon-xs"
            aria-label="清空搜索" @click="clearSearch"><X /></Button>
        </div>
        <Button type="button" variant="outline" size="sm" :disabled="busy || loading"
          :aria-busy="loading || busy" @click="loadDocker">
          <Refresh :class="{ 'animate-spin': loading || busy }" />刷新
        </Button>
      </div>
    </header>

    <div v-if="loadError" role="alert" class="panel error">
      <CircleAlert /> <span>{{ loadError }}</span>
      <Button type="button" size="sm" variant="outline" @click="loadDocker">重试</Button>
    </div>
    <div v-if="!inventory && loading" class="panel empty" role="status">
      <Spinner class="animate-spin" />正在检查 Docker…
    </div>
    <section v-else-if="inventory && !inventory.ready" class="panel setup">
      <div class="notice">
        <h2><CircleAlert :size="17" />Docker 尚未就绪</h2>
        <p>{{ check.message || inventory.message }}</p>
        <p v-if="check.missingItems?.length" class="muted">缺少 {{ check.missingItems.join('、') }}</p>
      </div>
      <template v-if="check.guides?.length">
        <button type="button" class="disclosure" aria-controls="docker-guides" :aria-expanded="guidesOpen"
          @click="guidesOpen = !guidesOpen">
          安装与配置 <ChevronDown :size="14" />
        </button>
        <div v-show="guidesOpen" id="docker-guides">
          <section v-for="guide in check.guides" :key="guide.title" class="guide">
            <h3>{{ guide.title }}</h3>
            <p v-if="guide.description" class="muted">{{ guide.description }}</p>
            <dl v-for="item in guide.commands" :key="item.label">
              <dt>{{ item.label }}</dt>
              <dd>
                <code>{{ item.command }}</code>
                <Tip text="复制命令">
                  <Button type="button" size="icon-sm" variant="ghost" :aria-label="'复制' + item.label + '命令'"
                    @click="copyText(item.command, '命令')"><Copy /></Button>
                </Tip>
              </dd>
            </dl>
          </section>
        </div>
      </template>
    </section>

    <section v-else-if="inventory?.ready" class="panel resources" :aria-busy="busy || loading">
      <div v-if="rows.length" class="compact">
        <Choice :model-value="filter.key" small label="选择排序列" placeholder="排序" :options="sortOptions"
          @update:model-value="sortBy" />
        <Button v-if="filter.key" type="button" size="icon-sm" variant="outline"
          :aria-label="filter.descending ? '切换为升序' : '切换为降序'" @click="sortBy(filter.key)">
          <component :is="arrow" />
        </Button>
      </div>
      <div v-if="rows.length" :key="tab" ref="frame" class="frame">
        <table :aria-label="isContainer ? 'Docker 容器' : 'Docker 镜像'">
          <thead>
            <tr>
              <th v-for="(label, key) in columns[tab]" :key="key" scope="col" :class="key"
                :aria-sort="filter.key === key ? direction : undefined">
                <button type="button" @click="sortBy(key)">
                  {{ label }} <component :is="key === filter.key ? arrow : ArrowUpDown" :size="13" />
                </button>
              </th>
              <th scope="col" class="actions">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="isContainer ? row.id || row.name : [row.id, row.repository, row.tag].join(':')">
              <td v-for="(label, key) in columns[tab]" :key="key" :class="key" :data-label="label">
                <Tip v-if="key === 'state'" :text="row.state">
                  <span class="state-label" :class="{ running: row.state === 'Running' }">
                    {{ states[row.state] || row.state || '未知' }}
                  </span>
                </Tip>
                <Tip v-else-if="key === 'id' && row.id" :text="'复制镜像 ID ' + row.id">
                  <button type="button" class="text-link" :aria-label="'复制镜像 ID ' + row.id"
                    @click="copyText(row.id, '镜像 ID')">
                    <span>{{ row.id }}</span><Copy :size="13" />
                  </button>
                </Tip>
                <Tip v-else :text="row[key]"><span class="value">{{ row[key] || '—' }}</span></Tip>
              </td>
              <td class="actions">
                <div role="group" :aria-label="isContainer ? row.name : row.repository + ':' + row.tag">
                  <template v-if="isContainer">
                    <Button v-if="row.state === 'Running'" type="button" size="sm" variant="outline"
                      :disabled="blocked || !row.name" @click="perform('stop', row)">停止</Button>
                    <Button v-else type="button" size="sm" variant="outline"
                      :disabled="blocked || !row.name" @click="perform('start', row)">启动</Button>
                    <Button type="button" size="sm" variant="outline"
                      :disabled="blocked || !row.name" @click="perform('restart', row)">重启</Button>
                  </template>
                  <Button type="button" size="sm" variant="ghost" class="remove" aria-haspopup="dialog"
                    :disabled="blocked || !(isContainer ? row.name : row.id)" @click="askDelete(row)">删除</Button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else class="empty" role="status">
        <template v-if="filter.query.trim()">
          没有匹配的{{ isContainer ? '容器' : '镜像' }}
          <Button type="button" size="sm" variant="outline" @click="clearSearch">显示全部</Button>
        </template>
        <template v-else>暂无 Docker {{ isContainer ? '容器' : '镜像' }}</template>
      </div>
    </section>

    <Dialog :open="!!pendingDelete" @update:open="open => { if (!open) cancelDelete() }">
      <DialogContent v-if="pendingDelete" :show-close-button="false" class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>删除 Docker {{ deletingImage ? '镜像' : '容器' }}？</DialogTitle>
          <DialogDescription class="leading-relaxed [overflow-wrap:anywhere]">
            <template v-if="deletingImage">
              将按 ID 删除镜像 <strong class="text-foreground">{{ pendingDelete.row.id }}</strong>
              （{{ pendingDelete.row.repository }}:{{ pendingDelete.row.tag }}）。
            </template>
            <template v-else>
              将强制删除容器 <strong class="text-foreground">{{ pendingDelete.row.name }}</strong>，容器内未持久化的数据将丢失。
            </template>
            此操作无法撤销。
          </DialogDescription>
        </DialogHeader>
        <p v-if="actionError" role="alert" class="text-sm text-destructive [overflow-wrap:anywhere]">{{ actionError }}</p>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="busy" @click="cancelDelete">取消</Button>
          <Button type="button" variant="destructive" :disabled="blocked"
            @click="perform(deletingImage ? 'images' : 'delete', pendingDelete.row)">
            {{ busy ? '删除中…' : '确认删除' }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.docker-view { container: docker / inline-size; }
.heading, .tools, .tabs, .tabs button, .error, .empty, h2, .disclosure, dd,
.compact, .actions div { display: flex; align-items: center; gap: 8px; }
.heading { gap: 16px; flex-wrap: wrap; }
.tabs { gap: 2px; background: var(--soft); border-radius: 9px; padding: 3px; }
.tabs button { height: 29px; padding: 0 10px; color: var(--muted); font-size: 13px; gap: 5px; border-radius: 7px; }
.tabs button:hover, .tabs button[aria-pressed=true] { color: var(--text); }
.tabs button[aria-pressed=true] { background: white; box-shadow: var(--shadow); font-weight: 550; }
.tabs span { font-size: 12px; color: var(--muted); }
.search { position: relative; width: clamp(210px, 22cqi, 265px); }
.search :deep(input) { padding-inline: 31px; font-size: 13px; height: 32px; }
.search > svg, .search button { position: absolute; top: 50%; translate: 0 -50%; color: var(--muted); }
.search > svg { left: 10px; }
.search button { right: 4px; }
.empty, .error, .setup { overflow-wrap: anywhere; font-size: 13px; }
.empty { min-height: 160px; padding: 20px; justify-content: center; color: var(--muted); }
.error { color: var(--danger); padding: 12px 16px; margin-bottom: 12px; }
.error button { margin-left: auto; color: var(--text); }
.notice, .guide { padding: 18px; }
.notice svg { color: #b36c11; }
.setup p { margin-top: 6px; }
.guide, .disclosure { border-top: 1px solid var(--line); }
.disclosure { width: 100%; padding: 12px 18px; font-weight: 550; justify-content: space-between; }
.disclosure:hover { color: var(--accent); }
.disclosure[aria-expanded=true] svg { transform: rotate(180deg); }
.guide dl { margin-top: 14px; }
.guide dd { background: var(--soft); padding: 5px 6px 5px 12px; border-radius: 8px; margin-top: 5px; }
.guide code { flex: 1; white-space: pre-wrap; font-size: 12px; }
.resources { overflow: hidden; }
.compact { display: none; }
.frame { overflow: auto; max-height: max(300px, calc(100dvh - 150px)); scroll-padding-top: 42px; }
table { text-align: left; font-size: 13px; table-layout: fixed; width: 100%; }
thead { position: sticky; top: 0; z-index: 1; background: var(--soft); }
th, td { padding: 11px 9px; overflow-wrap: anywhere; }
th { font-size: 12px; color: var(--muted); padding-block: 2px; font-weight: 500; white-space: nowrap; }
th button { display: inline-flex; align-items: center; gap: 4px; min-height: 35px; }
th button:hover, th[aria-sort] { color: var(--accent); }
th:not([aria-sort]) svg { opacity: .65; }
th:first-child, td:first-child { padding-left: 18px; }
th:last-child, td:last-child { padding-right: 16px; }
th.state { width: 92px; }
th.repository { width: 25%; }
th.id { width: 160px; }
th.createdAt { width: 28%; }
th.size { width: 104px; }
th.actions { width: 84px; }
th.status + th.actions { width: 192px; }
tbody tr + tr { border-top: 1px solid var(--line); }
tbody tr:hover { background: #fafbfc; }
td:first-child { font-weight: 550; }
td.ports, td.status, td.createdAt { color: var(--muted); }
.size, .actions { text-align: right; }
.actions div { justify-content: flex-end; gap: 6px; }
.actions button { padding-inline: 9px; }
.remove { color: var(--danger); }
.remove:hover { background: #fff1f1; }
.state-label { display: inline-flex; align-items: center; color: var(--muted); gap: 6px; font-size: 12px; }
.state-label::before { content: ''; height: 6px; width: 6px; border-radius: 50%; background: #adb2bb; }
.running { color: var(--green); }
.running::before { background: #1a976e; }
.text-link { max-width: 100%; text-align: left; }
.text-link svg { color: var(--muted); }
@container docker (min-width: 841px) {
  .value { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
}
@container docker (max-width: 840px) {
  .compact { display: flex; justify-content: flex-end; padding: 9px 14px; background: var(--soft); }
  .compact :deep([data-slot=select-trigger]) { font-size: 13px; }
  .frame { max-height: none; overflow: visible; }
  thead { display: none; }
  table, tbody { display: block; }
  tbody tr {
    display: grid; align-items: center; gap: 6px 16px; padding: 14px;
    grid-template-columns: minmax(0, 1fr) auto;
  }
  td, td:first-child, td:last-child { padding: 0; min-width: 0; }
  td:first-child { font-size: 14px; }
  .state, .size { grid-area: 1 / 2; text-align: right; }
  .ports, .image, .status, .createdAt, .tag, .id { grid-column: 1 / -1; }
  td:is(.ports, .image, .status, .createdAt, .tag, .id)::before {
    content: attr(data-label); color: var(--muted); display: inline-block; width: 62px; font-size: 12px;
  }
  .actions { grid-column: 1 / -1; margin-top: 3px; }
}
@container docker (max-width: 620px) {
  .heading { width: 100%; justify-content: space-between; gap: 8px; }
  .tools:has(.search) { width: 100%; }
  .heading:not(:has(.tabs)) { width: auto; }
  .search { min-width: 0; flex: 1; }
  .search :deep(input) { height: 36px; font-size: 16px; }
}
</style>
