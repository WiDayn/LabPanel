<script setup>
import { nextTick, onUnmounted, ref, useId } from 'vue'

const props = defineProps({
  label: { type: String, required: true },
  text: String,
  icon: { type: String, default: 'info' },
})
const emit = defineEmits(['activate'])
const id = useId()
const trigger = ref(null)
const tip = ref(null)
const open = ref(false)
let pinned = false

function hide() {
  pinned = false
  open.value = false
  window.removeEventListener('scroll', hide, true)
  window.removeEventListener('resize', hide)
  document.removeEventListener('pointerdown', outside, true)
}
function outside(event) {
  if (!trigger.value?.contains(event.target)) hide()
}
async function show() {
  if (open.value) return
  open.value = true
  await nextTick()
  if (!tip.value || !trigger.value) return
  const button = trigger.value.getBoundingClientRect()
  const box = tip.value.getBoundingClientRect()
  const x = button.left + (button.width - box.width) / 2
  tip.value.style.left = Math.max(8, Math.min(x, window.innerWidth - box.width - 8)) + 'px'
  tip.value.style.top = (button.top >= box.height + 8 ? button.top - box.height - 6 : button.bottom + 6) + 'px'
  window.addEventListener('scroll', hide, true)
  window.addEventListener('resize', hide)
  document.addEventListener('pointerdown', outside, true)
}
function activate() {
  if (props.icon === 'info') {
    if (pinned) return hide()
    pinned = true
    show()
  } else {
    emit('activate')
  }
}
onUnmounted(hide)
</script>

<template>
  <button ref="trigger" type="button" :aria-label="label" :aria-describedby="open ? id : undefined"
    class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded text-gray-500 hover:bg-gray-100 hover:text-blue-700 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500"
    @pointerenter="$event.pointerType === 'mouse' && show()" @pointerleave="!pinned && hide()"
    @focus="show" @blur="hide" @keydown.esc.stop="hide" @click.stop="activate">
    <svg class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <template v-if="icon === 'copy'">
        <rect x="8" y="8" width="13" height="13" rx="2" />
        <path d="M15 5V4a1 1 0 0 0-1-1H5a2 2 0 0 0-2 2v9a1 1 0 0 0 1 1h1" />
      </template>
      <path v-else-if="icon === 'check'" d="m4 12 5 5L20 6" />
      <path v-else-if="icon === 'edit'" d="m4 16 12-12a2.8 2.8 0 0 1 4 4L8 20l-5 1 1-5Zm10-10 4 4" />
      <template v-else>
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v5m0-9v.4" />
      </template>
    </svg>
  </button>
  <Teleport to="body">
    <span v-if="open" ref="tip" :id="id" role="tooltip"
      class="pointer-events-none fixed z-50 w-max max-w-[min(18rem,90vw)] rounded-md bg-gray-900 px-3 py-2 text-xs leading-5 text-white shadow-sm">
      {{ text || label }}
    </span>
  </Teleport>
</template>
