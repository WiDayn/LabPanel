<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, Spinner } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { api } from '@/lib/api'
import { endpoint, originalIndex, readTargets, recheckRules } from './rules'

const props = defineProps({ rules: Array, snapshot: Object, refreshing: Boolean })
const emit = defineEmits(['close', 'updated'])
const snapshot = props.snapshot
const rows = ref([])
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const result = ref('')
const eligible = computed(() => rows.value.filter(row => row.target && !row.done))
const selected = computed(() => eligible.value.filter(row => row.selected))
const all = computed(() => eligible.value.length > 0 && selected.value.length === eligible.value.length)
const lifetime = new AbortController()
const { signal } = lifetime

async function load() {
  if (loading.value || saving.value) return
  loading.value = true
  error.value = ''
  try {
    const targets = await readTargets(signal)
    if (signal.aborted) return
    rows.value = props.rules.map(rule => {
      const match = targets.find(item => !item.disabled && item.binding.address === rule.localIP &&
        item.binding.container === rule.candidate)
      return {
        rule, target: match?.binding, selected: !!match && props.rules.length === 1, done: false,
        error: match ? '' : '地址归属已变化或存在冲突，请重载配置后核对',
      }
    })
  } catch (err) {
    error.value = err.message || '无法读取容器网卡'
  } finally {
    loading.value = false
  }
}

function toggleAll() {
  const next = !all.value
  for (const row of eligible.value) row.selected = next
}

async function bind(row, current) {
  const { rule, target } = row
  const index = originalIndex(current, rule)
  if (current[index].candidate !== target.container) {
    throw new Error('候选容器已变化，请重载配置后核对')
  }
  const { binding } = await api('/proxies/confirm-binding', {
    method: 'POST', body: { name: rule.name, binding: target }, timeoutMs: 60000,
  })
  // A duplicate LXD UUID may be replaced on the first confirmation for this container.
  if (binding?.instanceId && binding.instanceId !== target.instanceId) {
    for (const other of rows.value) {
      if (other.target?.instanceId === target.instanceId && other.target.container === target.container) {
        other.target = { ...other.target, instanceId: binding.instanceId }
      }
    }
  }
  row.done = true
  row.selected = false
}

async function confirmBindings() {
  if (loading.value || props.refreshing || saving.value || !selected.value.length) return
  saving.value = true
  error.value = result.value = ''
  const batch = selected.value
  let succeeded = 0
  try {
    const current = await recheckRules(snapshot, signal)
    for (const row of batch) {
      if (signal.aborted) return
      row.error = ''
      try {
        await bind(row, current)
        succeeded++
      } catch (err) {
        row.error = err.message || '无法确认绑定结果，请重载配置后核对'
      }
    }
    result.value = `已绑定 ${succeeded} 条` + (succeeded < batch.length ? `，${batch.length - succeeded} 条需要处理` : '')
    if (!signal.aborted) emit('updated')
  } catch (err) {
    error.value = err.message || '无法核对代理配置'
  } finally {
    saving.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => lifetime.abort())
</script>

<template>
  <Dialog :open="true" @update:open="open => { if (!open && !saving) emit('close') }">
    <DialogContent class="grid-cols-1 sm:max-w-xl" :show-close-button="!saving">
      <DialogTitle>确认容器绑定</DialogTitle>
      <DialogDescription>绑定会为所选 LXD 网卡保留当前地址。地址归属核验失败时，FRP 将暂停对应转发。预览版和正式版共用这些规则。</DialogDescription>
      <p v-if="loading" role="status"><Spinner class="animate-spin" />正在核对容器网卡…</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <template v-if="rows.length">
        <button v-if="rows.length > 1" type="button" class="pick" role="checkbox"
          :aria-checked="all ? 'true' : selected.length ? 'mixed' : 'false'"
          :disabled="saving || !eligible.length" @click="toggleAll">
          <span class="box"><Check v-if="all" :size="13" /><i v-else-if="selected.length"></i></span>
          全选可确认规则（{{ eligible.length }}）
        </button>
        <ul tabindex="0" aria-label="待核对规则">
          <li v-for="row in rows" :key="row.rule.name">
            <button class="pick" type="button" role="checkbox" :aria-checked="row.selected"
              :disabled="saving || !row.target || row.done" @click="row.selected = !row.selected">
              <span class="box"><Check v-if="row.selected" :size="13" /></span>
              <span class="info">
                <strong>{{ row.rule.name }} · {{ row.rule.type.toUpperCase() }} 远程端口 {{ row.rule.remotePort }}</strong>
                <span>{{ endpoint(row.rule.localIP, row.rule.localPort) }} → {{ row.rule.candidate }}
                  <template v-if="row.target">· {{ row.target.device }}</template>
                </span>
                <span v-if="row.error" role="alert">{{ row.error }}</span>
                <span v-else-if="row.done" class="done">已绑定</span>
              </span>
            </button>
          </li>
        </ul>
      </template>
      <p v-if="result" role="status">{{ result }}</p>
      <div class="actions">
        <Button variant="outline" :disabled="saving" @click="emit('close')">关闭</Button>
        <Button v-if="error && !rows.length" @click="load">重试</Button>
        <Button v-else :disabled="saving || loading || refreshing || !selected.length" @click="confirmBindings">
          {{ saving ? '绑定中…' : `确认绑定（${selected.length}）` }}
        </Button>
      </div>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
ul { overflow:auto; max-height:43dvh; border:1px solid var(--line); border-radius:var(--control-radius); }
li + li { border-top:1px solid var(--line); }
.pick, .actions, [role=status] { display:flex; align-items:center; gap:9px; font-size:13px; }
.pick { text-align:left; }
li .pick { width:100%; padding:10px 12px; align-items:flex-start; }
li .pick:focus-visible { outline-offset:-2px; }
li .pick:hover:enabled { background:var(--soft); }
.box { display:grid; place-items:center; width:16px; height:16px; margin-top:2px; border:1px solid #939aa4; border-radius:4px; flex-shrink:0; }
[aria-checked=true] .box, [aria-checked=mixed] .box { background:var(--accent); border-color:var(--accent); color:white; }
.box i { width:8px; height:2px; background:currentColor; }
:disabled .box { opacity:.45; }
.info { display:grid; gap:2px; color:var(--muted); font-size:12px; overflow-wrap:anywhere; min-width:0; }
strong { font-size:13px; color:var(--text); }
.done { color:var(--green); }
[role=alert] { color:var(--danger); overflow-wrap:anywhere; font-size:13px; }
.actions { justify-content:flex-end; flex-wrap:wrap; }
</style>
