<script setup>
import { defineAsyncComponent, h, onMounted, onUnmounted, ref, watch } from 'vue'
import { Menu, Search, Check, CircleAlert, Spinner } from '@/icons'
import { TooltipProvider } from '@/components/ui/tooltip'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import Sidebar from './components/Sidebar.vue'
import SearchBox from './components/SearchBox.vue'
import Experiments from './views/Experiments.vue'
import Login from './views/Login.vue'
import { message, warning, now, page, pages, appTitle, signedOut, loading, refreshError, refresh } from '@/lib/lab'
import { manualCopy } from '@/lib/copy'

function lazyView(loader) {
  return defineAsyncComponent({
    loader, timeout: 25000,
    loadingComponent: () => h('div', { class:'loading', role:'status' }, [h(Spinner, { class:'animate-spin' }), '正在载入']),
    errorComponent: () => h('div', { class:'poll-error', role:'alert' }, [
      '页面载入失败', h('button', { onClick:() => location.reload() }, '重新载入'),
    ]),
  })
}
const views = {
  experiments: Experiments,
  overview: lazyView(() => import('./views/Overview.vue')),
  gpu: lazyView(() => import('./views/Gpu.vue')),
  containers: lazyView(() => import('./views/Containers.vue')),
  settings: lazyView(() => import('./views/Settings.vue')),
  storage: lazyView(() => import('./views/Storage.vue')),
  docker: lazyView(() => import('./views/Docker.vue')),
  frp: lazyView(() => import('./views/Frp.vue')),
  documents: lazyView(() => import('./views/Documents.vue')),
}
const drawer = ref(false)
const finder = ref(false)
const main = ref(null)

function openSearch() {
  drawer.value = false
  finder.value = true
}
function onKey(e) {
  if (signedOut.value) return
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    if (finder.value) finder.value = false
    else if (!document.querySelector('[role=dialog]') || drawer.value) openSearch()
  }
}
watch([page,appTitle,signedOut], () => {
  document.title = (signedOut.value ? '登录' : pages[page.value]) + ' · ' + appTitle.value + ' Preview'
}, {immediate:true})
watch(page, () => main.value?.scrollTo(0,0))
watch(signedOut, value => {
  if (!value) return
  drawer.value = finder.value = false
  manualCopy.value = ''
})
let timer
function tick() { now.value = Date.now() }
onMounted(() => {
  timer = setInterval(tick, 1000)
  document.addEventListener('keydown', onKey)
  document.addEventListener('visibilitychange', tick)
})
onUnmounted(() => {
  clearInterval(timer)
  document.removeEventListener('keydown', onKey)
  document.removeEventListener('visibilitychange', tick)
})
</script>

<template>
  <TooltipProvider :delay-duration="380">
    <Login v-if="signedOut" />
    <div v-else class="shell">
      <aside><Sidebar @search="openSearch" /></aside>
      <header class="mobile-bar">
        <button aria-label="打开导航" @click="drawer=true"><Menu :size="18" /></button>
        <div class="mobile-brand">
          <img src="/assets/labpanel.svg" alt="" width="23" height="23">
          <strong class="truncate">{{ appTitle }}</strong>
          <small>Preview</small>
        </div>
        <button aria-label="搜索" @click="openSearch"><Search :size="17" /></button>
      </header>
      <main ref="main">
        <div v-if="loading" class="loading" role="status"><Spinner class="animate-spin" :size="19" />正在读取监控数据</div>
        <div v-else :key="page" class="view">
          <div v-if="refreshError" class="poll-error" role="alert">
            <CircleAlert :size="15"/> {{ refreshError }}刷新失败，正在重试
            <button @click="refresh()">立即刷新</button>
          </div>
          <component :is="views[page]" />
        </div>
      </main>
    </div>
    <Dialog v-model:open="drawer">
      <DialogContent class="drawer">
        <DialogTitle class="sr-only">导航</DialogTitle>
        <DialogDescription class="sr-only">切换功能和显卡</DialogDescription>
        <Sidebar @close="drawer=false" @search="openSearch" />
      </DialogContent>
    </Dialog>
    <SearchBox v-model="finder" />
    <Dialog :open="Boolean(manualCopy)" @update:open="manualCopy=''">
      <DialogContent>
        <DialogTitle>手动复制</DialogTitle>
        <DialogDescription>自动复制受到浏览器限制，请复制下方内容。</DialogDescription>
        <textarea aria-label="待复制内容" class="rounded-xl border p-3 text-sm" rows="7" :value="manualCopy" readonly @focus="$event.target.select()"></textarea>
      </DialogContent>
    </Dialog>
    <Transition name="feedback">
      <div v-if="message" class="feedback" role="status">
        <CircleAlert v-if="warning" :size="16" />
        <Check v-else :size="16" />
        {{ message }}
      </div>
    </Transition>
  </TooltipProvider>
