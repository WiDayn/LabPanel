<script setup>
import { computed, onMounted, ref } from 'vue'
import api from '@/utils/api'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'

const props = defineProps({ name: { type: String, required: true } })
const emit = defineEmits(['busy', 'changed'])
const endpoint = `/lxc/storage/mounts/${encodeURIComponent(props.name)}`
const mounts = ref([])
const deviceNames = ref([])
const loading = ref(false)
const saving = ref(false)
const loaded = ref(false)
const error = ref('')
const draft = ref(null)
const originalName = ref('')
const editing = computed(() => originalName.value !== '')
const removing = ref(null)
const templates = ref([])
const templateName = ref('')
const loadingTemplates = ref(false)
const templateError = ref(false)
const mountModes = [{ label: '只读', readonly: true }, { label: '读写', readonly: false }]
const duplicateDevice = computed(() => {
  const name = draft.value?.name.trim()
  return !!name && name !== originalName.value && deviceNames.value.includes(name)
})
const availableTemplates = computed(() => templates.value.filter(template => !deviceNames.value.includes(template.name)))

async function loadMounts() {
  loading.value = true
  error.value = ''
  try {
    const { data } = await api.get(endpoint, { timeout: 15000 })
    mounts.value = data.mounts || []
    deviceNames.value = data.deviceNames || mounts.value.map(mount => mount.name)
    loaded.value = true
  } catch (err) {
    loaded.value = false
    error.value = err.response?.data?.error || '无法加载目录挂载'
  } finally {
    loading.value = false
  }
}

async function loadTemplates() {
  if (loadingTemplates.value) return
  loadingTemplates.value = true
  templateError.value = false
  templates.value = []
  try {
    const { data } = await api.get(`${endpoint}/templates`, { timeout: 20000 })
    templates.value = data.templates || []
  } catch {
    templateError.value = true
  } finally {
    loadingTemplates.value = false
  }
}

function edit(mount) {
  removing.value = null
  error.value = ''
  originalName.value = mount?.name ?? ''
  templateName.value = ''
  draft.value = mount ? { ...mount } : { name: '', source: '', path: '', readonly: true }
  if (!mount) loadTemplates()
}

function applyTemplate(name) {
  templateName.value = name
  const template = availableTemplates.value.find(item => item.name === name)
  if (template) {
    const { name, source, path, readonly } = template
    draft.value = { name, source, path, readonly }
    error.value = ''
  }
}

async function save() {
  if (duplicateDevice.value) return
  const { name, source, path, readonly } = draft.value
  const payload = { name: name.trim(), source, path, readonly }
  await submit(() => editing.value
    ? api.put(`${endpoint}/${encodeURIComponent(originalName.value)}`, payload, { timeout: 45000 })
    : api.post(endpoint, payload, { timeout: 45000 }))
}

async function remove() {
  const name = removing.value.name
  await submit(() => api.delete(`${endpoint}/${encodeURIComponent(name)}`, { timeout: 45000 }))
}

async function submit(request) {
  if (saving.value) return
  saving.value = true
  emit('busy', true)
  error.value = ''
  try {
    await request()
    draft.value = null
    removing.value = null
    emit('changed')
    await loadMounts()
  } catch (err) {
    error.value = err.response?.data?.error || '无法确认操作结果，请刷新后核对'
  } finally {
    saving.value = false
    emit('busy', false)
  }
}

onMounted(loadMounts)
</script>

