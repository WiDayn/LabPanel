<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Box, Copy, Info, Spinner, LogOut, Radio, ShieldUser, Type } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import EnvironmentCheck from '@/components/frp/EnvironmentCheck.vue'
import SystemUpdate from '@/components/SystemUpdate.vue'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'
import { appTitle, logout, refresh, refreshError, reporting, reportStatus, toast, username } from '@/lib/lab'

const controller = new AbortController()
const { signal } = controller
const title = ref(appTitle.value)
const admin = ref(username.value)
const current = ref('')
const password = ref('')
const confirm = ref('')
const accountError = ref('')
const titleError = ref('')
const savingTitle = ref(false)
const savingAccount = ref(false)
const confirmAccount = ref(false)
const reportChange = ref(null)
const savingDefaults = ref(false)
const configBusy = computed(() => savingTitle.value || savingAccount.value || savingDefaults.value)
const settingsUnavailable = computed(() => !username.value || refreshError.value.includes('系统设置'))

// Preserve edits while the shared data refreshes in the background.
watch(appTitle, (value, previous) => {
  if (title.value === previous) title.value = value
})
watch(username, (value, previous) => {
  if (admin.value === previous) admin.value = value
  if (confirmAccount.value) {
    confirmAccount.value = false
    accountError.value = '管理员账号已变化，请重新核对'
  }
})

async function afterSave(message, key = '系统设置') {
  try {
    await refresh()
    if (!refreshError.value.includes(key)) return toast(message)
  } catch {
    // The write succeeded even if the follow-up read failed.
  }
  toast(message + '，刷新失败，请重新加载页面', true)
}

async function rename() {
  if (configBusy.value || settingsUnavailable.value) return
  const value = title.value.trim()
  if (value === appTitle.value) return
  if (!value) {
    titleError.value = '系统标题不能为空'
    return
  }
  titleError.value = ''
  savingTitle.value = true
  try {
    const result = await api('/system-settings/title', { method: 'PUT', body: { title: value } })
    title.value = result.title || value
    if (!signal.aborted) appTitle.value = title.value
    await afterSave(result.message || '系统标题已更新')
  } catch (err) {
    titleError.value = err.message || '保存系统标题失败'
  } finally {
    savingTitle.value = false
  }
}

function reviewAccount() {
  if (configBusy.value || settingsUnavailable.value) return
  if (!admin.value.trim() || !current.value) {
    accountError.value = '账号和当前密码不能为空'
  } else if (password.value !== confirm.value) {
    accountError.value = '两次输入的新密码不一致'
  } else if (password.value !== password.value.trim()) {
    accountError.value = '新密码首尾不能有空格'
  } else if (admin.value.trim() === username.value && !password.value) {
    accountError.value = '请修改账号或填写新密码'
  } else {
    accountError.value = ''
    confirmAccount.value = true
  }
}

async function saveAccount() {
  if (configBusy.value || settingsUnavailable.value || !confirmAccount.value) return
  confirmAccount.value = false
  savingAccount.value = true
  try {
    const result = await api('/system-settings/account', {
      method: 'PUT',
      body: { username: admin.value.trim(), currentPassword: current.value, newPassword: password.value },
    })
    current.value = password.value = confirm.value = ''
    admin.value = result.username || admin.value.trim()
    if (!signal.aborted) username.value = admin.value
    await afterSave(result.message || '管理员账号已更新')
  } catch (err) {
    accountError.value = err.message || '保存管理员账号失败'
  } finally {
    savingAccount.value = false
  }
}

const defaults = ref({ lxcImage: '', lxcBackupDir: '' })
const savedDefaults = ref(null)
const loadingDefaults = ref(false)
const defaultsError = ref('')
const confirmDefaults = ref(false)
const defaultsChanged = computed(() => savedDefaults.value && (
  defaults.value.lxcImage.trim() !== savedDefaults.value.lxcImage ||
  defaults.value.lxcBackupDir.trim() !== savedDefaults.value.lxcBackupDir
))

async function readDefaults() {
  const data = await api('/app-config', { signal })
  if (typeof data?.lxcImage !== 'string' || typeof data?.lxcBackupDir !== 'string') {
    throw new Error('容器默认设置不完整，请重新读取')
  }
  return { lxcImage: data.lxcImage || 'ubuntu:22.04', lxcBackupDir: data.lxcBackupDir || './backups' }
}

