<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpDown, HardDrive } from '@/icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import Choice from '@/components/Choice.vue'
import ProgressLine from '@/components/ProgressLine.vue'
import { api } from '@/lib/api'
import { toast } from '@/lib/lab'
import { formatBytes, storageName } from './storage'

const props = defineProps({ storage: Object, containers: Array })
const pools = computed(() => props.storage.data?.pools || [])
const locations = computed(() => (props.storage.data?.mounts || []).map(path => ({ value: path, label: path })))
const columns = { name: '名称', location: '位置', availableBytes: '可用 / 总计', count: '容器' }
const order = ref('')
const descending = ref(false)
const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })
function sort(key) {
  descending.value = order.value === key && !descending.value
  order.value = key
}

const rows = computed(() => {
  const counts = new Map()
  for (const { storagePool } of props.containers || []) {
    counts.set(storagePool, (counts.get(storagePool) || 0) + 1)
  }
  const list = pools.value.map(pool => ({
    ...pool,
    location: pool.source || pool.driver,
    count: props.containers ? counts.get(pool.name) || 0 : null,
    availablePercent: pool.totalBytes > 0 && pool.availableBytes != null
      ? pool.availableBytes / pool.totalBytes * 100 : null,
  }))
  if (!order.value) return list
  return list.sort((left, right) => {
    const a = left[order.value]
    const b = right[order.value]
    if (a == null || b == null) return Number(a == null) - Number(b == null)
    const result = typeof a === 'number' ? a - b : collator.compare(a, b)
    return descending.value ? -result : result
  })
})

const open = ref(false)
const name = ref('')
const mount = ref('')
const saving = ref(false)
const error = ref('')
const unavailable = computed(() => props.storage.loading || !!props.storage.error ||
  !!props.storage.data?.mountError || !locations.value.length)
const invalid = computed(() => {
  const value = name.value.trim()
  if (!value) return ''
  if (!storageName.test(value)) return '请以英文字母或数字开头，仅使用英文字母、数字、点、横线或下划线'
  return pools.value.some(pool => pool.name === value) ? '此存储池名称已被使用' : ''
})
const canSave = computed(() => !saving.value && !unavailable.value && name.value.trim() &&
  !invalid.value && locations.value.some(item => item.value === mount.value))

function setOpen(value) {
  if (saving.value) return
  if (value) name.value = mount.value = error.value = ''
  open.value = value
}

