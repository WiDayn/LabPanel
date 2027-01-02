<script setup>
import { computed, ref, useId } from 'vue'
import { ChevronDown, ServerRack } from '@/icons'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { hostStatus, loading, refreshError } from '@/lib/lab'
import { formatBytes, formatFrequency } from '@/lib/telemetry'

const modulesId = useId()
const expanded = ref(false)
const system = computed(() => hostStatus.value.system ?? {})
const summary = computed(() => hostStatus.value.summary ?? {})
const uptime = computed(() => {
  const seconds = system.value.uptimeSeconds
  if (!(seconds > 0)) return '—'
  const days = Math.floor(seconds / 86400)
  return (days ? days + ' 天 ' : '') + Math.floor(seconds / 3600) % 24 + ' 小时 ' + Math.floor(seconds / 60) % 60 + ' 分钟'
})
const cpus = computed(() => {
  const { cpus, cpuModel, cpuCores, cpuThreads, cpuMhz } = system.value
  const packages = cpus?.length ? cpus : [{ model: cpuModel, cores: cpuCores, threads: cpuThreads }]
  return packages.map((cpu, index) => {
    const model = cpu.model || cpuModel || ''
    const frequency = cpu.maxMhz || cpu.currentMhz || cpuMhz
    const name = frequency ? model.replace(/\s+(CPU\s*)?@\s*[\d.]+\s*GHz/i, '') : model
    const topology = [cpu.cores && cpu.cores + ' 核', cpu.threads && cpu.threads + ' 线程'].filter(Boolean).join(' ')
    return {
      label: cpus?.length ? 'CPU ' + (cpu.index ?? index + 1) : 'CPU',
      value: [name, topology, frequency > 0 && formatFrequency(frequency)].filter(Boolean).join(' · ') || '—',
    }
  })
})
const collator = new Intl.Collator('zh-CN', { numeric: true })
const known = text => text && !/unknown|not specified|not provided|no module/i.test(text)
const modules = computed(() => (system.value.memoryModules ?? [])
  .filter(module => module.sizeBytes > 0)
  .map((module, index) => {
    const slots = new Set([module.bankLocator, module.locator].filter(known))
    const brand = [module.manufacturer, module.partNumber].filter(known).join(' ')
    return {
      slot: [...slots].join(' / ') || 'DIMM ' + (index + 1),
      detail: [brand, formatBytes(module.sizeBytes), module.speed].filter(known).join(' · '),
    }
  }).sort((a, b) => collator.compare(a.slot, b.slot)))
</script>

<template>
  <Dialog>
    <DialogTrigger as-child>
      <Button type="button" variant="outline" size="sm"><ServerRack aria-hidden="true" />主机配置</Button>
    </DialogTrigger>
    <DialogContent class="sm:max-w-xl">
      <DialogTitle>主机配置</DialogTitle>
      <DialogDescription v-if="hostStatus.system">
        {{ system.hostname || '—' }} · 已运行 {{ uptime }} · {{ hostStatus.processes?.length ?? 0 }} 个进程
      </DialogDescription>
      <DialogDescription v-else>
        {{ refreshError.includes('主机') ? '主机配置读取失败' : loading ? '正在读取主机配置…' : '暂无主机配置' }}
      </DialogDescription>
      <dl v-if="hostStatus.system" class="details">
        <div><dt>操作系统</dt><dd>{{ system.os || '—' }}</dd></div>
        <div v-for="cpu in cpus" :key="cpu.label"><dt>{{ cpu.label }}</dt><dd>{{ cpu.value }}</dd></div>
        <div><dt>GPU</dt><dd>{{ system.gpus?.join('、') || '—' }}</dd></div>
        <div>
          <dt>已安装内存</dt>
          <dd>
            {{ formatBytes(system.memoryInstalledBytes || system.memoryTotalBytes) }}
            <Button v-if="modules.length" variant="ghost" size="sm" :aria-expanded="expanded"
              :aria-controls="modulesId" @click="expanded = !expanded">
              {{ modules.length }} 条内存 <ChevronDown aria-hidden="true" />
            </Button>
            <dl v-if="modules.length" v-show="expanded" :id="modulesId" class="modules">
              <div v-for="(module, index) in modules" :key="index">
                <dt>{{ module.slot }}</dt><dd>{{ module.detail }}</dd>
              </div>
            </dl>
          </dd>
        </div>
        <div><dt>最高温度</dt><dd>{{ summary.temperatureC > 0 ? summary.temperatureC.toFixed(1) + ' °C' : '—' }}</dd></div>
        <div><dt>网络下行</dt><dd>{{ formatBytes(summary.networkRxBps, true) }} · 累计 {{ formatBytes(summary.networkRxBytes) }}</dd></div>
        <div><dt>网络上行</dt><dd>{{ formatBytes(summary.networkTxBps, true) }} · 累计 {{ formatBytes(summary.networkTxBytes) }}</dd></div>
      </dl>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
.details { min-width: 0; font-size: 13px; overflow-wrap: anywhere; }
dl > div { display: grid; grid-template-columns: 86px minmax(0, 1fr); gap: 5px 12px; padding-block: 10px; border-top: 1px solid var(--line); }
dt { color: var(--muted); }
.details button { margin-left: 6px; height: 24px; vertical-align: middle; color: var(--accent); }
.details [aria-expanded="true"] svg { transform: rotate(180deg); }
.modules { margin-top: 8px; font-size: 12px; }
.modules div { grid-template-columns: 34% minmax(0, 1fr); }
@media (max-width: 510px) {
  dl > div, .modules div { grid-template-columns: minmax(0, 1fr); }
}
</style>
