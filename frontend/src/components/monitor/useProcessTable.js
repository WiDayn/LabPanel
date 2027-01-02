import { computed, ref } from 'vue'
import { refreshError } from '@/lib/lab'

const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })
const missing = value => value == null || value === '' || value === '—' || Number.isNaN(value)

function field(row, key) {
  if (key === 'duration') return row.job?.startedAt > 0 ? -row.job.startedAt : null
  if (key === 'job') return row.job?.name || row.job?.id
  return row[key]
}

function matches(row, term) {
  if (!term) return true
  const fields = [row.name, row.pid, row.hostPid, row.user, row.group || '未分组', row.owner, row.job?.name]
  if (row.job) fields.push('#' + row.job.id)
  if (row.gpu != null) fields.push('GPU ' + row.gpu)
  return fields.some(value => value != null && String(value).toLowerCase().includes(term))
}

export function useProcessTable(source, initialKey, initialDescending = true) {
  const query = ref('')
  const sortKey = ref(initialKey)
  const descending = ref(initialDescending)
  function sortBy(key) {
    descending.value = key === sortKey.value ? !descending.value : ['cpu', 'memory', 'duration'].includes(key)
    sortKey.value = key
  }
  function compare(a, b) {
    const left = field(a, sortKey.value)
    const right = field(b, sortKey.value)
    if (missing(left) || missing(right)) return Number(missing(left)) - Number(missing(right))
    const delta = typeof left === 'number' ? left - right : collator.compare(left, right)
    if (delta) return descending.value ? -delta : delta
    if (sortKey.value === 'cpu') return (b.memory ?? -1) - (a.memory ?? -1)
    return (a.gpu ?? 0) - (b.gpu ?? 0) || a.hostPid - b.hostPid
  }
  const rows = computed(() => {
    const term = query.value.trim().toLowerCase()
    return source.value.filter(row => matches(row, term)).sort(compare)
  })
  return { query, sortKey, descending, sortBy, rows }
}

// A failed experiment refresh can leave an old PID in the shared store.
export function verifiedProcesses(rows) {
  if (!refreshError.value.includes('实验')) return rows
  return rows.map(row => row.job ? { ...row, job: null, pid: null } : row)
}
