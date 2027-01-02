<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { Activity, ArrowRight, ArrowUpRight, Info, Network } from '@/icons'
import { Button } from '@/components/ui/button'
import Tip from '@/components/Tip.vue'
import { go, gpus, gpuStatus } from '@/lib/lab'
import { withDeviceData } from '@/lib/telemetry'

const modes = [
  { id: 'path', label: '链路' },
  { id: 'read', label: 'P2P 读' },
  { id: 'write', label: 'P2P 写' },
]
const meanings = {
  PIX: '单个 PCIe 交换机', PXB: '多个 PCIe 交换机', PHB: '经 PCIe 主桥',
  NODE: '同一 NUMA 节点内跨主桥', SYS: '跨 NUMA 节点', SOC: '片上互连',
  CNS: '芯片组不支持', GNS: '显卡不支持', TNS: '拓扑不支持', NS: '不支持',
  OK: '支持', U: '驱动未确定', '—': '未取得',
}
const peerStatuses = { supported: '支持', unsupported: '不支持', unknown: '未取得' }
const describe = code => /^NV[0-9]+$/.test(code) ? code.slice(2) + ' 条 NVLink' : meanings[code] || ''
const mode = ref('path')
const selectedKey = ref('')
const grid = ref(null)

const devices = computed(previous => {
  const cards = gpus.value
  if (previous?.length === cards.length && cards.every((gpu, i) =>
    gpu.index === previous[i].index && gpu.name === previous[i].name && gpu.uuid === previous[i].uuid
  )) return previous
  return cards.map(({ index, name, uuid }) => ({ index, name, uuid }))
})
const pairKey = (source, target) => (source.uuid || source.index) + ':' + (target.uuid || target.index)
const edges = computed(() => new Map((gpuStatus.value.topology?.pairs || []).map(edge => [
  edge.sourceUuid + ':' + edge.targetUuid, edge,
])))

function peerStatus(status, code) {
  const label = peerStatuses[status] || peerStatuses.unknown
  return { label, code: code || label, reason: code && describe(code) !== label ? describe(code) : '' }
}
function connection(source, target) {
  if (source === target) return null
  const key = pairKey(source, target)
  const edge = edges.value.get(key)
  const read = peerStatus(edge?.p2pRead, edge?.p2pReadCode)
  const write = peerStatus(edge?.p2pWrite, edge?.p2pWriteCode)
  return {
    key, source, target, path: edge?.path || '—', read: read.code, write: write.code,
    details: { read, write },
  }
}

const matrix = computed(() => devices.value.map(source => ({
  source, cells: devices.value.map(target => connection(source, target)),
})))
const pairs = computed(() => matrix.value.flatMap(row => row.cells.filter(Boolean)))
const firstPair = computed(() => pairs.value.find(pair => edges.value.has(pair.key)))
const selected = computed(() => firstPair.value &&
  (pairs.value.find(pair => pair.key === selectedKey.value) ?? firstPair.value))
const legend = computed(() => [...new Set(pairs.value.map(pair => pair[mode.value]))].filter(describe))

const actions = { path: '到', read: '读取', write: '写入' }
function cellLabel(pair) {
  const code = pair[mode.value]
  const direction = 'GPU ' + pair.source.index + ' ' + actions[mode.value] + ' GPU ' + pair.target.index
  const labels = new Set([direction, pair.details[mode.value]?.label, code, describe(code)])
  return [...labels].filter(Boolean).join('，')
}
function tone(code) {
  if (/^NV[0-9]+$/.test(code) || code === 'OK' || code === '支持') return 'supported'
  if (code === 'PIX' || code === 'PXB') return code
  return code === '—' || code === '未取得' ? 'unknown' : 'neutral'
}

async function revealSelection(focus = false) {
  await nextTick()
  const cell = grid.value?.querySelector('[tabindex="0"]')
  if (focus) cell?.focus({ preventScroll: true })
  cell?.scrollIntoView({ block: 'nearest', inline: 'nearest', container: 'nearest' })
}

watch(devices, () => {
  const hadFocus = grid.value?.contains(document.activeElement)
  selectedKey.value = selected.value?.key ?? ''
  if (grid.value && selected.value) revealSelection(hadFocus)
})

function reverse() {
  const { source, target } = selected.value
  selectedKey.value = pairKey(target, source)
  revealSelection()
}

