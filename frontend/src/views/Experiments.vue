<script setup>
import { computed, nextTick, onMounted, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import {
  ArrowLeft, ChevronRight, Copy, Eye, CodeDocument, Flask, Inbox, Spinner,
  Search, Sliders, X,
} from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import Choice from '@/components/Choice.vue'
import ExperimentDetail from '@/components/ExperimentDetail.vue'
import ExperimentTrend from '@/components/ExperimentTrend.vue'
import Tip from '@/components/Tip.vue'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'
import {
  clock, experimentTime, go, jobs, liveEstimate, navigation, refreshError, reporting, reportStatus,
  statusLabel, target,
} from '@/lib/lab'

const errors = computed(() => refreshError.value.split('、'))
const loadFailed = computed(() => errors.value.includes('实验'))
const reportState = computed(() => {
  const status = reportStatus.value
  if (status.enabled == null || errors.value.includes('上报')) return { text: '上报状态未知' }
  if (!reporting.value) return { text: '上报已关闭' }
  if (status.error || status.listening === false || status.dns === false || status.health === false) return { text: '上报异常' }
  return { text: '上报已开启', ready: true }
})
const reference = ref('')
const guides = shallowRef(null)
const prompt = computed(() => guides.value?.prompt)
const content = computed(() => reference.value === 'Skill' ? guides.value?.skill : prompt.value)
const guideKey = 'labpanel:preview:instructions'
const fetching = ref(false)
const guideError = ref('')
const lifetime = new AbortController()
let syncTimer

// Always fetch on entry. Only use a validator from a bundle verified in this
// session, so editing an old local copy cannot make it the source of a prompt.
async function syncGuides() {
  if (fetching.value || document.hidden) return
  fetching.value = true
  guideError.value = ''
  try {
    const revision = guides.value?.revision
    const data = await api('/experiments/instructions', {
      signal: lifetime.signal, ifNoneMatch: revision && '"' + revision + '"',
    })
    if (lifetime.signal.aborted) return
    if (data) {
      if (!data.prompt?.trim() || !data.skill?.trim() || !/^[a-f0-9]{64}$/.test(data.revision)) {
        throw new Error('接入规范不完整')
      }
      guides.value = data
    }
    if (!guides.value) throw new Error('未收到接入规范')
    const raw = JSON.stringify(guides.value)
    try {
      if (localStorage.getItem(guideKey) !== raw) localStorage.setItem(guideKey, raw)
    } catch { /* Restricted storage still permits a session-only copy. */ }
  } catch (err) {
    if (!lifetime.signal.aborted) guideError.value = err.message
  } finally {
    fetching.value = false
  }
}

function showReference(name) {
  reference.value = name
  syncGuides()
}
function onStorage(event) {
  if (!event.key || event.key === guideKey) syncGuides()
}
onMounted(() => {
  syncGuides()
  syncTimer = setInterval(syncGuides, 60000)
  document.addEventListener('visibilitychange', syncGuides)
  window.addEventListener('storage', onStorage)
})
onBeforeUnmount(() => {
  lifetime.abort()
  clearInterval(syncTimer)
  document.removeEventListener('visibilitychange', syncGuides)
  window.removeEventListener('storage', onStorage)
})

const filterOpen = ref(false)
const container = ref('*')
const state = ref('*')
const query = ref('')
const group = ref('all')
const queue = ref(null)
const detail = ref(null)
const label = job => job.state || statusLabel[job.status]
const active = job => ['running', 'stale'].includes(job.status)
function deviceText(job) {
  const indices = job.gpus.map(card => card.index)
  if (!indices.length) return ''
  return indices.length > 3 ? indices.length + ' 张 GPU' : 'GPU ' + indices.join(', ')
}
function dueTime(job) {
  if (!job.eta) return ''
  const at = experimentTime(job)
  if (!liveEstimate(job, at) || job.eta <= at) return ''
  const date = new Date(job.eta)
  const today = new Date(at)
  if (date.getFullYear() !== today.getFullYear()) return date.getFullYear()+'/'+(date.getMonth()+1)+'/'+date.getDate()
  const prefix = date.toDateString() === today.toDateString() ? '' : (date.getMonth()+1)+'/'+date.getDate()+' '
  return prefix + clock(job.eta)
}
const term = computed(() => query.value.trim().toLowerCase())
function choices(all, field) {
  return [{ value: '*', label: all }, ...Array.from(new Set(jobs.value.map(field).filter(Boolean)), value => ({ value, label: value }))]
}
const containerOptions = computed(() => choices('全部容器', job => job.container))
const stateOptions = computed(() => choices('全部状态', label))
const filterCount = computed(() => Number(container.value !== '*') + Number(state.value !== '*'))
function matches(job) {
  if (container.value !== '*' && job.container !== container.value) return false
  if (state.value !== '*' && label(job) !== state.value) return false
  return !term.value || ['#' + job.id, job.name, job.container, job.dir, job.output, job.log, job.note, job.source, ...job.stages]
    .some(value => value?.toLowerCase().includes(term.value))
}
const groups = computed(() => {
  const all = jobs.value.filter(matches)
  const live = all.filter(active)
  const finished = all.filter(job => !active(job))
  return [
    { id: 'all', label: '全部', list: [...live, ...finished] },
    { id: 'running', label: '进行中', list: live },
    { id: 'ended', label: '已结束', list: finished },
  ]
})
const visible = computed(() => groups.value.find(item => item.id === group.value).list)
const current = computed(() => jobs.value.find(job => job.id === target.value))
const selected = computed(() => target.value ? current.value : visible.value[0])

function showGroup(id) {
  group.value = id
  if (target.value) go('experiments')
  if (queue.value) queue.value.scrollTop = 0
}
function resetFilters() {
  container.value = state.value = '*'
  query.value = ''
  filterOpen.value = false
  showGroup('all')
}
function revealCurrent([route], [previousRoute]) {
  const job = current.value
  if (!job) return
  if (container.value !== '*' && container.value !== job.container) container.value = '*'
  if (state.value !== '*' && state.value !== label(job)) state.value = '*'
  if (!matches(job)) query.value = ''
  if (group.value !== 'all') group.value = active(job) ? 'running' : 'ended'
  if (previousRoute === route) return
  nextTick(() => {
    if (queue.value?.offsetWidth) {
      queue.value.querySelector('[aria-pressed=true]')?.scrollIntoView({ block:'nearest' })
    } else {
      detail.value?.closest('main')?.scrollTo(0, 0)
      detail.value?.focus({ preventScroll: true })
    }
  })
}
watch([navigation, () => current.value?.status, () => current.value && matches(current.value)], revealCurrent, { immediate: true })
function changeFilter(field, value) {
  if (field === 'container') container.value = value
  else if (field === 'state') state.value = value
  else query.value = value
  showGroup(field === 'state' || field === 'query' ? 'all' : group.value)
}
function openJob(id) {
  if (target.value !== id) go('experiments', id)
}
</script>

<template>
  <div class="experiments" :class="{ 'show-detail': !!current }">
    <header class="page-head">
      <div class="page-title">
        <button class="return icon-btn" aria-label="返回实验列表" @click="go('experiments')"><ArrowLeft :size="18" /></button>
        <h1>实验看板</h1>
        <button class="report" :class="{ready:reportState.ready}" @click="go('settings')">
          <i></i>{{ reportState.text }}<ChevronRight :size="13" />
        </button>
      </div>
      <div class="tools">
        <Button variant="outline" @click="showReference('Skill')"><CodeDocument />查看 Skill</Button>
        <div class="split">
          <Button v-if="!prompt && guideError" @click="syncGuides">重试获取 Prompt</Button>
          <Button v-else :disabled="!prompt" @click="copyText(prompt,'Prompt')"><Copy />复制 Prompt</Button>
          <Tip text="查看 Prompt">
            <Button size="icon" aria-label="查看 Prompt" @click="showReference('Prompt')"><Eye /></Button>
          </Tip>
        </div>
      </div>
    </header>

    <section v-if="!jobs.length && loadFailed" class="empty welcome panel" role="status">
      <Inbox :size="24" /><h2>暂时无法读取实验</h2>
    </section>
    <section v-else-if="!jobs.length" class="empty welcome panel">
      <span class="glyph"><Flask :size="26" /></span>
      <h2>{{ reporting ? '等待容器注册实验' : '暂无实验记录' }}</h2>
      <p v-if="reportState.ready">复制 Prompt，交给实验容器里的 Agent 注册任务。</p>
      <Button v-else variant="outline" @click="go('settings')">检查上报设置 <ChevronRight /></Button>
    </section>
    <div v-else class="workspace">
      <section class="collection" aria-label="实验列表">
        <div class="search-tools">
          <div class="search">
            <Search :size="15" />
            <Input type="search" aria-label="搜索实验" placeholder="搜索实验、路径或备注" :model-value="query"
              @update:model-value="changeFilter('query', $event)" @keydown.esc="changeFilter('query','')" />
            <button v-if="query" class="icon-btn" aria-label="清除搜索" @click="changeFilter('query','')"><X :size="14" /></button>
          </div>
          <Popover v-model:open="filterOpen">
            <PopoverTrigger as-child>
              <Button class="filter" variant="outline" aria-label="筛选容器和实验状态" :class="{filtered:filterCount}">
                <Sliders />筛选<span v-if="filterCount">{{ filterCount }}</span>
              </Button>
            </PopoverTrigger>
            <PopoverContent align="end" class="grid w-64 gap-3">
              <div class="flex items-center justify-between"><h3>筛选实验</h3>
                <Button size="sm" variant="ghost" @click="resetFilters">重置</Button>
              </div>
              <Choice class="w-full" :model-value="container" :options="containerOptions" label="实验容器"
                @update:model-value="changeFilter('container', $event)" />
              <Choice class="w-full" :model-value="state" :options="stateOptions" label="实验状态"
                @update:model-value="changeFilter('state', $event)" />
              <Button size="sm" @click="filterOpen=false">查看 {{ visible.length }} 个实验</Button>
            </PopoverContent>
          </Popover>
        </div>
        <div class="tabs" role="group" aria-label="实验状态">
          <span :style="{transform:'translateX('+groups.findIndex(g=>g.id===group)*100+'%)'}"></span>
          <button v-for="item in groups" :key="item.id" :aria-pressed="group===item.id" @click="showGroup(item.id)">
            {{ item.label }} <span>{{ item.list.length }}</span>
          </button>
        </div>
        <div ref="queue" class="queue">
          <button v-for="j in visible" :key="j.id" class="job" :class="j.status"
            :aria-pressed="j.id===selected?.id" @click="openJob(j.id)">
            <span class="job-info">
              <span class="job-title">
                <small>#{{ j.id }}</small>
                <Tip :text="j.name"><strong class="truncate">{{ j.name }}</strong></Tip>
                <span><time v-if="dueTime(j)" class="due">
                  预计 {{ dueTime(j) }}
                </time>{{ label(j) }}</span>
              </span>
              <span class="job-sub">
                <span class="truncate">{{ j.container }}</span>
                <i v-if="j.container && (j.stage || j.step)">·</i><span v-if="j.step">Step {{ j.step }}<template v-if="j.total">/{{ j.total }}</template></span>
                <span class="truncate">{{ j.stage }}</span>
                <span v-if="j.gpus.length" class="device">{{ deviceText(j) }}</span>
              </span>
              <ExperimentTrend class="job-bottom" compact :job="j" />
            </span>
            <ChevronRight class="next" :size="14" />
          </button>
          <div v-if="!visible.length" class="empty">
            <Inbox :size="25" /><span>没有匹配的实验</span>
            <Button size="sm" variant="outline" @click="resetFilters">查看全部</Button>
          </div>
        </div>
      </section>
      <div class="inspector" ref="detail" tabindex="-1">
        <ExperimentDetail v-if="selected" :key="selected.id" :job="selected" @edit="openJob" />
        <div v-else-if="target" class="empty panel">
          <Inbox :size="24" />未找到该实验
          <Button size="sm" variant="outline" @click="resetFilters">查看全部</Button>
        </div>
        <div v-else class="empty panel">
          <Flask :size="24" />调整筛选条件后查看实验详情
        </div>
      </div>
    </div>

    <Dialog :open="!!reference" @update:open="!$event && (reference='')">
      <DialogContent class="sm:max-w-xl">
        <DialogTitle>{{ reference === 'Skill' ? 'SKILL.md' : '接入 Prompt' }}</DialogTitle>
        <DialogDescription>在实验所在的容器内直连上报服务。{{ reportState.text }}。<span v-if="content && guideError">同步失败，显示上次有效版本。</span></DialogDescription>
        <div v-if="!content && fetching" role="status" class="flex items-center gap-2 muted">
          <Spinner :size="16" class="animate-spin" />正在读取接入规范…
        </div>
        <div v-else-if="!content && guideError" role="alert" class="skill-error">
          {{ guideError }}<Button size="sm" variant="outline" @click="syncGuides">重试</Button>
        </div>
        <pre v-else tabindex="0" :aria-label="reference + ' 原文'" class="ref-text">{{ content || '上报地址不可用' }}</pre>
        <div class="flex flex-wrap justify-between gap-2">
          <Button variant="outline" @click="showReference(reference==='Skill' ? 'Prompt' : 'Skill')">
            查看 {{ reference==='Skill' ? 'Prompt' : 'Skill' }}
          </Button>
          <Button :disabled="!content" @click="copyText(content,reference)"><Copy />复制 {{ reference }}</Button>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.experiments { container-type:inline-size; --available:clamp(618px,100dvh - 118px,935px); }
.page-title,.report,.tools,.split,.search-tools,.tabs,.job,.job-title,.job-sub,.skill-error { display:flex; align-items:center; }
.page-title { gap:15px; }
.report { gap:7px; color:#946110; font-size:12px; }
.report i { width:6px; height:6px; border-radius:50%; background:currentColor;  }
.report.ready { color:var(--muted); }
.report.ready i { background:#22a276;  }
.report:hover { color:var(--accent); }
.report svg { margin-left:-4px; }
.tools { gap:10px; }
.split { border-radius:var(--control-radius); box-shadow:var(--shadow); }
.split [data-slot=button]:first-child { border-radius:8px 0 0 8px; border-right:none; box-shadow:none; padding-inline:15px 12px; }
.split [data-slot=button][data-size=icon] { border-radius:0 8px 8px 0; height:36px; width:36px; box-shadow:none; border-left-color:#ffffff36; padding-right:2px; }
.split [data-slot=button]:focus-visible { z-index:1; }
.workspace { display:grid; grid-template-columns:clamp(300px,36%,466px) minmax(0,1fr); gap:18px; }
.collection { display:grid; grid-template-rows:36px 36px minmax(0,1fr); gap:12px; height:var(--available); min-width:0; }
.search-tools { gap:8px; }
.search { min-width:0; flex:1; position:relative; color:var(--muted); }
.search > svg,.search button { position:absolute; top:50%; translate:0 -50%; }
.search > svg { left:12px; pointer-events:none; }
.search button { right:5px; }
.search [data-slot=input] { padding-inline:34px 31px; color:var(--text); font-size:13px; }
.filter.filtered { background:var(--mint); color:var(--accent); border-color:#acd3dc; }
.tabs { position:relative; background:#f1f2f5; border:1px solid #e5e6ea; border-radius:9px; padding:2px; isolation:isolate; }
.tabs > span { position:absolute; width:calc((100% - 4px)/3); height:calc(100% - 4px); z-index:-1; background:#fff; border-radius:7px; box-shadow:var(--shadow); transition:transform .25s var(--ease); }
.tabs button { width:33.333%; height:100%; font-size:13px; color:#555b63; border-radius:7px; display:flex; align-items:center; justify-content:center; gap:6px; }
.tabs button[aria-pressed=true] { color:#181a1e; font-weight:560; }
.tabs button[aria-pressed=true] span { color:var(--accent); }
.tabs button span { font-size:12px; }
.queue { display:flex; flex-direction:column; background:#fafbfc; border-radius:10px; border:1px solid var(--line); min-height:0; max-height:100%; align-self:start; overflow:auto; }
.job { gap:12px; flex-shrink:0; position:relative; border:1px solid transparent; text-align:left; padding:13px 15px; align-items:flex-start; --fill:#879dab; --track:#e1e5e9; }
.job:focus-visible { outline-offset:-3px; }
.job:not(:first-child)::before { content:''; position:absolute; left:16px; right:16px; top:-1px; height:1px; background:#e7e9ed; }
.job:hover { background:#ffffff90; }
.job[aria-pressed=true] { background:#eef8fa; box-shadow:inset 3px 0 var(--accent); z-index:1; --track:#d8e9ed; }
.job[aria-pressed=true]::before,.job[aria-pressed=true]+.job::before { display:none; }
.job-info { display:flex; flex-direction:column; min-width:0; flex:1; align-self:stretch; justify-content:center; }
.job-title { gap:7px; }
.job-title small { color:var(--muted); font-size:12px; }
.job-title strong { font-weight:560; font-size:14px; letter-spacing:-.025em; }
.job-title > span { margin-left:auto; font-size:12px; color:var(--state-ink,#555e6a); flex-shrink:0; }
.due { color:var(--muted); margin-right:8px; }
.job.running { --state-ink:var(--accent); --fill:var(--teal); }
.job.failed { --state-ink:var(--danger); --fill:#d9878d; }
.job.done { --state-ink:var(--green); --fill:#60ac90; }
.job.stale { --state-ink:#946110; --fill:#d6a457; }
.job-sub { font-size:12px; color:#626a76; gap:6px; margin-top:3px; white-space:nowrap; }
.job-sub i { font-style:normal; }
.job-sub > span:first-child { max-width:42%; }
.job-sub .device { margin-left:auto; font-size:11.5px; }
.job-bottom { margin-top:clamp(6px,3.3vh - 18px,16px); font-size:11.5px; color:#606875; }
.job[aria-pressed=true] .job-bottom { color:var(--state-ink,#555e6a); }
.inspector { min-width:0; outline:none; }
.empty { min-height:240px; height:100%; display:flex; flex-direction:column; align-items:center; justify-content:center; gap:12px; color:var(--muted); }
.welcome { min-height:200px; height:auto; gap:10px; padding:28px; align-items:flex-start; }
.welcome .glyph { height:36px; color:var(--accent); }
.welcome h2 { color:var(--text); font-size:18px; letter-spacing:-.02em; }
.welcome p { max-width:26em; line-height:1.8; text-wrap:balance; }
.welcome button { margin-top:6px; }
.next,.return { display:none; }
.skill-error { justify-content:space-between; color:var(--danger); gap:8px; overflow-wrap:anywhere; }
.ref-text { width:100%; min-width:0; max-height:52dvh; padding:14px; background:var(--soft); border:1px solid var(--line); border-radius:10px; font-size:13px; line-height:1.7; white-space:pre-wrap; overflow-wrap:anywhere; overflow:auto; }
@container (width < 940px) {
  .workspace { gap:12px; grid-template-columns:minmax(280px,35%) minmax(0,1fr); }
  .job { gap:8px; padding-inline:10px; }
  .job-title strong { font-size:13px; }
}
@container (width < 790px) {
  .workspace { display:block; }
  .collection { height:auto; grid-template-rows:36px 36px auto; }
  .inspector,.show-detail .collection,.show-detail .tools { display:none; }
  .show-detail .inspector { display:block; }
  .show-detail .return { display:inline-grid; }
  .job { padding:13px; min-height:87px; gap:11px; }
  .next { display:block; align-self:center; color:#81909c; }
  .job-title strong { font-size:14px; }
  .job[aria-pressed=true] { border-color:transparent; box-shadow:none; background:transparent; }
  .job[aria-pressed=true]+.job::before { display:block; }
}
@media (min-width:840px) and (max-width:1080px) {
  .experiments { --available:clamp(618px,100dvh - 144px,935px); }
  .job { padding-block:clamp(6px,4.3vh - 28px,21px); }
}
@container (width < 535px) {
  .tools,.page-title { width:100%; gap:7px; }
  .tools { justify-content:space-between; }
  .report { margin-left:auto; }
  .tools button { font-size:12px; }
  .search [data-slot=input] { font-size:16px; }
  .search [data-slot=input]::placeholder { font-size:13px; }
}
@container (width < 362px) {
  .tools button:first-child svg,.next { display:none; }
  .job { padding:12px 8px; }
  .job-title strong { font-size:13px; }
}
</style>
