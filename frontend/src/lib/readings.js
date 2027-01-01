const gib = 1024 ** 3
const mibToGib = value => Number.isFinite(value) && value >= 0 ? value / 1024 : null
const reading = value => Number.isFinite(value) && value >= 0 ? value : null
const percent = value => value <= 100 ? reading(value) : null
const groups = process => (process.groups || []).map(g=>g.name).join('、')

export function gpuDevices(status) {
  if (!status.available) return []
  return (status.gpus || []).map(card => ({
    ...card, total:mibToGib(card.memoryTotalMiB), memory:mibToGib(card.memoryUsedMiB),
    util:percent(card.utilization), fan:percent(card.fanPercent), temp:reading(card.temperature),
    power:reading(card.powerWatts), maxPower:reading(card.maxPowerWatts),
    maxTemp:reading(card.maxTemperatureCelsius), targetTemp:reading(card.temperatureTargetCelsius),
  })).sort((a,b)=>a.index-b.index)
}

export function lxcInventory(list, metrics) {
  const readings = new Map((metrics.containers || []).filter(c=>c.runtimeType !== 'docker').map(c=>[c.name,c]))
  const rows = list.containers ?? Array.from(readings.values())
  return rows.map(row => {
    const metric = readings.get(row.name)
    const state = row.state?.toLowerCase()
    const status = ['running','stopped'].includes(state) ? state : 'unknown'
    const measured = status==='running' && metric?.state?.toLowerCase() === 'running'
    return {
      ...row, status, ip:row.ipv4 || '', image:row.image || '',
      memory:measured && metric.memoryBytes >= 0 ? metric.memoryBytes / gib : null,
      cpu:measured ? reading(metric.cpuPercent) : null,
      disk:metric?.diskUsageBytes > 0 ? metric.diskUsageBytes / gib : null,
      total:null, capacity:null,
    }
  })
}

const states = { '运行中':'running', '已完成':'done', '失败':'failed', '已取消':'cancelled', '已退出':'exited', '上报中断':'stale' }
const colors = ['cyan','amber','violet','blue','green','rose']
function worker(process, cards) {
  const card = cards.find(g=>g.pids.includes(process.pid))
  return {
    pid:process.localPid || null, hostPid:process.pid, name:process.command || '—',
    gpu:card?.index ?? null, memory:card?.pids.length===1 ? mibToGib(card.usedMemoryMiB) : null,
  }
}
export function experiment(run) {
  const stages = Array.isArray(run.stages) ? run.stages : []
  const status = states[run.state] || 'exited'
  const step = Math.max(1, run.step || 1)
  const ratio = run.total > 0 ? Math.min(1,Math.max(0,run.value/run.total)) : null
  const cards = (run.gpus || []).map(card=>({...card,pids:card.pids || []}))
  const workers = run.processes?.length ? run.processes : (run.pid ? [run] : [])
  const parts = run.name.split('-').filter(Boolean)
  const initials = (parts.length > 1 ? parts[0][0] + parts[1][0] : run.name.slice(0,2)).toUpperCase()
  return {
    ...run, id:String(run.id), status, initials, color:colors[run.id % colors.length],
    dir:run.cwd, stages, step, stage:stages[step-1] || '', total:stages.length,
    startedAt:run.started*1000, lastReport:run.updated*1000,
    endedAt:['running','stale'].includes(status) ? null : run.updated*1000,
    eta:run.estimatedFinishAt ? run.estimatedFinishAt*1000 : null,
    stageEta:run.estimatedStageAt ? run.estimatedStageAt*1000 : null,
    stageTotal:run.total, stageProgress:ratio, progress:ratio===null ? null : ratio*100,
    gpus:cards, processes:workers.map(p=>worker(p,cards)),
  }
}

// Keep unregistered CUDA workloads visible. Link only a matching, live host PID
// in the correct container, including a worker with allocations on several cards.
export function processRows(devices, active) {
  const byPid = new Map()
  for (const job of active) {
    for (const p of job.processes) byPid.set(p.hostPid,{job,pid:p.pid})
  }
  return devices.flatMap(card => (card.processes || []).map(p => {
    const match = byPid.get(p.pid)
    const linked = !!p.containerName && match?.job.container === p.containerName
    return {
      gpu:card.index, hostPid:p.pid, pid:linked ? match.pid : null, job:linked ? match.job : null,
      name:p.processName || '—', memory:mibToGib(p.usedMemoryMiB), user:p.user, group:groups(p),
      owner:p.containerName || (p.ownerType==='host' ? '母机' : '—'), container:p.containerName || '',
    }
  }))
}
