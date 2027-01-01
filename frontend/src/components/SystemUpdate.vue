<script setup>
import { computed, ref, watch } from 'vue'
import {
  ChevronDown, CircleArrowUp, CircleCheck, Copy, Download, Gauge, GitBranch,
  GitCommitHorizontal, Github, LoaderCircle, RefreshCw,
} from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { api } from '@/lib/api'
import Tip from './Tip.vue'
import { copyText } from '@/lib/copy'
import { refresh, toast, versionInfo } from '@/lib/lab'

const sources = [
  { id: 'github', label: 'GitHub' },
  { id: 'gh-proxy-org', label: 'gh-proxy.org' },
  { id: 'gh-proxy', label: 'gh-proxy.com' },
]
const sourceKey = 'labpanel:preview:update-source'

function readSource() {
  try {
    const saved = localStorage.getItem(sourceKey)
    return sources.find(item => item.id === saved) ?? sources[0]
  } catch {
    return sources[0]
  }
}

const source = ref(readSource())
const query = ref('')
const error = ref('')
const checked = ref(null)
const probe = ref(null)
const task = ref(null)
const detailsOpen = ref(false)
const confirmApply = ref(false)
const busy = computed(() => !!query.value)
const branch = computed(() => versionInfo.value.branch || checked.value?.branch)
const branches = computed(() => {
  const items = ['preview', 'main']
  if (branch.value && !items.includes(branch.value)) items.unshift(branch.value)
  return items
})
const version = computed(() => versionInfo.value.version || checked.value?.current?.version)
const commit = computed(() => versionInfo.value.commit || checked.value?.current?.commit)
const commitDate = computed(() => versionInfo.value.commitDate || checked.value?.current?.commitDate)
const remote = computed(() => checked.value || (probe.value?.reachable ? probe.value : null))
const latency = computed(() => {
  if (!probe.value) return '未测速'
  if (!probe.value.reachable) return '不可用'
  return probe.value.latencyMs == null ? '—' : probe.value.latencyMs + ' ms'
})

watch([() => versionInfo.value.branch, () => versionInfo.value.commit], ([name, revision]) => {
  if (checked.value && ((name && name !== checked.value.branch) ||
    (revision && revision !== checked.value.current?.commit))) {
    checked.value = null
    confirmApply.value = false
  }
})

function selectSource(item) {
  if (busy.value || item.id === source.value.id) return
  source.value = item
  checked.value = probe.value = null
  error.value = ''
  try {
    localStorage.setItem(sourceKey, item.id)
  } catch {
    toast('浏览器无法保存更新来源，本次选择仍有效', true)
  }
}

async function requestUpdate(action) {
  if (busy.value) return
  if (action === 'apply' && (!confirmApply.value || !checked.value?.hasUpdate)) return
  confirmApply.value = false
  error.value = ''
  query.value = action
  if (action === 'check') checked.value = null
  if (action === 'probe') probe.value = null
  try {
    const result = await api('/system-update/' + action, {
      method: 'POST', body: { source: source.value.id },
    })
    if (action === 'check') {
      if (versionInfo.value.branch && result.branch !== versionInfo.value.branch) {
        error.value = '更新服务检查的是 ' + result.branch + ' 分支，与当前分支不一致。请核对服务器配置。'
        return
      }
      checked.value = result
      if (!probe.value?.reachable) probe.value = null
    } else if (action === 'probe') {
      probe.value = result
      if (!result.reachable) error.value = result.message || '更新来源不可用'
      if (!result.reachable || result.remoteCommit !== checked.value?.remoteCommit) checked.value = null
    } else {
      task.value = { ...result, branch: branch.value, label: source.value.label }
      detailsOpen.value = true
      checked.value = null
      refresh().catch(() => {
        toast('任务已启动，暂时无法刷新版本信息', true)
      })
    }
  } catch (err) {
    error.value = err.message || '更新请求失败，请稍后重试'
  } finally {
    query.value = ''
  }
}
</script>

