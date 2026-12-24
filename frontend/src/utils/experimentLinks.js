import { onMounted, onUnmounted, ref } from 'vue'
import api from './api'

export function useExperimentLinks() {
  const links = ref({})
  let timer
  let stopped = false
  async function refresh() {
    try {
      const { data } = await api.get('/experiments/active')
      links.value = data
    } catch {
      links.value = {}
    } finally {
      if (!stopped) timer = setTimeout(refresh, 5000)
    }
  }
  onMounted(refresh)
  onUnmounted(() => {
    stopped = true
    clearTimeout(timer)
  })
  return links
}
