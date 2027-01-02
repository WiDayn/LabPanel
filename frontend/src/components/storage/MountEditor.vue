<script setup>
import { computed, ref } from 'vue'
import { ArrowRight, Folder, Pencil } from '@/icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import Choice from '@/components/Choice.vue'
import { api } from '@/lib/api'
import { toast } from '@/lib/lab'
import { mountPath, storageName, useStorageRead } from './storage'

const props = defineProps({ name: String, mounts: Object, blocked: String })
const emit = defineEmits(['check'])
const endpoint = mountPath(props.name)
const list = computed(() => props.mounts.data?.mounts || [])
const devices = computed(() => new Set([
  ...(props.mounts.data?.deviceNames || []), ...list.value.map(item => item.name),
]))
const saving = ref(false)
const mode = ref('')
const original = ref(null)
const draft = ref({})
const error = ref('')
const title = { add: '新增挂载', edit: '编辑挂载', remove: '移除挂载' }
const unavailable = computed(() => !!props.blocked || saving.value || props.mounts.loading ||
  !props.mounts.data || !!props.mounts.error)
const stale = computed(() => {
  if (!original.value) return false
  const item = list.value.find(row => row.name === original.value.name)
  return !item?.editable || ['source', 'path', 'readonly'].some(key => item[key] !== original.value[key])
})

const template = ref('')
const templates = useStorageRead(() => mode.value === 'add' ? endpoint + '/templates' : '', 20000)
const available = computed(() => (templates.data?.templates || []).filter(item => !devices.value.has(item.name)))
const choices = computed(() => [
  { label: '手动填写', value: '/' },
  ...available.value.map(item => ({ value: item.name, label: item.name + ' · ' + item.sourceContainer })),
])
const templateHint = computed(() => {
  if (templates.loading) return '正在读取挂载…'
  if (templates.error) return '读取失败，可手动填写'
  return available.value.length ? '手动填写' : '暂无可复用挂载'
})

function fields({ name = '', source = '', path = '', readonly = true } = {}) {
  return { name, source, path, readonly }
}
function applyTemplate(value) {
  template.value = value
  const item = available.value.find(row => row.name === value)
  if (item) draft.value = fields(item)
  error.value = ''
}

const nameError = computed(() => {
  const name = draft.value.name?.trim()
  if (!name) return ''
  if (!storageName.test(name)) return '请以英文字母或数字开头，仅使用英文字母、数字、点、横线或下划线'
  if (name !== original.value?.name && devices.value.has(name)) return '此设备名已在当前容器中使用'
  return ''
})
function invalidPath(path) {
  return !!path && (!path.startsWith('/') || path.slice(1).split('/').some(part => !part || part === '.' || part === '..'))
}
const pathError = computed(() => {
  const { path } = draft.value
  if (!path) return ''
  if (invalidPath(path)) return '请填写规范的绝对路径，避开根目录'
  const conflict = list.value.find(row => row.name !== original.value?.name && row.path === path)
  return conflict ? '此路径已由设备「' + conflict.name + '」使用' : ''
})
const canSubmit = computed(() => {
  if (unavailable.value || stale.value || !mode.value) return false
  if (mode.value === 'remove') return true
  const { name, source, path } = draft.value
  return name.trim() && source && path && !nameError.value && !invalidPath(source) && !pathError.value
})

let trigger
function show(event, action, item) {
  if (unavailable.value || (item && !item.editable)) return
  trigger = event.currentTarget
  mode.value = action
  original.value = item || null
  draft.value = fields(item)
  template.value = error.value = ''
}
function close() {
  if (!saving.value) mode.value = ''
}

