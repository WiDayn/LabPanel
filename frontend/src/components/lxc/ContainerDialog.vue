<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { ArrowUpRight, Copy, Spinner } from '@/icons'
import { api } from '@/lib/api'
import { go } from '@/lib/lab'
import { copyText } from '@/lib/copy'
import CreateFields from './CreateFields.vue'
import GroupPicker from './GroupPicker.vue'
import { useResource } from './useResource'

const props = defineProps({
  request: { type: Object, required: true },
  groups: { type: Object, required: true },
  blocked: String,
  processCount: Number,
})
const emit = defineEmits(['close', 'done', 'created'])

// One instance per dialog. Keep the original target even when the inventory is replaced.
const { kind, name } = props.request
const operations = {
  create: { label: '新增容器', method: 'POST', path: '/lxc/create?async=1' },
  defaults: { label: '容器默认设置', method: 'PUT', path: '/app-config' },
  groups: { label: '分配分组', method: 'PUT', path: '/lxc/groups/container' },
  password: { label: '修改密码', method: 'PUT', path: '/lxc/password' },
  config: { label: '容器配置', method: 'PUT', path: '/lxc/config' },
  start: { label: '启动', method: 'POST', path: '/lxc/start' },
  stop: { label: '停止', method: 'POST', path: '/lxc/stop' },
  'force-stop': { label: '强制关机', method: 'POST', path: '/lxc/force-stop' },
  restart: { label: '重启', method: 'POST', path: '/lxc/restart' },
  delete: { label: '删除', method: 'DELETE', path: '/lxc/delete' },
}
const { label, method, path } = operations[kind]
const power = ['start', 'stop', 'force-stop', 'restart', 'delete'].includes(kind)
const danger = power && kind !== 'start'
const submitLabel = power ? '确认' + label : kind === 'create' ? '创建' : '保存'
const error = ref('')
const saving = ref(false)
const adding = ref(false)
const busy = computed(() => saving.value || adding.value)
const create = ref(null)
const picker = ref(null)
const password = ref('')
const image = ref('')
const directory = ref('')
const yaml = ref('')
const config = useResource(kind === 'config' ? path + '/' + encodeURIComponent(name) : path)
let disposed = false
onBeforeUnmount(() => { disposed = true })

if (kind === 'config' || kind === 'defaults') {
  watch(() => config.data, data => {
    if (kind === 'config') yaml.value = data?.config || ''
    else {
      image.value = data?.lxcImage || 'ubuntu:22.04'
      directory.value = data?.lxcBackupDir || './backups'
    }
  })
  config.load()
}

const unavailable = computed(() => {
  if (props.blocked || config.busy || config.error) return true
  if (kind === 'config') return !yaml.value.trim() || yaml.value === config.data?.config
  if (kind === 'groups') return props.groups.busy || !!props.groups.error
  return false
})

function close() {
  if (!busy.value) emit('close')
}

async function payload() {
  if (power) return { name }
  if (kind === 'defaults') {
    if (!image.value.trim() || !directory.value.trim()) throw new Error('请填写默认镜像和备份目录')
    return { lxcImage: image.value.trim(), lxcBackupDir: directory.value.trim() }
  }
  if (kind === 'config') return { name, config: yaml.value }
  if (kind === 'groups') return { containerName: name, groupIds: await picker.value.resolve() }

  const fields = kind === 'create' ? create.value.configuration() : { name }
  if (!password.value.trim()) throw new Error('请填写 Root 密码')
  if (/[\r\n\0]/.test(password.value)) throw new Error('Root 密码不能包含换行符或空字符')
  fields.password = password.value
  if (kind === 'create') fields.groupIds = await picker.value.resolve()
  return fields
}

