export const metrics = [
  { id: 'util', label: '负载', unit: '%', limit: 100 },
  { id: 'memory', label: '显存', unit: 'GiB', capacity: 'total', sum: true },
  { id: 'power', label: '功率', unit: 'W', capacity: 'maxPower', sum: true },
  { id: 'temp', label: '温度', unit: '°C', capacity: 'maxTemp' },
  { id: 'fan', label: '风扇', unit: '%', limit: 100 },
]
export const ranges = [
  { label: '1 小时', value: '1h', hours: 1 },
  { label: '24 小时', value: '24h', hours: 24 },
  { label: '7 天', value: '7d', hours: 168 },
  { label: '30 天', value: '30d', hours: 720 },
]

const colors = ['#12899d', '#8775c4', '#d99140', '#5381cb', '#d36a81', '#49a37b', '#86623c', '#8493a9']
export function cardColor(index) {
  return colors[index] || 'hsl(' + Math.round(index * 137.508 % 360) + ' 49% 45%)'
}

const nonnegative = value => Number.isFinite(value) && value >= 0 ? value : null
export const percent = value => value <= 100 ? nonnegative(value) : null
export const validLimit = value => Number.isFinite(value) && value > 0

export function formatMemory(value) {
  if (nonnegative(value) === null) return '—'
  return value < 1 ? Math.round(value * 1024) + ' MiB' : value.toFixed(1) + ' GiB'
}

export function formatReading(value, metric) {
  if (!Number.isFinite(value)) return '—'
  if (metric.id === 'memory') return formatMemory(value)
  if (metric.unit === '%') return percent(value) === null ? '—' : Math.round(value) + '%'
  return (metric.id === 'power' ? Number(value.toFixed(1)) : Math.round(value)) + ' ' + metric.unit
}

// Match raw fields by hardware identity, never by the position of a GPU in a page.
export function withDeviceData(devices, status) {
  const raw = status.gpus || []
  return devices.map(gpu => {
    const device = raw.find(row => gpu.uuid ? row.uuid === gpu.uuid : row.index === gpu.index)
    return {
      ...gpu,
      telemetry: device?.telemetry ?? gpu.telemetry ?? [],
      memorySeries: device?.memorySeries ?? gpu.memorySeries ?? [],
      pcie: device?.pcie ?? gpu.pcie,
      nvlink: device?.nvlink ?? gpu.nvlink,
    }
  })
}

function samples(points, read) {
  const byTime = new Map()
  for (const point of points || []) {
    const time = Date.parse(point.timestamp)
    if (Number.isFinite(time)) byTime.set(time, { time, ...read(point) })
  }
  return [...byTime.values()].sort((a, b) => a.time - b.time)
}

function readMemory(point) {
  const mib = nonnegative(point.usedMemoryMiB)
  return mib === null ? null : mib / 1024
}

export function ownerSeries(gpu) {
  return gpu.memorySeries.map(({ ownerType, containerName, label, points }, index) => ({
    id: ownerType + ':' + (containerName || label),
    name: ownerType === 'total' ? '进程合计' : (label || containerName || '—'),
    color: ownerType === 'total' ? '#303842' : cardColor(index),
    aggregate: ownerType === 'total',
    points: samples(points, point => ({ memory: readMemory(point) })),
  })).filter(row => row.points.some(point => Number.isFinite(point.memory)))
}

export function makeHistory(devices, status, range) {
  const pending = Boolean(status.range && status.range !== range.value)
  const cards = devices.map(gpu => ({
    gpu, color: cardColor(gpu.index),
    points: pending ? [] : samples(gpu.telemetry, point => ({
      util: percent(point.utilization),
      memory: readMemory(point),
      power: nonnegative(point.powerWatts),
      temp: nonnegative(point.temperature),
      fan: percent(point.fanPercent),
    })),
  }))
  const span = range.hours * 3600000
  const stamp = Date.parse(status.updatedAt)
  const end = Math.max(Number.isFinite(stamp) ? stamp : -Infinity, ...cards.map(c => c.points.at(-1)?.time ?? -Infinity))
  // The Go collector buckets device history to 240 intervals, then appends the current sample.
  // Owner history is change-based, so the gap rule only applies to device telemetry.
  const interval = status.intervalSeconds * 1000
  const bucket = validLimit(interval) ? Math.ceil(span / (240 * interval)) * interval : null
  return { cards, pending, span, start: end - span, end, maxGap: bucket ? 2 * bucket : Infinity }
}

// Only sum samples from the same instant. A partial total would understate consumption.
export function alignSeries(rows, metric, start, end) {
  const times = new Set()
  const maps = rows.map(row => {
    const byTime = new Map()
    for (const point of row.points) {
      if (point.time < start || point.time > end) continue
      times.add(point.time)
      byTime.set(point.time, point[metric.id])
    }
    return byTime
  })
  const sorted = [...times].sort((a, b) => a - b)
  const lines = rows.map((row, i) => ({ ...row, values: sorted.map(time => maps[i].get(time) ?? null) }))
  return { times: sorted, lines }
}

export function sumValues(lines, times) {
  return times.map((_, i) => {
    let sum = 0
    for (const line of lines) {
      if (!Number.isFinite(line.values[i])) return null
      sum += line.values[i]
    }
    return sum
  })
}

// Separate paths at missing readings and collection outages. Close each fill at its own baseline.
export function trace(times, values, maximum, { start, end, maxGap }) {
  let path = '', area = '', segment = '', firstX, lastX
  function close() {
    if (!segment) return
    path += segment
    area += segment + 'L' + lastX + ' 200L' + firstX + ' 200Z'
    segment = ''
  }
  if (validLimit(maximum) && end > start) {
    times.forEach((time, i) => {
      const value = values[i]
      if (time < start || time > end || !Number.isFinite(value)) return close()
      if (time - times[i - 1] > maxGap) close()
      lastX = (1000 * (time - start) / (end - start)).toFixed(2)
      const point = lastX + ' ' + (200 - 200 * value / maximum).toFixed(2)
      // A zero-length segment with round caps keeps isolated samples visible.
      if (!segment) {
        firstX = lastX
        segment = 'M' + point
      }
      segment += 'L' + point
    })
    close()
  }
  return { path, area }
}
