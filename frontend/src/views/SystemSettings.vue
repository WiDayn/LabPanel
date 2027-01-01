<template>
  <div class="min-h-screen bg-gray-50">
    <AppHeader />

    <main class="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-6 space-y-6">
      <Card class="p-6">
        <form class="space-y-3" @submit.prevent="saveTitle">
          <label for="system-title" class="block text-lg font-semibold text-gray-900">系统标题</label>
          <div class="flex items-center gap-3">
            <Input id="system-title" v-model="titleForm.title" />
            <Button type="submit" class="shrink-0" :disabled="savingTitle">{{ savingTitle ? '保存中…' : '保存' }}</Button>
          </div>
          <div v-if="titleMessage" role="status" :class="titleMessageClass">{{ titleMessage }}</div>
        </form>
      </Card>

      <Card class="space-y-3 p-6">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center">
            <h2 class="text-lg font-semibold text-gray-900">实验上报</h2>
            <HintButton label="实验上报说明" text="启用时自动预留网桥 IP 并配置 DNS。同一 LXD 容器内的用户共享实验读写权限。关闭后暂停接收上报。" />
          </div>
          <label class="flex items-center gap-2 text-sm">
            <input type="checkbox" role="switch" aria-label="启用实验上报" class="h-5 w-9 cursor-pointer appearance-none rounded-full bg-gray-300 p-0.5 transition-colors before:block before:h-4 before:w-4 before:rounded-full before:bg-white before:shadow-sm before:transition-transform checked:bg-blue-600 checked:before:translate-x-4 focus-visible:outline-blue-600 disabled:opacity-50" :checked="reporting.enabled" :disabled="reportBusy || reporting.enabled == null"
              @change="toggleReporting">
          </label>
        </div>
        <div class="flex items-center gap-1">
          <code class="select-all text-sm">kanban.lab-panel.lxd</code>
          <CopyButton compact label="复制上报地址" text="http://kanban.lab-panel.lxd" />
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-sm text-gray-700" role="status">
            <span v-if="reportBusy">正在检查…</span>
            <span v-else-if="reportError || reporting.error" class="text-red-700">{{ reportError || reporting.error }}</span>
            <span v-else-if="!reporting.enabled">已关闭</span>
            <span v-else class="flex flex-wrap gap-4">
              <span v-for="key in ['dns', 'health']" :key="key" class="inline-flex items-center gap-1.5">
                <span class="h-2 w-2 rounded-full" :class="reporting[key] ? 'bg-emerald-500' : 'bg-red-500'"></span>
                {{ key === 'dns' ? 'DNS' : 'HTTP' }} {{ reporting[key] ? '正常' : '异常' }}
              </span>
            </span>
          </p>
          <Button variant="outline" size="sm" :disabled="reportBusy || reporting.enabled === false" @click="loadReporting()">检查连通性</Button>
        </div>
      </Card>

      <Card class="p-6">
        <div class="mb-5">
          <h2 class="text-lg font-semibold text-gray-900">管理员账号</h2>
        </div>

        <form class="space-y-4" @submit.prevent="saveAccount">
          <div>
            <label class="block text-sm font-medium mb-2">账号</label>
            <Input v-model="accountForm.username" />
          </div>

          <div>
            <label class="block text-sm font-medium mb-2">当前密码</label>
            <Input v-model="accountForm.currentPassword" type="password" />
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="block text-sm font-medium mb-2">新密码（可选）</label>
              <Input v-model="accountForm.newPassword" type="password" />
            </div>
            <div>
              <label class="block text-sm font-medium mb-2">确认新密码</label>
              <Input v-model="accountForm.confirmPassword" type="password" />
            </div>
          </div>

          <div v-if="accountMessage" :class="accountMessageClass">{{ accountMessage }}</div>

          <div class="flex justify-end">
            <Button type="submit" :disabled="savingAccount">
              {{ savingAccount ? '保存中...' : '保存账号' }}
            </Button>
          </div>
        </form>
      </Card>

      <Card class="p-6">
        <div class="pb-4 border-b">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div>
              <h2 class="text-lg font-semibold text-gray-900">系统更新</h2>
            </div>

            <div class="inline-flex w-fit rounded-md border bg-white p-1">
              <button
                v-for="option in updateSources"
                :key="option.value"
                :disabled="applyingUpdate || checkingUpdate || probingUpdate"
                type="button"
                class="h-8 px-3 text-sm font-medium rounded transition-colors"
                :class="updateSource === option.value ? 'bg-blue-600 text-white' : 'text-gray-600 hover:bg-gray-100'"
                @click="selectUpdateSource(option.value)"
              >
                {{ option.label }}
              </button>
            </div>
          </div>
        </div>

        <dl class="grid gap-3 py-4 text-sm sm:grid-cols-[2fr_1fr_1fr]">
          <div>
            <dt class="text-gray-500">当前版本</dt>
            <dd class="mt-1 break-all font-medium">{{ versionDisplay || '加载中…' }}</dd>
          </div>
          <div>
            <dt class="text-gray-500">远端提交</dt>
            <dd class="mt-1 font-mono">{{ updateCheck?.remoteCommitShort || '—' }}</dd>
          </div>
          <div>
            <dt class="text-gray-500">延迟</dt>
            <dd class="mt-1 tabular-nums">{{ probeLatencyText }}</dd>
          </div>
        </dl>
        <div v-if="updateMessage" role="status" :class="updateMessageClass">{{ updateMessage }}</div>
        <details v-if="updateCommand" class="mt-2 text-sm">
          <summary class="cursor-pointer text-gray-600">任务详情</summary>
          <div class="mt-1 flex items-center gap-2">
            <code class="break-all text-xs">{{ updateCommand }}</code>
            <CopyButton compact label="复制查询命令" :text="updateCommand" />
          </div>
        </details>

        <div class="mt-4 flex flex-wrap justify-end gap-3">
          <Button variant="outline" :disabled="probingUpdate || checkingUpdate || applyingUpdate" @click="probeUpdateSource">
            {{ probingUpdate ? '测速中...' : '测速' }}
          </Button>
          <Button variant="outline" :disabled="checkingUpdate || applyingUpdate || probingUpdate" @click="checkUpdate">
            {{ checkingUpdate ? '检查中...' : '检查更新' }}
          </Button>
          <Button :disabled="applyingUpdate || checkingUpdate || probingUpdate" @click="applyUpdate">
            {{ applyingUpdate ? '启动中...' : '开始更新' }}
          </Button>
        </div>
      </Card>
    </main>
  </div>
