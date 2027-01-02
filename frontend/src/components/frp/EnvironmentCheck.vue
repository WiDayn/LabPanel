<script setup>
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { Activity, ChevronDown, CircleAlert, CircleCheck, Copy, Refresh, Spinner } from '@/icons'
import { Button } from '@/components/ui/button'
import Tip from '@/components/Tip.vue'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'

const props = defineProps({ frpOnly: Boolean })
const emit = defineEmits(['ready'])
const keys = props.frpOnly ? ['frp'] : ['frp', 'lxc', 'docker']
const labels = { frp:'FRP', lxc:'LXC / LXD', docker:'Docker' }
const result = shallowRef(null)
const expanded = ref('')
const loading = ref(false)
const error = ref('')
const controller = new AbortController()

async function check() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const data = await api('/check', { signal: controller.signal, timeoutMs: 30000 })
    if (controller.signal.aborted) return
    if (keys.some(key => typeof data?.[key]?.ready !== 'boolean')) {
      throw new Error('环境检查结果不完整，请重新检查')
    }
    result.value = data
    expanded.value = ''
    if (props.frpOnly && data.frp.ready) emit('ready')
  } catch (err) {
    if (!controller.signal.aborted) error.value = err.message || '环境检查失败'
  } finally {
    loading.value = false
  }
}

onMounted(check)
onBeforeUnmount(() => controller.abort())
</script>

<template>
  <section v-if="!frpOnly || !result?.frp.ready" class="panel environment" :aria-busy="loading">
    <header>
      <h2><Activity :size="17" />{{ frpOnly ? 'FRP 环境' : '环境检查' }}</h2>
      <Button size="sm" variant="outline" :disabled="loading" @click="check">
        <Spinner v-if="loading" class="animate-spin" /><Refresh v-else />
        {{ loading ? '检查中…' : error ? '重试' : '重新检查' }}
      </Button>
    </header>
    <p v-if="error" role="alert">{{ error }}</p>
    <div v-else-if="result" class="checks">
      <article v-for="key in keys" :key="key">
        <div class="summary" :class="{ missing: !result[key].ready }">
          <CircleCheck v-if="result[key].ready" :size="16" /><CircleAlert v-else :size="16" />
          <h3 v-if="result[key].ready">{{ result[key].message || (result[key].name || labels[key]) + ' 已就绪' }}</h3>
          <template v-else>
            <h3>{{ result[key].name || labels[key] }}</h3>
            <span>{{ result[key].installed ? '尚未就绪' : '未安装' }}</span>
          </template>
          <Button v-if="!frpOnly && result[key].guides?.length" size="sm" variant="ghost"
            :aria-expanded="expanded === key" :aria-controls="'guide-' + key"
            @click="expanded = expanded === key ? '' : key">
            安装指引<ChevronDown :class="{ flipped: expanded === key }" />
          </Button>
        </div>
        <p v-if="!result[key].ready && result[key].message" class="muted">{{ result[key].message }}</p>
        <p v-if="result[key].missingItems?.length" class="missing">缺少 {{ result[key].missingItems.join('、') }}</p>
        <div v-if="result[key].guides?.length" v-show="frpOnly || expanded === key" :id="'guide-' + key">
          <div v-for="guide in result[key].guides" :key="guide.title" class="guide">
            <h3>{{ guide.title }}</h3>
            <p class="muted">{{ guide.description }}</p>
            <div v-for="item in guide.commands" :key="item.label" class="step">
              <div>{{ item.label }}</div>
              <div class="command">
                <code>{{ item.command }}</code>
                <Tip text="复制命令">
                  <button class="icon-btn" :aria-label="'复制' + item.label" @click="copyText(item.command, '命令')">
                    <Copy :size="15" />
                  </button>
                </Tip>
              </div>
            </div>
          </div>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
.environment { padding:16px 20px; font-size:13px; overflow-wrap:anywhere; }
header, h2, .summary, .command { display:flex; align-items:center; gap:9px; }
header, .command { justify-content:space-between; }
h2 { font-size:16px; letter-spacing:-.02em; }
article { padding-top:12px; }
article + article { border-top:1px solid var(--line); margin-top:12px; }
.summary { color:var(--green); font-size:12px; flex-wrap:wrap; gap:5px 8px; }
.summary h3 { color:var(--text); font-size:13px; }
.summary button { margin-left:auto; }
.flipped { transform:rotate(180deg); }
p { margin-top:4px; font-size:12px; }
.missing { color:#905519; }
[role=alert] { color:var(--danger); margin-top:10px; }
.guide, .step { margin-top:14px; }
.command { margin-top:6px; padding:6px 8px 6px 12px; background:var(--soft); border-radius:var(--control-radius); }
.command code { white-space:pre-wrap; user-select:all; font-size:12px; min-width:0; }
.icon-btn { flex-shrink:0; }
@media (max-width:640px) { .environment { padding:14px 16px; } }
</style>
