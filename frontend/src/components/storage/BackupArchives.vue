<script setup>
import { computed, ref } from 'vue'
import { ArrowUpRight, Copy, FileText, Folder } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import Tip from '@/components/Tip.vue'
import { api } from '@/lib/api'
import { go, toast } from '@/lib/lab'
import { copyText } from '@/lib/copy'
import { active, formatBytes, formatTime } from './storage'

const props = defineProps({ archives: Object, config: Object, restores: Array, status: Object })
const list = computed(() => props.archives.data?.archives || [])
const directory = computed(() => props.config.data?.lxcBackupDir?.trim() || './backups')
const inUse = computed(() => new Set(props.restores.filter(active).map(task => task.backupFile?.split('/').pop())))
const pending = ref(null)
const deleting = ref(false)
const error = ref('')
const disabled = computed(() => deleting.value || props.archives.loading || !!props.archives.error)
const checking = computed(() => props.status.loading || props.archives.loading)
const reason = computed(() => {
  if (!pending.value) return ''
  if (props.status.error) return '恢复状态读取失败。' + props.status.error
  const file = pending.value
  if (inUse.value.has(file.name)) return '此归档正在用于恢复容器'
  const current = list.value.find(item => item.name === file.name)
  if (!current || current.path !== file.path || current.modifiedAt !== file.modifiedAt || current.sizeBytes !== file.sizeBytes) {
    return '归档文件已变更，请重新选择'
  }
  return ''
})

function restore(archive) {
  if (!disabled.value) go('containers', '?restore=' + encodeURIComponent(archive.name))
}

let trigger
function requestDelete(event, file) {
  if (disabled.value || inUse.value.has(file.name)) return
  trigger = event.currentTarget
  error.value = ''
  pending.value = file
  props.archives.load()
  if (!props.status.loading) props.status.load()
}

async function remove() {
  if (!pending.value || disabled.value || checking.value || reason.value) return
  deleting.value = true
  error.value = ''
  try {
    await api('/lxc/backup-archives', { method: 'DELETE', body: { name: pending.value.name }, timeoutMs: 30000 })
    pending.value = null
    toast('已删除备份归档')
    await props.archives.load()
  } catch (err) {
    error.value = err.message || '删除失败，请刷新后核对文件'
    props.archives.load()
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <section class="panel" aria-labelledby="backup-archives">
    <div class="flex flex-wrap items-center justify-between gap-2 px-[var(--gutter)] py-4">
      <h2 id="backup-archives">
        备份归档 <span v-if="archives.data" class="muted ml-1 text-xs font-normal">{{ list.length }}</span>
      </h2>
      <div v-if="config.error" class="flex items-center gap-2 text-xs text-destructive" role="alert">
        备份目录读取失败。{{ config.error }}
        <Button type="button" variant="outline" size="sm" :disabled="config.loading" @click="config.load">重试</Button>
      </div>
      <div v-else-if="config.data" class="path min-w-0 break-all">
        <Folder :size="14" /><span class="sr-only">备份目录</span>{{ directory }}
        <Tip text="复制备份目录">
          <Button type="button" variant="ghost" size="icon-xs" aria-label="复制备份目录" @click="copyText(directory, '备份目录')"><Copy /></Button>
        </Tip>
      </div>
    </div>
    <div v-if="archives.error" role="alert" class="flex items-center justify-between gap-2 px-[var(--gutter)] pb-4 text-[13px] text-destructive">
      {{ archives.error }}
      <Button type="button" variant="outline" size="sm" :disabled="archives.loading" @click="archives.load">重试</Button>
    </div>
    <p v-else-if="!list.length" role="status" class="muted pb-8 pt-3 text-center text-[13px]">
      {{ archives.loading ? '正在读取归档…' : '备份目录中暂无 .tar.gz 文件' }}
    </p>
    <ul>
      <li v-for="file in list" :key="file.path || file.name">
        <FileText :size="18" class="muted file-icon" />
        <div class="min-w-0 break-all">
          <strong>{{ file.name }}</strong>
          <div v-if="file.path" class="path">
            {{ file.path }}
            <Tip text="复制归档路径">
              <Button type="button" variant="ghost" size="icon-xs" :aria-label="'复制归档路径 ' + file.name"
                @click="copyText(file.path, '归档路径')"><Copy /></Button>
            </Tip>
          </div>
        </div>
        <div class="metadata">
          <span>{{ formatBytes(file.sizeBytes) }}</span>
          <time :datetime="file.modifiedAt">{{ formatTime(file.modifiedAt) }}</time>
        </div>
        <div class="actions">
          <Button type="button" variant="outline" size="sm" :disabled="disabled" :aria-label="'从归档恢复 ' + file.name"
            @click="restore(file)">恢复<ArrowUpRight /></Button>
          <span v-if="inUse.has(file.name)" class="muted px-1 text-xs">恢复中</span>
          <Button v-else type="button" variant="ghost" size="sm" class="text-destructive" aria-haspopup="dialog"
            :disabled="disabled" :aria-label="'删除归档 ' + file.name" @click="requestDelete($event, file)">删除</Button>
        </div>
      </li>
    </ul>
  </section>

  <Dialog :open="!!pending" @update:open="open => { if (!open && !deleting) pending = null }">
    <DialogContent v-if="pending" :show-close-button="!deleting" class="grid-cols-1 sm:max-w-md [overflow-wrap:anywhere]"
      @close-auto-focus.prevent="trigger?.focus()">
      <DialogHeader>
        <DialogTitle>删除备份归档？</DialogTitle>
        <DialogDescription>将永久删除 <strong class="text-foreground">{{ pending.name }}</strong>，此操作无法撤销。</DialogDescription>
      </DialogHeader>
      <div class="muted text-[13px]">
        <p class="break-all">{{ pending.path }}</p>
        {{ formatBytes(pending.sizeBytes) }} · {{ formatTime(pending.modifiedAt) }}
      </div>
      <p v-if="!deleting && checking" role="status" class="muted text-[13px]">正在核对归档和恢复任务…</p>
      <p v-else-if="!deleting && (reason || error || archives.error)" role="alert" class="text-destructive text-[13px]">
        {{ reason || error || archives.error }}
      </p>
      <DialogFooter>
        <Button type="button" variant="outline" :disabled="deleting" @click="pending = null">取消</Button>
        <Button type="button" variant="destructive" :disabled="disabled || checking || !!reason" @click="remove">
          {{ deleting ? '删除中…' : '确认删除' }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
li,.path,.metadata,.actions { display:flex; gap:6px; align-items:center; }
li { display:grid; grid-template-columns:auto minmax(0,1fr) auto 137px; gap:16px;
  padding:13px var(--gutter); border-top:1px solid var(--line); font-size:13px; }
.path,time { font-size:12px; color:var(--muted); }
.metadata { flex-direction:column; align-items:flex-end; gap:3px; }
.actions { justify-content:flex-end; }
@container storage (width < 700px) {
  li { grid-template-columns:minmax(0,1fr) auto; gap:7px 10px; }
  .file-icon { display:none; }
  .metadata { flex-flow:row wrap; align-items:center; gap:8px; font-size:12px; }
  .actions { grid-column:2; grid-row:1/3; }
}
@container storage (width < 500px) {
  li > div:first-of-type { grid-column:1/-1; }
  .actions { grid-row:2; }
}
</style>
