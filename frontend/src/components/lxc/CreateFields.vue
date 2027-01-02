<script setup>
import { computed, ref, watch } from 'vue'
import Choice from '@/components/Choice.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Refresh } from '@/icons'
import { useResource } from './useResource'

const props = defineProps({ disabled: Boolean, restore: String })
const name = ref('')
const source = ref(props.restore == null ? 'default_image' : 'backup')
const image = ref('')
const pool = ref('*')
const backup = ref('')
const requestedFile = ref(props.restore || '')
const defaults = useResource('/app-config')
const storage = useResource('/lxc/storage')
const archives = useResource('/lxc/backup-archives')
const sources = [
  { value: 'default_image', label: '默认镜像' },
  { value: 'custom_image', label: '自定义镜像' },
  { value: 'backup', label: '备份恢复' },
]
const pools = computed(() => [
  { value: '*', label: '默认位置' },
  ...(storage.data?.pools || []).map(item => ({ value: item.name, label: item.name })),
])
const files = computed(() => archives.data?.archives || [])
const options = computed(() => files.value.map(file => ({ value: file.name, label: file.displayLabel || file.name })))
const selected = computed(() => files.value.find(file => file.name === backup.value))
const meta = computed(() => {
  const file = selected.value
  if (!file) return ''
  const stamp = Date.parse(file.modifiedAt)
  return [
    Number.isFinite(stamp) && new Date(stamp).toLocaleString('zh-CN', { hour12: false }),
    Number.isFinite(file.sizeBytes) && (file.sizeBytes / 1024 ** 3).toFixed(2) + ' GiB',
    file.path,
  ].filter(Boolean).join(' · ')
})

defaults.load()
storage.load()
watch(source, value => {
  if (value === 'backup' && !archives.data && !archives.busy) archives.load()
}, { immediate: true })
watch(files, () => {
  const wanted = backup.value || requestedFile.value
  if (files.value.some(file => file.name === wanted)) {
    backup.value = wanted
    requestedFile.value = ''
  } else {
    requestedFile.value = wanted
    backup.value = ''
  }
})

function configuration() {
  const containerName = name.value.trim()
  if (!containerName) throw new Error('请填写容器名称')
  if (!/^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$/.test(containerName)) {
    throw new Error('名称限 63 个字符，以字母或数字开头，可含下划线、点和短横线')
  }
  if (source.value === 'default_image' && (defaults.busy || defaults.error)) throw new Error('请先读取默认镜像')
  if (source.value === 'custom_image' && !image.value.trim()) throw new Error('请填写自定义镜像')
  if (source.value === 'backup' && (archives.busy || archives.error || !selected.value)) {
    throw new Error('请从备份列表选择备份包')
  }
  return {
    name: containerName,
    storagePool: pool.value === '*' ? '' : pool.value,
    sourceType: source.value,
    image: source.value === 'custom_image' ? image.value.trim() : '',
    backupFile: source.value === 'backup' ? selected.value.name : '',
  }
}

defineExpose({ configuration })
</script>

<template>
  <div class="grid min-w-0 gap-3 sm:grid-cols-2">
    <label class="grid gap-1.5 font-medium">
      容器名称
      <Input v-model="name" autocomplete="off" autocapitalize="off" :disabled="disabled" />
    </label>
    <div class="grid min-w-0 gap-1.5">
      <span class="font-medium">存储池</span>
      <Choice v-model="pool" label="存储池" data-lxc-source class="w-full" :options="pools"
        :disabled="disabled || storage.busy || !!storage.error" />
    </div>
  </div>
  <div v-if="storage.error" class="flex items-center justify-between gap-2 text-xs text-amber-800" role="status">
    <span>存储池读取失败，将使用默认位置。{{ storage.error }}</span>
    <Button type="button" size="sm" variant="outline" :disabled="disabled" @click="storage.load()">重试</Button>
  </div>
  <div class="grid min-w-0 gap-2">
    <span class="font-medium">创建来源</span>
    <div role="group" aria-label="创建来源" class="sources">
      <button v-for="option in sources" :key="option.value" type="button" :disabled="disabled"
        :aria-pressed="option.value === source" @click="source = option.value">{{ option.label }}</button>
    </div>
    <template v-if="source === 'default_image'">
      <div v-if="defaults.error" role="alert" class="flex items-center justify-between gap-2 text-destructive">
        <span>{{ defaults.error }}</span>
        <Button type="button" variant="outline" size="sm" :disabled="disabled" @click="defaults.load()">重试</Button>
      </div>
      <p v-else class="muted text-[13px]" role="status">
        {{ defaults.busy ? '正在读取镜像…' : defaults.data?.lxcImage || 'ubuntu:22.04' }}
      </p>
    </template>
    <Input v-else-if="source === 'custom_image'" v-model="image" aria-label="自定义镜像" placeholder="ubuntu:24.04"
      autocomplete="off" :disabled="disabled" />
    <template v-else>
      <div class="flex min-w-0 items-center gap-2">
        <Choice v-model="backup" data-lxc-source class="min-w-0 flex-1" label="选择备份包" :options="options"
          :placeholder="archives.busy ? '正在读取备份列表…' : '选择备份包'"
          :disabled="disabled || archives.busy || !!archives.error" />
        <Button type="button" variant="outline" :disabled="disabled || archives.busy" @click="archives.load()">
          <Refresh :class="{ 'animate-spin': archives.busy }" />刷新列表
        </Button>
      </div>
      <p v-if="archives.error" role="alert" class="text-destructive">{{ archives.error }}</p>
      <p v-else-if="!archives.busy && !selected && requestedFile" role="alert" class="text-destructive">
        未找到备份包「{{ requestedFile }}」，请刷新列表或重新选择。
      </p>
      <p v-else-if="!archives.busy && !files.length" role="status" class="muted text-xs">备份目录中暂无 .tar.gz 文件</p>
      <p v-else-if="meta" class="muted text-xs">{{ meta }}</p>
    </template>
  </div>
</template>

<style scoped>
/* Choice portals its options to the document body. */
:global(body:has([data-lxc-source][data-state=open]) [data-slot=select-content]) {
  max-width: min(460px, 100vw - 24px);
  overflow-wrap: anywhere;
}
.sources { display: flex; padding: 3px; border-radius: 10px; background: var(--soft); }
.sources button { flex: 1; color: var(--muted); border-radius: 7px; padding: 6px 0; font-size: 13px; }
.sources button[aria-pressed=true] { background: white; color: var(--text); box-shadow: var(--shadow); font-weight: 550; }
</style>
