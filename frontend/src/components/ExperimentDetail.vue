<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import {
  ArrowUpRight, Box, Check, ChevronDown, ChevronRight, Clock, Copy, FileText, Folder, Gpu, Info,
  Pencil, Timer, X,
} from '@/icons'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Popover, PopoverTrigger, PopoverContent } from '@/components/ui/popover'
import { containers, duration, go, gpus, now, statusLabel, toast, updateNote } from '@/lib/lab'
import { copyText } from '@/lib/copy'
import { cardColor, formatMemory } from '@/lib/telemetry'
import ExperimentTrend from './ExperimentTrend.vue'
import Tip from './Tip.vue'

const props = defineProps({ job: { type: Object, required: true } })
const emit = defineEmits(['edit'])
const live = computed(() => ['running', 'stale'].includes(props.job.status))
const exited = computed(() => props.job.status === 'exited' || props.job.state === '已退出')
const memoryTotal = computed(() => {
  const cards = props.job.gpus
  if (!cards.length || cards.some(card => !Number.isFinite(card.usedMemoryMiB))) return props.job.memory || '—'
  return formatMemory(cards.reduce((sum,card) => sum + card.usedMemoryMiB,0)/1024)
})
const hasContainer = computed(() => containers.value.some(c => c.name === props.job.container))
const paths = computed(() => [
  ['工作目录', props.job.cwd || props.job.dir],
  ['输出目录', props.job.output],
  ['日志文件', props.job.log],
].filter(([, path]) => path))

const dateFormat = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  second: '2-digit', hourCycle: 'h23',
})
function timestamp(ms) {
  return ms > 0 && Number.isFinite(ms) ? dateFormat.format(ms) : '—'
}

// Use the server clock as the baseline even if the browser clock differs.
const sampledAt = ref(now.value)
watch(() => props.job.serverTime, () => { sampledAt.value = now.value })
const serverNow = computed(() => props.job.serverTime
  ? props.job.serverTime * 1000 + Math.max(0, now.value - sampledAt.value)
  : now.value)
const elapsed = computed(() => {
  const { startedAt, status, lastReport, endedAt } = props.job
  const end = status === 'running' ? serverNow.value : (endedAt || lastReport)
  return startedAt > 0 && end >= startedAt ? duration(end - startedAt) : '—'
})
const estimateSources = {
  reporter: '实验端上报的全程剩余时间',
  rate: '根据当前阶段的实际推进速度动态估算',
  history: '根据相同容器、目录、名称及阶段的最近成功实验耗时中位数估算',
  stages: '按当前阶段的进度，假设后续阶段耗时相近。不同阶段工作量差异较大时误差会增加。',
}
const estimate = computed(() => {
  const { status, eta, stageEta, estimateSource, lastReport } = props.job
  if (status !== 'running' || serverNow.value - lastReport > 90000) return null
  if (eta > serverNow.value) {
    const label = estimateSource === 'stages' ? '全程粗估' : '预计实验完成'
    let explanation = estimateSources[estimateSource] || ''
    if (stageEta > serverNow.value && stageEta !== eta) {
      explanation += ' · 预计当前阶段结束 ' + timestamp(stageEta)
    }
    return { time:eta, label, explanation }
  }
  if (stageEta > serverNow.value) return { time:stageEta, label:'预计阶段结束', explanation:estimateSources.rate }
  return null
})

const phaseList = ref(null)
function revealPhase() {
  const list = phaseList.value
  const current = list?.querySelector('[aria-current="step"]')
  if (current && list.clientHeight) list.scrollTop = current.offsetTop - (list.clientHeight - current.offsetHeight) / 2
}
watch(() => props.job.step, revealPhase, {flush:'post'})
watch(phaseList, (list, _, onCleanup) => {
  if (!list) return
  // A narrow list view keeps the inspector mounted but hidden. Position the
  // current step once the list has a real height, also after a breakpoint change.
  const observer = new ResizeObserver(revealPhase)
  observer.observe(list)
  onCleanup(() => observer.disconnect())
}, {flush:'post'})

