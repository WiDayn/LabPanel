<script setup>
defineProps({ value: {type:Number, required:true}, label:String })
</script>

<template>
  <span class="progress-line" role="progressbar" :aria-label="label" :aria-valuenow="value" aria-valuemin="0" aria-valuemax="100">
    <span :style="{transform:'scaleX('+ Math.min(1,Math.max(0,value / 100)) +')'}"></span>
  </span>
</template>

<style scoped>
.progress-line { display:block; height:5px; overflow:hidden; border-radius:12px; background:var(--track,#e3e6eb); }
.progress-line span { display:block; height:100%; border-radius:inherit; background:var(--fill,#329eb4); transform-origin:left; transition:transform .34s var(--ease); }
</style>
