import { computed, onScopeDispose, shallowReactive, toValue, watch, watchEffect } from 'vue'
import { api } from '@/lib/api'

export const storageName = /^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$/
export const mountPath = name => '/lxc/storage/mounts/' + encodeURIComponent(name)
export const active = task => task.status === 'queued' || task.status === 'running'

const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
const number = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 })
export function formatBytes(bytes) {
  if (!Number.isFinite(bytes) || bytes < 0) return '—'
  const power = Math.min(units.length - 1, Math.floor(Math.log2(Math.max(1, bytes)) / 10))
  return number.format(bytes / 1024 ** power) + ' ' + units[power]
}

export function formatTime(value) {
  const date = new Date(value)
  return value && Number.isFinite(date.getTime()) ? date.toLocaleString('zh-CN', { hour12: false }) : '—'
}

// A new target clears the previous data. A failed refresh keeps it visible.
export function useStorageRead(path, timeoutMs) {
  const state = shallowReactive({ data: null, loading: false, error: '', load, replace })
  let controller
  let disposed = false

  function replace(data) {
    controller?.abort()
    state.data = data
    state.loading = false
    state.error = ''
  }

  async function load() {
    const url = toValue(path)
    if (disposed || !url) return
    controller?.abort()
    controller = new AbortController()
    const { signal } = controller
    state.loading = true
    try {
      const data = await api(url, { signal, timeoutMs })
      if (signal.aborted) return
      state.data = data
      state.error = ''
    } catch (error) {
      if (!signal.aborted) state.error = error.message || '读取失败'
    } finally {
      if (!signal.aborted) state.loading = false
    }
  }

  watch(() => toValue(path), () => {
    replace(null)
    load()
  }, { immediate: true })
  onScopeDispose(() => {
    disposed = true
    controller?.abort()
  })
  return state
}

export function useTasks(path, key, timeoutMs, onFinish) {
  const feed = useStorageRead(path, timeoutMs)
  const rows = computed(() => {
    // Restore status can contain both an external import and an older result for the same name.
    const seen = new Set()
    const items = []
    for (const task of feed.data?.[key] || []) {
      if (seen.has(task.name)) continue
      seen.add(task.name)
      items.push({ ...task, kind: key })
    }
    return items
  })

  watchEffect(onCleanup => {
    if (feed.loading || (!feed.error && key !== 'moves' && !rows.value.some(active))) return
    const timer = setTimeout(feed.load, 3000)
    onCleanup(() => clearTimeout(timer))
  })
  watch(rows, (next, previous) => {
    const ended = previous.some(task => active(task) && !next.some(item =>
      item.name === task.name && item.taskId === task.taskId && active(item),
    ))
    if (ended) onFinish()
  })

  function record(task) {
    if (!task) return feed.load()
    // Stop a GET started before the POST from replacing the newly accepted task.
    const rest = (feed.data?.[key] || []).filter(item => item.name !== task.name)
    feed.replace({ [key]: [task, ...rest] })
    if (!active(task)) onFinish()
  }

  return { feed, rows, record }
}
