<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { Check, X } from '@/icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import GroupTag from './GroupTag.vue'

const props = defineProps({
  resource: { type: Object, required: true },
  initial: { type: Array, default: () => [] },
  disabled: Boolean,
})
const emit = defineEmits(['busy', 'error', 'created'])
const selected = ref([...props.initial])
const input = ref('')
const adding = ref(false)
const options = computed(() => props.resource.data?.groups || [])
const unavailable = computed(() => props.disabled || props.resource.busy || !!props.resource.error)
const locked = computed(() => unavailable.value || adding.value)
const includes = group => selected.value.some(item => item.id === group.id)
let disposed = false
onBeforeUnmount(() => { disposed = true })

function toggle(group) {
  if (includes(group)) selected.value = selected.value.filter(item => item.id !== group.id)
  else selected.value.push(group)
}

async function resolve() {
  const names = input.value.trim().split(/\s+/).filter(Boolean)
  if (names.length) {
    if (adding.value || props.resource.busy || props.resource.error) throw new Error('请先读取分组')
    adding.value = true
    emit('busy', true)
    emit('error', '')
    try {
      while (names.length && !disposed) {
        const name = names[0]
        let group = [...options.value, ...selected.value].find(item => item.name.toLowerCase() === name.toLowerCase())
        if (!group) {
          const response = await api('/lxc/groups', { method: 'POST', body: { name } })
          group = response?.group || response
          if (!group?.id) throw new Error('服务未返回分组信息')
          emit('created', group)
        }
        if (!includes(group)) selected.value.push(group)
        // If a later creation fails, only retry the uncommitted names.
        names.shift()
        input.value = names.join(' ')
      }
    } catch (error) {
      if (!disposed) props.resource.load()
      throw error
    } finally {
      adding.value = false
      emit('busy', false)
    }
  }
  return selected.value.map(group => group.id)
}

function commit() {
  if (!locked.value) resolve().catch(error => emit('error', error.message || '创建分组失败'))
}

function onKey(event) {
  if (event.isComposing || event.keyCode === 229 || locked.value) return
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    commit()
  } else if (event.key === 'Backspace' && !input.value && selected.value.length) {
    event.preventDefault()
    selected.value.pop()
  }
}

function paste(event) {
  if (locked.value) return
  const text = event.clipboardData?.getData('text') || ''
  if (!/\S\s+\S/.test(text)) return
  event.preventDefault()
  input.value = [input.value, text].join(' ').trim()
  commit()
}

defineExpose({ resolve })
</script>

<template>
  <div class="grid min-w-0 gap-2">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <label for="lxc-group-input" class="font-medium">分组</label>
      <span v-if="resource.busy || adding" role="status" class="muted text-xs">
        {{ adding ? '正在创建分组…' : '正在读取分组…' }}
      </span>
    </div>
    <div v-if="resource.error" role="alert" class="flex items-center justify-between gap-2 text-destructive">
      <span>读取分组失败，{{ resource.error }}</span>
      <Button type="button" size="sm" variant="outline" :disabled="disabled" @click="resource.load()">重试</Button>
    </div>
    <div v-if="options.length" class="options" role="group" aria-label="可选分组">
      <button v-for="group in options" :key="group.id" type="button" :disabled="locked"
        :aria-pressed="includes(group)" @click="toggle(group)">
        <GroupTag :group="group"><Check v-if="includes(group)" :size="12" /></GroupTag>
      </button>
    </div>
    <div class="tags">
      <GroupTag v-for="group in selected" :key="group.id" :group="group">
        <button type="button" :aria-label="'移除 ' + group.name" :disabled="locked" @click="toggle(group)">
          <X :size="13" />
        </button>
      </GroupTag>
      <Input id="lxc-group-input" v-model="input" :disabled="unavailable" :readonly="adding" autocomplete="off"
        placeholder="输入名称，回车或空格添加" @keydown="onKey" @paste="paste" />
    </div>
  </div>
</template>

<style scoped>
.options, .tags { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.options { max-height: 108px; overflow: auto; margin-block: -3px; padding: 3px; }
.options button { max-width: 100%; display: flex; border-radius: 6px; }
.tags {
  border: 1px solid #dfe1e5;
  border-radius: var(--control-radius);
  padding: 6px 9px;
  box-shadow: var(--shadow);
}
.tags:focus-within { border-color: var(--teal); box-shadow: 0 0 0 3px #087f9614; }
.tags input { flex: 1 0 min(100%, 185px); padding: 0; height: 24px; border: 0; box-shadow: none; }
.tags input::placeholder { font-size: 13px; }
.tags button { display: grid; place-items: center; height: 20px; width: 18px; }
</style>