async function create() {
  if (!canSave.value) return
  saving.value = true
  error.value = ''
  try {
    const body = { name: name.value.trim(), mount: mount.value }
    await api('/lxc/storage/pools', { method: 'POST', body, timeoutMs: 40000 })
    open.value = false
    toast('已创建存储池 ' + body.name)
    props.storage.load()
  } catch (err) {
    error.value = err.message || '无法确认创建结果，请刷新后核对'
    props.storage.load()
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="panel">
    <div class="flex items-center justify-between gap-2 px-[var(--gutter)] py-4">
      <h2>存储池 <span v-if="storage.data" class="muted ml-1 text-xs font-normal">{{ rows.length }}</span></h2>
      <Dialog :open="open" @update:open="setOpen">
        <DialogTrigger as-child>
          <Button type="button" size="sm" :disabled="unavailable">添加存储池</Button>
        </DialogTrigger>
        <DialogContent v-if="open" class="grid-cols-1 sm:max-w-md" :show-close-button="!saving">
          <DialogHeader>
            <DialogTitle>添加存储池</DialogTitle>
            <DialogDescription>在本地磁盘上创建目录型存储池。</DialogDescription>
          </DialogHeader>
          <form class="grid min-w-0 gap-4" novalidate @submit.prevent="create">
            <label class="grid min-w-0 gap-2 text-[13px] font-medium">
              存储池名称
              <Input v-model="name" :disabled="saving" required maxlength="63" autocomplete="off"
                :aria-invalid="!!invalid" :aria-describedby="invalid ? 'pool-name-error' : undefined" />
              <span v-if="invalid" id="pool-name-error" role="alert" class="text-destructive">{{ invalid }}</span>
            </label>
            <div class="grid min-w-0 gap-2">
              <label for="pool-mount" class="text-[13px] font-medium">挂载点</label>
              <Choice id="pool-mount" v-model="mount" data-storage-choice label="挂载点" class="w-full" placeholder="选择本地磁盘"
                :options="locations" :disabled="saving || unavailable" />
              <p v-if="mount && name.trim() && !invalid" class="muted break-all text-xs">
                {{ mount }}/labpanel-pools/{{ name.trim() }}
              </p>
            </div>
            <p v-if="error || storage.error || storage.data?.mountError" role="alert" class="text-destructive break-all text-[13px]">
              {{ error || storage.error || storage.data.mountError }}
            </p>
            <DialogFooter>
              <Button type="button" variant="outline" :disabled="saving" @click="setOpen(false)">取消</Button>
              <Button type="submit" :disabled="!canSave">{{ saving ? '创建中…' : '创建存储池' }}</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
    <div v-if="storage.error || storage.data?.mountError" class="notice text-destructive" role="alert">
      <span>{{ storage.error || storage.data.mountError }}</span>
      <Button type="button" variant="outline" size="sm" :disabled="storage.loading" @click="storage.load">重试</Button>
    </div>
    <p v-else-if="storage.data && !locations.length" class="notice muted">暂无可用于创建存储池的本地挂载磁盘</p>
    <table v-if="rows.length" aria-label="存储池">
      <thead>
        <tr>
          <th v-for="(label, key) in columns" :key="key" scope="col"
            :aria-sort="key === order ? (descending ? 'descending' : 'ascending') : undefined">
            <button type="button" @click="sort(key)">
              {{ label }} <component :is="key !== order ? ArrowUpDown : descending ? ArrowDown : ArrowUp" :size="13" />
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="pool in rows" :key="pool.name">
          <td>
            <div class="flex items-center gap-2.5">
              <span class="drive"><HardDrive :size="18" /></span>
              <div>
                <strong>{{ pool.name }}</strong>
                <div v-if="pool.source" class="muted text-xs">{{ pool.driver }}</div>
              </div>
            </div>
          </td>
          <td class="muted break-all">{{ pool.location || '—' }}</td>
          <td>
            <div class="capacity">
              <span><span class="mobile-only">可用 </span>{{ formatBytes(pool.availableBytes) }}
                <span class="muted"> / {{ formatBytes(pool.totalBytes) }}</span>
              </span>
              <ProgressLine v-if="pool.availablePercent != null" :label="pool.name + ' 可用空间占比'" :value="pool.availablePercent" />
            </div>
          </td>
          <td>{{ pool.count ?? '—' }}<span class="mobile-only"> 个容器</span></td>
        </tr>
      </tbody>
    </table>
    <p v-else-if="!storage.error" class="muted border-t py-9 text-center text-[13px]" role="status">
      {{ storage.loading ? '正在读取存储池…' : '暂无存储池' }}
    </p>
  </section>
</template>

<style scoped>
.notice { display:flex; justify-content:space-between; align-items:center; gap:10px; font-size:13px; padding:0 var(--gutter) 14px; }
table { width:100%; table-layout:fixed; font-size:13px; text-align:left; }
th,td { border-top:1px solid var(--line); padding:13px var(--gutter); }
th { padding-block:0; font-weight:500; font-size:12px; background:#fafafb; color:var(--muted); }
th button { min-height:39px; display:inline-flex; align-items:center; gap:5px; }
th:first-child { width:22%; }
th:nth-child(3) { width:clamp(206px,26%,310px); }
th:last-child { width:100px; }
th button:hover,th[aria-sort] { color:var(--accent); }
th:nth-last-child(-n+2),td:last-child { text-align:right; }
.drive { display:grid; place-items:center; flex:none; width:34px; height:34px; border-radius:9px; background:var(--soft); color:var(--muted); }
.capacity { display:grid; text-align:right; gap:6px; }
.mobile-only { display:none; }
@container storage (width < 670px) {
  table,thead,tbody { display:block; }
  tr { display:grid; gap:6px 10px; border-top:1px solid var(--line); padding:13px var(--gutter); grid-template-columns:minmax(0,1fr) auto; }
  thead tr { display:flex; justify-content:space-between; background:#fafafb; padding-block:0; gap:2px; }
  th:nth-child(n),td { border:0; padding:0; width:auto; }
  th button { gap:2px; font-size:11px; }
  td:last-child { grid-column:2; grid-row:1; align-self:center; color:var(--muted); }
  td:nth-child(2),td:nth-child(3) { grid-column:1/-1; }
  .capacity { text-align:left; }
  .mobile-only { display:inline; }
}
</style>