</template>

<style scoped>
.shell { display:grid; grid-template-columns:clamp(202px,16vw,232px) minmax(0,1fr); height:100dvh; max-width:1920px; margin:0 auto; }
aside { min-height:0; overflow:hidden; }
main { background:#fff; border:1px solid #e1e4e8; border-radius:16px; margin:9px 9px 9px 0; min-width:0; overflow:auto; }
.view { min-height:100%; padding:22px; animation:enter-view .2s var(--ease); }
.mobile-bar { display:none; }
.loading,.poll-error { display:flex; align-items:center; gap:8px; font-size:13px; }
.loading { color:var(--muted); justify-content:center; min-height:50vh; }
.poll-error { flex-wrap:wrap; padding:10px 13px; margin-bottom:14px; color:#905519; background:#fff5e7; border-radius:10px; }
.poll-error button { margin-left:auto; font-weight:580; }
.feedback { position:fixed; bottom:26px; left:50%; transform:translateX(-50%); z-index:100; display:flex; align-items:center; gap:9px; border-radius:28px; padding:11px 19px; width:max-content; max-width:90vw; background:#202126; color:white; font-size:13px; box-shadow:0 8px 22px #20212b26; pointer-events:none; }
.feedback-enter-active,.feedback-leave-active { transition:opacity .16s, translate .16s; }
.feedback-enter-from,.feedback-leave-to { opacity:0; translate:0 6px; }
:global([data-slot=dialog-content].drawer) {
  top:0; left:0; translate:0 0; width:248px; height:100dvh; max-height:none; background:#f6f7f9; padding:0; border:0;
  border-radius:0 18px 18px 0; animation:reveal-nav .2s var(--ease); overflow:hidden; display:block;
}
@keyframes reveal-nav { from { transform:translateX(-100%); } to { transform:translateX(0); } }
@media(max-width:1080px) {
  .shell { grid-template-columns:minmax(0,1fr); grid-template-rows:auto minmax(0,1fr); }
  aside { display:none; }
  .mobile-bar { display:flex; padding:4px 12px; align-items:center; justify-content:space-between; }
  .mobile-brand { display:flex; gap:7px; align-items:center; min-width:0; }
  .mobile-brand img,.mobile-brand small,.mobile-bar button { flex-shrink:0; }
  .mobile-bar button { display:grid; place-items:center; width:38px; height:38px; border-radius:12px; }
  .mobile-bar button:hover { background:#e9eaed; }
  .mobile-bar strong { letter-spacing:-.03em; font-size:16px; }
  .mobile-bar small { margin-left:3px; color:var(--muted); font-size:12px; font-weight:450; }
  main { margin:0 6px 6px; border-radius:14px; }
  .view { padding:18px; }
}
@media(max-width:640px) {
  main { margin:0; border-radius:0; border-bottom:0; border-inline:0; }
  .view { padding:15px 13px 24px; }
}
</style>