async function submit() {
  if (busy.value || unavailable.value) return
  saving.value = true
  error.value = ''
  try {
    const body = await payload()
    if (disposed || props.blocked) return
    const result = await api(path, { method, body, timeoutMs: 120000 })
    if (!disposed) emit('done', result, body.name)
  } catch (err) {
    error.value = err.message || label + '失败'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog :open="true" @update:open="!$event && close()">
    <DialogContent :show-close-button="!busy && !power" class="grid-cols-1 [overflow-wrap:anywhere]"
      :class="{ 'sm:max-w-3xl': kind === 'config', 'sm:max-w-md': power || kind === 'password' }">
      <DialogHeader class="text-left">
        <DialogTitle class="pr-7">{{ power ? '确认' + label + '容器？' : label }}</DialogTitle>
        <DialogDescription v-if="power" class="leading-relaxed">
          即将{{ label }}容器 <strong class="text-foreground">{{ name }}</strong>。
          <template v-if="kind === 'delete'">容器及其根磁盘数据将被永久删除，无法恢复。</template>
          <template v-else-if="kind === 'force-stop'">容器将立即停止，未保存的数据可能丢失。</template>
          <template v-else-if="danger">容器内的进程将结束，未保存的工作可能丢失。</template>
          <span v-if="danger && processCount" class="mt-2 block text-destructive">
            当前检测到 {{ processCount }} 条 GPU 进程记录。
          </span>
        </DialogDescription>
        <DialogDescription v-else-if="name">{{ name }}</DialogDescription>
        <DialogDescription v-else class="sr-only">
          {{ kind === 'create' ? '选择镜像或备份，创建新的 LXC 容器' : '设置默认镜像和备份目录' }}
        </DialogDescription>
      </DialogHeader>

      <form class="grid min-w-0 grid-cols-1 gap-4" @submit.prevent="submit">
        <div v-if="config.busy" class="muted flex items-center gap-2 py-6" role="status">
          <Spinner class="animate-spin" />正在读取配置…
        </div>
        <div v-else-if="config.error" class="flex items-center justify-between gap-2 text-destructive" role="alert">
          <span>{{ config.error }}</span>
          <Button type="button" variant="outline" size="sm" @click="config.load()">重试</Button>
        </div>
        <template v-else-if="kind === 'defaults'">
          <label class="grid gap-1.5 font-medium">
            默认 LXC 镜像
            <Input v-model="image" placeholder="ubuntu:22.04" :disabled="busy" />
          </label>
          <label class="grid gap-1.5 font-medium">
            容器备份目录
            <Input v-model="directory" placeholder="./backups" :disabled="busy" />
          </label>
        </template>
        <div v-else-if="kind === 'config'" class="grid min-w-0 gap-2">
          <div class="flex items-center justify-between gap-2">
            <label for="lxc-yaml" class="font-medium">YAML 配置</label>
            <Button type="button" size="sm" variant="ghost" :disabled="!yaml" @click="copyText(yaml, 'YAML 配置')">
              <Copy />复制
            </Button>
          </div>
          <Textarea id="lxc-yaml" v-model="yaml" class="yaml" :disabled="busy" :spellcheck="false"
            autocomplete="off" autocapitalize="off" wrap="off" />
        </div>
        <CreateFields v-if="kind === 'create'" ref="create" :restore="request.restore" :disabled="busy" />
        <GroupPicker v-if="kind === 'groups' || kind === 'create'" ref="picker" :resource="groups"
          :initial="request.groups" :disabled="saving" @busy="adding = $event" @error="error = $event"
          @created="emit('created', $event)" />
        <label v-if="kind === 'create' || kind === 'password'" class="grid gap-1.5 font-medium">
          {{ kind === 'password' ? '新 Root 密码' : 'Root 密码' }}
          <Input v-model="password" type="password" autocomplete="new-password" :disabled="busy" />
          <span v-if="kind === 'create'" class="muted text-xs font-normal">容器启动后，系统会配置 Root 密码和 SSH 登录。</span>
        </label>
        <p v-if="(blocked && !saving) || error" class="text-sm text-destructive" role="alert">{{ blocked || error }}</p>
        <Button v-if="kind === 'delete' && /FRP/i.test(error)" type="button" variant="outline"
          class="justify-self-start" :disabled="busy" @click="go('frp')">
          管理 FRP 绑定 <ArrowUpRight />
        </Button>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="busy" @click="close">取消</Button>
          <Button type="submit" :variant="danger ? 'destructive' : 'default'" :disabled="busy || unavailable">
            <Spinner v-if="saving" class="animate-spin" />{{ saving ? '提交中…' : submitLabel }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
.yaml[data-slot=textarea] {
  field-sizing: fixed;
  height: min(52dvh, 480px);
  max-height: none;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  line-height: 1.65;
  tab-size: 2;
}
</style>