async function loadDefaults() {
  if (loadingDefaults.value || signal.aborted) return
  loadingDefaults.value = true
  defaultsError.value = ''
  try {
    const data = await readDefaults()
    savedDefaults.value = data
    defaults.value = { ...data }
  } catch (err) {
    savedDefaults.value = null
    defaultsError.value = err.message || '无法读取容器默认设置'
  } finally {
    loadingDefaults.value = false
  }
}

function reviewDefaults() {
  if (configBusy.value || loadingDefaults.value || !defaultsChanged.value) return
  if (!defaults.value.lxcImage.trim() || !defaults.value.lxcBackupDir.trim()) {
    defaultsError.value = '请填写 LXC 镜像和容器备份目录'
    return
  }
  defaultsError.value = ''
  confirmDefaults.value = true
}

async function saveDefaults() {
  if (configBusy.value || !confirmDefaults.value || !defaultsChanged.value) return
  confirmDefaults.value = false
  savingDefaults.value = true
  try {
    // Both fields are required by the service, even when only one was edited.
    const current = await readDefaults()
    if (signal.aborted) return
    if (current.lxcImage !== savedDefaults.value.lxcImage || current.lxcBackupDir !== savedDefaults.value.lxcBackupDir) {
      savedDefaults.value = null
      defaultsError.value = '容器默认设置已变化，请重新读取后核对'
      return
    }
    const result = await api('/app-config', {
      method: 'PUT',
      body: { lxcImage: defaults.value.lxcImage.trim(), lxcBackupDir: defaults.value.lxcBackupDir.trim() },
    })
    toast(result.message || '容器默认设置已更新')
    await loadDefaults()
  } catch (err) {
    defaultsError.value = err.message || '保存容器默认设置失败'
  } finally {
    savingDefaults.value = false
  }
}

const reportAction = ref('')
const reportError = ref('')
const checkedReport = ref(null)
const status = computed(() => checkedReport.value ?? reportStatus.value)
const enabled = computed(() => checkedReport.value?.enabled ?? reporting.value)
const reportKnown = computed(() => typeof status.value.enabled === 'boolean')
const checks = { dns: 'DNS', health: 'HTTP' }

// A normal status poll omits the DNS and HTTP tests. Keep the last check
// only while the gateway and its listening state are unchanged.
watch(reportStatus, value => {
  if (!checkedReport.value) return
  if ('dns' in value || ['enabled', 'listening', 'host', 'error'].some(key => value[key] !== checkedReport.value[key])) {
    checkedReport.value = null
  }
})

async function loadReporting(next) {
  if (reportAction.value) return
  const saving = typeof next === 'boolean'
  if (saving && (reportChange.value !== next || !reportKnown.value || next === enabled.value)) return
  reportChange.value = null
  reportAction.value = saving ? '正在保存…' : '正在检查…'
  reportError.value = ''
  try {
    checkedReport.value = saving
      ? await api('/experiments/reporting', { method: 'PUT', body: { enabled: next } })
      : await api('/experiments/reporting?check=1', { signal })
    if (saving) await afterSave(checkedReport.value.enabled ? '实验上报已启用' : '实验上报已关闭', '上报')
  } catch (err) {
    reportError.value = err.message || '无法获取实验上报状态'
  } finally {
    reportAction.value = ''
  }
}

watch(enabled, () => { reportChange.value = null })
onMounted(() => {
  loadReporting()
  loadDefaults()
})
onBeforeUnmount(() => controller.abort())
</script>

