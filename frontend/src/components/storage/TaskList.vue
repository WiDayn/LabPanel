<script setup>
import { computed, ref } from 'vue'
import { ChevronDown, CircleAlert, CircleCheck, Clock, Copy, Spinner } from '@/icons'
import { Button } from '@/components/ui/button'
import ProgressLine from '@/components/ProgressLine.vue'
import Tip from '@/components/Tip.vue'
import { copyText } from '@/lib/copy'
import { active, formatTime } from './storage'

const props = defineProps({ tasks: Array, loading: Boolean, failed: Boolean })
const expanded = ref(new Set())
const statuses = { queued: '排队中', running: '进行中', failed: '失败', completed: '已完成' }
const icons = { queued: Clock, running: Spinner, failed: CircleAlert, completed: CircleCheck }
const stages = {
  checking: '核对容量和快照', stopping: '关闭容器', moving: '迁移容器和快照', verifying: '核对存储和设备',
  starting: '启动容器', exporting: '导出备份', collecting: '整理文件', importing: '导入备份', creating: '初始化容器',
}
function label(task) {
  if (task.kind === 'moves') return '迁移'
  if (task.kind === 'backups') return '备份'
  if (task.stage === 'external') return '导入或清理'
  return task.backupFile ? '恢复' : '创建'
}

function describe(task) {
  const creating = task.status === 'running' && task.stage === 'creating'
  const progress = creating ? task.imageDownloadPct : task.progress
  const message = task.message || ''
  const download = creating && task.imageDownload
  const logAt = message.search(/原始输出:|输出:|Importing instance:/)
  const brief = logAt < 0 ? message : message.slice(0, logAt).trim().replace(/[，,：:]$/, '')
  let summary = download ? '正在下载镜像 · ' + download : brief || stages[task.stage]
  if (summary?.length > 140) summary = summary.slice(0, 140) + '…'
  return {
    ...task,
    key: task.kind + '-' + (task.taskId || task.name),
    label: label(task),
    percent: Number.isFinite(progress) ? Math.min(100, Math.max(0, progress)) : null,
    summary,
    log: logAt >= 0 || message.length > 140 ? message : '',
    warnings: (task.warnings || []).filter(warning => !summary?.includes(warning)),
    files: task.exportedFiles?.length ? task.exportedFiles : task.archivePath?.split('\n').filter(Boolean) || [],
  }
}

const rows = computed(() => props.tasks.map(describe))
function toggle(key) {
  if (expanded.value.has(key)) expanded.value.delete(key)
  else expanded.value.add(key)
}
</script>

<template>
  <section class="panel" aria-labelledby="storage-progress">
    <h2 id="storage-progress" class="px-[var(--gutter)] py-4">任务进度</h2>
    <p v-if="!rows.length" class="muted pb-7 pt-2 text-center text-[13px]" role="status">
      {{ loading ? '正在读取任务…' : failed ? '任务状态暂不可用' : '暂无任务' }}
    </p>
    <ul v-else class="task-list">
      <li v-for="row in rows" :key="row.key" :class="row.status">
        <div class="heading">
          <span class="status" aria-live="polite">
            <component :is="icons[row.status] || Clock" :class="{ 'animate-spin': row.status === 'running' }" :size="15" />
            {{ statuses[row.status] || row.status }}
          </span>
          <span>{{ row.label }}</span>
          <strong>{{ row.name }}</strong>
          <span v-if="row.kind === 'moves'" class="muted">{{ row.sourcePool }} → {{ row.targetPool }}</span>
          <time :datetime="row.updatedAt">{{ formatTime(row.updatedAt) }}</time>
        </div>
        <div class="detail">
          <div class="min-w-0">
            <p v-if="row.summary" class="summary">{{ row.summary }}</p>
            <p v-if="row.backupFile" class="muted break-all">备份包 {{ row.backupFile }}</p>
            <p v-if="row.status === 'failed' && row.containerCreated && !row.summary?.includes('已创建')" class="text-destructive">
              容器已创建，{{ row.failureStage || '后续配置' }}失败
            </p>
            <p v-for="warning in row.warnings" :key="warning" class="text-amber-800">{{ warning }}</p>
            <div v-for="file in row.files" :key="file" class="file">
              <span class="break-all">{{ file }}</span>
              <Tip text="复制文件路径">
                <Button type="button" size="icon-xs" variant="ghost" aria-label="复制文件路径" @click="copyText(file, '文件路径')"><Copy /></Button>
              </Tip>
            </div>
          </div>
          <div v-if="row.percent != null" class="progress">
            <ProgressLine :value="row.percent" :label="row.name + (row.imageDownload ? ' 镜像下载进度' : ' ' + row.label + '进度')" />
            {{ row.percent }}%
          </div>
          <div v-else-if="active(row)" class="indeterminate motion-safe:animate-pulse" role="progressbar"
            :aria-label="row.name + ' ' + row.label + '进度'" :aria-valuetext="row.summary" />
        </div>
        <template v-if="row.log">
          <button type="button" class="text-link mt-1 text-xs" :aria-expanded="expanded.has(row.key)" @click="toggle(row.key)">
            {{ expanded.has(row.key) ? '收起日志' : '查看日志' }}<ChevronDown :size="12" :class="{ 'rotate-180': expanded.has(row.key) }" />
          </button>
          <pre v-if="expanded.has(row.key)" tabindex="0" class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap rounded-lg bg-muted p-3 text-xs">{{ row.log }}</pre>
        </template>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.task-list { max-height:min(50dvh,450px); overflow:auto; }
li { border-top:1px solid var(--line); padding:13px var(--gutter); font-size:13px; --fill:var(--teal); }
.heading,.detail,.status,.progress,.file { display:flex; align-items:center; }
.heading { gap:5px 12px; flex-wrap:wrap; }
.status { gap:5px; font-size:12px; color:var(--accent); }
time { margin-left:auto; color:var(--muted); font-size:12px; }
.detail { justify-content:space-between; gap:8px 20px; margin-top:5px; }
.summary,.file { color:var(--muted); }
.file { gap:5px; font-size:12px; }
.progress,.indeterminate { width:clamp(128px,24cqi,240px); flex-shrink:0; }
.progress { font-size:12px; gap:10px; }
.progress :deep(.progress-line) { flex:1; }
.indeterminate { background:var(--mint); height:5px; border-radius:6px; }
.completed { --fill:var(--green); }
.completed .status { color:var(--green); }
.failed { --fill:var(--danger); }
.failed .status,.failed .summary { color:var(--danger); }
@container storage (width < 540px) {
  .heading { gap:4px 10px; }
  .heading time { width:100%; }
  .detail { flex-direction:column; align-items:stretch; }
  .progress,.indeterminate { width:100%; }
}
</style>
