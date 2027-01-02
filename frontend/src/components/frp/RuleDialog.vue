<script setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { Refresh } from '@/icons'
import Choice from '@/components/Choice.vue'
import Tip from '@/components/Tip.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { canBind, conflict, endpoint, originalIndex, readTargets, recheckRules, sameBinding, sameRule } from './rules'

const props = defineProps({ action: String, rule: Object, snapshot: Object })
const emit = defineEmits(['close', 'saved'])
const original = props.rule
const deleting = props.action === 'delete'
const title = { add: '新增代理', edit: '编辑代理', delete: '删除代理' }[props.action]
const draft = ref({
  name: original?.name ?? '',
  localIP: original?.localIP ?? '127.0.0.1',
  localPort: original?.localPort ?? 22,
  remotePort: original?.remotePort ?? 20022,
  comment: original?.comment ?? '',
})
const mode = ref(original?.binding ? 'container' : 'manual')
const initialType = original?.type.toLowerCase() ?? 'tcp'
const protocol = ref(canBind(initialType) ? initialType : 'other')
const otherType = ref(protocol.value === 'other' ? initialType : '')
const modes = computed(() => [
  { value: 'manual', label: '手动目标' },
  { value: 'container', label: '绑定容器', disabled: protocol.value === 'other' },
])
const protocols = computed(() => [
  { value: 'tcp', label: 'TCP' },
  { value: 'udp', label: 'UDP' },
  { value: 'other', label: '其他', disabled: mode.value === 'container' },
])
const targets = shallowRef([])
const selected = ref('')
const target = computed(() => targets.value[selected.value]?.binding)
const options = computed(() => targets.value.map(({ binding, disabled }, index) => ({
  value: String(index), disabled,
  label: `${binding.container} · ${binding.device} · ${binding.address}${disabled ? '（归属冲突）' : ''}`,
})))
const loading = ref(false)
const targetError = ref('')
const error = ref('')
const saving = ref(false)
const reviewed = shallowRef(null)
const reviewing = computed(() => deleting || !!reviewed.value)
const backButton = ref(null)
const nameInput = ref(null)
const lifetime = new AbortController()
let request

