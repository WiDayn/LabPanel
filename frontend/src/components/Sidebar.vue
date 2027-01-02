<script setup>
import { computed, ref, watch } from 'vue'
import { ScrollAreaRoot, ScrollAreaViewport, ScrollAreaScrollbar, ScrollAreaThumb } from 'reka-ui'
import { Search, ExperimentBoard, ServerRack, Gpu, Layers, Settings, Command, HardDrive, Box, FileText, Network } from '@/icons'
import { appTitle, username, containers, gpus, go, page, pages, running, target, hostStatus, versionInfo, refreshError } from '@/lib/lab'
import Tip from './Tip.vue'

const emit = defineEmits(['search', 'close'])
const nav = computed(() => [
  {key:'experiments', icon:ExperimentBoard, count:refreshError.value.includes('实验')?'—':running.value.length},
  {key:'overview', icon:ServerRack},
  {key:'gpu', icon:Gpu, count:refreshError.value.includes('显卡')?'—':gpus.value.length},
  {key:'containers', icon:Layers, count:refreshError.value.split('、').includes('容器')?'—':containers.value.length},
  {key:'storage', icon:HardDrive},
  {key:'docker', icon:Box},
  {key:'frp', icon:Network},
  {key:'documents', icon:FileText},
  {key:'settings', icon:Settings}
])
function sum(field) {
  const values = gpus.value.map(g=>g[field])
  return values.length && values.every(Number.isFinite) ? values.reduce((a,b)=>a+b,0) : null
}
const used = computed(() => sum('memory'))
const total = computed(() => sum('total'))
const loadText = gpu => gpu.util==null ? '—' : Math.round(gpu.util)+'%'
function describe(gpu) {
  return [gpu.name, gpu.memory!=null && gpu.memory.toFixed(1)+' GiB', gpu.temp!=null && gpu.temp+' °C'].filter(Boolean).join(' · ')
}
const list = ref(null)
watch([page, target, list], () => {
  list.value?.querySelector('.active')?.scrollIntoView({block:'nearest',inline:'nearest'})
}, { flush:'post' })

function open(view, id) {
  go(view, id)
  emit('close')
}
</script>

<template>
  <div class="sidebar">
    <div class="brand-line">
      <img class="brand-mark" src="/assets/labpanel.svg" width="34" height="34" alt="">
      <div class="brand-copy"><strong>{{ appTitle }}</strong><small>Preview</small></div>
    </div>
    <button class="finder" type="button" @click="emit('search')">
      <Search :size="15" /> 搜索
      <kbd><Command :size="11" /> K</kbd>
    </button>
    <nav aria-label="主导航">
      <button v-for="item in nav" :key="item.key" class="nav-entry" :aria-current="page === item.key ? 'page' : undefined" @click="open(item.key)">
        <component :is="item.icon" :size="17" />
        {{ pages[item.key] }}
        <span v-if="item.count !== undefined">{{ item.count }}</span>
      </button>
    </nav>
    <section class="load" v-if="gpus.length">
      <header>显卡负载</header>
      <ScrollAreaRoot class="gpu-list" type="hover" :scroll-hide-delay="360">
        <ScrollAreaViewport class="gpu-scroll" aria-label="各显卡负载">
          <div ref="list">
            <Tip v-for="gpu in gpus" :key="gpu.uuid || gpu.index" :text="describe(gpu)">
              <button class="gpu-entry" :aria-label="'GPU ' + gpu.index + ' 负载 ' + loadText(gpu)" :class="{active:page==='gpu' && target===String(gpu.index)}" @click="open('gpu', String(gpu.index))">
                <span>GPU {{ gpu.index }}</span>
                <i><b :style="{width:(gpu.util ?? 0)+'%'}"></b></i>
                <span>{{ loadText(gpu) }}</span>
              </button>
            </Tip>
          </div>
        </ScrollAreaViewport>
        <ScrollAreaScrollbar orientation="vertical" class="rail"><ScrollAreaThumb class="thumb" /></ScrollAreaScrollbar>
      </ScrollAreaRoot>
    </section>
    <div class="spacer"></div>
    <button class="node panel" @click="open('overview')">
      <span class="node-name"><i v-if="hostStatus.updatedAt && !refreshError" class="live-dot"></i><span class="truncate">{{ hostStatus.system?.hostname || '整机概览' }}</span></span>
      <template v-if="total && used!=null">
        <span class="node-vram"><span>显存</span><strong>{{ used.toFixed(1) }}<span> / {{ Number(total.toFixed(1)) }} GiB</span></strong></span>
        <i class="usage"><b :style="{width:Math.min(100,100*used/total)+'%'}"></b></i>
      </template>
    </button>
    <button class="account" aria-label="管理员设置" @click="open('settings')">
      <span class="avatar">{{ Array.from(username).slice(0,2).join('').toUpperCase() }}</span>
      <span class="truncate">{{ username }}<small v-if="versionInfo.version">v{{ versionInfo.version }}</small></span>
      <Settings :size="16" />
    </button>
  </div>
