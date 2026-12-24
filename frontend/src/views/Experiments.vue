<script setup>
import { computed, ref, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import AppHeader from '@/components/AppHeader.vue'
import Button from '@/components/ui/Button.vue'
import api from '@/utils/api'

const runs = ref([])
const selected = ref(Number(useRoute().query.run) || null)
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
async function refresh() {
  clearTimeout(timer)
  const current = ++generation
  try {
    const { data } = await api.get('/experiments', { timeout: 8000 })
    if (current !== generation) return
    runs.value = data.map(r => ({
      ...r,
      elapsed: duration(r.updated - r.started),
      updated: new Date(r.updated * 1000).toLocaleString('zh-CN', { month:'numeric', day:'numeric', hour:'2-digit', minute:'2-digit', second:'2-digit' })
    }))
    if (!loaded.value && !selected.value) selected.value = data[0]?.id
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
    .some(value => value.toLowerCase().includes(key)))
})
function byStatus(state) {
  return state === '全部' ? matching.value : matching.value.filter(r => r.state === state)
}
const visible = computed(() => byStatus(filter.value))
const dialog = ref(null)
const field = ref(null)
const message = ref('')
const editing = ref(null)
const draft = ref('')
const ticket = ref(null)
const busy = ref(false)
const deadline = computed(() => ticket.value ? new Date(ticket.value.expires * 1000).toLocaleString('zh-CN', {timeZone:'Asia/Shanghai', hour12:false}) : '')
const instruction = computed(() => {
  if (!ticket.value) return ''
  return [
    '请把当前实验接入 LabPanel。先检查运行环境、进程和可用日志，自主选择合适的上报方式，例如训练回调、日志跟踪、批量任务计数或自定义采集。不要重启已有任务。由实验所在环境直接上报，母机自动识别容器。source 填写实际方式。',
    '从以下地址选择本机可达的母机网桥地址，使用 POST，禁用代理与重定向。' + ticket.value.endpoints.join('、'),
    'Content-Type: application/json\nAuthorization: Bearer ' + ticket.value.token,
    '首次注册截止北京时间 ' + deadline.value + '。请原样读取上方 Authorization 行，保留大小写、连字符和下划线。凭据首次成功后绑定这一次运行，后续更新沿用。用环境变量或标准输入传递，勿写入代码、日志或回复。',
    '作业名按 项目-任务-变体 命名，每段只用小写英文字母或数字。以下是首报格式，全部替换为实际值。localPid 必须是目标容器内实际作业进程 PID，读取日志时也要填被跟踪的实际进程。工作目录、输出目录和日志填容器内绝对路径，未知的可选路径留空。备注简述目的和参数。',
    JSON.stringify({name:'geoair-train-baseline',localPid:123,cwd:'/workspace/GeoAir',output:'/workspace/GeoAir/results',log:'/workspace/GeoAir/run.log',note:'基线组，种子 42',source:'训练脚本回调',stages:['准备数据','训练','验证','导出'],seq:1,step:1,value:0,total:1,unit:'批',state:'运行中'}),
    '先列出阶段。切换阶段立即上报，如 Step 2/4 训练。阶段内计数单独填写，如 36/80 epoch，未知总量填 0。后续向原地址发送完整进度快照，例如',
    JSON.stringify({seq:2,step:2,value:36,total:80,unit:'epoch',state:'运行中'}),
    'seq 每次递增，重试同一请求保持原值。每 5–30 秒更新或心跳，超过 90 秒显示中断。结束时再发送一次，state 填已完成、失败或已取消。上报失败不要中断训练。返回首报响应的 id、阶段、结果路径。'
  ].join('\n\n')
})
async function openDialog(run = null) {
  editing.value = run
  draft.value = run?.note || ''
  ticket.value = null
  message.value = ''
  dialog.value.showModal()
  if (!run) await submit()
}
async function submit() {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    if (editing.value) {
      await api.put('/experiments/' + editing.value.id + '/note', {note:draft.value.trim()})
      dialog.value.close()
      await refresh()
      return
    }
    if (!ticket.value || ticket.value.expires * 1000 <= Date.now()) {
      const response = await api.post('/experiments/ticket')
      if (!dialog.value.open || editing.value) return
      ticket.value = response.data
    }
    try {
      await navigator.clipboard.writeText(instruction.value)
      message.value = '已复制，15 分钟内首次注册'
    } catch {
      field.value.focus()
      field.value.select()
      message.value = '已选中，请手动复制'
    }
  } catch (err) {
    message.value = err.response?.data?.error || '操作失败，请重试'
  } finally {
    busy.value = false
  }
}
function paths(r) {
  return { '工作目录': r.cwd, '输出目录': r.output || '—', '日志文件': r.log || '—' }
}
</script>

