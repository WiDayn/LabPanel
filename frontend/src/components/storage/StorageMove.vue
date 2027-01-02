<script setup>
import { computed, ref, watch } from 'vue'
import { ArrowRight } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import Choice from '@/components/Choice.vue'
import { api } from '@/lib/api'
import { toast } from '@/lib/lab'
import { formatBytes, mountPath, useStorageRead } from './storage'

const props = defineProps({ container: Object, storage: Object, blocked: String })
const emit = defineEmits(['started', 'check'])
const destination = ref('')
const pending = ref(null)
const saving = ref(false)
const error = ref('')
const options = computed(() => (props.storage.data?.pools || [])
  .filter(pool => pool.name !== props.container.storagePool)
  .map(pool => ({ value: pool.name, label: pool.name + ' · 可用 ' + formatBytes(pool.availableBytes) })))
const ready = computed(() => !props.blocked && !saving.value && !props.storage.error && !props.storage.loading &&
  options.value.some(item => item.value === destination.value))
const mounts = useStorageRead(() => pending.value ? mountPath(pending.value.name) : '', 15000)
const changed = computed(() => pending.value && (
  pending.value.source !== props.container.storagePool || pending.value.state !== props.container.state ||
  pending.value.pool !== destination.value
))
watch(options, list => {
  if (!list.some(item => item.value === destination.value)) destination.value = ''
})

function open(value) {
  if (saving.value) return
  if (!value) {
    pending.value = null
    return
  }
  if (!ready.value) return
  const { name, storagePool, state } = props.container
  pending.value = { name, source: storagePool, state, pool: destination.value }
  error.value = ''
}

const canSubmit = computed(() => pending.value && ready.value && !changed.value &&
  !mounts.loading && !mounts.error && Array.isArray(mounts.data?.mounts))
async function submit() {
  if (!canSubmit.value) return
  const { name, pool } = pending.value
  saving.value = true
  error.value = ''
  try {
    const result = await api('/lxc/storage/moves', { method: 'POST', body: { name, pool }, timeoutMs: 30000 })
    pending.value = null
    destination.value = ''
    emit('started', result.move)
    toast('已提交 ' + name + ' 的迁移任务')
  } catch (err) {
    error.value = err.message || '无法确认迁移结果，请查看任务状态'
    emit('check')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="move">
    <label for="storage-destination">目标存储池</label>
    <Choice id="storage-destination" v-model="destination" data-storage-choice label="目标存储池" class="destination"
      :options="options" :disabled="saving || storage.loading || !!storage.error"
      :placeholder="storage.loading ? '正在读取存储池…' : options.length ? '选择存储池' : '暂无其他存储池'" />
    <Dialog :open="!!pending" @update:open="open">
      <DialogTrigger as-child>
        <Button type="button" :disabled="!ready">迁移存储</Button>
      </DialogTrigger>
      <DialogContent v-if="pending" :show-close-button="!saving" class="grid-cols-1 [overflow-wrap:anywhere]">
        <DialogHeader>
          <DialogTitle class="pr-7">迁移容器 {{ pending.name }}</DialogTitle>
          <DialogDescription>
            容器文件和快照将迁往目标存储池。<template v-if="pending.state === 'Running'">迁移期间服务会中断，验证通过后将重新启动容器。</template>
          </DialogDescription>
        </DialogHeader>
        <div class="flex min-w-0 items-center gap-3 rounded-lg bg-muted px-4 py-3 font-medium">
          {{ pending.source }} <ArrowRight class="muted" /> {{ pending.pool }}
        </div>
        <p v-if="mounts.loading" role="status" class="muted text-[13px]">正在核对当前挂载…</p>
        <div v-else-if="mounts.error" class="flex items-center justify-between gap-2 text-[13px] text-destructive" role="alert">
          {{ mounts.error }}
          <Button type="button" size="sm" variant="outline" @click="mounts.load">重试</Button>
        </div>
        <div v-else-if="mounts.data?.mounts?.length">
          <h3 class="mb-2 text-[13px]">保留在原位置的挂载</h3>
          <ul class="muted grid max-h-48 gap-2 overflow-auto text-[13px]">
            <li v-for="item in mounts.data.mounts" :key="item.name">
              {{ item.pool ? item.pool + ' / ' : '' }}{{ item.source }} → {{ item.path }}
            </li>
          </ul>
        </div>
        <p v-else-if="canSubmit" class="muted text-[13px]">当前容器没有额外挂载</p>
        <p v-if="!saving && (error || blocked || changed || storage.error)" class="text-destructive text-[13px]" role="alert">
          {{ error || blocked || storage.error || '容器状态或存储池已变更，请关闭后重新选择' }}
        </p>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="open(false)">取消</Button>
          <Button type="button" :disabled="!canSubmit" @click="submit">{{ saving ? '提交中…' : '开始迁移' }}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
    <div v-if="storage.error" class="flex w-full items-center justify-between gap-2 text-destructive" role="alert">
      {{ storage.error }}
      <Button type="button" variant="outline" size="sm" :disabled="storage.loading" @click="storage.load">重试</Button>
    </div>
  </div>
</template>

<style scoped>
.move { display:flex; align-items:center; flex-wrap:wrap; gap:12px; border-top:1px solid var(--line); padding:16px var(--gutter); font-size:13px; }
.move :deep(.destination) { width:clamp(225px,32cqi,380px); max-width:100%; }
@container storage (width < 510px) {
  .move { gap:8px; }
  .move label { width:100%; }
  .move :deep(.destination) { width:auto; flex:1; }
}
</style>