</template>

<style scoped>
.sidebar { width:100%; height:100dvh; min-height:0; display:flex; flex-direction:column; padding:23px 15px 16px; gap:clamp(10px,4vh - 19px,18px); overflow-y:auto; }
.sidebar > :not(.load,.spacer) { flex-shrink:0; }
.brand-line { display:flex; gap:9px; align-items:center; padding:0 4px 2px; }
.brand-copy { min-width:0; overflow-wrap:anywhere; }
.brand-line strong { display:block; font-size:16px; font-weight:650; line-height:1.3; letter-spacing:-.035em; }
@media(max-width:1080px) { .brand-line { padding-right:31px; } }
.brand-line small { display:block; font-size:11.5px; line-height:1.35; color:var(--muted); }
.brand-mark { flex-shrink:0; }
.finder, .nav-entry, .gpu-entry, .account { display:flex; align-items:center; padding:0 12px; gap:10px; width:100%; border:1px solid transparent; }
.finder { background:white; border-color:var(--line); border-radius:var(--control-radius); font-size:13px; color:var(--muted); height:35px; }
.finder:hover, .node:hover { border-color:#c9cdd1; }
kbd { display:flex; align-items:center; margin-left:auto; gap:2px; background:#f6f6f7; border-radius:5px; font:500 11px 'Geist Variable', sans-serif; padding:2px 5px; }
nav { display:grid; gap:3px; }
.nav-entry:nth-child(4), .nav-entry:nth-child(8) { margin-top:5px; }
.nav-entry { color:#434852; height:38px; border-radius:var(--control-radius); font-size:13.5px; font-weight:470; }
.nav-entry span { margin-left:auto; font-size:12px; color:var(--muted); }
.nav-entry:hover, .gpu-entry:hover, .account:hover, .gpu-entry.active { background:#eceef1; }
.nav-entry[aria-current] { color:var(--text); background:white; font-weight:590; border-color:#e1e2e7; box-shadow:var(--shadow); }
.nav-entry[aria-current] svg { color:var(--accent); }
.nav-entry[aria-current] span { color:#08798a; }
.load { display:flex; flex-direction:column; min-height:88px; margin-top:5px; }
.gpu-list { min-height:0; overflow:hidden; }
.gpu-list :deep(.gpu-scroll) { height:100%; overscroll-behavior:contain; }
.gpu-list :deep(.rail) { width:9px; padding:2px 1px 2px 4px; touch-action:none; user-select:none; display:flex; }
.gpu-list :deep(.thumb) { flex:1; border-radius:8px; background:#b9c2cc; }
.gpu-list :deep(.rail:hover .thumb) { background:#8e9aa9; }
.gpu-entry:focus-visible { outline-offset:-2px; }
.load header { padding:0 12px; margin-bottom:7px; color:var(--muted); font-size:12px; }
.gpu-entry { height:clamp(28px,3.75vh,39px); font-size:12px; border-radius:9px; letter-spacing:-.015em; font-weight:470; }
.gpu-entry span:last-child { text-align:right; width:33px; font-size:11.5px; color:#5b626c; }
.gpu-entry i, .usage { display:block; height:5px; border-radius:6px; background:#e3e5e9; flex:1; overflow:hidden; }
.gpu-entry b, .usage b { display:block; height:100%; border-radius:inherit; background:#abb3be; transition:width .48s; }
.gpu-entry:hover b, .gpu-entry.active b { background: var(--teal); }
.spacer { flex:1; }
.node { padding:13px; text-align:left; font-size:12px; border-radius:10px; }
.node-name { display:flex; align-items:center; gap:8px; font-size:13px; font-weight:570; }
.node-vram { display:flex; justify-content:space-between; margin:12px 0 8px; color:var(--muted); gap:3px; }
.node-vram strong { color:var(--text); font-size:12.5px; font-weight:560; }
.node-vram strong span { color:var(--muted); font-weight:420; }
.usage { height:6px; background:#eeeff3; }
.usage b { background:#3297a9; }
.account { border-radius:8px; padding:6px 8px; text-align:left; font-size:13px; font-weight:560; }
.account small { display:block; font-size:11px; color:var(--muted); font-weight:420; }
.account svg { margin-left:auto; color:var(--muted); }
.avatar { display:grid; place-items:center; flex-shrink:0; width:32px; height:32px; background:#e2e9ec; border-radius:100%; color:#36535f; font-size:12px; }
@media(max-height:960px) {
  .sidebar { gap:12px; padding-top:18px; padding-bottom:9px; }
  .load { margin-top:0; }
  .nav-entry { height:34px; }
  .node { padding:10px 12px; }
  .node-vram { margin:7px 0; }
}
@media(max-height:788px) { .node { display:none; } .sidebar { gap:10px; } }
@media(max-height:715px) {
  nav { gap:1px; }
  .nav-entry { height:31px; }
  .sidebar { padding-top:10px; }
}
</style>
