<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Box, HardDrive, Refresh, Spinner } from '@/icons'
import { Button } from '@/components/ui/button'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import StoragePools from '@/components/storage/StoragePools.vue'
import MountEditor from '@/components/storage/MountEditor.vue'
import StorageMove from '@/components/storage/StorageMove.vue'
import TaskList from '@/components/storage/TaskList.vue'
import BackupArchives from '@/components/storage/BackupArchives.vue'
import { active, mountPath, useStorageRead, useTasks } from '@/components/storage/storage'
import { api } from '@/lib/api'
import { go, lxc, navigation, refresh, refreshError, routeQuery, target, toast } from '@/lib/lab'

const sections = [
  { id: '', label: '存储池' },
  { id: 'mounts', label: '目录挂载' },
  { id: 'backups', label: '备份与恢复' },
  { id: 'moves', label: '存储迁移' },
]
const section = computed(() => sections.find(item => item.id === target.value)?.id || '')
const inventory = computed(() => lxc.value?.containers)
const inventoryFailed = computed(() => refreshError.value.split('、').includes('容器'))
const options = computed(() => (inventory.value || []).map(item => ({ value: item.name, label: item.name })))
const name = ref('')
const selected = computed(() => inventory.value?.find(item => item.name === name.value))
const states = { Running: '运行中', Stopped: '已停止', Frozen: '已冻结' }

watch(navigation, () => {
  const requested = routeQuery.value.get('container')
  if (requested) name.value = requested
  else if (!name.value || !selected.value) name.value = inventory.value?.[0]?.name || ''
}, { immediate: true })
watch(inventory, items => {
  if (!name.value && items?.length) name.value = items[0].name
})

function navigate(id, container = name.value) {
  const query = id && container ? '?container=' + encodeURIComponent(container) : ''
  go('storage', id + query)
}

const refreshing = ref(false)
const submitting = ref('')
const storage = useStorageRead(() => !section.value || section.value === 'moves' ? '/lxc/storage' : '', 30000)
const archives = useStorageRead(() => section.value === 'backups' ? '/lxc/backup-archives' : '', 30000)
const config = useStorageRead(() => section.value === 'backups' ? '/app-config' : '', 12000)
const mounts = useStorageRead(() => section.value === 'mounts' && selected.value ? mountPath(name.value) : '', 15000)
const backups = useTasks('/lxc/backup-status', 'backups', 10000, archives.load)
const restores = useTasks('/lxc/restore-status', 'restores', 8000, () => refresh())
const moves = useTasks('/lxc/storage/moves', 'moves', 5000, () => {
  refresh()
  storage.load()
  mounts.load()
})
const feeds = [
  { label: '备份', ...backups },
  { label: '恢复', ...restores },
  { label: '迁移', ...moves },
]
const issues = computed(() => feeds.filter(item => item.feed.error))
const checking = computed(() => feeds.some(item => !item.feed.data && item.feed.loading))
const tasks = computed(() => feeds.flatMap(item => item.rows.value))
const visibleTasks = computed(() => tasks.value.filter(task => {
  if (!section.value) return true
  if (section.value === 'backups' && task.kind !== 'moves') return true
  if (section.value === 'moves' && task.kind === 'moves') return true
  return active(task) && task.name === name.value
}).sort((a, b) => Number(active(b)) - Number(active(a)) || Date.parse(b.updatedAt) - Date.parse(a.updatedAt)))

const blocked = computed(() => {
  if (inventoryFailed.value) return '容器列表读取失败，请刷新后重试'
  if (!inventory.value) return '正在读取容器列表…'
  if (!selected.value) return name.value ? '未找到容器「' + name.value + '」，请选择其他容器' : '暂无可选容器'
  if (section.value === 'mounts' && selected.value.type !== 'container') return '仅 LXD 容器支持修改目录挂载'
  if (section.value === 'moves') {
    if (selected.value.type !== 'container' || !selected.value.storagePool) return '请选择已有存储池的 LXD 容器'
    if (!['Running', 'Stopped'].includes(selected.value.state)) return '容器运行或停止后可迁移'
  }
  const conflict = tasks.value.find(task => task.name === name.value && active(task))
  if (conflict) return '此容器有任务正在执行，请等待任务结束'
  if (submitting.value === name.value) return '正在提交备份…'
  if (checking.value) return '正在核对任务状态…'
  return ''
})

function reloadTasks() {
  return Promise.all(feeds.map(({ feed }) => !feed.loading && feed.load()))
}

async function reload() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await Promise.all([refresh(), storage.load(), mounts.load(), archives.load(), config.load(), reloadTasks()])
  } finally {
    refreshing.value = false
  }
}

let disposed = false
async function backup() {
  if (submitting.value || blocked.value || !selected.value) return
  const container = selected.value.name
  submitting.value = container
  try {
    const result = await api('/lxc/backup', { method: 'POST', body: { name: container }, timeoutMs: 30000 })
    if (disposed) return
    backups.record(result.backup)
    toast('已提交 ' + container + ' 的备份任务')
  } catch (error) {
    if (disposed) return
    toast(error.message || '无法确认备份结果，请刷新查看任务状态', true)
    reloadTasks()
  } finally {
    submitting.value = ''
  }
}

