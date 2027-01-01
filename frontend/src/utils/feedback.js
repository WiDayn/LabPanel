import { watch } from 'vue'

export function dismissSuccess(message, type) {
  watch(message, (value, _, onCleanup) => {
    if (!value || (type && type.value !== 'success')) return
    const timer = setTimeout(() => { message.value = '' }, 3000)
    onCleanup(() => clearTimeout(timer))
  })
}
