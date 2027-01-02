import { onBeforeUnmount, reactive } from 'vue'
import { api } from '@/lib/api'

// Keep the previous successful sample during polling. Only the latest request
// can replace it, including when the selection changes back to an earlier key.
export function useResource(path) {
  const resource = reactive({ data: null, busy: false, error: '', load })
  let controller

  async function load(url = path, timeoutMs) {
    controller?.abort()
    controller = new AbortController()
    const { signal } = controller
    resource.busy = true
    resource.error = ''
    try {
      const data = await api(url, { signal, timeoutMs })
      if (!signal.aborted) resource.data = data
    } catch (error) {
      if (!signal.aborted) resource.error = error.message || '读取失败'
    } finally {
      if (!signal.aborted) resource.busy = false
    }
  }

  onBeforeUnmount(() => controller?.abort())
  return resource
}
