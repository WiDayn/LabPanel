<script setup>
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { ChevronDown, Copy, Network, Power, Refresh, Spinner } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import EnvironmentCheck from '@/components/frp/EnvironmentCheck.vue'
import RuleTable from '@/components/frp/RuleTable.vue'
import RuleDialog from '@/components/frp/RuleDialog.vue'
import BindingReview from '@/components/frp/BindingReview.vue'
import { endpoint, readRules } from '@/components/frp/rules'
import Tip from '@/components/Tip.vue'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'
import { toast } from '@/lib/lab'

const ready = ref(false)
const snapshot = shallowRef(null)
const loadingRules = ref(false)
const rulesError = ref('')
const service = shallowRef(null)
const loadingStatus = ref(false)
const statusError = ref('')
const showDetail = ref(false)
const detailCommand = computed(() => service.value?.detailCommand || 'systemctl status frpc')
const confirmRestart = ref(false)
const restarting = ref(false)
const restartError = ref('')
const change = shallowRef(null)
const review = shallowRef(null)
const controller = new AbortController()
const { signal } = controller
const locked = computed(() => loadingRules.value || !!rulesError.value || !snapshot.value || restarting.value)

async function loadRules() {
  if (loadingRules.value || signal.aborted) return
  loadingRules.value = true
  rulesError.value = ''
  try {
    snapshot.value = await readRules(signal)
  } catch (err) {
    if (!signal.aborted) rulesError.value = err.message || '读取 FRP 配置失败'
  } finally {
    loadingRules.value = false
  }
}

async function loadStatus() {
  if (loadingStatus.value || signal.aborted) return
  loadingStatus.value = true
  statusError.value = ''
  try {
    const result = await api('/status', { signal })
    if (typeof result?.active !== 'boolean') throw new Error('无法识别 FRP 服务状态')
    service.value = result
  } catch (err) {
    service.value = null
    if (!signal.aborted) statusError.value = err.message || '获取 FRP 服务状态失败'
  } finally {
    loadingStatus.value = false
  }
}

function loadPanel() {
  ready.value = true
  loadStatus()
  loadRules()
}

async function restart() {
  if (!confirmRestart.value || restarting.value || !service.value) return
  restarting.value = true
  restartError.value = ''
  try {
    const result = await api('/restart', { method: 'POST', timeoutMs: 65000 })
    if (signal.aborted) return
    confirmRestart.value = false
    toast(result.message || 'FRP 服务已重启')
  } catch (err) {
    restartError.value = err.message || '无法确认重启结果，请核对服务状态'
  } finally {
    await loadStatus()
    restarting.value = false
  }
}

function openRule(action, rule) {
  if (locked.value || change.value || review.value) return
  change.value = { action, rule }
}

function saved(message) {
  change.value = null
  toast(message)
  loadPanel()
}

onBeforeUnmount(() => controller.abort())
</script>

