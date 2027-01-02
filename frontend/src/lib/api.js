import { ref } from 'vue'

const sessionKey = 'labpanel:v2:session'
function restore() {
  try { return sessionStorage.getItem(sessionKey) || '' }
  catch { return '' }
}
export const session = ref(restore())

export function setSession(token) {
  session.value = token
  try {
    if (token) sessionStorage.setItem(sessionKey, token)
    else sessionStorage.removeItem(sessionKey)
  } catch { /* Private browsing can restrict storage. */ }
}

export async function api(path, {method='GET', body, signal, timeoutMs, ifNoneMatch} = {}) {
  const token = session.value
  const headers = {}
  if (token && path !== '/login') headers.Authorization = 'Bearer ' + token
  if (ifNoneMatch) headers['If-None-Match'] = ifNoneMatch
  const json = body !== undefined && !(body instanceof FormData)
  if (json) headers['Content-Type'] = 'application/json'
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal?.aborted) abort()
  signal?.addEventListener('abort', abort, { once:true })
  const timeout = setTimeout(abort, timeoutMs ?? (method === 'GET' ? 18000 : 65000))
  try {
    const response = await fetch('/api' + path, {
      method, headers, signal:controller.signal, cache:'no-store', redirect:'error',
      body:json ? JSON.stringify(body) : body,
    })
    if (response.status === 401 && token && session.value === token) setSession('')
    if (response.status === 304 && ifNoneMatch) return null
    if (response.status === 204) return null
    const type = response.headers.get('content-type') || ''
    const data = type.includes('application/json') ? await response.json() : await response.text()
    if (!response.ok) {
      const fallback = response.status === 401 ? '登录已失效，请重新登录' : '服务请求失败（' + response.status + '）'
      throw new Error(data?.error || data?.message || fallback)
    }
    if (type.includes('text/html')) throw new Error('服务返回了非预期的页面')
    return data
  } catch (error) {
    if (controller.signal.aborted && !signal?.aborted) throw new Error('服务响应超时，请稍后重试')
    if (error instanceof TypeError) throw new Error('无法连接面板服务')
    throw error
  } finally {
    clearTimeout(timeout)
    signal?.removeEventListener('abort', abort)
  }
}
