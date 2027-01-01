<script setup>
import { computed, ref, onMounted, onUnmounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppHeader from '@/components/AppHeader.vue'
import Button from '@/components/ui/Button.vue'
import CopyButton from '@/components/ui/CopyButton.vue'
import HintButton from '@/components/ui/HintButton.vue'
import api from '@/utils/api'

const runs = ref([])
const route = useRoute()
const selected = ref(null)
watch(() => route.query.run, id => { selected.value = Number(id) || null }, { immediate: true })
const error = ref('')
const loaded = ref(false)
let timer
let stopped = false
let generation = 0
function duration(seconds) {
  const n = Math.max(0, seconds)
  return [Math.floor(n / 3600), Math.floor(n / 60) % 60, n % 60]
    .map(part => String(part).padStart(2, '0')).join(':')
}
const clock = new Intl.DateTimeFormat('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' })
function estimate(run) {
  if (run.state !== '运行中') return null
  const time = run.estimatedFinishAt || run.estimatedStageAt
  if (!time || time <= run.serverTime) return null
  return {
    time: clock.format(time * 1000),
    stageOnly: !run.estimatedFinishAt,
    remaining: duration(time - run.serverTime),
  }
}

async function refresh() {
  clearTimeout(timer)
  const current = ++generation
  try {
    const { data } = await api.get('/experiments', { timeout: 8000 })
    if (current !== generation) return
    runs.value = data.map(r => ({
      ...r,
      elapsed: duration((r.state === '运行中' ? r.serverTime || r.updated : r.updated) - r.started),
      updated: clock.format(r.updated * 1000),
      eta: estimate(r),
    }))
    loaded.value = true
    error.value = ''
  } catch {
    error.value = '暂时无法更新实验，正在重试'
  } finally {
    if (!stopped && current === generation) timer = setTimeout(refresh, 3000)
  }
}
onMounted(refresh)
onUnmounted(() => {
  stopped = true
  clearTimeout(timer)
})
const filter = ref('全部')
const query = ref('')
const colors = {
  '运行中': 'bg-emerald-500',
  '上报中断': 'bg-amber-500',
  '已完成': 'bg-gray-400',
  '失败': 'bg-red-500',
  '已退出': 'bg-orange-500',
  '已取消': 'bg-gray-400'
}
const matching = computed(() => {
  const key = query.value.trim().toLowerCase()
  return runs.value.filter(r => [r.name, r.container, r.cwd, r.output, r.log, r.note, '#' + r.id]
    .some(value => value?.toLowerCase().includes(key)))
})
function byStatus(state) {
  return state === '全部' ? matching.value : matching.value.filter(r => r.state === state)
}
const visible = computed(() => byStatus(filter.value))
const dialog = ref(null)
const tabs = computed(() => ['全部', ...Object.keys(colors)].filter(state =>
  ['全部', '运行中', '已完成', filter.value].includes(state) || byStatus(state).length > 0
))
const message = ref('')
const editing = ref(null)
const draft = ref('')
const busy = ref(false)
const skill = ref('')
const prompt = '请在实验容器内访问 http://kanban.lab-panel.lxd 获取接入规范，将当前实验注册到看板并持续上报进度。'

async function openDialog(run = null) {
  editing.value = run
  draft.value = run?.note || ''
  message.value = ''
  skill.value = ''
  dialog.value.showModal()
  if (run) return
  busy.value = true
  try {
    skill.value = (await api.get('/experiments/skill')).data
  } catch {
    message.value = '无法读取 Skill，请重新打开'
  } finally {
    busy.value = false
  }
}

async function saveNote() {
  busy.value = true
  message.value = ''
  try {
    await api.put('/experiments/' + editing.value.id + '/note', { note: draft.value.trim() })
    dialog.value.close()
    await refresh()
  } catch (err) {
    message.value = err.response?.data?.error || '保存失败，请重试'
  } finally {
    busy.value = false
  }
}

function paths(run) {
  return Object.entries({ 工作目录: run.cwd, 输出目录: run.output, 日志文件: run.log })
    .filter(([, path]) => path)
}

// A card can be shared by several processes. List its aggregate memory once.
function resources(run) {
  const processes = new Map((run.processes || []).map(p => [p.pid, p]))
  if (!processes.size && run.pid) processes.set(run.pid, run)
  const rows = (run.gpus || []).map(card => {
    const workers = card.pids.map(pid => processes.get(pid))
    return {
      gpu: 'GPU ' + card.index,
      memory: card.usedMemoryMiB + ' MiB',
      commands: workers.map(p => p?.command || '—'),
      pids: card.pids,
      locals: workers.map(p => p?.localPid || '—'),
    }
  })
  for (const p of processes.values()) {
    if (run.gpus?.some(card => card.pids.includes(p.pid))) continue
    rows.push({
      gpu: run.gpus?.length ? '—' : run.gpu,
      memory: run.gpus?.length ? '—' : run.memory || '—',
      commands: [p.command], pids: [p.pid], locals: [p.localPid],
    })
  }
  return rows
}
</script>

