<script setup>
defineProps({ group: { type: Object, required: true } })

const colors = {
  blue: '#3365a1', emerald: '#157653', amber: '#956321', violet: '#7852ac',
  rose: '#ac415d', cyan: '#08768c', lime: '#557b21', orange: '#a54b18',
  indigo: '#5458af', slate: '#555f70',
}
</script>

<template>
  <span class="group-tag" :style="{ '--tone': colors[group.color] || colors.slate }">
    <span class="truncate">{{ group.name }}</span><slot />
  </span>
</template>

<style scoped>
.group-tag {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  gap: 4px;
  padding: 2px 7px;
  border-radius: 6px;
  font-size: 12px;
  line-height: 1.4;
  background: color-mix(in srgb, var(--tone) 9%, white);
  color: var(--tone);
}
button[aria-pressed] > .group-tag { padding: 4px 9px; }
button[aria-pressed=true] > .group-tag { box-shadow: inset 0 0 0 1px currentColor; }
button:hover > .group-tag { background: color-mix(in srgb, var(--tone) 15%, white); }
</style>
