<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { Copy, Info, Spinner, LogOut, Radio, ShieldUser, Type } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import SystemUpdate from '@/components/SystemUpdate.vue'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'
import { appTitle, logout, refresh, reporting, reportStatus, toast, username } from '@/lib/lab'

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
const confirmDisable = ref(false)

// Preserve edits while the shared data refreshes in the background.
watch(appTitle, (value, previous) => {
  if (title.value === previous) title.value = value
})
watch(username, (value, previous) => {
  if (admin.value === previous) admin.value = value
})

async function afterSave(message) {
  try {
    await refresh()
    toast(message)
  } catch (err) {
    toast(message + '，刷新失败，请重新加载页面', true)
  }
}

async function rename() {
  if (savingTitle.value) return
  const value = title.value.trim()
  if (!value) {
    titleError.value = '系统标题不能为空'
    return
  }
  titleError.value = ''
  savingTitle.value = true
  try {
    const result = await api('/system-settings/title', { method: 'PUT', body: { title: value } })
    title.value = result.title
    await afterSave(result.message || '系统标题已更新')
  } catch (err) {
    titleError.value = err.message || '保存系统标题失败'
  } finally {
    savingTitle.value = false
  }
}

function reviewAccount() {
  if (savingAccount.value) return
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
  if (savingAccount.value || !confirmAccount.value) return
  confirmAccount.value = false
  savingAccount.value = true
  try {
    const result = await api('/system-settings/account', {
      method: 'PUT',
      body: { username: admin.value.trim(), currentPassword: current.value, newPassword: password.value },
    })
    current.value = password.value = confirm.value = ''
    admin.value = result.username
    await afterSave(result.message || '管理员账号已更新')
  } catch (err) {
    accountError.value = err.message || '保存管理员账号失败'
  } finally {
    savingAccount.value = false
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
  if (next === false && !confirmDisable.value) return
  confirmDisable.value = false
  reportAction.value = saving ? '正在保存…' : '正在检查…'
  reportError.value = ''
  try {
    checkedReport.value = saving
      ? await api('/experiments/reporting', { method: 'PUT', body: { enabled: next } })
      : await api('/experiments/reporting?check=1')
    if (saving) await afterSave(checkedReport.value.enabled ? '实验上报已启用' : '实验上报已关闭')
  } catch (err) {
    reportError.value = err.message || '无法获取实验上报状态'
  } finally {
    reportAction.value = ''
  }
}

function toggleReporting(value) {
  if (value) loadReporting(true)
  else confirmDisable.value = true
}

onMounted(() => loadReporting())
</script>

<template>
  <div class="settings">
    <header class="page-head">
      <h1>系统设置</h1>
      <Button variant="outline" @click="logout"><LogOut />退出登录</Button>
    </header>
    <div class="sections">
      <div class="column">
        <form class="panel block-panel" @submit.prevent="rename" novalidate>
          <h2><Type :size="16" /><label for="app-title">系统标题</label></h2>
          <div class="inline-fields">
            <Input id="app-title" v-model="title" :disabled="savingTitle" @input="titleError = ''" />
            <Button type="submit" variant="outline" :disabled="savingTitle || title === appTitle">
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
              @update:model-value="toggleReporting" />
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
            <Button type="submit" :disabled="savingAccount || (admin.trim() === username && !password && !confirm)">{{ savingAccount ? '正在保存…' : '保存账号' }}</Button>
          </div>
        </form>
      </div>
      <SystemUpdate />
    </div>

    <Dialog v-model:open="confirmDisable">
      <DialogContent class="sm:max-w-sm">
        <DialogTitle>关闭实验上报？</DialogTitle>
        <DialogDescription>预览版与正式版（main）共用上报服务。关闭后，两边都会暂停接收实验注册和进度，已有作业会继续运行。</DialogDescription>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="confirmDisable = false">取消</Button>
          <Button variant="destructive" @click="loadReporting(false)">确认关闭</Button>
        </div>
      </DialogContent>
    </Dialog>
    <Dialog v-model:open="confirmAccount">
      <DialogContent class="sm:max-w-sm">
        <DialogTitle>修改管理员账号？</DialogTitle>
        <DialogDescription>预览版与正式版（main）共用管理员账号。保存后，两边都需要使用更新后的账号和密码登录。</DialogDescription>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="confirmAccount = false">取消</Button>
          <Button @click="saveAccount">确认保存</Button>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.settings { container-type:inline-size; max-width:1190px; margin:0 auto; }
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
.pair label { display:grid; gap:6px; color:#434852; }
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
@container(width < 430px) {
  .pair { grid-template-columns:minmax(0,1fr); }
  .connection [role=status] { gap:10px; }
}
</style>