<template>
  <div class="settings">
    <header class="page-head">
      <div class="flex items-center gap-1">
        <h1>系统设置</h1>
        <Popover>
          <PopoverTrigger class="icon-btn" aria-label="共享设置说明"><Info :size="15" /></PopoverTrigger>
          <PopoverContent class="text-sm">预览版与正式版共用系统标题、管理员账号、实验上报和容器默认设置。</PopoverContent>
        </Popover>
      </div>
      <Button variant="outline" @click="logout"><LogOut />退出登录</Button>
    </header>
    <div class="sections">
      <div class="column">
        <form class="panel block-panel" @submit.prevent="rename" novalidate>
          <h2><Type :size="16" /><label for="app-title">系统标题</label></h2>
          <div class="inline-fields">
            <Input id="app-title" v-model="title" :disabled="savingTitle || settingsUnavailable" @input="titleError = ''" />
            <Button type="submit" variant="outline" :disabled="configBusy || settingsUnavailable || title.trim() === appTitle">
              {{ savingTitle ? '保存中…' : '保存' }}
            </Button>
          </div>
          <p role="alert" v-if="titleError">{{ titleError }}</p>
        </form>

        <section class="panel block-panel">
          <div class="line">
            <h2><Radio :size="17" />实验上报
              <Popover>
                <PopoverTrigger class="icon-btn" aria-label="实验上报说明"><Info :size="14" /></PopoverTrigger>
                <PopoverContent class="text-sm">启用时自动预留网桥 IP 并配置 DNS。同一 LXD 容器内的用户共享实验读写权限。</PopoverContent>
              </Popover>
            </h2>
            <Switch :model-value="enabled" :disabled="!!reportAction || !reportKnown" aria-label="启用实验上报"
              @update:model-value="reportChange = $event" />
          </div>
          <div v-if="status.host" class="address line">
            <code>{{ status.host }}</code>
            <button class="icon-btn" aria-label="复制上报地址" @click="copyText('http://' + status.host, '上报地址')">
              <Copy :size="15" />
            </button>
          </div>
          <div class="line connection">
            <div role="status">
              <template v-if="reportAction"><Spinner :size="14" class="animate-spin" />{{ reportAction }}</template>
              <span v-else-if="reportError || status.error" class="error">{{ reportError || status.error }}</span>
              <template v-else-if="!reportKnown">无法获取上报状态</template>
              <template v-else-if="!enabled">已关闭</template>
              <span v-else-if="status.listening === false" class="error">上报服务未监听</span>
              <template v-else>
                <span v-for="(label, key) in checks" :key="key" :class="{ error: status[key] === false }">
                  <i class="live-dot" :class="{ unknown: status[key] == null }"></i>
                  {{ label }} {{ status[key] == null ? '未检查' : status[key] ? '正常' : '异常' }}
                </span>
              </template>
            </div>
            <Button size="sm" variant="outline" :disabled="!!reportAction || (reportKnown && !enabled && !reportError)"
              @click="loadReporting()">{{ reportError ? '重试' : '检查连通性' }}</Button>
          </div>
        </section>

        <form class="panel block-panel" novalidate @input="accountError = ''" @submit.prevent="reviewAccount">
          <h2><ShieldUser :size="17" />管理员账号</h2>
          <div class="pair">
            <label>账号<Input v-model="admin" name="username" autocapitalize="off" autocomplete="username" :spellcheck="false" :disabled="savingAccount" /></label>
            <label>当前密码<Input v-model="current" type="password" autocomplete="current-password" :disabled="savingAccount" /></label>
            <label>新密码（可选）<Input v-model="password" type="password" autocomplete="new-password" :disabled="savingAccount" /></label>
            <label>确认新密码<Input v-model="confirm" type="password" autocomplete="new-password" :disabled="savingAccount" /></label>
          </div>
          <div class="line save">
            <p role="alert" v-if="accountError">{{ accountError }}</p>
            <Button type="submit" :disabled="configBusy || settingsUnavailable || (admin.trim() === username && !password && !confirm)">{{ savingAccount ? '正在保存…' : '保存账号' }}</Button>
          </div>
        </form>

        <form class="panel block-panel" novalidate @input="defaultsError = ''" @submit.prevent="reviewDefaults">
          <h2><Box :size="17" />容器默认设置</h2>
          <div v-if="loadingDefaults" role="status" class="inline-fields muted">
            <Spinner :size="14" class="animate-spin" />正在读取容器默认设置…
          </div>
          <div v-else-if="savedDefaults" class="pair">
            <label>LXC 镜像
              <Input v-model="defaults.lxcImage" :disabled="savingDefaults" :spellcheck="false" autocapitalize="off" placeholder="ubuntu:22.04" />
            </label>
            <label>容器备份目录
              <Input v-model="defaults.lxcBackupDir" :disabled="savingDefaults" :spellcheck="false" autocapitalize="off" placeholder="./backups" />
            </label>
          </div>
          <div v-if="!loadingDefaults" class="line save">
            <p v-if="defaultsError" role="alert">{{ defaultsError }}</p>
            <Button v-if="!savedDefaults" type="button" variant="outline" @click="loadDefaults">重新读取</Button>
            <Button v-else type="submit" variant="outline" :disabled="configBusy || !defaultsChanged">
              {{ savingDefaults ? '保存中…' : '保存容器设置' }}
            </Button>
          </div>
        </form>
      </div>
      <div class="column">
        <SystemUpdate />
        <EnvironmentCheck />
      </div>
    </div>

    <Dialog :open="reportChange !== null" @update:open="open => { if (!open) reportChange = null }">
      <DialogContent class="sm:max-w-sm">
        <DialogTitle>{{ reportChange ? '启用' : '关闭' }}实验上报？</DialogTitle>
        <DialogDescription v-if="reportChange">预览版与正式版共用上报服务。启用后会自动预留网桥 IP 并配置 DNS，同一 LXD 容器内的用户共享实验读写权限。</DialogDescription>
        <DialogDescription v-else>预览版与正式版共用上报服务。关闭后，两边都会暂停接收实验注册和进度，已有作业会继续运行。</DialogDescription>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="reportChange = null">取消</Button>
          <Button :variant="reportChange ? 'default' : 'destructive'" :disabled="!!reportAction || !reportKnown"
            @click="loadReporting(reportChange)">{{ reportChange ? '确认启用' : '确认关闭' }}</Button>
        </div>
      </DialogContent>
    </Dialog>
    <Dialog v-model:open="confirmAccount">
      <DialogContent class="sm:max-w-sm">
        <DialogTitle>修改管理员账号？</DialogTitle>
        <DialogDescription>预览版与正式版（main）共用管理员账号。保存后，两边都需要使用更新后的账号和密码登录。</DialogDescription>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="confirmAccount = false">取消</Button>
          <Button :disabled="configBusy || settingsUnavailable" @click="saveAccount">确认保存</Button>
        </div>
      </DialogContent>
    </Dialog>
    <Dialog v-model:open="confirmDefaults">
      <DialogContent class="grid-cols-1 sm:max-w-sm">
        <DialogTitle>修改容器默认设置？</DialogTitle>
        <DialogDescription>预览版和正式版后续创建容器、备份时都会使用以下配置。</DialogDescription>
        <dl class="defaults">
          <dt>LXC 镜像</dt><dd>{{ defaults.lxcImage.trim() }}</dd>
          <dt>备份目录</dt><dd>{{ defaults.lxcBackupDir.trim() }}</dd>
        </dl>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="confirmDefaults = false">取消</Button>
          <Button :disabled="configBusy" @click="saveDefaults">确认保存</Button>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.settings { container-type:inline-size; max-width:1190px; margin:0 auto; }