<template>
  <div class="min-h-screen bg-gray-50">
    <AppHeader />
    <main class="mx-auto max-w-7xl space-y-5 px-4 py-6 sm:px-6 lg:px-8">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-xl font-semibold text-gray-900">实验看板</h2>
          <p class="mt-1 text-xs text-gray-600">{{ error || (loaded ? "每 3 秒刷新 · 时间为最近上报时间" : "正在加载…") }}</p>
        </div>
        <Button size="sm" variant="outline" @click="openDialog()">复制给 Agent</Button>
      </div>
      <section class="overflow-hidden rounded-lg border border-gray-200 bg-white">
        <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b px-4 sm:px-5">
          <div class="flex flex-wrap gap-x-4 sm:gap-x-6">
            <button v-for="s in ['全部', ...Object.keys(colors)]" :key="s"
              :aria-pressed="filter === s" class="-mb-px border-b-2 py-4 text-sm font-medium"
              :class="filter === s ? 'border-blue-600 text-blue-700' : 'border-transparent text-gray-600 hover:text-gray-900'"
              @click="filter = s">
              {{ s }} <span class="ml-0.5 text-xs tabular-nums">{{ byStatus(s).length }}</span>
            </button>
          </div>
          <input v-model="query" type="search" aria-label="搜索实验" placeholder="搜索名称、编号、容器、目录或备注"
            class="my-2 h-8 w-full rounded-md border px-3 text-xs focus:outline-blue-500 sm:w-64">
        </div>
        <div class="overflow-x-auto">
          <table class="panel-table w-full min-w-[970px] text-left text-sm text-gray-800">
            <thead><tr>
              <th v-for="label in ['实验 / 容器','状态','阶段','阶段进度','资源','已用时间','备注']"
                :key="label" class="py-2.5 font-medium">{{ label }}</th>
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
                  <td>{{ r.stages[r.step - 1] }}
                    <p class="mt-1 text-xs text-gray-500">Step {{ r.step }}/{{ r.stages.length }}</p>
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
                    <span v-else>已处理 {{ r.value }} {{ r.unit }} · 总量未知</span>
                  </td>
                  <td>{{ r.gpu }}<p class="text-xs text-gray-500">{{ r.memory }}</p></td>
                  <td class="font-mono text-xs">{{ r.elapsed }}</td>
                  <td class="w-48">
                    <button class="line-clamp-2 text-left text-xs leading-5 hover:text-blue-700 hover:underline"
                      :class="r.note ? 'text-gray-700' : 'text-blue-600'" :aria-label="'编辑备注 ' + r.name"
                      @click="openDialog(r)">{{ r.note || '＋ 添加备注' }}</button>
                  </td>
                </tr>
                <tr v-if="selected === r.id">
                  <td colspan="7" class="bg-gray-50/80 py-4">
                    <div class="grid grid-cols-2 gap-6 pl-4 text-xs">
                      <dl class="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-2">
                        <template v-for="(path,label) in paths(r)" :key="label">
                          <dt class="text-gray-500">{{ label }}</dt>
                          <dd class="select-all break-all font-mono">{{ path }}</dd>
                        </template>
                      </dl>
                      <div class="space-y-2">
                        <ol class="flex flex-wrap items-center gap-2">
                          <li v-for="(stage,i) in r.stages" :key="stage"
                            :class="i + 1 === r.step ? 'font-semibold text-blue-700' : 'text-gray-500'">
                            <span v-if="i" class="mr-2 font-normal text-gray-400">→</span>{{ i + 1 }}. {{ stage }}
                          </li>
                        </ol>
                        <p>{{ r.source }} · {{ r.command }} · 容器 PID {{ r.localPid }} · 母机 PID {{ r.pid }}</p>
                        <div v-if="['运行中','上报中断'].includes(r.state)" class="flex gap-4 text-blue-700">
                          <RouterLink :to="'/overview?run=' + r.id">查看进程</RouterLink>
                          <RouterLink v-if="r.memory" :to="'/gpu-monitor?run=' + r.id">查看显卡</RouterLink>
                        </div>
                        <button class="break-all text-left text-gray-600 hover:underline" @click="openDialog(r)">
                          备注　{{ r.note || '添加备注' }} <span class="ml-2 text-blue-700">编辑</span>
                        </button>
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
      <dialog ref="dialog" @close="ticket=null" class="w-[min(34rem,92vw)] rounded-lg border p-5 shadow-lg backdrop:bg-black/30">
        <h3 class="mb-4 font-semibold">{{ editing ? '编辑备注 · ' + editing.name : '复制给 Agent' }}</h3>
        <template v-if="editing">
          <textarea v-model="draft" aria-label="备注" maxlength="200" placeholder="实验目的、参数变更或需要关注的问题"
            class="h-28 w-full rounded-md border p-3 text-sm"></textarea>
          <p class="text-xs text-gray-500">{{ draft.length }}/200</p>
        </template>
        <template v-else>
          <p class="mt-3 text-sm text-gray-600">Agent 自主选择上报方式。首次注册后，凭据仅绑定本次实验。<span v-if="ticket" class="block">首次注册截止 {{ deadline }}（北京时间）</span></p>
          <p v-if="busy && !ticket" class="mt-3 text-sm">正在获取母机地址…</p>
          <textarea v-show="ticket" ref="field" readonly :value="instruction" aria-label="上报指令"
            class="mt-4 h-72 w-full rounded-md border bg-gray-50 p-3 text-sm leading-6"></textarea>
        </template>
        <div class="mt-4 flex items-center justify-end gap-2">
          <span role="status" class="mr-auto text-xs text-gray-600">{{ message }}</span>
          <Button size="sm" variant="ghost" @click="dialog.close()">取消</Button>

          <Button size="sm" :disabled="busy" @click="submit">{{ editing ? '保存备注' : '复制指令' }}</Button>
        </div>
      </dialog>
    </main>
  </div>
</template>
