<script setup>
import { onUnmounted, ref } from 'vue'
import Button from './Button.vue'
import HintButton from './HintButton.vue'

const props = defineProps({
  text: { type: String, required: true },
  label: { type: String, required: true },
  compact: Boolean,
  disabled: Boolean,
})
const copied = ref(false)
const manual = ref(null)
const field = ref(null)
let timer
onUnmounted(() => clearTimeout(timer))

// Keep HTTP copying inside the click gesture, including inside modal dialogs.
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

async function copy() {
  const text = props.text
  if (!text || props.disabled) return
  const parent = manual.value.closest('dialog[open]') || document.body
  let success = false
  if (window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      success = true
    } catch {
      // Fall through when the browser denies clipboard permissions.
    }
  }
  if (!manual.value || props.text !== text) return
  clearTimeout(timer)
  copied.value = success || copySelection(text, parent)
  if (copied.value) {
    timer = setTimeout(() => { copied.value = false }, 2000)
  } else {
    manual.value.showModal()
    field.value.focus()
    field.value.select()
  }
}
</script>

<template>
  <HintButton v-if="compact" :label="copied ? '已复制' : label" :icon="copied ? 'check' : 'copy'" @activate="copy" />
  <Button v-else size="sm" :disabled="disabled || !text" @click="copy">
    <span aria-live="polite">{{ copied ? '✓ 已复制' : label }}</span>
  </Button>
  <dialog ref="manual" aria-label="手动复制" class="w-[min(30rem,92vw)] rounded-lg border p-5 shadow-lg backdrop:bg-black/30">
    <p class="mb-3 text-sm">浏览器限制了自动复制，请手动复制选中内容。</p>
    <textarea ref="field" readonly :aria-label="label" :value="text" class="h-32 w-full rounded-md border p-2 text-sm"></textarea>
    <div class="mt-3 text-right"><Button size="sm" variant="outline" @click="manual.close()">关闭</Button></div>
  </dialog>
</template>