<template>
  <section class="panel system-update" aria-labelledby="system-update-heading">
    <h2 id="system-update-heading"><RefreshCw :size="16" aria-hidden="true" />系统更新</h2>
    <div class="release">
      <div class="branches" aria-label="版本分支">
        <span v-for="item in branches" :key="item" class="branch" :class="{ current: item === branch }">
          <GitBranch :size="14" aria-hidden="true" /><code>{{ item }}</code>
          {{ item === branch ? '当前分支' : item === 'main' ? '正式分支' : '预览分支' }}
        </span>
      </div>
      <div class="caption">
        <span class="muted">当前版本</span>
        <span role="status" :class="{ latest: checked?.hasUpdate === false }">
          <template v-if="query === 'check'"><LoaderCircle :size="14" class="animate-spin" />正在检查更新…</template>
          <template v-else-if="checked">
            <CircleArrowUp v-if="checked.hasUpdate" :size="14" aria-hidden="true" />
            <CircleCheck v-else :size="14" aria-hidden="true" />{{ checked.message }}
          </template>
        </span>
      </div>
      <strong class="version">{{ version ? 'v' + version : '—' }}</strong>
      <div class="revision">
        <code><GitCommitHorizontal :size="16" aria-hidden="true" />{{ commit && commit !== 'unknown' ? commit : '提交未知' }}</code>
        <time v-if="commitDate && commitDate !== 'unknown'">{{ commitDate }}</time>
      </div>
      <dl>
        <div>
          <dt>远端提交</dt>
          <dd><Tip v-if="remote" :text="remote.remoteCommit"><code tabindex="0">{{ remote.remoteCommitShort || remote.remoteCommit }}</code></Tip><span v-else>未检查</span></dd>
        </div>
        <div>
          <dt>延迟</dt>
          <dd aria-live="polite">{{ query === 'probe' ? '测速中…' : latency }}</dd>
        </div>
      </dl>
    </div>

    <div>
      <h3>更新来源</h3>
      <div class="sources" role="group" aria-label="更新来源">
        <button v-for="item in sources" :key="item.id" type="button"
          :aria-pressed="item.id === source.id" :disabled="busy" @click="selectSource(item)">
          <Github v-if="item.id === 'github'" :size="15" aria-hidden="true" />{{ item.label }}
        </button>
      </div>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="actions">
      <Button type="button" variant="outline" :disabled="busy" @click="requestUpdate('probe')">
        <Gauge aria-hidden="true" />{{ query === 'probe' ? '测速中' : '测速' }}
      </Button>
      <Button type="button" variant="outline" :disabled="busy" @click="requestUpdate('check')">
        {{ query === 'check' ? '检查中…' : '检查更新' }}
      </Button>
      <Button type="button" :disabled="busy || !checked?.hasUpdate" @click="confirmApply = true">
        <Download aria-hidden="true" />{{ query === 'apply' ? '启动中…' : '开始更新' }}
      </Button>
    </div>

    <div v-if="task" class="task">
      <div class="caption">
        <span role="status"><CircleCheck :size="14" aria-hidden="true" />{{ task.message }}</span>
        <Button variant="ghost" size="sm" type="button" :aria-expanded="detailsOpen"
          aria-controls="update-task" @click="detailsOpen = !detailsOpen">
          任务详情<ChevronDown :class="{ flipped: detailsOpen }" aria-hidden="true" />
        </Button>
      </div>
      <div v-show="detailsOpen" id="update-task">
        <p>{{ task.branch }} · {{ task.label }}</p>
        <div v-if="task.command" class="command">
          <code>{{ task.command }}</code>
          <Button type="button" size="sm" variant="outline" @click="copyText(task.command, '查询命令')">
            <Copy aria-hidden="true" />复制查询命令
          </Button>
        </div>
      </div>
    </div>

    <Dialog v-model:open="confirmApply">
      <DialogContent class="sm:max-w-sm">
        <DialogTitle>开始更新系统？</DialogTitle>
        <DialogDescription class="break-words">
          将通过 {{ source.label }} 更新 {{ branch }} 分支，检查到的远端提交为 {{ checked?.remoteCommitShort }}。服务重启时，面板会短暂断开连接。
        </DialogDescription>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="confirmApply = false">取消</Button>
          <Button :disabled="busy || !checked?.hasUpdate" @click="requestUpdate('apply')">确认更新</Button>
        </div>
      </DialogContent>
    </Dialog>
  </section>
