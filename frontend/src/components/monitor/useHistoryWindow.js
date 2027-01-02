import { computed, ref, watch } from 'vue'
import { clock } from '@/lib/lab'

function dateLabel(time) {
  const date = new Date(time)
  return (date.getMonth() + 1) + '/' + date.getDate()
}

export function sampleTime(time) {
  return dateLabel(time) + ' ' + clock(time, true)
}

function nearest(times, time) {
  return times.reduce((best, value, i) =>
    Math.abs(value - time) < Math.abs(times[best] - time) ? i : best, 0)
}

// Keep the selected timestamps stable when polling shifts the sample indices.
export function useHistoryWindow(domain, times, identity) {
  const zoom = ref(null)
  const cursor = ref(null)
  const bounds = computed({
    get() {
      const values = times.value
      const last = values.length - 1
      if (zoom.value && last > 0) {
        const [from, to] = zoom.value.map(time => nearest(values, time))
        if (from < to) return [from, to]
      }
      return [0, last]
    },
    set([from, to]) {
      zoom.value = from === 0 && to === times.value.length - 1
        ? null : [times.value[from], times.value[to]]
      cursor.value = null
    },
  })
  watch(identity, () => {
    zoom.value = null
    cursor.value = null
  })
  const viewport = computed(() => {
    const [from, to] = bounds.value
    if (from === 0 && to === times.value.length - 1) return domain.value
    const start = times.value[from]
    const end = times.value[to]
    return { start, end, span: end - start, maxGap: domain.value.maxGap }
  })
  const active = computed(() => {
    const [from, to] = bounds.value
    return cursor.value === null ? to : Math.max(from, Math.min(to, nearest(times.value, cursor.value)))
  })
  const fraction = computed(() => 100 * (times.value[active.value] - viewport.value.start) / viewport.value.span)
  const labels = computed(() => {
    const { start, span } = viewport.value
    if (!Number.isFinite(start)) return []
    const days = span / 86400000
    return Array.from({ length: 7 }, (_, i) => {
      const time = start + i * span / 6
      // The first bucket can start just before a 24 h window.
      if (days >= 6 || (days >= 1 && (i === 0 || i === 6))) return dateLabel(time)
      if (days >= 2) return dateLabel(time) + ' ' + clock(time)
      return clock(time, span < 360000)
    })
  })

  function pointerRatio(event) {
    const { left, width } = event.currentTarget.getBoundingClientRect()
    return Math.max(0, Math.min(1, (event.clientX - left) / width))
  }
  function inspect(event) {
    cursor.value = viewport.value.start + pointerRatio(event) * viewport.value.span
  }
  function move(event) {
    const [from, to] = bounds.value
    const indices = {
      ArrowLeft: active.value - 1, ArrowDown: active.value - 1,
      ArrowRight: active.value + 1, ArrowUp: active.value + 1,
      Home: from, End: to,
    }
    if (event.key === 'Escape') cursor.value = null
    if (!Object.hasOwn(indices, event.key)) return
    event.preventDefault()
    cursor.value = times.value[Math.max(from, Math.min(to, indices[event.key]))]
  }
  function wheel(event) {
    if (!event.ctrlKey || !event.deltaY || times.value.length < 3) return
    event.preventDefault()
    const [from, to] = bounds.value
    const last = times.value.length - 1
    const previousWidth = to - from
    const step = Math.ceil(previousWidth / 4) * Math.sign(event.deltaY)
    const width = Math.min(last, Math.max(1, previousWidth + step))
    const shift = Math.round((width - previousWidth) * pointerRatio(event))
    const left = Math.min(last - width, Math.max(0, from - shift))
    bounds.value = [left, left + width]
  }
  return { bounds, viewport, active, fraction, labels, cursor, inspect, move, wheel }
}
