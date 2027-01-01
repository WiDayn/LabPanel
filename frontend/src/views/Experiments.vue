<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import {
  ArrowLeft, ChevronRight, Copy, Eye, FileCode2, FlaskConical, Inbox, LoaderCircle,
  Search, SlidersHorizontal, X,
} from 'lucide-vue-next'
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
  go, jobs, navigation, refreshError, reporting, reportStatus, reportUrl,
  running, statusLabel, target,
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
const prompt = computed(() => {
  const url = reportUrl.value
  return url ? '请在实验所在的容器内直连 ' + url + ' 获取接入规范，自行选择注册和上报方式。名称使用小写的“项目-任务-变体”，按真实流程列出阶段和 Step 序号，填写容器内实际进程和路径。保持已有实验运行，持续上报进度，结束后核对状态并反馈实验 ID 和结果路径。' : ''
})
const reference = ref('')
const skill = ref('')
const fetching = ref(false)
const skillError = ref('')
const content = computed(() => reference.value === 'Skill' ? skill.value : prompt.value)
async function showReference(name) {
  reference.value = name
  if (name !== 'Skill' || fetching.value || skill.value) return
  fetching.value = true
  skillError.value = ''
  try {
    const text = await api('/experiments/skill')
    if (typeof text !== 'string' || !text.trim()) throw new Error('服务端未返回接入规范')
    skill.value = text
  } catch (err) {
    skillError.value = err.message || '无法读取 Skill'
  } finally {
    fetching.value = false
  }
}