async function loadTargets() {
  request?.abort()
  selected.value = ''
  targets.value = []
  targetError.value = ''
  loading.value = false
  if (deleting || mode.value !== 'container') return
  request = new AbortController()
  const { signal } = request
  loading.value = true
  try {
    const list = await readTargets(signal)
    if (signal.aborted) return
    targets.value = list
    if (original?.binding) {
      const index = list.findIndex(item => !item.disabled && sameBinding(item.binding, original.binding))
      if (index !== -1) selected.value = String(index)
    }
  } catch (err) {
    if (!signal.aborted) targetError.value = err.message || '无法读取容器网卡'
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

watch(mode, loadTargets, { immediate: true })
onBeforeUnmount(() => {
  request?.abort()
  lifetime.abort()
})

function port(value) {
  const text = String(value).trim()
  const number = Number(text)
  return /^\d+$/.test(text) && number >= 1 && number <= 65535 ? number : null
}

const proxy = computed(() => {
  const binding = mode.value === 'container' ? target.value : null
  return {
    name: draft.value.name.trim(),
    type: protocol.value === 'other' ? otherType.value.trim().toLowerCase() : protocol.value,
    localIP: binding?.address || draft.value.localIP.trim(),
    localPort: port(draft.value.localPort),
    remotePort: port(draft.value.remotePort),
    comment: draft.value.comment,
    binding,
  }
})
const collision = computed(() => conflict(props.snapshot.proxies, proxy.value, original))
const unchanged = computed(() => original && sameRule(original, proxy.value))

function validate(rule) {
  if (!rule.name || !rule.type) return '请填写名称和协议类型'
  if (mode.value === 'container') {
    if (!canBind(rule.type)) return '容器绑定仅支持 TCP 和 UDP'
    if (!rule.binding || loading.value || targets.value[selected.value]?.disabled) return '请选择可用的容器网卡'
  } else if (!rule.localIP) return '请输入目标地址'
  if (!rule.localPort || !rule.remotePort) return '本地和远程端口须为 1 至 65535 的整数'
  return collision.value
}

async function reviewChange() {
  if (saving.value || reviewing.value || unchanged.value) return
  error.value = validate(proxy.value)
  if (error.value) return
  reviewed.value = proxy.value
  await nextTick()
  backButton.value?.$el.focus()
}

async function goBack() {
  if (saving.value) return
  if (deleting) return emit('close')
  error.value = ''
  reviewed.value = null
  await nextTick()
  nameInput.value?.$el.focus()
}

async function save() {
  if (saving.value || !reviewing.value) return
  saving.value = true
  error.value = ''
  const { signal } = lifetime
  try {
    const rules = await recheckRules(props.snapshot, signal)
    if (signal.aborted) return
    const index = original ? originalIndex(rules, original) : null
    const next = reviewed.value
    if (!deleting) {
      const problem = conflict(rules, next, original)
      if (problem) throw new Error(problem)
    }
    let result
    if (deleting) {
      result = await api('/proxies', { method: 'DELETE', body: { index, name: original.name } })
    } else if (original) {
      result = await api('/proxies', { method: 'PUT', body: { index, originalName: original.name, proxy: next } })
    } else {
      result = await api('/proxies', { method: 'POST', body: { proxy: next } })
    }
    if (!signal.aborted) emit('saved', result.message || title + '成功')
  } catch (err) {
    error.value = err.message || title + '失败，请重载配置后核对'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog :open="true" @update:open="open => { if (!open && !saving) emit('close') }">
    <DialogContent class="grid-cols-1" :show-close-button="!saving">
      <DialogTitle>{{ reviewing ? '确认' + title + '？' : title }}</DialogTitle>
      <DialogDescription v-if="!reviewing" class="sr-only">设置 FRP 代理的映射端口和转发目标</DialogDescription>
      <form v-if="!reviewing" novalidate @input="error = ''" @submit.prevent="reviewChange">
        <div class="pair">
          <label>名称<Input ref="nameInput" v-model="draft.name" autocomplete="off" :spellcheck="false" /></label>
          <div class="field">
            <label for="frp-protocol">类型</label>
            <Choice id="frp-protocol" v-model="protocol" :options="protocols" label="类型" class="w-full"
              @update:model-value="error = ''" />
          </div>
        </div>
        <label v-if="protocol === 'other'">协议类型<Input v-model="otherType" :spellcheck="false" /></label>
        <div class="field">
          <label for="frp-mode">目标模式</label>
          <Choice id="frp-mode" v-model="mode" :options="modes" label="目标模式" class="w-full"
            @update:model-value="error = ''" />
        </div>
        <label v-if="mode === 'manual'">目标地址
          <Input v-model="draft.localIP" placeholder="127.0.0.1" :spellcheck="false" autocapitalize="off" />
        </label>
        <div v-else class="field">
          <label for="frp-target">容器网卡</label>
          <div class="select-target">
            <Choice id="frp-target" v-model="selected" label="容器网卡" :options="options" :disabled="loading"
              :placeholder="loading ? '正在读取…' : '请选择容器网卡'" class="w-full" @update:model-value="error = ''" />
            <Tip text="刷新容器网卡">
              <Button type="button" variant="outline" size="icon" aria-label="刷新容器网卡" :disabled="loading" @click="loadTargets">
                <Refresh :class="{ 'animate-spin': loading }" />
              </Button>
            </Tip>
          </div>
          <p v-if="targetError" role="alert">{{ targetError }}</p>
          <p v-else-if="!loading && !targets.length" class="muted">没有可用的运行中 LXD 容器网卡。</p>
          <p v-else-if="!loading && original?.binding && !target" role="alert">原网卡或地址无法核验，请重新选择。</p>
          <p v-else-if="!loading && targets.every(item => item.disabled)" role="alert">地址归属冲突，请核对容器网卡。</p>
        </div>
        <div class="pair">
          <label>本地端口<Input v-model="draft.localPort" inputmode="numeric" placeholder="22" /></label>
          <label>远程端口<Input v-model="draft.remotePort" inputmode="numeric" placeholder="20022" /></label>
        </div>
        <label>备注（可选）<Input v-model="draft.comment" /></label>
        <p v-if="error || collision" role="alert">{{ error || collision }}</p>
        <div class="actions">
          <Button type="button" variant="outline" @click="emit('close')">取消</Button>
          <Button type="submit" :disabled="unchanged || !!collision || (mode === 'container' && (loading || !target))">保存</Button>
        </div>
      </form>

      <template v-else>
        <DialogDescription>
          预览版与正式版共用 FRP 配置。{{ deleting ? '删除后该端口将停止转发。' : original ? '保存后立即应用，可能中断原有连接。' : '保存后将通过远程端口开放目标服务。' }}
        </DialogDescription>
        <template v-for="(rule, index) in [original, reviewed]" :key="index">
          <div v-if="rule" class="summary">
            <div><span class="muted">{{ index ? '保存后' : '原规则' }}</span><strong>{{ rule.name }}</strong>
              <span v-if="rule.paused">已暂停</span>
            </div>
            <code>{{ rule.type.toUpperCase() }} {{ endpoint(snapshot.serverAddr, rule.remotePort) }} → {{ endpoint(rule.localIP, rule.localPort) }}</code>
            <span>{{ rule.binding ? rule.binding.container + ' · ' + rule.binding.device : '手动目标' }}</span>
            <span v-if="rule.comment" class="muted">{{ rule.comment }}</span>
          </div>
        </template>
        <p v-if="original?.paused && !deleting">保存后会重新启用这条暂停的规则。</p>
        <p v-if="original?.binding && !sameBinding(original.binding, reviewed?.binding)">解除原绑定后，已保留的地址仍由 LXD 管理。</p>
        <p v-if="reviewed?.binding">系统将核对 DHCP 租约，并为所选网卡保留此地址。</p>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="actions">
          <Button ref="backButton" variant="outline" :disabled="saving" @click="goBack">{{ deleting ? '取消' : '返回编辑' }}</Button>
          <Button :variant="deleting ? 'destructive' : 'default'" :disabled="saving" @click="save">
            {{ saving ? '提交中…' : deleting ? '确认删除' : '确认保存' }}
          </Button>
        </div>
      </template>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
form, .field, form label, .summary, .pair { display:grid; grid-template-columns:minmax(0,1fr); gap:6px; font-size:13px; }
form { gap:14px; }
.field label { display:block; }
.pair { grid-template-columns:minmax(0,1fr) minmax(0,1fr); gap:12px; }
.select-target, .actions, .summary > div { display:flex; align-items:center; gap:8px; }
.actions { justify-content:flex-end; }
.summary, p { font-size:13px; overflow-wrap:anywhere; }
.summary { padding:12px; background:var(--soft); border-radius:var(--control-radius); }
.summary > div { flex-wrap:wrap; }
.summary code, .field p { font-size:12px; }
[role=alert] { color:var(--danger); }
@media (max-width:370px) {
  .pair { gap:8px; }
  .pair:first-child { grid-template-columns:minmax(0,1fr); }
}
</style>