</template>

<script setup>
import CopyButton from '@/components/ui/CopyButton.vue'
import HintButton from '@/components/ui/HintButton.vue'
import { dismissSuccess } from '@/utils/feedback'
import { computed, onMounted, ref } from 'vue'
import api from '@/utils/api'
import AppHeader from '@/components/AppHeader.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import { setAppTitle } from '@/utils/publicConfig'

const titleForm = ref({ title: '' })
const accountForm = ref({
  username: '',
  currentPassword: '',
  newPassword: '',
  confirmPassword: '',
})

const savingTitle = ref(false)
const savingAccount = ref(false)
const probingUpdate = ref(false)
const checkingUpdate = ref(false)
const applyingUpdate = ref(false)
const titleMessage = ref('')
const titleMessageType = ref('success')
const accountMessage = ref('')
const accountMessageType = ref('success')
const updateMessage = ref('')
const updateMessageType = ref('success')
const updateCommand = ref('')
dismissSuccess(titleMessage, titleMessageType)
dismissSuccess(accountMessage, accountMessageType)
const versionInfo = ref({})
const updateCheck = ref(null)
const probeResult = ref(null)
const updateSourceStorageKey = 'labpanel:update-source'
const defaultUpdateSource = 'github'

const updateSources = [
  { label: 'GitHub', value: 'github' },
  { label: 'gh-proxy.org', value: 'gh-proxy-org' },
  { label: 'gh-proxy.com', value: 'gh-proxy' },
]

const readSavedUpdateSource = () => {
  if (typeof window === 'undefined') return defaultUpdateSource

  try {
    const savedSource = window.localStorage.getItem(updateSourceStorageKey)
    return updateSources.some((source) => source.value === savedSource) ? savedSource : defaultUpdateSource
  } catch {
    return defaultUpdateSource
  }
}

const saveUpdateSource = (source) => {
  if (typeof window === 'undefined') return

  try {
    window.localStorage.setItem(updateSourceStorageKey, source)
  } catch {
    // Ignore unavailable browser storage and keep the in-memory selection active.
  }
}

const updateSource = ref(readSavedUpdateSource())

const titleMessageClass = computed(() =>
  titleMessageType.value === 'success' ? 'text-sm text-green-600' : 'text-sm text-red-500'
)
const accountMessageClass = computed(() =>
  accountMessageType.value === 'success' ? 'text-sm text-green-600' : 'text-sm text-red-500'
)
const updateMessageClass = computed(() =>
  updateMessageType.value === 'success' ? 'text-sm text-green-600' : 'text-sm text-red-500'
)
const versionDisplay = computed(() => versionInfo.value.display || '')
const selectedUpdateSource = computed(() => updateSources.find((source) => source.value === updateSource.value))
const probeLatencyText = computed(() => {
  if (!probeResult.value) return '-'
  if (!probeResult.value.reachable) return '不可用'
  return `${probeResult.value.latencyMs} ms`
})

const loadSettings = async () => {
  const response = await api.get('/system-settings')
  titleForm.value.title = response.data.title || ''
  accountForm.value.username = response.data.username || ''
}

const loadVersion = async () => {
  const response = await api.get('/version')
  versionInfo.value = response.data || {}
}