const filterOpen = ref(false)
const container = ref('*')
const state = ref('*')
const query = ref('')
const group = ref(running.value.length ? 'running' : 'all')
const queue = ref(null)
const detail = ref(null)
const label = job => job.state || statusLabel[job.status]
const active = job => ['running', 'stale'].includes(job.status)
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
  return [
    { id: 'running', label: '进行中', list: all.filter(active) },
    { id: 'ended', label: '已结束', list: all.filter(job => !active(job)) },
    { id: 'all', label: '全部', list: all },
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
        <Button variant="outline" @click="showReference('Skill')"><FileCode2 />查看 Skill</Button>
        <div class="split">
          <Button :disabled="!prompt" @click="copyText(prompt,'Prompt')"><Copy />复制 Prompt</Button>
          <Tip text="查看 Prompt">
            <Button size="icon" aria-label="查看 Prompt" @click="showReference('Prompt')"><Eye /></Button>
          </Tip>
        </div>
      </div>
    </header>

    <section v-if="!jobs.length && loadFailed" class="empty welcome panel">
      <Inbox :size="24" /><h2>暂时无法读取实验</h2>
      <p>连接恢复后，实验列表会自动更新。</p>
    </section>
    <section v-else-if="!jobs.length" class="empty welcome panel">
      <span class="glyph"><FlaskConical :size="26" /></span>
      <h2>{{ reporting ? '等待容器注册实验' : '暂无实验记录' }}</h2>
      <p v-if="reportState.ready">将 Prompt 交给实验容器内的 Agent。注册后，阶段进度和关联进程会自动显示在这里。</p>
      <p v-else-if="reportStatus.enabled === false">在系统设置中开启实验上报，然后从实验所在的容器注册任务。</p>
      <p v-else>请在系统设置中检查上报服务。容器注册实验后，看板会自动更新。</p>
      <Button v-if="reportState.ready" variant="outline" @click="showReference('Prompt')">查看接入 Prompt <ChevronRight /></Button>
      <Button v-else variant="outline" @click="go('settings')">前往系统设置 <ChevronRight /></Button>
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
                <SlidersHorizontal />筛选<span v-if="filterCount">{{ filterCount }}</span>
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
          <button v-for="j in visible" :key="j.id" class="job" :class="[j.color,j.status]"
            :aria-pressed="j.id===selected?.id" @click="openJob(j.id)">
            <span class="monogram">{{ j.initials }}</span>
            <span class="job-info">
              <span class="job-title"><strong class="truncate">{{ j.name }}</strong><span>{{ label(j) }}</span></span>
              <span class="job-sub">
                <span class="truncate">{{ j.container }}</span>
                <i>·</i><span v-if="j.step">{{ j.step }}<template v-if="j.total">/{{ j.total }}</template></span>
                <span class="truncate">{{ j.stage }}</span>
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
          <FlaskConical :size="24" />调整筛选条件后查看实验详情
        </div>
      </div>
    </div>

    <Dialog :open="!!reference" @update:open="!$event && (reference='')">
      <DialogContent class="sm:max-w-xl">
        <DialogTitle>{{ reference === 'Skill' ? 'SKILL.md' : '接入 Prompt' }}</DialogTitle>
        <DialogDescription>在实验所在的容器内直连上报服务。{{ reportState.text }}。</DialogDescription>
        <div v-if="reference === 'Skill' && fetching" role="status" class="flex items-center gap-2 muted">
          <LoaderCircle :size="16" class="animate-spin" />正在读取接入规范…
        </div>
        <div v-else-if="reference === 'Skill' && skillError" role="alert" class="skill-error">
          {{ skillError }}<Button size="sm" variant="outline" @click="showReference('Skill')">重试</Button>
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
.report i { width:6px; height:6px; border-radius:50%; background:currentColor; box-shadow:0 0 0 3px #c38b271c; }
.report.ready { color:var(--muted); }
.report.ready i { background:#22a276; box-shadow:0 0 0 3px #23aa7c1c; }
.report:hover { color:var(--accent); }
.report svg { margin-left:-4px; }
.tools { gap:10px; }
.split { border-radius:30px; background:#1f2024; box-shadow:0 1px 3px #20212415; }
.split [data-slot=button]:first-child { border-radius:30px 0 0 30px; border-right:none; box-shadow:none; padding-inline:15px 12px; }
.split [data-slot=button][data-size=icon] { border-radius:0 30px 30px 0; height:36px; width:36px; box-shadow:none; border-left-color:#ffffff36; padding-right:2px; }
.split [data-slot=button]:focus-visible { z-index:1; }
.workspace { display:grid; grid-template-columns:clamp(300px,36%,466px) minmax(0,1fr); gap:18px; }
.collection { display:grid; grid-template-rows:36px 36px minmax(0,1fr); gap:12px; height:var(--available); min-width:0; }
.search-tools { gap:8px; }
.search { min-width:0; flex:1; position:relative; color:var(--muted); }
.search > svg,.search button { position:absolute; top:50%; translate:0 -50%; }
.search > svg { left:12px; pointer-events:none; }
.search button { right:5px; }
.search [data-slot=input] { border-radius:24px; padding-inline:34px 31px; color:var(--text); font-size:13px; }
.filter.filtered { background:var(--mint); color:var(--accent); border-color:#acd3dc; }
.tabs { position:relative; background:#f1f2f5; border:1px solid #e5e6ea; border-radius:24px; padding:2px; isolation:isolate; }
.tabs > span { position:absolute; width:calc((100% - 4px)/3); height:calc(100% - 4px); z-index:-1; background:#fff; border-radius:19px; box-shadow:0 1px 4px #19263513, 0 0 0 1px #1526350a; transition:transform .25s var(--ease); }
.tabs button { width:33.333%; height:100%; font-size:13px; color:#555b63; border-radius:18px; display:flex; align-items:center; justify-content:center; gap:6px; }
.tabs button[aria-pressed=true] { color:#181a1e; font-weight:560; }
.tabs button[aria-pressed=true] span { color:var(--accent); }
.tabs button span { font-size:12px; }
.queue { display:flex; flex-direction:column; background:#f4f5f7; border-radius:17px; border:1px solid #e4e6eb; min-height:0; padding:3px; overflow:auto; }
.job { gap:12px; flex-shrink:0; border-radius:14px; position:relative; border:1px solid transparent; text-align:left; padding:clamp(8px,4.3vh - 24px,23px) 15px; align-items:flex-start; min-height:calc((var(--available) - 115px)/6); --fill:#879dab; --track:#e1e5e9; }
.job:not(:first-child)::before { content:''; position:absolute; left:16px; right:16px; top:-1px; height:1px; background:#e7e9ed; }
.job:hover { background:#ffffff90; }
.job[aria-pressed=true] { background:white; border-color:#acd3dc; box-shadow:0 0 0 2px #3aa3b010,0 5px 15px #1b657c0c; z-index:1; --track:#dcedf1; }
.job[aria-pressed=true]::before,.job[aria-pressed=true]+.job::before { display:none; }
.monogram { width:33px; height:33px; flex:none; display:grid; place-items:center; font-weight:590; font-size:11.5px; letter-spacing:-.015em; border-radius:50%; background:var(--wash); color:var(--ink); margin-top:clamp(0px,1.5vh - 10px,9px); }
.cyan { --wash:#dcf3f7; --ink:#186879; }
.amber { --wash:#fbead9; --ink:#8d5024; }
.violet { --wash:#eae5f9; --ink:#68528d; }
.blue { --wash:#e2eafb; --ink:#405f94; }
.green { --wash:#dff1e5; --ink:#316a4d; }
.rose { --wash:#fae5e9; --ink:#8f4c61; }
.job-info { display:flex; flex-direction:column; min-width:0; flex:1; align-self:stretch; justify-content:center; }
.job-title { justify-content:space-between; gap:8px; }
.job-title strong { font-weight:560; font-size:14px; letter-spacing:-.025em; }
.job-title > span { font-size:12px; color:var(--state-ink,#555e6a); flex-shrink:0; }
.job.running { --state-ink:var(--accent); --fill:var(--teal); }
.job.failed { --state-ink:var(--danger); --fill:#d9878d; }
.job.done { --state-ink:var(--green); --fill:#60ac90; }
.job.stale { --state-ink:#946110; --fill:#d6a457; }
.job-sub { font-size:12px; color:#626a76; gap:6px; margin-top:3px; white-space:nowrap; }
.job-sub i { font-style:normal; }
.job-sub > span:first-child { max-width:45%; }
.job-bottom { margin-top:clamp(6px,3.3vh - 18px,16px); font-size:11.5px; color:#606875; }
.job[aria-pressed=true] .job-bottom { color:var(--state-ink,#555e6a); }
.inspector { min-width:0; outline:none; }
.empty { min-height:240px; height:100%; display:flex; flex-direction:column; align-items:center; justify-content:center; gap:12px; color:var(--muted); }
.welcome { min-height:clamp(350px,64dvh,710px); gap:14px; padding:24px; text-align:center; }
.welcome .glyph { height:54px; width:54px; justify-content:center; color:var(--accent); background:var(--mint); border-radius:18px; }
.welcome h2 { color:var(--text); font-size:18px; letter-spacing:-.02em; }
.welcome p { max-width:26em; line-height:1.8; text-wrap:balance; }
.welcome button { margin-top:6px; }
.next,.return { display:none; }
.skill-error { justify-content:space-between; color:var(--danger); gap:8px; overflow-wrap:anywhere; }
.ref-text { width:100%; min-width:0; max-height:52dvh; padding:14px; background:var(--soft); border:1px solid var(--line); border-radius:10px; font-size:13px; line-height:1.7; white-space:pre-wrap; overflow-wrap:anywhere; overflow:auto; }
@container (width < 940px) {
  .workspace { gap:12px; grid-template-columns:minmax(280px,35%) minmax(0,1fr); }
  .job { gap:8px; padding-inline:10px; }
  .monogram { width:29px; height:29px; font-size:10.5px; }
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