</template>

<style scoped>
.system-update { display:flex; flex-direction:column; min-width:0; padding:20px; gap:16px; font-size:13px; container-type:inline-size; overflow-wrap:anywhere; }
h2, .caption, [role=status], .revision, .revision code, dl div, .sources button, .actions, .command { display:flex; align-items:center; }
.caption, .command, .revision { justify-content:space-between; gap:8px; }
.caption, code, dl, .hint, .revision, .task, [role=alert] { font-size:12px; }
.hint, .task, .revision, dt, .branch { color:var(--muted); }
h2 { gap:9px; font-size:16px; font-weight:600; letter-spacing:-.02em; }
.release { background:#f7f8fa; border:1px solid #ebedf0; border-radius:12px; padding:14px 16px; }
.branches, .branch { display:flex; align-items:center; gap:6px; font-size:12px; }
.branches { flex-wrap:wrap; margin-bottom:13px; padding-bottom:12px; border-bottom:1px solid var(--line); gap:6px 20px; }
.branch code { font-family:inherit; font-size:13px; color:#434b57; font-weight:570; }
.branch.current, .branch.current code { color:#096f81; }
.branch.current { border-radius:7px; background:#e1f3f6; padding:4px 8px; }
.caption, .revision { flex-wrap:wrap; }
[role=status] { gap:5px; color:var(--accent); font-weight:520; }
[role=status].latest { color:var(--green); }
[role=alert] { color:var(--danger); }
.version { display:block; margin:4px 0 8px; font-size:26px; font-weight:560; line-height:1.25; letter-spacing:-.045em; }
.revision code { gap:5px; }
dl { display:grid; grid-template-columns:1.3fr 1fr; margin-top:12px; padding-top:12px; border-top:1px solid var(--line); }
dl div { gap:4px 10px; flex-wrap:wrap; }
dl div + div { border-left:1px solid var(--line); padding-left:18px; }
dd { font-weight:510; }
.sources { display:grid; grid-template-columns:.85fr 1fr 1fr; padding:4px; gap:2px; margin-top:8px; border-radius:11px; background:var(--soft); }
.sources button { justify-content:center; gap:6px; height:33px; border-radius:8px; color:var(--muted); font-weight:500; white-space:nowrap; }
.sources button:hover:enabled { color:var(--text); }
.sources button[aria-pressed=true] { color:var(--text); background:white; box-shadow:0 1px 3px #1922331a,0 0 0 1px #19223308; }
.actions { gap:8px; }
.actions button:first-child { margin-right:auto; }
.task { border-top:1px solid var(--line); padding-top:10px; }
.flipped { transform:rotate(180deg); }
.command { margin-top:8px; flex-wrap:wrap; }
.command code { color:var(--text); user-select:all; }
@container (max-width: 343px) {
  .release { padding:12px; }
  .branches { gap:6px 12px; }
  .branch { gap:4px; font-size:11px; }
  .branch code { font-size:12px; }
  .version { font-size:22px; }
  dl div { gap:3px; flex-direction:column; align-items:flex-start; }
  dl div + div { padding-left:10px; }
  .sources { grid-template-columns:.65fr 1fr 1.06fr; font-size:12px; }
  .sources svg { display:none; }
  .actions { display:grid; grid-template-columns:.75fr 1fr 1fr; gap:6px; }
  .actions button { padding-inline:3px; font-size:12px; gap:4px; }
  .actions button:first-child { margin-right:0; }
}
@container (max-width: 260px) {
  .sources, .actions { grid-template-columns:minmax(0,1fr); }
}
@media (max-width: 640px) {
  .system-update { padding:16px; }
}
</style>