const selectUpdateSource = (source) => {
  if (!updateSources.some((option) => option.value === source)) return

  updateSource.value = source
  saveUpdateSource(source)
  probeResult.value = null
  updateCheck.value = null
  updateCommand.value = ''
  updateMessage.value = ''
}

const saveTitle = async () => {
  titleMessage.value = ''
  const title = titleForm.value.title.trim()
  if (!title) {
    titleMessageType.value = 'error'
    titleMessage.value = '系统标题不能为空'
    return
  }

  savingTitle.value = true
  try {
    const response = await api.put('/system-settings/title', { title })
    setAppTitle(response.data.title || title)
    titleForm.value.title = response.data.title || title
    titleMessageType.value = 'success'
    titleMessage.value = response.data.message || '系统标题已更新'
  } catch (err) {
    titleMessageType.value = 'error'
    titleMessage.value = err.response?.data?.error || '保存系统标题失败'
  } finally {
    savingTitle.value = false
  }
}

const saveAccount = async () => {
  accountMessage.value = ''
  const username = accountForm.value.username.trim()
  const newPassword = accountForm.value.newPassword.trim()
  const confirmPassword = accountForm.value.confirmPassword.trim()

  if (!username || !accountForm.value.currentPassword) {
    accountMessageType.value = 'error'
    accountMessage.value = '账号和当前密码不能为空'
    return
  }
  if (newPassword !== confirmPassword) {
    accountMessageType.value = 'error'
    accountMessage.value = '两次输入的新密码不一致'
    return
  }

  savingAccount.value = true
  try {
    const response = await api.put('/system-settings/account', {
      username,
      currentPassword: accountForm.value.currentPassword,
      newPassword,
    })
    accountForm.value.username = response.data.username || username
    accountForm.value.currentPassword = ''
    accountForm.value.newPassword = ''
    accountForm.value.confirmPassword = ''
    accountMessageType.value = 'success'
    accountMessage.value = response.data.message || '管理员账号已更新'
  } catch (err) {
    accountMessageType.value = 'error'
    accountMessage.value = err.response?.data?.error || '保存管理员账号失败'
  } finally {
    savingAccount.value = false
  }
}

const probeUpdateSource = async () => {
  updateCommand.value = ''
  updateMessage.value = ''
  probeResult.value = null
  probingUpdate.value = true
  try {
    const response = await api.post('/system-update/probe', { source: updateSource.value })
    probeResult.value = response.data
    updateMessageType.value = response.data.reachable ? 'success' : 'error'
    const label = selectedUpdateSource.value?.label || response.data.source || '当前节点'
    updateMessage.value = response.data.reachable
      ? ''
      : `${label} 不可用：${response.data.message || '连通性检测失败'}`
  } catch (err) {
    updateMessageType.value = 'error'
    updateMessage.value = err.response?.data?.error || '测速失败'
  } finally {
    probingUpdate.value = false
  }
}

const checkUpdate = async () => {
  updateCommand.value = ''
  updateMessage.value = ''
  checkingUpdate.value = true
  try {
    await loadVersion()
    const response = await api.post('/system-update/check', { source: updateSource.value })
    updateCheck.value = response.data
    updateMessageType.value = 'success'
    updateMessage.value = response.data.message || '检查完成'
  } catch (err) {
    updateMessageType.value = 'error'
    updateMessage.value = err.response?.data?.error || '检查更新失败'
  } finally {
    checkingUpdate.value = false
  }
}

const applyUpdate = async () => {
  updateCommand.value = ''
  updateMessage.value = ''
  applyingUpdate.value = true
  try {
    const response = await api.post('/system-update/apply', { source: updateSource.value })
    updateMessageType.value = 'success'
    updateMessage.value = response.data.message || '更新任务已启动'
    updateCommand.value = response.data.command || ''
  } catch (err) {
    updateMessageType.value = 'error'
    updateMessage.value = err.response?.data?.error || '启动更新失败'
  } finally {
    applyingUpdate.value = false
  }
}

const reporting = ref({})
const reportBusy = ref(false)
const reportError = ref('')
function toggleReporting(event) {
  event.target.checked = reporting.value.enabled
  loadReporting(!reporting.value.enabled)
}
async function loadReporting(enabled) {
  reportBusy.value = true
  reportError.value = ''
  try {
    const response = enabled === undefined
      ? await api.get('/experiments/reporting?check=1')
      : await api.put('/experiments/reporting', { enabled })
    reporting.value = response.data
  } catch (err) {
    reportError.value = err.response?.data?.error || '实验上报设置请求失败'
  } finally {
    reportBusy.value = false
  }
}

onMounted(() => {
  loadReporting()
  loadSettings().catch((err) => {
    accountMessageType.value = 'error'
    accountMessage.value = err.response?.data?.error || '加载系统设置失败'
  })
  loadVersion().catch(() => {
    versionInfo.value = {}
  })
})
</script>