<template>
  <section class="space-y-3">
    <div class="flex flex-wrap justify-end gap-2">
      <Button size="sm" variant="outline" :disabled="loading || saving" @click="loadMounts">刷新</Button>
      <Button size="sm" :disabled="!loaded || loading || saving" @click="edit()">新增挂载</Button>
    </div>
    <p v-if="error" role="alert" class="break-words text-sm text-red-700">{{ error }}</p>
    <p v-if="loading" role="status" class="text-sm text-gray-600">正在读取目录挂载…</p>
    <p v-else-if="loaded && !mounts.length" class="text-sm text-gray-600">暂无目录挂载</p>
    <ul v-if="mounts.length" class="divide-y rounded-md border border-gray-200">
      <li v-for="mount in mounts" :key="mount.name" class="flex flex-wrap items-center justify-between gap-3 p-3">
        <div class="min-w-0 text-sm">
          <div class="break-all font-medium text-gray-900">{{ mount.name }} · {{ mount.readonly ? '只读' : '读写' }}</div>
          <div class="mt-1 break-all text-gray-700">{{ mount.pool ? `${mount.pool} / ` : '' }}{{ mount.source }} → {{ mount.path }}</div>
        </div>
        <div v-if="mount.editable" class="flex gap-2">
          <Button size="sm" variant="outline" :disabled="!loaded || loading || saving" @click="edit(mount)">编辑</Button>
          <Button size="sm" variant="destructive" :disabled="!loaded || loading || saving" @click="draft = null; removing = mount; error = ''">移除</Button>
        </div>
        <span v-else class="text-xs text-gray-600">{{ mount.pool ? '存储池卷' : '只可查看' }}</span>
      </li>
    </ul>
    <form v-if="draft" class="space-y-3 border-t pt-3" @submit.prevent="save">
      <fieldset :disabled="saving" class="space-y-3">
        <legend class="mb-2 text-sm font-semibold">{{ editing ? '编辑挂载' : '新增挂载' }}</legend>
        <div v-if="!editing" class="space-y-1">
          <label class="block text-sm font-medium">
            复用其他容器挂载
            <select
              :value="templateName"
              :disabled="loadingTemplates || !availableTemplates.length"
              class="mt-1 h-10 w-full min-w-0 truncate rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:bg-gray-50 disabled:text-gray-600"
              @change="applyTemplate($event.target.value)"
            >
              <option value="">{{ loadingTemplates ? '正在读取挂载…' : templateError ? '无法读取挂载' : availableTemplates.length ? '手动填写' : '暂无可复用挂载' }}</option>
              <option v-for="template in availableTemplates" :key="template.name" :value="template.name">
                {{ template.name }} · {{ template.sourceContainer }}
              </option>
            </select>
          </label>
          <Button v-if="templateError" size="sm" variant="outline" @click="loadTemplates">重试</Button>
        </div>
        <label class="block text-sm font-medium">
          设备名
          <Input
            v-model="draft.name"
            class="mt-1"
            maxlength="63"
            :aria-invalid="duplicateDevice || undefined"
            :aria-describedby="duplicateDevice ? 'mount-device-conflict' : undefined"
            required
          />
        </label>
        <p v-if="duplicateDevice" id="mount-device-conflict" role="alert" class="text-sm text-red-700">此设备名已在当前容器中使用。</p>
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="block text-sm font-medium">
            宿主机目录
            <Input v-model="draft.source" class="mt-1" required />
          </label>
          <label class="block text-sm font-medium">
            容器路径
            <Input v-model="draft.path" class="mt-1" required />
          </label>
        </div>
        <fieldset>
          <legend class="mb-1 text-sm font-medium">访问模式</legend>
          <div class="inline-grid grid-cols-2 gap-1 rounded-md border border-gray-200 bg-gray-50 p-1">
            <label v-for="mode in mountModes" :key="mode.label" class="cursor-pointer text-sm">
              <input v-model="draft.readonly" name="mount-access" type="radio" :value="mode.readonly" class="peer sr-only" />
              <span class="flex h-8 items-center justify-center whitespace-nowrap rounded px-4 font-medium text-gray-700 hover:bg-gray-100 peer-checked:bg-blue-100 peer-checked:text-blue-800 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-blue-600 peer-disabled:opacity-50">{{ mode.label }}</span>
            </label>
          </div>
        </fieldset>
      </fieldset>
      <div class="flex justify-end gap-2">
        <Button variant="outline" :disabled="saving" @click="draft = null">取消</Button>
        <Button type="submit" :disabled="saving || !loaded || duplicateDevice">{{ saving ? '保存中…' : '保存挂载' }}</Button>
      </div>
    </form>
    <div v-if="removing" class="space-y-3 border-t pt-3">
      <p class="break-words text-sm">移除挂载「{{ removing.name }}」？宿主机目录和文件会保留。</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" :disabled="saving" @click="removing = null">取消</Button>
        <Button variant="destructive" :disabled="saving || !loaded" @click="remove">{{ saving ? '移除中…' : '确认移除' }}</Button>
      </div>
    </div>
  </section>
</template>
