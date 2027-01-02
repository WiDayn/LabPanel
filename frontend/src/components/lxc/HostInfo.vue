<script setup>
import { computed } from 'vue'
import { Copy, Refresh, ServerRack } from '@/icons'
import { Button } from '@/components/ui/button'
import Tip from '@/components/Tip.vue'
import { copyText } from '@/lib/copy'
import { useResource } from './useResource'

defineProps({ check: { type: Object, required: true } })
const emit = defineEmits(['retry'])
const host = useResource('/host-info')
host.load()
const addresses = computed(() => {
  const data = host.data || {}
  const bridge = data.recommendedContainerHostIP ? [data.recommendedContainerHostIP] : data.bridgeIPs
  return [
    { label: '容器网桥', values: bridge, tip: '在容器内通过网桥访问宿主机' },
    { label: '局域网', values: data.lanIPs, tip: '在同一局域网内访问宿主机' },
  ]
})
</script>

<template>
  <section class="host" aria-label="宿主机 IP">
    <h2><ServerRack :size="16" />宿主机 IP</h2>
    <div v-for="group in addresses" :key="group.label" class="addresses">
      <Tip :text="group.tip"><span tabindex="0" class="muted">{{ group.label }}</span></Tip>
      <Tip v-for="ip in group.values" :key="ip" :text="'复制 ' + ip">
        <button type="button" :aria-label="'复制 ' + ip" @click="copyText(ip, '宿主机 IP')">{{ ip }} <Copy :size="13" /></button>
      </Tip>
      <span v-if="!group.values?.length" class="muted">{{ host.busy ? '读取中…' : host.error ? '—' : '未检测到' }}</span>
    </div>
    <span v-if="host.error" role="alert" class="text-destructive">{{ host.error }}</span>
    <Tip text="刷新宿主机 IP">
      <Button type="button" size="icon-xs" variant="ghost" class="muted" :disabled="host.busy"
        aria-label="刷新宿主机 IP" @click="host.load()">
        <Refresh :class="{ 'animate-spin': host.busy }" />
      </Button>
    </Tip>
  </section>
  <section v-if="check.error || check.data?.lxc?.ready === false" class="guide panel" aria-label="LXC 环境检查">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2>{{ check.error ? '环境检查失败' : 'LXC / LXD 尚未就绪' }}</h2>
      <Button type="button" size="sm" variant="outline" :disabled="check.busy" @click="emit('retry')">
        {{ check.busy ? '检查中…' : '重新检查' }}
      </Button>
    </div>
    <p role="status">{{ check.error || check.data?.lxc?.message }}</p>
    <p v-if="check.data?.lxc?.missingItems?.length">缺少 {{ check.data.lxc.missingItems.join('、') }}</p>
    <section v-for="guide in check.data?.lxc?.guides" :key="guide.title" class="guide-item">
      <h3>{{ guide.title }}</h3>
      <p class="muted">{{ guide.description }}</p>
      <div v-for="step in guide.commands" :key="step.label">
        <div class="mt-2 mb-1 flex items-center justify-between gap-2">
          <span>{{ step.label }}</span>
          <Button size="sm" variant="ghost" type="button" @click="copyText(step.command, '命令')"><Copy />复制</Button>
        </div>
        <pre tabindex="0" class="overflow-auto rounded-lg bg-muted p-3 text-xs">{{ step.command }}</pre>
      </div>
    </section>
  </section>
</template>

<style scoped>
.host, .host h2, .addresses, .addresses button { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.host { margin: -5px 0 16px; font-size: 13px; gap: 6px 16px; overflow-wrap: anywhere; }
.host h2 { font-size: 13px; font-weight: 550; }
.addresses { gap: 4px 10px; }
.addresses button { color: var(--text); min-height: 26px; border-radius: 5px; }
.addresses button:hover { color: var(--accent); }
.host svg { color: var(--muted); }
.guide { padding: 16px; margin-bottom: 16px; font-size: 13px; overflow-wrap: anywhere; }
.guide h2 { color: #965d28; }
.guide-item { border-top: 1px solid var(--line); margin-top: 12px; padding-top: 12px; }
.guide p { margin-top: 4px; }
@container containers (max-width: 505px) {
  .host { gap: 0 12px; font-size: 12px; }
  .host h2 { flex-basis: calc(100% - 40px); }
  .host > button { order: 1; }
  .addresses { order: 2; }
}
</style>