async function submit() {
  if (!canSubmit.value) return
  const action = mode.value
  const url = original.value ? endpoint + '/' + encodeURIComponent(original.value.name) : endpoint
  const method = { add: 'POST', edit: 'PUT', remove: 'DELETE' }[action]
  const body = action === 'remove' ? undefined : { ...draft.value, name: draft.value.name.trim() }
  saving.value = true
  error.value = ''
  try {
    await api(url, { method, body, timeoutMs: 45000 })
    mode.value = ''
    toast(action === 'remove' ? '已移除挂载' : '已保存挂载')
    await props.mounts.load()
  } catch (err) {
    error.value = err.message || '无法确认操作结果，请刷新后核对'
    emit('check')
    await props.mounts.load()
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="border-t">
    <div class="flex items-center justify-between gap-2 px-[var(--gutter)] py-3.5">
      <h2>目录挂载 <span v-if="mounts.data" class="muted ml-1 text-xs font-normal">{{ list.length }}</span></h2>
      <Button type="button" size="sm" :disabled="unavailable" aria-haspopup="dialog" @click="show($event, 'add')">新增挂载</Button>
    </div>
    <div v-if="mounts.error" class="flex items-center justify-between gap-3 px-[var(--gutter)] pb-4 text-[13px] text-destructive" role="alert">
      {{ mounts.error }}
      <Button type="button" size="sm" variant="outline" :disabled="mounts.loading" @click="mounts.load">重试</Button>
    </div>
    <p v-else-if="!list.length" class="muted pb-8 pt-3 text-center text-[13px]" role="status">
      {{ mounts.loading ? '正在读取目录挂载…' : '暂无目录挂载' }}
    </p>
    <ul>
      <li v-for="item in list" :key="item.name">
        <div class="identity">
          <Folder :size="17" class="muted" />
          <strong>{{ item.name }}</strong>
          <span class="muted whitespace-nowrap text-xs">{{ item.readonly ? '只读' : '读写' }}</span>
        </div>
        <div class="mapping">
          <span>{{ item.pool ? item.pool + ' / ' : '' }}{{ item.source }}</span>
          <ArrowRight :size="14" />
          <span>{{ item.path }}</span>
        </div>
        <div v-if="item.editable" class="actions">
          <Button type="button" variant="outline" size="sm" :disabled="unavailable" aria-haspopup="dialog"
            :aria-label="'编辑挂载 ' + item.name" @click="show($event, 'edit', item)"><Pencil />编辑</Button>
          <Button type="button" variant="ghost" size="sm" class="text-destructive" :disabled="unavailable" aria-haspopup="dialog"
            :aria-label="'移除挂载 ' + item.name" @click="show($event, 'remove', item)">移除</Button>
        </div>
        <span v-else class="muted text-right text-xs">{{ item.pool ? '存储池卷' : '只可查看' }}</span>
      </li>
    </ul>
  </div>

  <Dialog :open="!!mode" @update:open="!$event && close()">
    <DialogContent v-if="mode" :show-close-button="!saving" class="grid-cols-1 sm:max-w-lg [overflow-wrap:anywhere]"
      @close-auto-focus.prevent="trigger?.focus()">
      <DialogHeader>
        <DialogTitle>{{ title[mode] }}</DialogTitle>
        <DialogDescription v-if="mode === 'remove'">
          确认从 {{ name }} 移除挂载「{{ original.name }}」？宿主机目录和文件会保留。
        </DialogDescription>
        <DialogDescription v-else>容器 {{ name }}</DialogDescription>
      </DialogHeader>
      <form class="grid min-w-0 gap-4 text-[13px]" novalidate @submit.prevent="submit">
        <p v-if="mode === 'remove'" class="muted break-all">{{ original.source }} → {{ original.path }}</p>
        <template v-else>
          <div v-if="mode === 'add'" class="field">
            <label for="mount-template">复用其他容器挂载</label>
            <Choice id="mount-template" data-storage-choice class="w-full" label="复用其他容器挂载" :model-value="template"
              :options="choices" :disabled="saving || !available.length" :placeholder="templateHint"
              @update:model-value="applyTemplate" />
            <div v-if="templates.error" class="flex items-center justify-between gap-2 text-destructive" role="alert">
              {{ templates.error }}
              <Button type="button" variant="outline" size="sm" :disabled="templates.loading || saving" @click="templates.load">重试</Button>
            </div>
          </div>
          <div class="field">
            <label for="mount-name">设备名</label>
            <Input id="mount-name" v-model="draft.name" maxlength="63" required autocomplete="off" :disabled="saving"
              :aria-invalid="!!nameError" :aria-describedby="nameError ? 'mount-name-error' : undefined" />
            <span v-if="nameError" id="mount-name-error" role="alert" class="text-destructive">{{ nameError }}</span>
          </div>
          <div class="field">
            <label for="mount-source">宿主机目录</label>
            <Input id="mount-source" v-model="draft.source" required placeholder="/mnt/disk/data" autocomplete="off"
              :disabled="saving" :aria-invalid="invalidPath(draft.source)" aria-describedby="mount-source-help" />
            <span id="mount-source-help" class="text-xs" :class="invalidPath(draft.source) ? 'text-destructive' : 'muted'">
              使用 /mnt、/media 或 /srv 下已挂载磁盘内的目录绝对路径
            </span>
          </div>
          <div class="field">
            <label for="mount-path">容器路径</label>
            <Input id="mount-path" v-model="draft.path" required placeholder="/data" autocomplete="off" :disabled="saving"
              :aria-invalid="!!pathError" :aria-describedby="pathError ? 'mount-path-error' : undefined" />
            <span v-if="pathError" id="mount-path-error" role="alert" class="text-destructive">{{ pathError }}</span>
          </div>
          <div class="flex items-center justify-between">
            <span id="access-label">访问模式</span>
            <div class="access" role="group" aria-labelledby="access-label">
              <button v-for="readonly in [true, false]" :key="String(readonly)" type="button"
                :aria-pressed="draft.readonly === readonly" :disabled="saving" @click="draft.readonly = readonly">
                {{ readonly ? '只读' : '读写' }}
              </button>
            </div>
          </div>
        </template>
        <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
        <p v-if="blocked || mounts.error || stale" role="alert" class="text-destructive">
          {{ blocked || mounts.error || '挂载配置已变更，请关闭后重新选择' }}
        </p>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="close">取消</Button>
          <Button v-if="mode === 'remove'" type="submit" variant="destructive" :disabled="!canSubmit">
            {{ saving ? '移除中…' : '确认移除' }}
          </Button>
          <Button v-else type="submit" :disabled="!canSubmit">{{ saving ? '保存中…' : '保存挂载' }}</Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
li { display:grid; align-items:center; gap:10px 20px; grid-template-columns:minmax(130px,22%) minmax(0,1fr) 134px;
  border-top:1px solid var(--line); padding:14px var(--gutter); font-size:13px; }
.identity,.mapping,.actions,.access { display:flex; align-items:center; gap:8px; }
.actions { justify-content:flex-end; gap:4px; }
.mapping { color:var(--muted); word-break:break-all; }
.mapping span:last-child { color:var(--text); }
.field { display:grid; gap:6px; min-width:0; }
.field label { font-weight:510; }
.access { background:var(--soft); border-radius:9px; padding:3px; gap:2px; }
.access button { color:var(--muted); border-radius:7px; height:29px; padding:0 16px; }
.access button[aria-pressed=true] { background:white; box-shadow:var(--shadow); color:var(--text); font-weight:550; }
@container storage (width < 730px) {
  li { grid-template-columns:minmax(0,1fr) auto; gap:8px; }
  .mapping { grid-column:1/-1; grid-row:2; font-size:12px; }
}
@container storage (width < 420px) {
  .identity { flex-wrap:wrap; gap:4px; }
  .identity svg,.actions svg { display:none; }
  .mapping { display:grid; grid-template-columns:auto minmax(0,1fr); gap:3px 6px; }
  .mapping span:first-child { grid-column:1/-1; }
}
</style>