<template>
  <div class="frp">
    <header class="page-head">
      <h1>端口转发</h1>
      <div v-if="ready" class="actions">
        <Button variant="outline" :disabled="loadingRules || restarting" @click="loadRules">
          <Refresh :class="{ 'animate-spin': loadingRules }" />{{ loadingRules ? '重载中…' : '重载配置' }}
        </Button>
        <Button :disabled="locked" @click="openRule('add')">新增代理</Button>
      </div>
    </header>

    <EnvironmentCheck frp-only @ready="loadPanel" />
    <template v-if="ready">
      <section class="panel service">
        <div class="service-line">
          <h2><Network :size="17" />FRP 服务</h2>
          <div role="status">
            <template v-if="restarting || loadingStatus">
              <Spinner :size="14" class="animate-spin" />{{ restarting ? '正在重启…' : '正在刷新…' }}
            </template>
            <span v-else-if="statusError" class="error">{{ statusError }}</span>
            <template v-else-if="service">
              <i class="live-dot" :class="{ stopped: !service.active }"></i>
              {{ service.active ? '运行中' : '已停止' }}<span class="muted">{{ service.status }}</span>
            </template>
          </div>
          <span v-if="snapshot?.serverAddr" class="server">
            <span class="muted">服务器</span>
            <code>{{ snapshot.serverPort ? endpoint(snapshot.serverAddr, snapshot.serverPort) : snapshot.serverAddr }}</code>
          </span>
          <div class="actions">
            <Button variant="outline" size="sm" :disabled="loadingStatus || restarting" @click="loadStatus">
              {{ statusError ? '重试' : '刷新状态' }}
            </Button>
            <Button variant="outline" size="sm" :disabled="!service || loadingStatus || restarting"
              @click="restartError = ''; confirmRestart = true"><Power />重启服务</Button>
            <Button variant="ghost" size="sm" :disabled="!service" aria-controls="frp-detail"
              :aria-expanded="showDetail" @click="showDetail = !showDetail">
              详情<ChevronDown :class="{ flipped: showDetail }" />
            </Button>
          </div>
        </div>
        <div v-show="showDetail && service" id="frp-detail" class="detail">
          <div class="command">
            <code>{{ detailCommand }}</code>
            <Tip text="复制查询命令">
              <button class="icon-btn" aria-label="复制查询命令" @click="copyText(detailCommand, '查询命令')">
                <Copy :size="15" />
              </button>
            </Tip>
          </div>
          <pre v-if="service?.statusDetail" tabindex="0" aria-label="服务详细状态">{{ service.statusDetail }}</pre>
          <p v-else class="muted">暂无详细状态</p>
        </div>
      </section>

      <RuleTable :snapshot="snapshot" :loading="loadingRules" :error="rulesError" :disabled="locked"
        @edit="openRule('edit', $event)" @delete="openRule('delete', $event)" @review="review = $event" />

      <RuleDialog v-if="change" v-bind="change" :snapshot="snapshot" @close="change = null" @saved="saved" />
      <BindingReview v-if="review" :rules="review" :snapshot="snapshot" :refreshing="loadingRules"
        @close="review = null" @updated="loadRules" />
      <Dialog :open="confirmRestart" @update:open="value => { if (!restarting) confirmRestart = value }">
        <DialogContent class="sm:max-w-sm" :show-close-button="!restarting">
          <DialogTitle>重启 FRP 服务？</DialogTitle>
          <DialogDescription>
            预览版与正式版共用 FRP 服务。重启会短暂中断所有转发连接，包括通过这些端口建立的 SSH 会话。
          </DialogDescription>
          <p v-if="restartError" role="alert" class="error">{{ restartError }}</p>
          <div class="actions justify-end">
            <Button variant="outline" :disabled="restarting" @click="confirmRestart = false">取消</Button>
            <Button variant="destructive" :disabled="restarting || !service" @click="restart">
              {{ restarting ? '重启中…' : '确认重启' }}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </template>
  </div>
</template>

<style scoped>
.frp { container-type:inline-size; max-width:1440px; margin:0 auto; }
.service { padding:14px 18px; margin-bottom:16px; font-size:13px; }
.service-line, h2, .actions, [role=status], .server, .command { display:flex; align-items:center; gap:8px; }
.service-line, .actions { flex-wrap:wrap; }
.service-line { gap:12px 18px; }
.service-line .actions { margin-left:auto; }
.server, [role=status], .detail { overflow-wrap:anywhere; min-width:0; font-size:12px; }
.server .muted { flex-shrink:0; }
.server code { user-select:all; }
.live-dot.stopped { background:var(--danger); }
.error { color:var(--danger); overflow-wrap:anywhere; font-size:13px; }
.flipped { transform:rotate(180deg); }
.detail { border-top:1px solid var(--line); margin-top:12px; padding-top:10px; }
.command { margin-bottom:6px; }
pre { background:var(--soft); padding:12px; border-radius:var(--control-radius); max-height: min(38dvh,320px); overflow:auto; }
@container(width < 740px) {
  .service { padding:14px; }
  .service-line { gap:10px 14px; }
  .server { flex-basis:100%; }
  .service-line .actions { margin-left:0; }
}
@container(width < 360px) {
  .actions { gap:5px; }
  .actions button { padding-inline:8px; }
}
</style>