const directions = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] }
function move(event, row, column) {
  if (event.altKey || event.metaKey || event.ctrlKey) return
  const step = directions[event.key]
  const last = matrix.value.length - 1
  if (event.key === 'Home') column = row === 0 ? 1 : 0
  else if (event.key === 'End') column = row === last ? last - 1 : last
  else if (step && last === 1) [row, column] = [column, row]
  else if (step) {
    do {
      row += step[0]
      column += step[1]
    } while (row === column)
  } else return
  event.preventDefault()
  const next = matrix.value[row]?.cells[column]
  if (!next) return
  selectedKey.value = next.key
  revealSelection(true)
}

const rates = [{ id: 'rx', label: '接收 RX' }, { id: 'tx', label: '发送 TX' }]
const positive = value => Number.isInteger(value) && value > 0
const rateAvailable = value => Number.isFinite(value) && value >= 0
function spec(generation, width) {
  return [positive(generation) ? 'Gen ' + generation : '', positive(width) ? '×' + width : ''].filter(Boolean).join(' ')
}
function links(gpu) {
  const { pcie, nvlink } = gpu
  const rows = []
  if (pcie) {
    const current = spec(pcie.linkGeneration, pcie.linkWidth)
    const max = spec(pcie.maxLinkGeneration, pcie.maxLinkWidth)
    if (current || max || rateAvailable(pcie.rxBytesPerSecond) || rateAvailable(pcie.txBytesPerSecond)) {
      rows.push({ gpu, protocol: 'PCIe', current, max, rx: pcie.rxBytesPerSecond, tx: pcie.txBytesPerSecond })
    }
  }
  if (nvlink && (nvlink.detected || positive(nvlink.activeLinks) ||
    rateAvailable(nvlink.rxBytesPerSecond) || rateAvailable(nvlink.txBytesPerSecond))) {
    const current = Number.isInteger(nvlink.activeLinks) && nvlink.activeLinks >= 0
      ? nvlink.activeLinks + ' 条活跃链路' : ''
    rows.push({ gpu, protocol: 'NVLink', current, rx: nvlink.rxBytesPerSecond, tx: nvlink.txBytesPerSecond })
  }
  return rows.length ? rows : [{ gpu }]
}
const traffic = computed(() => withDeviceData(gpus.value, gpuStatus.value).flatMap(links))
const hasTraffic = computed(() => traffic.value.some(row => row.protocol))
const peak = computed(() => Math.max(0, ...traffic.value.flatMap(row => [row.rx, row.tx]).filter(rateAvailable)))
function formatRate(value) {
  if (!rateAvailable(value)) return '—'
  for (const [unit, divisor] of [['GiB', 1024 ** 3], ['MiB', 1024 ** 2], ['KiB', 1024]]) {
    if (value >= divisor) return `${(value / divisor).toFixed(1)} ${unit}/s`
  }
  return `${Math.round(value)} B/s`
}
</script>