// The service reports a card total for all bound workers. A worker can also span cards.
const workers = computed(() => new Map(props.job.processes.map(p => [p.hostPid, p])))
const resources = computed(() => {
  const job = props.job
  const assigned = new Set()
  const rows = (job.gpus || []).map(card => {
    const processes = card.pids.map(hostPid => {
      assigned.add(hostPid)
      return workers.value.get(hostPid) || { hostPid }
    })
    return {
      gpu: card.index,
      memory: Number.isFinite(card.usedMemoryMiB) ? card.usedMemoryMiB + ' MiB' : '—',
      processes,
    }
  })
  for (const p of workers.value.values()) {
    if (assigned.has(p.hostPid)) continue
    rows.push({
      gpu: p.gpu,
      memory: Number.isFinite(p.memory) ? p.memory.toFixed(2) + ' GiB' : '—',
      processes: [p],
    })
  }
  return rows
})
function canLink(index) {
  return live.value && gpus.value.some(device => device.index === index)
}

const editing = ref(false)
const editor = ref(null)
const draft = ref('')
const saving = ref(false)
const error = ref('')
const length = computed(() => Array.from(draft.value).length)
function edit() {
  emit('edit', props.job.id)
  draft.value = props.job.note || ''
  error.value = ''
  editing.value = true
  nextTick(() => editor.value?.$el.focus())
}
async function save() {
  if (saving.value || length.value > 200) return
  saving.value = true
  error.value = ''
  try {
    await updateNote(props.job.id, draft.value.trim())
    editing.value = false
    toast('备注已保存')
  } catch (err) {
    error.value = err.message || '保存失败，请重试'
    toast(error.value, true)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="detail" :class="job.status">
    <section class="panel visual">
      <div class="title">
        <div class="job-heading">
          <FileText :size="17" />
          <h2>{{ job.name }}</h2>
          <span class="status"><i></i>{{ job.state || statusLabel[job.status] }}</span>
        </div>
        <button v-if="hasContainer" class="container-link" @click="go('containers', job.container)">
          <Box :size="14" />{{ job.container }}<ArrowUpRight :size="13" />
        </button>
        <span v-else-if="job.container" class="container-link"><Box :size="14" />{{ job.container }}</span>
      </div>
      <div class="meta">
        <span>#{{ job.id }}</span>
        <Popover v-if="paths.length">
          <PopoverTrigger class="location" aria-label="查看并复制实验路径">
            <Folder :size="14" /><span class="truncate">{{ paths[0][1] }}</span><ChevronDown :size="13" />
          </PopoverTrigger>
          <PopoverContent align="start" class="w-[min(400px,90vw)] max-h-[70dvh] overflow-auto">
            <div v-for="[key, value] in paths" :key="key" class="path">
              <div><small>{{ key }}</small><code>{{ value }}</code></div>
              <button class="icon-btn" :aria-label="'复制'+key" @click="copyText(value,key)"><Copy :size="14" /></button>
            </div>
          </PopoverContent>
        </Popover>
      </div>
      <div class="chart-and-phases" :class="{single:job.stages.length <= 1}">
        <ExperimentTrend :job="job" />
        <div v-if="job.stages.length > 1" class="phases">
          <h3>实验阶段</h3>
          <ol ref="phaseList" aria-label="实验阶段">
            <li v-for="(name,i) in job.stages" :key="i" :class="{past:i+1 < job.step}"
              :aria-current="i+1 === job.step ? 'step' : undefined">
              <span class="number">
                <Check v-if="i+1 === job.step && job.status === 'done'" :size="12" />
                <X v-else-if="i+1 === job.step && job.status === 'failed'" :size="12" />
                <template v-else>{{ i+1 }}</template>
              </span>
              {{ name }}
            </li>
          </ol>
        </div>
      </div>
      <div class="timestamps">
        <span>开始 <time>{{ timestamp(job.startedAt) }}</time></span>
        <span>最近上报 <time>{{ timestamp(job.lastReport) }}</time></span>
      </div>
    </section>
    <dl class="panel metrics">
      <div>
        <dt><Timer :size="14" />{{ job.status === 'stale' || exited ? '上报时用时' : '已用时间' }}</dt>
        <dd>{{ elapsed }}</dd>
      </div>
      <div>
        <dt>
          <Clock :size="14" />{{ live ? (estimate?.label || '预计完成') : '结束时间' }}
          <Tip v-if="estimate?.explanation" :text="estimate.explanation">
            <button class="estimate-info" aria-label="预计时间依据"><Info :size="14" /></button>
          </Tip>
        </dt>
        <dd v-if="estimate" class="time">
          <time>{{ timestamp(estimate.time) }}</time>
          <small>剩余 {{ duration(estimate.time - serverNow) }}</small>
        </dd>
        <dd v-else-if="!live && !exited && job.endedAt" class="time"><time>{{ timestamp(job.endedAt) }}</time></dd>
        <dd v-else>—</dd>
      </div>
      <div>
        <dt><Gpu :size="15" />{{ live ? '显存占用' : '显存快照' }}</dt>
        <dd>{{ memoryTotal }}</dd>
      </div>
    </dl>
    <section class="panel processes">
      <header>
        <h3>{{ live ? '关联进程' : '进程快照' }} <span>{{ workers.size }}</span></h3>
        <button v-if="live && workers.size" class="text-link" @click="go('overview',job.id)">进程监控 <ArrowUpRight :size="14" /></button>
      </header>
      <p v-if="!resources.length" class="muted p-2 text-xs">暂无关联进程信息</p>
      <div v-else class="process-list">
        <table aria-label="实验进程与显卡">
          <thead><tr><th>显卡</th><th>进程</th><th>容器 PID</th><th>母机 PID</th><th>显存</th></tr></thead>
          <tbody v-for="(row, i) in resources" :key="i">
            <tr v-for="(process, n) in row.processes" :key="process.hostPid">
              <td v-if="!n" :rowspan="row.processes.length">
                <button v-if="canLink(row.gpu)" class="text-link card-link" @click="go('gpu',row.gpu+'?run='+job.id)">
                  <i :style="{ background:cardColor(row.gpu) }"></i>GPU {{ row.gpu }}<ChevronRight :size="12" />
                </button>
                <span v-else-if="row.gpu != null">GPU {{ row.gpu }}</span>
                <span v-else class="muted">{{ !job.gpus?.length ? job.gpu || '—' : '—' }}</span>
              </td>
              <td class="command">{{ process.name || '—' }}</td>
              <td>{{ process.pid ?? '—' }}<small class="mobile-process">{{ process.name }}</small></td>
              <td>{{ process.hostPid ?? '—' }}</td>
              <td v-if="!n" class="memory" :rowspan="row.processes.length">{{ row.memory }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="job.source" class="source">上报来源 · {{ job.source }}</p>
    </section>
    <section class="panel note">
      <template v-if="editing">
        <Textarea v-model="draft" ref="editor" aria-label="实验备注" rows="2" :disabled="saving"
          :aria-invalid="length > 200" @keydown.meta.enter.prevent="save" @keydown.ctrl.enter.prevent="save"
          @keydown.esc="!saving && (editing=false)" />
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="note-actions">
          <span :class="{over:length>200}">{{ length }} / 200</span>
          <Button variant="ghost" size="sm" :disabled="saving" @click="editing=false">取消</Button>
          <Button size="sm" :disabled="saving || length > 200" @click="save"><Check />{{ saving ? '保存中…' : '保存备注' }}</Button>
        </div>
      </template>
      <button v-else class="note-button" aria-label="编辑备注" @click="edit">
        <strong>备注</strong>
        <span>{{ job.note || '添加备注' }}</span>
        <Pencil :size="14" />
      </button>
    </section>
  </div>
</template>

<style scoped>
.detail { --stage-color:#1595ac; --status-ink:#08798d; display:flex; flex-direction:column; gap:12px; min-width:0; animation:enter-view .2s var(--ease); container-type:inline-size; }
.done { --stage-color:#25936a; --status-ink:var(--green); }
.failed { --stage-color:#c24750; --status-ink:var(--danger); }
.stale { --stage-color:#c38b27; --status-ink:#925e0b; }
.cancelled,.exited { --stage-color:#7c8796; --status-ink:#545e6b; }
.visual { padding:16px 14px 12px; display:flex; flex-direction:column; }
.title,.job-heading,.container-link,.location,.status,.meta,.timestamps,li,.number,dt,header,.card-link,.note-button,.note-actions,.path { display:flex; align-items:center; }
.title,header,.path { justify-content:space-between; gap:8px; }
.title { padding:0 6px; flex-wrap:wrap; }
.job-heading { gap:9px; min-width:0; }
.job-heading h2 { font-size:16px; letter-spacing:-.025em; overflow-wrap:anywhere; }
.status { gap:6px; flex-shrink:0; padding:3px 8px; background:color-mix(in srgb,var(--stage-color) 10%,white); color:var(--status-ink); border-radius:20px; font-size:11.5px; font-weight:500; }
.status i { width:6px; height:6px; border-radius:100%; background:currentColor; }
.container-link { padding:5px 9px; border-radius:6px; background:var(--soft); gap:6px; font-size:12px; color:#444a55; overflow-wrap:anywhere; text-align:left; }
button.container-link:hover { background:#e8edf1; }
.meta,.timestamps { padding-inline:6px; color:var(--muted); font-size:12px; }
.meta { gap:12px; margin:3px 0 10px; }
.location { gap:7px; min-width:0; padding-block:4px; font-size:12.5px; }
.location:hover { color:var(--accent); }
.path { font-size:13px; overflow-wrap:anywhere; }
.path + .path { margin-top:13px; }
.path small { display:block; color:var(--muted); margin-bottom:3px; }
.path code { white-space:pre-wrap; user-select:all; }
.path button { flex-shrink:0; }
.chart-and-phases { display:grid; grid-template-columns:minmax(0,1fr) clamp(165px,31%,240px); gap:10px; flex:1; }
.chart-and-phases.single { grid-template-columns:minmax(0,1fr); }
.phases { background:#f7f8f9; border-radius:7px; padding:14px 8px 10px 14px; display:flex; flex-direction:column; }
.phases h3 { color:#444a53; font-weight:550; font-size:13px; }
ol { display:flex; flex-direction:column; margin-top:6px; max-height:clamp(144px,21dvh,240px); overflow:auto; position:relative; padding-inline:5px; margin-left:-5px; }
li { font-size:12.5px; gap:10px; color:var(--muted); position:relative; isolation:isolate; padding-block:8px; overflow-wrap:anywhere; flex-shrink:0; }
li:not(:last-child)::before,li:not(:first-child)::after { content:''; position:absolute; left:9px; height:50%; border-left:1px solid #ccd2db; z-index:-1; }
li::before { bottom:0; }
li::after { top:0; }
li.past::before,li.past::after,li[aria-current]::after { border-color:#7fc3d0; }
.number { width:19px; height:19px; flex-shrink:0; justify-content:center; color:#707783; border:1px solid #d7dbe1; background:#fff; border-radius:50%; font-size:10.5px; font-weight:550; }
.past { color:#434c56; }
.past .number { color:#067e95; border-color:#a3d3dc; background:#e3f4f7; }
li[aria-current] { color:var(--text); font-weight:570; }
li[aria-current] .number { background:var(--status-ink); color:white; border-color:transparent; }
.timestamps { justify-content:space-between; flex-wrap:wrap; gap:4px 12px; margin-top:11px; }
.timestamps time { color:#434b56; margin-left:4px; }
.metrics { display:grid; grid-template-columns:1fr 1.35fr 1fr; }
.metrics > div { padding:clamp(12px,1.7vh,19px) clamp(11px,2.4cqw,22px); min-width:0; }
.metrics > div + div { border-left:1px solid var(--line); }
dt { color:var(--muted); gap:7px; font-size:12px; }
.estimate-info { display:grid; place-items:center; padding:4px; margin:-4px; color:var(--muted); }
.estimate-info:hover { color:var(--accent); }
dd { letter-spacing:-.035em; font-size:clamp(18px,3.55cqw,26px); font-weight:500; margin-top:6px; line-height:1.3; overflow-wrap:anywhere; }
dd.time { font-size:clamp(14px,2.45cqw,19px); letter-spacing:-.02em; }
dd small { display:block; color:var(--muted); font-size:12px; margin-top:3px; font-weight:400; letter-spacing:0; }
.processes { padding:13px; }
header { margin:1px 4px 10px; }
h3 { display:flex; align-items:center; gap:8px; }
h3 span { font-weight:450; color:var(--muted); font-size:12px; }
header button { font-size:12px; color:#525966; }
.process-list { overflow:auto; max-height:clamp(190px,33dvh,410px); }
table { width:100%; text-align:left; font-size:13px; white-space:nowrap; }
th,td { padding:10px 9px; }
th { position:sticky; top:0; font-size:12px; color:var(--muted); background:var(--soft); font-weight:450; padding-block:7px; }
td { padding-block:clamp(9px,1.3vh,16px); }
th:first-child { border-radius:8px 0 0 8px; }
th:last-child { border-radius:0 8px 8px 0; }
th:last-child,.memory { text-align:right; }
tbody + tbody { border-top:1px solid #e9eaed; }
tbody:last-child tr:last-child td { padding-bottom:5px; }
.card-link { font-size:12px; gap:6px; font-weight:540; }
.card-link i { width:7px; height:7px; border-radius:2px; }
.card-link svg { color:#7b8390; }
.mobile-process { display:none; }
.source { margin:10px 4px 0; color:var(--muted); font-size:12px; overflow-wrap:anywhere; }
.note { padding:11px 13px; }
.note-button { width:100%; gap:12px; text-align:left; padding:5px; font-size:13px; }
.note-button strong { flex-shrink:0; font-weight:540; }
.note-button span { color:#606774; overflow-wrap:anywhere; white-space:pre-wrap; }
.note-button svg { margin-left:auto; color:var(--muted); }
.note-button:hover svg { color:var(--accent); }
.note-actions { justify-content:flex-end; gap:8px; margin-top:8px; flex-wrap:wrap; }
.note-actions span { color:var(--muted); font-size:12px; margin-right:auto; }
.note [role=alert],.note-actions .over { color:var(--danger); font-size:12px; }
@media (min-width:840px) and (max-height:790px) {
  .detail { gap:10px; }
  td { padding-block:8px; }
  .note { padding-block:8px; }
  .visual { padding-top:12px; }
  .meta { margin-block:2px 8px; }
}
@container (width < 590px) {
  th,td { padding-inline:5px; font-size:12px; }
  .chart-and-phases { gap:8px; }
  .phases { padding:11px; }
  .timestamps { font-size:11px; }
}
@container (width < 490px) {
  .mobile-process { display:block; color:var(--muted); margin-top:3px; font-size:10px; }
  .title { align-items:flex-start; }
  .chart-and-phases { grid-template-columns:minmax(0,1fr); }
  .metrics > div { padding:12px 9px; }
  dd { font-size:clamp(14px,4.25cqw,19px); }
  dd.time { font-size:13px; }
  dd small { font-size:11px; }
  dt { gap:4px; font-size:11px; }
  .processes { padding:11px 9px; }
  .card-link { gap:3px; }
  th:nth-child(2),.command { display:none; }
}
@container (width < 375px) {
  .metrics > div { padding:10px 6px; }
  dt > svg,.card-link svg { display:none; }
  th,td { padding-inline:3px; font-size:11px; }
  .job-heading { flex-wrap:wrap; }
}
</style>
