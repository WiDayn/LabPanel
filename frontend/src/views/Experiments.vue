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
const busy = ref(false)
const showSkill = ref(false)
const skill = ref('')
const prompt = '请把当前实验接入 LabPanel 实验看板。在实验所在容器内直连 http://kanban.lab-panel.lxd:27707/SKILL.md 获取接入规范（禁用代理和重定向），根据实际情况自主选择上报方式，持续报告阶段、阶段内进度和最终状态。保持已有任务运行，返回实验 ID 和结果路径。'
const instruction = computed(() => showSkill.value ? skill.value : prompt)

async function openDialog(run = null, viewSkill = false) {
  editing.value = run
  draft.value = run?.note || ''
  showSkill.value = viewSkill
  message.value = ''
  dialog.value.showModal()
  if (run) return
  if (!viewSkill) {
    await submit()
    return
  }
  busy.value = true
  try {
    skill.value = (await api.get('/experiments/skill')).data
  } catch {
    message.value = '无法读取 Skill，请重新打开'
  } finally {
    busy.value = false
  }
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
    try {
      await navigator.clipboard.writeText(instruction.value)
      message.value = showSkill.value ? '已复制 Skill' : '已复制，可重复使用'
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
        <div class="flex flex-wrap justify-end gap-2">
          <Button size="sm" variant="outline" :disabled="busy" @click="openDialog(null, true)">查看 Skill</Button>
          <Button size="sm" :disabled="busy" @click="openDialog()">复制 Prompt</Button>
        </div>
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
      <dialog ref="dialog" class="w-[min(34rem,92vw)] rounded-lg border p-5 shadow-lg backdrop:bg-black/30">
        <h3 class="mb-4 font-semibold">{{ editing ? '编辑备注 · ' + editing.name : showSkill ? 'SKILL.md' : '复制给 Agent' }}</h3>
        <template v-if="editing">
          <textarea v-model="draft" aria-label="备注" maxlength="200" placeholder="实验目的、参数变更或需要关注的问题"
            class="h-28 w-full rounded-md border p-3 text-sm"></textarea>
          <p class="text-xs text-gray-500">{{ draft.length }}/200</p>
        </template>
        <template v-else>
          <p class="break-all text-xs text-gray-600">容器内地址　http://kanban.lab-panel.lxd:27707/SKILL.md</p>
          <textarea ref="field" readonly :value="instruction" :aria-label="showSkill ? 'Skill 原文' : '上报指令'"
            class="mt-3 w-full rounded-md border bg-gray-50 p-3 text-sm leading-6"
            :class="showSkill ? 'h-[55vh]' : 'h-40'"></textarea>
        </template>
        <div class="mt-4 flex items-center justify-end gap-2">
          <span role="status" class="mr-auto text-xs text-gray-600">{{ message }}</span>
          <Button size="sm" variant="ghost" @click="dialog.close()">{{ editing ? '取消' : '关闭' }}</Button>

          <Button size="sm" :disabled="busy || (!editing && !instruction)" @click="submit">{{ editing ? '保存备注' : showSkill ? '复制 Skill' : '复制 Prompt' }}</Button>
        </div>
      </dialog>
    </main>
  </div>
</template>