function onVisible() {
  if (!document.hidden) reloadTasks()
}
watch(navigation, reloadTasks)
onMounted(() => document.addEventListener('visibilitychange', onVisible))
onBeforeUnmount(() => {
  disposed = true
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <div class="storage-view">
    <header class="page-head">
      <h1>存储与备份</h1>
      <nav aria-label="存储管理">
        <button v-for="item in sections" :key="item.id" type="button"
          :aria-current="section === item.id ? 'page' : undefined" @click="navigate(item.id)">
          {{ item.label }}
        </button>
      </nav>
      <Tip text="刷新存储和任务">
        <Button type="button" variant="outline" size="icon" aria-label="刷新存储和任务"
          :disabled="refreshing || !!submitting" @click="reload">
          <Refresh :class="{ 'animate-spin': refreshing }" />
        </Button>
      </Tip>
    </header>

    <div class="grid min-w-0 gap-4">
      <StoragePools v-if="!section" :storage="storage" :containers="inventoryFailed ? undefined : inventory" />
      <section v-else class="panel" aria-label="容器操作">
        <div class="subject">
          <Choice data-storage-choice class="container-select" label="选择容器" :model-value="selected?.name || ''"
            :placeholder="options.length ? '选择容器' : '暂无可选容器'" :options="options"
            :disabled="!!submitting" @update:model-value="navigate(section, $event)">
            <Box />
          </Choice>
          <template v-if="selected">
            <span class="state" :class="{ running: selected.state === 'Running' }">
              {{ states[selected.state] || selected.state || '状态未知' }}
            </span>
            <span v-if="selected.storagePool" class="pool">
              <HardDrive :size="15" /><span class="sr-only">当前存储池</span>{{ selected.storagePool }}
            </span>
          </template>
          <Button v-if="section === 'backups'" type="button" class="ml-auto"
            :disabled="!!blocked || !!submitting" @click="backup">
            <Spinner v-if="submitting" class="animate-spin" />{{ submitting ? '提交中…' : '立即备份' }}
          </Button>
        </div>
        <p v-if="blocked" class="reason" role="status">{{ blocked }}</p>
        <MountEditor v-if="section === 'mounts' && selected" :key="selected.name"
          :name="selected.name" :mounts="mounts" :blocked="blocked" @check="reloadTasks" />
        <StorageMove v-if="section === 'moves' && selected" :key="selected.name"
          :container="selected" :storage="storage" :blocked="blocked"
          @started="moves.record" @check="reloadTasks" />
      </section>

      <div v-if="issues.length" class="issues" role="alert">
        <div class="min-w-0">
          <p v-for="item in issues" :key="item.label">{{ item.label }}状态读取失败，正在重试。{{ item.feed.error }}</p>
        </div>
        <Button type="button" size="sm" variant="outline" :disabled="issues.some(item => item.feed.loading)"
          @click="reloadTasks">重试</Button>
      </div>
      <TaskList v-if="visibleTasks.length || section === 'backups' || section === 'moves'"
        :tasks="visibleTasks" :loading="checking" :failed="!!issues.length" />
      <BackupArchives v-if="section === 'backups'" :archives="archives" :config="config"
        :restores="restores.rows.value" :status="restores.feed" />
    </div>
  </div>
</template>

<style scoped>
.storage-view { container:storage / inline-size; --gutter:clamp(14px,1.8vw,22px); overflow-wrap:anywhere; }
.page-head { gap:10px; }
h1 { margin-right:auto; }
nav { display:flex; gap:2px; padding:3px; background:var(--soft); border-radius:10px; }
nav button { color:var(--muted); font-size:13px; font-weight:500; height:30px; border-radius:7px; padding:0 13px; }
nav button:hover { color:var(--text); }
nav button[aria-current] { color:var(--text); background:white; box-shadow:0 1px 3px #191b2014,0 0 0 1px #191b2005; }
.subject,.issues,.state,.pool { display:flex; align-items:center; gap:7px; }
.subject { padding:16px var(--gutter); flex-wrap:wrap; gap:10px 16px; font-size:13px; color:var(--muted); }
.subject :deep(.container-select) { width:clamp(190px,26cqi,320px); max-width:100%; color:var(--text); }
.subject :deep([data-slot=select-value]) { margin-right:auto; }
:global([data-storage-choice] [data-slot=select-value]) { display:block; text-align:left; }
:global(body:has([data-storage-choice][data-state=open]) [data-slot=select-content]) {
  max-width:min(480px, 100vw - 24px);
  overflow-wrap:anywhere;
}
.state::before { content:''; width:7px; height:7px; background:#adb1ba; border-radius:50%; }
.running::before { background:#1a976e; }
.reason { margin:-3px var(--gutter) 14px; color:var(--muted); font-size:13px; }
.issues { justify-content:space-between; padding:10px var(--gutter); background:#fff5e7; color:#905519; font-size:13px; border-radius:10px; }
@container storage (width < 600px) {
  nav { width:100%; order:1; }
  nav button { flex:auto; padding:0 3px; font-size:12px; }
  .subject { gap:10px; }
  .subject :deep(.container-select) { width:100%; }
  .pool { max-width:calc(100% - 90px); }
}
</style>
