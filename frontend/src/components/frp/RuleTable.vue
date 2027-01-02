<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpDown, Cable, Copy, Spinner } from '@/icons'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import Tip from '@/components/Tip.vue'
import { copyText } from '@/lib/copy'
import { endpoint, pendingBinding } from './rules'

const props = defineProps({ snapshot: Object, loading: Boolean, error: String, disabled: Boolean })
defineEmits(['edit', 'delete', 'review'])
const columns = {
  name: '名称', type: '类型', target: '目标', localPort: '本地端口', remotePort: '映射地址', comment: '备注',
}
const sortKey = ref('')
const descending = ref(false)
const sortOpen = ref(false)
const arrow = computed(() => descending.value ? ArrowDown : ArrowUp)
const direction = computed(() => descending.value ? 'descending' : 'ascending')
const collator = new Intl.Collator('zh-CN', { numeric: true, sensitivity: 'base' })

function sortBy(key) {
  descending.value = sortKey.value === key && !descending.value
  sortKey.value = key
  sortOpen.value = false
}

function sortValue(rule) {
  return sortKey.value === 'target' ? rule.binding?.container || rule.localIP : rule[sortKey.value]
}

const rules = computed(() => props.snapshot?.proxies || [])
const pending = computed(() => rules.value.filter(pendingBinding))
const rows = computed(() => {
  if (!sortKey.value) return rules.value
  return [...rules.value].sort((left, right) => {
    const a = sortValue(left)
    const b = sortValue(right)
    const missingA = a == null || a === ''
    const missingB = b == null || b === ''
    if (missingA || missingB) return Number(missingA) - Number(missingB)
    const delta = typeof a === 'number' ? a - b : collator.compare(a, b)
    return descending.value ? -delta : delta
  })
})

function mapping(rule) {
  return endpoint(props.snapshot.serverAddr, rule.remotePort)
}
</script>

<template>
  <section class="panel mappings" :aria-busy="loading">
    <header>
      <h2>代理映射 <span v-if="snapshot">{{ rules.length }} 条</span></h2>
      <Popover v-if="rules.length" v-model:open="sortOpen">
        <PopoverTrigger as-child>
          <Button class="compact-sort" size="sm" variant="outline"
            :aria-label="sortKey ? '按' + columns[sortKey] + (descending ? '降序' : '升序') : '排序'">
            {{ columns[sortKey] || '排序' }}<component :is="sortKey ? arrow : ArrowUpDown" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" class="w-40 p-1" aria-label="代理排序">
          <button v-for="(label, key) in columns" :key="key" class="menu-option"
            :aria-pressed="sortKey === key" @click="sortBy(key)">
            {{ label }}<component v-if="sortKey === key" :is="arrow" class="end" />
          </button>
        </PopoverContent>
      </Popover>
      <Button v-if="pending.length" size="sm" variant="outline" :disabled="disabled" @click="$emit('review', pending)">
        批量确认（{{ pending.length }}）
      </Button>
    </header>
    <p v-if="error" role="alert">{{ error }}<template v-if="snapshot">。当前显示上次读取的配置，请重载后再操作。</template></p>
    <div v-if="!snapshot && loading" class="empty" role="status"><Spinner class="animate-spin" />正在读取代理配置…</div>
    <div v-else-if="snapshot && !rules.length && !error" class="empty"><Cable />暂无代理配置</div>
    <table v-if="rules.length" aria-label="代理映射">
      <thead>
        <tr>
          <th v-for="(label, key) in columns" :key="key" scope="col" :class="key"
            :aria-sort="sortKey === key ? direction : undefined">
            <button @click="sortBy(key)">
              {{ label }}<component :is="sortKey === key ? arrow : ArrowUpDown" :size="13" />
            </button>
          </th>
          <th scope="col" class="actions">操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="rule in rows" :key="rule.name">
          <td class="name">{{ rule.name }}</td>
          <td class="type">{{ rule.type.toUpperCase() }}</td>
          <td class="target">
            <template v-if="rule.binding">
              {{ rule.binding.container }}
              <div class="secondary">{{ rule.localIP }} · {{ rule.binding.device }}</div>
              <div v-if="rule.paused" class="paused">已暂停 · 地址归属未通过核验</div>
            </template>
            <template v-else>
              {{ rule.localIP }}
              <div v-if="pendingBinding(rule)" class="secondary">
                待确认 · {{ rule.candidate }}
                <button class="text-link" :disabled="disabled" :aria-label="'确认绑定 ' + rule.name"
                  @click="$emit('review', [rule])">确认绑定</button>
              </div>
              <div v-else class="secondary">手动目标</div>
            </template>
          </td>
          <td class="localPort" data-label="本地端口">{{ rule.localPort }}</td>
          <td class="remotePort" data-label="映射地址">
            <div class="address">
              <code>{{ mapping(rule) }}</code>
              <Tip text="复制映射地址">
                <button class="icon-btn" :aria-label="'复制 ' + rule.name + ' 的映射地址'" @click="copyText(mapping(rule), '映射地址')">
                  <Copy :size="14" />
                </button>
              </Tip>
            </div>
          </td>
          <td class="comment muted" data-label="备注" :class="{ blank: !rule.comment }">{{ rule.comment || '—' }}</td>
          <td class="actions">
            <div>
              <Button variant="outline" size="sm" :disabled="disabled" :aria-label="'编辑 ' + rule.name"
                @click="$emit('edit', rule)">编辑</Button>
              <Button variant="ghost" class="remove" size="sm" :disabled="disabled" :aria-label="'删除 ' + rule.name"
                @click="$emit('delete', rule)">删除</Button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.mappings { container-type:inline-size; overflow:hidden; }