<template>
  <div class="interconnect">
    <section class="panel topology" aria-label="GPU 拓扑">
      <header>
        <div class="heading">
          <h2><Network :size="16" aria-hidden="true" />GPU 拓扑</h2>
          <Tip v-if="selected" text="行是源显卡，列是目标显卡。用方向键选择连接，Home 和 End 跳到行首和行尾。">
            <Button type="button" size="icon-xs" variant="ghost" class="help" aria-label="拓扑矩阵操作说明"><Info /></Button>
          </Tip>
        </div>
        <div v-if="selected" class="modes" role="group" aria-label="拓扑视图">
          <Button
            v-for="option in modes" :key="option.id" type="button" variant="ghost" size="sm"
            :aria-pressed="mode === option.id" @click="mode = option.id"
          >{{ option.label }}</Button>
        </div>
      </header>
      <p v-if="!selected" class="empty">{{ gpus.length < 2 ? '显卡数量不足，暂无卡间链路' : '未取得 GPU 拓扑和 P2P 数据' }}</p>
      <div v-else class="topology-body">
        <div class="matrix" :style="{ '--columns': devices.length + 1 }">
          <div ref="grid" class="matrix-scroll">
            <table role="grid" aria-label="GPU 拓扑矩阵，行是源显卡，列是目标显卡">
              <thead>
                <tr>
                  <th scope="col"><span class="full">源 / 目标</span><span class="compact">GPU</span></th>
                  <th v-for="gpu in devices" :key="gpu.index" scope="col" :class="{ axis: gpu.index === selected.target.index }">
                    <span class="full">GPU </span>{{ gpu.index }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(row, i) in matrix" :key="row.source.index"
                  v-memo="[row, mode, row.source === selected.source ? selected.target.index : null]">
                  <th scope="row" :class="{ axis: row.source.index === selected.source.index }">
                    <span class="full">GPU </span>{{ row.source.index }}
                  </th>
                  <td v-for="(pair, j) in row.cells" :key="devices[j].index">
                    <button
                      v-if="pair" type="button" :class="tone(pair[mode])"
                      :aria-label="cellLabel(pair)" :aria-pressed="pair === selected"
                      :tabindex="pair === selected ? 0 : -1"
                      @click="selectedKey = pair.key" @keydown="move($event, i, j)"
                    >{{ pair[mode] }}</button>
                    <span v-else class="diagonal" aria-label="同一张显卡">—</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="legend">
            <span v-for="code in legend" :key="code"><b :class="tone(code)">{{ code }}</b>{{ describe(code) }}</span>
          </div>
        </div>

        <aside aria-label="连接详情" aria-live="polite">
          <div class="endpoints">
            <template v-for="(gpu, i) in [selected.source, selected.target]" :key="i">
              <Tip v-if="i === 1" text="交换源和目标">
                <Button type="button" size="icon-sm" variant="ghost" class="reverse"
                  aria-label="交换源和目标" @click="reverse">
                  <ArrowRight aria-hidden="true" />
                </Button>
              </Tip>
              <Button type="button" size="sm" variant="ghost" class="endpoint"
                :aria-label="`查看${i ? '目标' : '源'}显卡 GPU ${gpu.index} ${gpu.name}`" @click="go('gpu', String(gpu.index))">
                <span>GPU {{ gpu.index }}<ArrowUpRight aria-hidden="true" /></span>
                <small>{{ gpu.name || '—' }}</small>
              </Button>
            </template>
          </div>
          <dl>
            <div class="fact" :class="{ current: mode === 'path' }">
              <dt>链路</dt><dd>{{ selected.path }}</dd>
              <dd v-if="describe(selected.path)" class="description">{{ describe(selected.path) }}</dd>
            </div>
            <div v-for="option in modes.slice(1)" :key="option.id" class="fact" :class="{ current: mode === option.id }">
              <dt>{{ option.label }}</dt>
              <dd>{{ selected.details[option.id].label }}
                <span v-if="selected[option.id] !== selected.details[option.id].label"> · {{ selected[option.id] }}</span>
              </dd>
              <dd v-if="selected.details[option.id].reason" class="description">{{ selected.details[option.id].reason }}</dd>
            </div>
          </dl>
        </aside>
      </div>
    </section>

    <section class="panel traffic" aria-label="链路流量">
      <header>
        <div class="heading">
          <h2><Activity :size="16" aria-hidden="true" />链路流量</h2>
          <Tip text="RX 为显卡接收速率，TX 为发送速率。条长以本次采样中所有显卡的最高收发速率为基准。">
            <Button type="button" size="icon-xs" variant="ghost" class="help" aria-label="流量单位与比例说明"><Info /></Button>
          </Tip>
        </div>
      </header>
      <p v-if="!hasTraffic" class="empty">未取得 PCIe 或 NVLink 读数</p>
      <div v-else class="traffic-scroll">
        <table aria-label="各显卡 PCIe 和 NVLink 链路与收发速率">
          <thead>
            <tr>
              <th scope="col">显卡</th>
              <th scope="col">链路 · 当前 / 上限</th>
              <th v-for="rate in rates" :key="rate.id" scope="col">{{ rate.label }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in traffic" :key="row.gpu.index + '-' + row.protocol">
              <th scope="row">
                <Button type="button" variant="ghost" size="sm" class="device" @click="go('gpu', String(row.gpu.index))">
                  GPU {{ row.gpu.index }} <span>{{ row.gpu.name }}</span><ArrowUpRight aria-hidden="true" />
                </Button>
              </th>
              <td class="spec">
                <strong v-if="row.protocol">{{ row.protocol }}</strong>
                {{ row.current || '—' }}
                <span v-if="row.protocol === 'PCIe'" class="limit">/ <span class="mobile">上限</span> {{ row.max || '—' }}</span>
              </td>
              <td v-for="rate in rates" :key="rate.id">
                <div class="rate" :class="rate.id">
                  <span class="mobile">{{ rate.label }}</span>
                  <span>{{ formatRate(row[rate.id]) }}</span>
                  <span v-if="rateAvailable(row[rate.id])" class="track" aria-hidden="true">
                    <span :style="{ transform: `scaleX(${peak ? row[rate.id] / peak : 0})` }"></span>
                  </span>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style scoped>
.interconnect {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 620px), 1fr));
  gap: 16px;
  min-width: 0;
}
.panel {
  --inset: clamp(12px, 3cqi, 22px);
  display: grid;
  grid-template-rows: auto 1fr;
  font-size: 13px;
}
.topology { container: topology / inline-size; }
.traffic { container: traffic / inline-size; }
header, .heading, h2, .modes, .endpoints, .endpoint span, .legend {
  display: flex;
  align-items: center;
}
header {
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 8px;
  padding: 14px var(--inset) 10px;
  min-height: 56px;
}
h2 { gap: 7px; font-size: 15px; font-weight: 600; }
.heading { gap: 3px; }
.help, .reverse, .empty, .limit, .mobile { color: var(--muted); }
.help :deep(svg) { width: 14px; height: 14px; }
.empty { padding: 24px var(--inset) 40px; text-align: center; }
.modes { gap: 6px; }
.modes button {
  position: relative;
  padding: 0 8px;
  color: var(--muted);
  border-radius: 7px;
  font-size: 12px;
}
.modes button[aria-pressed="true"] { color: var(--accent); font-weight: 600; }
.modes button[aria-pressed="true"]::after {
  content: '';
  position: absolute;
  inset: auto 8px 0;
  height: 2px;
  background: currentColor;
  border-radius: 2px;
}
.topology-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(218px, 32cqi, 340px);
  gap: var(--inset);
  padding: 0 var(--inset) var(--inset);
}
.matrix { container: matrix / inline-size; align-self: center; min-width: 0; }
.matrix-scroll, .traffic-scroll {
  min-width: 0;
  overflow: auto;
  scroll-padding-top: 34px;
}
.matrix-scroll {
  --cell: 56px;
  max-height: clamp(320px, 58dvh, 392px);
  scroll-padding-left: var(--cell);
}
table { width: 100%; table-layout: fixed; font-size: 12px; }
th { font-weight: 500; }
.matrix table {
  min-width: calc(var(--columns) * var(--cell));
  max-width: calc(var(--columns) * 112px);
  margin-inline: auto;
  text-align: center;
  border-collapse: separate;
  border-spacing: 0;
}
.matrix th { position: sticky; z-index: 1; height: 32px; background: white; color: var(--muted); white-space: nowrap; }
.matrix thead th { top: 0; }
.matrix th:first-child { left: 0; }
.matrix thead th:first-child { z-index: 2; }
.matrix .axis { color: var(--accent); font-weight: 650; }
.matrix td { padding: 2px; }
.compact, .mobile { display: none; }
.diagonal { color: #a4a9b0; }
.PIX { color: #11687a; background: #d9f1f5; }
.PXB { color: #355e6c; background: #eaf2f5; }
.supported { color: var(--green); background: #e6f6ee; }
.neutral { color: #404c59; background: #ebeff2; }
.unknown { color: var(--muted); background: var(--soft); }
.matrix button {
  width: 100%;
  height: 32px;
  scroll-margin: 3px;
  border-radius: 6px;
  font-weight: 550;
  letter-spacing: -.01em;
}
.matrix button:hover { box-shadow: inset 0 0 0 1px var(--teal); }
.matrix button[aria-pressed="true"] { background: #08778d; color: white; }
.matrix button:focus-visible { outline-offset: 1px; }
.legend {
  margin-top: 12px;
  justify-content: center;
  gap: 6px clamp(10px, 4cqi, 24px);
  flex-wrap: wrap;
  color: var(--muted);
  font-size: 12px;
}
.legend b { margin-right: 5px; background: none; }
aside {
  display: grid;
  align-content: center;
  padding-left: var(--inset);
  border-left: 1px solid var(--line);
}
.endpoints { justify-content: space-between; margin: 0 -6px; }
.endpoint {
  min-width: 0; max-width: calc(50% - 16px); white-space: normal; overflow-wrap:anywhere; text-align:left;
  flex-direction: column;
  align-items: flex-start;
  height: auto;
  padding: 5px 6px;
  border-radius: 8px;
  gap: 2px;
}
.endpoint span { font-size: 15px; font-weight: 600; gap: 4px; }
.endpoint small, .device span { max-width:100%; font-size: 12px; font-weight: 400; color: var(--muted); }
.endpoint :deep(svg), .device :deep(svg) { width: 14px; height: 14px; color: var(--muted); }
.endpoint:hover, .device:hover, .reverse:hover { color: var(--accent); }
dl { border-top: 1px solid var(--line); padding-top: 15px; margin-top: 14px; }
.fact {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: baseline;
  gap: 5px;
}
.fact + .fact { margin-top: 12px; }
dt, .description { color: var(--muted); }
.fact.current dt, .fact.current dd:first-of-type { color: var(--accent); font-weight: 600; }
.description { grid-column: 1 / -1; font-size: 12px; line-height: 1.65; text-wrap: pretty; }
.traffic-scroll { max-height: clamp(378px, 68dvh, 464px); border-radius: 0 0 16px 16px; }
.traffic table { text-align: left; white-space: nowrap; height: 100%; }
.traffic thead th { position: sticky; top: 0; z-index: 1; height: 34px; background: #f8f9fa; color: var(--muted); }
.traffic th, .traffic td { padding-inline: 8px; }
.traffic th:first-child { width: 28%; padding-left: var(--inset); }
.traffic th:nth-child(2) { width: 31%; }
.traffic thead th:nth-last-child(-n+2) { text-align: right; }
.traffic tr > :last-child { padding-right: var(--inset); }
.traffic tbody tr { height: 43px; }
.traffic tbody tr + tr { border-top: 1px solid #eff0f3; }
.spec { white-space: normal; text-wrap: pretty; }
.spec strong { color:var(--muted); margin-right:4px; font-weight:500; }
.device span { overflow:hidden; text-overflow:ellipsis; }
.device { max-width:100%; margin-left: -6px; padding: 0 6px; color: var(--text); border-radius: 7px; }
.limit { margin-left: 3px; }
.rate {
  display: grid;
  justify-items: end;
  align-items: center;
  gap: 4px 12px;
  font-weight: 500;
}
.track { width: 100%; max-width: 124px; height: 3px; background: #edf0f2; border-radius: 8px; }
.track span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--teal);
  transform-origin: left;
  transition: transform .35s var(--ease);
}
.tx .track span { background: #8997a7; }
@container matrix (max-width: 505px) {
  .matrix-scroll { --cell: 44px; }
  .full { display: none; }
  .compact { display: inline; }
}
@container matrix (max-width: 360px) {
  .matrix-scroll { --cell: 41px; max-height: clamp(288px, 58dvh, 384px); }
  .matrix table, .legend { font-size: 11px; }
  .matrix td { padding: 1px; }
  .matrix button { border-radius: 4px; height: 30px; }
  .legend { column-gap: 9px; }
}
@container topology (max-width: 579px) {
  .topology-body { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  aside { border: 0; border-top: 1px solid var(--line); padding: 12px 0 2px; }
  dl { padding-top: 0; margin-top: 12px; border-top: 0; }
  .fact + .fact { margin-top: 8px; }
}
@container topology (max-width: 365px) {
  .modes { gap: 1px; }
  .modes button { padding-inline: 5px; }
  .modes button[aria-pressed="true"]::after { inset-inline: 5px; }
}
@container traffic (min-width: 800px) {
  .traffic table, .device { font-size: 13px; }
  .traffic thead { font-size: 12px; }
  .traffic th:first-child { width: 24%; }
  .traffic th:nth-child(2) { width: 26%; }
  .rate { grid-template-columns: minmax(0,1fr) auto; }
  .track { grid-column: 1; grid-row: 1; height: 4px; }
}
@container traffic (max-width: 549px) {
  .traffic-scroll { scroll-padding-top: 0; max-height: clamp(362px, 72dvh, 640px); }
  .traffic table, .traffic tbody { display: block; }
  .traffic thead { position: absolute; clip-path: inset(50%); width: 1px; height: 1px; overflow: hidden; }
  .traffic tbody tr {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px 16px;
    height: auto;
    padding: 10px var(--inset) 14px;
    border-top: 1px solid var(--line);
  }
  .traffic tbody tr > :is(th, td) { padding: 0; width: auto; }
  .traffic tbody th, .spec { grid-column: 1 / -1; }
  .mobile { display: inline; font-weight: 400; }
  .rate { grid-template-columns: auto 1fr; gap: 5px; margin-top: 4px; }
  .track { grid-column: 1 / -1; max-width: none; }
}
@container traffic (max-width: 365px) {
  .rate { grid-template-columns: 1fr; justify-items: start; gap: 3px; }
}
</style>
