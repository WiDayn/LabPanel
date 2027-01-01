import { ref } from 'vue'
import { toast } from './lab'

export const manualCopy = ref('')

// Keep the fallback inside the current focus scope when copying from a dialog.
function copySelection(text, parent) {
  const previous = document.activeElement
  const area = document.createElement('textarea')
  area.readOnly = true
  area.value = text
  area.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none'
  parent.append(area)
  let written = false
  function write(event) {
    if (!event.clipboardData) return
    event.clipboardData.setData('text/plain', text)
    event.preventDefault()
    written = true
  }
  try {
    area.focus({ preventScroll: true })
    area.select()
    area.setSelectionRange(0, text.length)
    document.addEventListener('copy', write, { once: true })
    return document.execCommand('copy') && written
  } catch {
    return false
  } finally {
    document.removeEventListener('copy', write)
    area.remove()
    previous?.focus({ preventScroll: true })
  }
}

export async function copyText(text, label) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const parent = document.activeElement?.closest('[role="dialog"]') || document.body
    if (!copySelection(text, parent)) {
      manualCopy.value = text
      return
    }
  }
  toast(label + ' 已复制')
}
