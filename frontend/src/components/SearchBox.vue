<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { Search, Layers, ServerRack, Gpu, Flask, ReturnKey, Settings, HardDrive, Network, Box, FileText } from '@/icons'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { containers, go, gpus, jobs, statusLabel, gpuProcesses } from '@/lib/lab'

const open = defineModel({type:Boolean})
const query = ref('')
const cursor = ref(0)
const list = ref(null)
const results = computed(() => {
  const term = query.value.trim().toLowerCase()
  const items = [
    ...jobs.value.map(j => ({ name:j.name, meta:j.container + ' · ' + statusLabel[j.status], icon:Flask,
      page:'experiments', id:j.id, keywords:[j.dir, j.note, j.stage, ...j.processes.flatMap(p=>[p.pid,p.hostPid,p.name])].join(' ') })),
    ...containers.value.map(c => ({ name:c.name, meta:'LXC · '+c.ip, icon:Layers, page:'containers', id:c.name })),
    ...gpus.value.map(g => ({ name:'GPU '+g.index, meta:g.name+(g.util==null?'':' · '+g.util+'%'), icon:Gpu, page:'gpu', id:String(g.index) })),
    ...gpuProcesses.value.filter(p=>!p.job).map(p=>({
      name:p.name+' · '+p.hostPid,meta:'GPU '+p.gpu+' · '+p.owner,icon:Gpu,page:'gpu',
      id:String(p.gpu)+'?pid='+p.hostPid,keywords:[p.user,p.group].join(' '),
    })),
    {name:'整机概览',meta:'进程监控',page:'overview',icon:ServerRack},
    {name:'显卡监控',meta:'GPU',page:'gpu',icon:Gpu},
    {name:'实验看板',meta:'',page:'experiments',icon:Flask},
    {name:'LXC 容器',meta:'',page:'containers',icon:Layers,keywords:'创建 分组 SSH'},
    {name:'容器监控',meta:'LXC · Docker',page:'containers',id:'?monitor=1',icon:Layers},
    {name:'存储与备份',meta:'LXC',page:'storage',icon:HardDrive,keywords:'迁移 挂载 存储池 归档 恢复'},
    {name:'Docker',meta:'容器与镜像',page:'docker',icon:Box},
    {name:'端口转发',meta:'FRP',page:'frp',icon:Network,keywords:'frpc 隧道 代理 绑定'},
    {name:'文档',meta:'Markdown',page:'documents',icon:FileText,keywords:'笔记'},
    {name:'系统设置',meta:'',page:'settings',icon:Settings,keywords:'系统标题 实验上报 管理员账号 密码 系统更新 环境检查'},
    {name:'显卡互连',meta:'GPU 拓扑',page:'gpu',id:'interconnect',icon:Gpu,keywords:'PCIe P2P NVLink'}
  ]
  return items.filter(item => [item.name,item.meta,item.keywords].join(' ').toLowerCase().includes(term))
})
watch(open, () => { query.value = ''; cursor.value = 0 })
watch(query, () => { cursor.value = 0; if (list.value) list.value.scrollTop = 0 })

function move(delta) {
  const count = results.value.length
  if (!count) return
  cursor.value = (cursor.value + delta + count) % count
  nextTick(() => list.value?.children[cursor.value]?.scrollIntoView({ block:'nearest' }))
}
function select(item) {
  if (!item) return
  open.value = false
  go(item.page, item.id)
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="search-dialog" :show-close-button="false">
      <DialogTitle class="sr-only">搜索 LabPanel</DialogTitle>
      <DialogDescription class="sr-only">用上下方向键选择，回车打开。</DialogDescription>
      <div class="search-bar">
        <Search :size="18" />
        <input v-model="query" placeholder="搜索实验、容器、GPU 或 PID" aria-label="全局搜索" role="combobox"
          aria-controls="search-results" aria-expanded="true" :aria-activedescendant="results.length ? 'result-'+cursor : undefined"
          @keydown.down.prevent="move(1)" @keydown.up.prevent="move(-1)"
          @keydown.enter.prevent="!$event.isComposing && select(results[cursor])" />
        <button @click="open=false">Esc</button>
      </div>
      <div id="search-results" ref="list" role="listbox" class="results">
        <button v-for="(item,i) of results" :key="[item.page,item.id].join('-')" :id="'result-'+i" role="option" :aria-selected="cursor===i"
          tabindex="-1" @pointermove="cursor=i" @click="select(item)">
          <component :is="item.icon" :size="16" />
          <span class="truncate">{{ item.name }}</span>
          <small class="truncate">{{ item.meta }}</small>
          <ReturnKey v-if="cursor===i" :size="14" />
        </button>
        <p v-if="!results.length">没有匹配的结果</p>
      </div>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
:global([data-slot=dialog-content].search-dialog) { padding:0; gap:0; overflow:hidden; }
.search-bar { display:flex; gap:12px; align-items:center; padding:14px 18px; border-bottom:1px solid var(--line); color:var(--muted); }
.search-bar input { flex:1; min-width:0; outline:none; color:var(--text); font-size:16px; }
.search-bar button { font-size:12px; border:1px solid var(--line); border-radius:6px; padding:2px 5px; }
.results { max-height:min(370px,58dvh); overflow:auto; padding:7px; }
.results button { display:flex; align-items:center; width:100%; gap:10px; border-radius:9px; padding:11px; }
.results button[aria-selected=true] { background:var(--soft); }
.results svg, small { color:var(--muted); }
.results small { margin-left:auto; min-width:0; max-width:42%; }
.results p { padding:32px; text-align:center; color:var(--muted); }
</style>