<template>
  <div class="min-h-screen bg-gray-50">
    <AppHeader />
    <main class="mx-auto max-w-7xl space-y-5 px-4 py-6 sm:px-6 lg:px-8">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center">
          <h2 class="text-xl font-semibold text-gray-900">实验看板</h2>
          <HintButton label="刷新与上报时间" text="每 3 秒刷新。状态下方是最近上报时间。" />
        </div>
        <div class="flex gap-2">
          <Button size="sm" variant="outline" :disabled="busy" @click="openDialog()">查看 Skill</Button>
          <CopyButton label="复制 Prompt" :text="prompt" />
        </div>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-700">{{ error }}</p>
      <p v-else-if="!loaded" role="status" class="text-sm text-gray-500">正在加载…</p>
      <section class="overflow-hidden rounded-lg border border-gray-200 bg-white">
        <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b px-4 sm:px-5">
          <div class="flex flex-wrap gap-x-4 sm:gap-x-6">
            <button v-for="s in tabs" :key="s"
              :aria-pressed="filter === s" class="-mb-px border-b-2 py-4 text-sm font-medium"
              :class="filter === s ? 'border-blue-600 text-blue-700' : 'border-transparent text-gray-600 hover:text-gray-900'"
              @click="filter = s">
              {{ s }} <span class="ml-0.5 text-xs tabular-nums">{{ byStatus(s).length }}</span>
            </button>
          </div>
          <input v-model="query" type="search" aria-label="搜索实验" placeholder="搜索实验"
            class="my-2 h-8 w-full rounded-md border px-3 text-xs focus:outline-blue-500 sm:w-64">
        </div>
        <div class="overflow-x-auto">
          <table class="panel-table w-full min-w-[1080px] text-left text-sm text-gray-800">
            <thead><tr>
              <th v-for="label in ['实验','状态','阶段','进度','GPU','已用','预计完成','备注']"
                :key="label" class="py-2 font-medium">
                {{ label }}
                <HintButton v-if="label === '预计完成'" label="预计完成时间说明" text="优先使用上报的全程预计时间。按进度推算时，非最后阶段只显示该阶段的预计结束时间。" />
              </th>
            </tr></thead>
            <tbody class="divide-y divide-gray-100">
              <template v-for="r in visible" :key="r.id">
                <tr :class="selected === r.id && 'bg-blue-50/50'">
                  <td class="py-3">
                    <button class="flex items-center gap-2 font-medium text-blue-700 hover:underline"
                      :aria-expanded="selected === r.id" @click="selected = selected === r.id ? null : r.id">
                      <span aria-hidden="true" class="h-1.5 w-1.5 border-b border-r border-gray-500"
                        :class="selected === r.id ? 'rotate-45' : '-rotate-45'"></span>
                      {{ r.name }}
                    </button>
                    <p class="ml-3.5 mt-1 text-xs text-gray-500">#{{ r.id }} · {{ r.container }}</p>
                  </td>
                  <td class="whitespace-nowrap">
                    <span class="mr-1.5 inline-block h-2 w-2 rounded-full" :class="colors[r.state]"></span>{{ r.state }}
                    <p class="mt-1 text-xs text-gray-500">{{ r.updated }}</p>
                  </td>
                  <td>
                    <span class="mr-1 text-xs tabular-nums text-gray-500">{{ r.step }}/{{ r.stages.length }}</span>
                    {{ r.stages[r.step - 1] }}
                  </td>
                  <td class="w-48 text-xs tabular-nums">
                    <template v-if="r.total">
                      <div class="flex justify-between">
                        <span>{{ r.value }} / {{ r.total }} {{ r.unit }}</span>
                        <span>{{ Math.round(100 * r.value / r.total) }}%</span>
                      </div>
                      <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-gray-100">
                        <div class="h-full rounded-full" :style="{ width: 100 * r.value / r.total + '%' }"
                          :class="r.state === '运行中' ? 'bg-blue-500' : colors[r.state]"></div>
                      </div>
                    </template>
                    <span v-else>{{ r.value }} {{ r.unit }}</span>
                  </td>
                  <td>
                    <span v-if="r.gpus?.length" class="font-medium">GPU {{ r.gpus.map(card => card.index).join('、') }}</span>
                    <span v-else>{{ r.gpu }}</span>
                    <p class="mt-1 whitespace-nowrap text-xs text-gray-500">{{ r.memory }}</p>
                  </td>
                  <td class="font-mono text-xs">{{ r.elapsed }}</td>
                  <td class="whitespace-nowrap text-xs tabular-nums">
                    <template v-if="r.eta">
                      <span>{{ r.eta.time }}</span>
                      <p class="mt-1 text-gray-600">{{ r.eta.stageOnly ? '本阶段 · ' : '' }}{{ r.eta.remaining }}</p>
                    </template>
                    <span v-else class="text-gray-500">—</span>
                  </td>
                  <td class="w-48">
                    <button v-if="r.note" class="line-clamp-2 break-words text-left text-xs leading-5 text-gray-700 hover:text-blue-700 hover:underline"
                      :aria-label="'编辑备注 ' + r.name" @click="openDialog(r)">{{ r.note }}</button>
                    <HintButton v-else icon="edit" label="添加备注" @activate="openDialog(r)" />
                  </td>
                </tr>
                <tr v-if="selected === r.id">
                  <td colspan="8" class="bg-gray-50/80 py-4">
                    <div class="grid grid-cols-[2fr_3fr] items-start gap-6 px-3">
                      <dl class="grid min-w-0 grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1">
                        <template v-for="[label, path] in paths(r)" :key="label">
                          <dt class="text-gray-500">{{ label }}</dt>
                          <dd class="flex items-center gap-1">
                            <span class="select-all break-all font-mono">{{ path }}</span>
                            <CopyButton compact :label="'复制' + label" :text="path" />
                          </dd>
                        </template>
                      </dl>
                      <div class="min-w-0 space-y-2">
                        <ol v-if="r.stages.length > 1" class="flex flex-wrap items-center gap-2">
                          <li v-for="(stage,i) in r.stages" :key="i"
                            :class="i + 1 === r.step ? 'font-semibold text-blue-700' : 'text-gray-500'">
                            <span v-if="i" class="mr-2 font-normal text-gray-400">→</span>{{ stage }}
                          </li>
                        </ol>
                        <table class="w-full text-xs tabular-nums" aria-label="实验进程与显卡">
                          <thead class="text-gray-500">
                            <tr><th v-for="key in ['进程','容器 PID','母机 PID','GPU','显存']" :key="key" class="py-1 font-medium">{{ key }}</th></tr>
                          </thead>
                          <tbody>
                            <tr v-for="(row,i) in resources(r)" :key="i" class="border-t border-gray-200 align-top">
                              <td class="py-1"><span v-for="(command,j) in row.commands" :key="j" class="block">{{ command }}</span></td>
                              <td class="py-1"><span v-for="(pid,j) in row.locals" :key="j" class="block">{{ pid }}</span></td>
                              <td class="py-1"><span v-for="pid in row.pids" :key="pid" class="block">{{ pid }}</span></td>
                              <td class="py-1">{{ row.gpu }}</td>
                              <td class="py-1">{{ row.memory }}</td>
                            </tr>
                          </tbody>
                        </table>
                        <div class="flex gap-4 text-blue-700">
                          <span class="text-gray-500">{{ r.source }}</span>
                          <template v-if="['运行中','上报中断'].includes(r.state)">
                            <RouterLink :to="'/overview?run=' + r.id">查看进程</RouterLink>
                            <RouterLink v-if="r.memory" :to="'/gpu-monitor?run=' + r.id">查看显卡</RouterLink>
                          </template>
                        </div>
                      </div>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <p v-if="loaded && !visible.length" class="p-8 text-center text-sm text-gray-500">{{ runs.length ? "没有匹配的实验" : "等待容器注册实验" }}</p>
      </section>
      <dialog ref="dialog" class="w-[min(34rem,92vw)] rounded-lg border p-5 shadow-lg backdrop:bg-black/30">
        <h3 class="mb-4 font-semibold">{{ editing ? '编辑备注 · ' + editing.name : 'SKILL.md' }}</h3>
        <template v-if="editing">
          <textarea v-model="draft" aria-label="备注" maxlength="200"
            class="h-28 w-full rounded-md border p-3 text-sm"></textarea>
          <p v-if="draft.length >= 180" class="text-xs text-gray-500">{{ draft.length }}/200</p>
        </template>
        <template v-else>
          <p v-if="busy" role="status" class="text-sm text-gray-500">正在读取…</p>
          <textarea v-else-if="skill" readonly :value="skill" aria-label="Skill 原文"
            class="h-[55vh] w-full rounded-md border bg-gray-50 p-3 text-sm leading-6"></textarea>
        </template>
        <div class="mt-4 flex items-center justify-end gap-2">
          <span role="status" class="mr-auto text-xs text-red-700">{{ message }}</span>
          <Button size="sm" variant="ghost" @click="dialog.close()">{{ editing ? '取消' : '关闭' }}</Button>
          <Button v-if="editing" size="sm" :disabled="busy" @click="saveNote">保存备注</Button>
          <CopyButton v-else-if="skill" label="复制 Skill" :text="skill" />
        </div>
      </dialog>
    </main>
  </div>
</template>