header, h2, .address, .actions div, .empty { display:flex; align-items:center; gap:8px; }
header { flex-wrap:wrap; padding:13px 18px; min-height:56px; }
h2 { margin-right:auto; }
h2 span, .secondary, .paused, .empty { font-size:12px; font-weight:440; color:var(--muted); }
.compact-sort { display:none; }
.empty { padding:38px 16px; border-top:1px solid var(--line); justify-content:center; }
[role=alert] { padding:0 18px 14px; font-size:13px; overflow-wrap:anywhere; }
[role=alert], .remove { color:var(--danger); }
.remove:hover { color:var(--danger); background:#fff1f1; }
table { width:100%; table-layout:fixed; font-size:13px; text-align:left; }
th, td { overflow-wrap:anywhere; padding:11px 8px; }
th:first-child, td:first-child { padding-left:18px; }
th:last-child, td:last-child { padding-right:18px; }
th { font-size:12px; font-weight:500; color:var(--muted); background:var(--soft); padding-block:3px; }
th button { display:inline-flex; align-items:center; gap:4px; white-space:nowrap; min-height:32px; }
th button:hover, th[aria-sort], .text-link { color:var(--accent); }
th:not([aria-sort]) svg { opacity:.64; }
th.name { width:16%; }
th.type { width:74px; }
th.target { width:21%; }
th.localPort { width:92px; }
th.remotePort { width:23%; }
th.actions { width:142px; }
tbody tr + tr { border-top:1px solid var(--line); }
.name { font-weight:560; }
.secondary { margin-top:2px; }
.text-link { margin-left:4px; min-height:24px; font-weight:540; }
.text-link:hover { text-decoration:underline; }
.text-link:disabled { opacity:.5; }
.paused { color:#905519; }
.address, .actions div { gap:5px; }
.address code { user-select:all; font-size:12px; }
.icon-btn { flex-shrink:0; }
@container (width < 830px) {
  .compact-sort { display:inline-flex; }
  header { padding:12px 14px; }
  table, tbody { display:block; }
  thead, .blank { display:none; }
  tbody tr {
    display:grid; grid-template-columns:minmax(0,1fr) auto; align-items:center; gap:7px 10px;
    padding:14px; border-top:1px solid var(--line);
  }
  td, td:first-child, td:last-child { min-width:0; padding:0; }
  .type { grid-area:1 / 2; text-align:right; color:var(--muted); font-size:12px; }
  .target { grid-area:2 / 1; }
  .localPort { grid-area:2 / 2; text-align:right; }
  td[data-label] { font-size:12px; }
  td[data-label]::before { content:attr(data-label); color:var(--muted); margin-right:6px; }
  .remotePort { display:flex; align-items:center; grid-column:1 / -1; }
  .remotePort::before { flex-shrink:0; }
  .actions { grid-column:2; justify-self:end; }
}
@container (width < 380px) {
  .comment, .actions { grid-column:1 / -1; }
  .compact-sort { padding-inline:8px; }
}
</style>
