import { computed, ref, shallowRef, watch } from 'vue'
import { api, session, setSession } from './api'
import { experiment, gpuDevices, lxcInventory, processRows } from './readings'

export const now = ref(Date.now())
export const message = ref('')
export const warning = ref(false)
let dismiss
export function toast(text, warn = false) {
  clearTimeout(dismiss)
  warning.value = warn
  message.value = text
  dismiss = setTimeout(() => { message.value = '' }, warn ? 4200 : 2200)
}

const pages = ['experiments', 'overview', 'gpu', 'containers', 'settings']
export const page = ref('overview')
export const target = ref('')
export const linkedRun = ref('')
export const navigation = ref(0)
function readHash() {
  const [path, query] = location.hash.slice(1).split('?')
  const [next, id] = path.split('/')
  linkedRun.value = new URLSearchParams(query).get('run') || ''
  page.value = pages.includes(next) ? next : 'overview'
  target.value = id || ''
  navigation.value++
}
readHash()
window.addEventListener('hashchange', readHash)
export function go(next, id = '') {
  const link = '#' + next + (String(id) ? '/' + id : '')
  if (location.hash !== link) history.pushState(null, '', link)
  readHash()
}

export const signedOut = computed(() => !session.value)
export const appTitle = ref('LabPanel')
export const username = ref('')
export const versionInfo = shallowRef({})
export const reportStatus = shallowRef({})
export const reporting = computed(() => reportStatus.value.enabled === true)
export const reportUrl = computed(() => reportStatus.value.host ? 'http://' + reportStatus.value.host : '')
export const gpuRange = ref('1h')
export const hostRange = ref('1h')
export const gpuStatus = shallowRef({})
export const hostStatus = shallowRef({})
const lxc = shallowRef({})
const lxcMetrics = shallowRef({})
const experiments = shallowRef([])
export const jobs = computed(() => experiments.value.map(experiment))
export const running = computed(() => jobs.value.filter(job=>job.status==='running' || job.status==='stale'))
export const gpus = computed(() => gpuDevices(gpuStatus.value))
export const gpuProcesses = computed(() => processRows(gpus.value,running.value))
export const containers = computed(() => lxcInventory(lxc.value,lxcMetrics.value))
export const loading = ref(Boolean(session.value))
const errors = ref({})
export const refreshError = computed(() => Object.values(errors.value).join('、'))
const requests = new Map()
let pollTimer
let epoch = 0

// Replace an in-flight sample only when the range changes or a write is committed.
// Slow collectors should be allowed to finish before their next automatic poll.
async function read(key, path, store, force = false) {
  const prior = requests.get(key)
  if (prior && !force && prior.path === path) return prior.promise
  prior?.controller.abort()
  const controller = new AbortController()
  const request = { path, controller }
  requests.set(key,request)
  request.promise = api(path,{signal:controller.signal}).then(data => {
    if (controller.signal.aborted) return
    store(data)
    delete errors.value[key]
  }).catch(() => {
    if (!controller.signal.aborted) errors.value[key] = key
  }).finally(() => {
    if (requests.get(key) === request) requests.delete(key)
  })
  return request.promise
}

function sample(force=false) {
  const period = page.value==='gpu' ? gpuRange.value : '1h'
  const range = page.value==='overview' ? hostRange.value : '1h'
  const actions = [
    read('显卡', '/gpu/monitor?range='+period, data=>{gpuStatus.value=data}, force),
    read('实验', '/experiments', data=>{experiments.value=data || []},force),
  ]
  if (force || page.value==='overview' || errors.value['主机']) {
    actions.push(read('主机','/host/metrics?range='+range,data=>{hostStatus.value=data},force))
  }
  if (force || page.value==='containers' || errors.value['容器指标']) {
    actions.push(read('容器指标','/lxc/metrics',data=>{lxcMetrics.value=data},force))
  }
  if (force || page.value==='settings' || page.value==='experiments' || errors.value['上报']) {
    actions.push(read('上报','/experiments/reporting', data=>{reportStatus.value=data},force))
  }
  if (force || page.value==='settings' || errors.value['系统设置'] || errors.value['版本']) {
    actions.push(read('系统设置','/system-settings',data=>{
      username.value = data.username
      appTitle.value = data.title || 'LabPanel'
    },force))
    actions.push(read('版本','/version',data=>{versionInfo.value=data},force))
  }
  return Promise.all(actions)
}

let nextInventory = 0
function inventory(force) {
  if (!force && Date.now()<nextInventory) return
  nextInventory = Date.now()+30000
  return read('容器','/lxc/list',data=>{lxc.value=data},force)
}

export async function refresh(force=true) {
  if (!session.value) return
  const generation = ++epoch
  clearTimeout(pollTimer)
  const list = inventory(force)
  await sample(force)
  if (page.value==='containers') await list
  if (generation!==epoch) return
  loading.value = false
  pollTimer = setTimeout(()=>{ if (!document.hidden) refresh(false) },5000)
  if (force && page.value!=='containers') await list
}

function clearData() {
  epoch++
  clearTimeout(pollTimer)
  clearTimeout(dismiss)
  for (const request of requests.values()) request.controller.abort()
  requests.clear()
  errors.value = {}
  username.value = message.value = ''
  gpuStatus.value = {}
  hostStatus.value = {}
  reportStatus.value = {}
  lxc.value = {}
  lxcMetrics.value = {}
  experiments.value = []
  loading.value = false
}
watch(session, token=>{
  clearData()
  if (token) {
    loading.value = true
    refresh()
  }
},{flush:'sync',immediate:true})

watch([page,gpuRange,hostRange],()=>{
  if (!session.value) return
  if (page.value==='containers') nextInventory = 0
  refresh(false)
})
document.addEventListener('visibilitychange',()=>{
  if (!document.hidden) refresh(false)
})
if (!session.value) {
  api('/version').then(data=>{ if (!session.value) versionInfo.value=data }).catch(()=>{})
  api('/public-config').then(data=>{
    if (!session.value && data.title) appTitle.value=data.title
  }).catch(()=>{})
}

export function logout() {
  setSession('')
  go('overview')
}
export async function login(name,password) {
  const data = await api('/login',{method:'POST',body:{ username:name,password }})
  if (!data.token) return '未收到登录凭据'
  setSession(data.token)
}
export async function updateNote(id,note) {
  await api('/experiments/'+encodeURIComponent(id)+'/note',{method:'PUT',body:{note}})
  if (session.value) await read('实验','/experiments',data=>{experiments.value=data || []},true)
}

export const statusLabel = {running:'运行中',stale:'上报中断',done:'已完成',failed:'失败',cancelled:'已取消',exited:'已退出'}
const pad = n => String(n).padStart(2,'0')
export function clock(ms,seconds=false) {
  if (!Number.isFinite(ms)) return '—'
  const date = new Date(ms)
  return pad(date.getHours()) + ':' + pad(date.getMinutes()) + (seconds ? ':' + pad(date.getSeconds()) : '')
}
export function duration(ms) {
  if (!Number.isFinite(ms)) return '—'
  const seconds = Math.max(0,Math.floor(ms/1000))
  return [Math.floor(seconds/3600), Math.floor(seconds/60)%60,seconds%60].map(pad).join(':')
}