.defaults { display:grid; grid-template-columns:auto minmax(0,1fr); gap:7px 12px; font-size:13px; }
.defaults dt { color:var(--muted); }
.defaults dd { overflow-wrap:anywhere; }
.sections { display:grid; grid-template-columns:minmax(0,1.09fr) minmax(0,.91fr); gap:18px; align-items:start; }
.column { display:flex; flex-direction:column; gap:16px; min-width:0; }
.block-panel { padding:20px; display:grid; grid-template-columns:minmax(0,1fr); gap:16px; font-size:13px; }
.block-panel h2,.line,.inline-fields,.connection [role=status],.connection span { display:flex; align-items:center; gap:9px; }
.block-panel h2 { font-size:16px; letter-spacing:-.02em; }
h2 .icon-btn { margin-left:-5px; }
.line { justify-content:space-between; }
.address { padding:6px 9px 6px 14px; font-size:13px; border-radius:10px; background:var(--soft); }
.address code { user-select:all; overflow-wrap:anywhere; }
.address button { flex-shrink:0; }
.connection { font-size:12px; color:#475460; flex-wrap:wrap; }
.connection [role=status] { flex-wrap:wrap; gap:8px 16px; margin-left:4px; min-width:0; }
.error .live-dot { background:var(--danger); box-shadow:0 0 0 3px #b3343f14; }
.live-dot.unknown { background:var(--muted); box-shadow:none; }
.pair { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:13px; }
.pair label { display:grid; grid-template-columns:minmax(0,1fr); gap:6px; color:#434852; }
.save { flex-wrap:wrap; }
.save button { margin-left:auto; }
[role=alert],.error { font-size:12px; color:var(--danger); overflow-wrap:anywhere; }
@media (max-height:865px) and (min-width:900px) {
  .block-panel, .system-update { padding:16px; gap:12px; }
  .pair { gap:10px 13px; }
  .column { gap:12px; }
}
@container(width < 800px) {
  .sections { grid-template-columns:minmax(0,1fr); gap:14px; }
  .column { gap:14px; }
  .block-panel { padding:16px; gap:13px; }
}
@container(width < 550px) {
}
@container(width < 430px) {
  .pair { grid-template-columns:minmax(0,1fr); }
  .connection [role=status] { gap:10px; }
}
</style>
