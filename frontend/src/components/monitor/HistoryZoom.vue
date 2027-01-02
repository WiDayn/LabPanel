<script setup>
import { SliderRoot, SliderThumb, SliderTrack, SliderRange } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { sampleTime } from './useHistoryWindow'

defineProps({ times: { type: Array, required: true } })
const bounds = defineModel({ type: Array, required: true })
</script>

<template>
  <div v-if="times.length > 2" class="zoom">
    <SliderRoot v-model="bounds" class="slider" :max="times.length - 1" :min-steps-between-thumbs="1"
      aria-label="缩放历史采样">
      <SliderTrack class="rail"><SliderRange class="selection" /></SliderTrack>
      <SliderThumb v-for="(label, index) in ['起点', '终点']" :key="label" class="handle"
        :aria-label="'缩放' + label" :aria-valuetext="sampleTime(times[bounds[index]])" />
    </SliderRoot>
    <Button v-if="bounds[0] || bounds[1] !== times.length - 1" type="button" variant="ghost" size="sm"
      @click="bounds = [0, times.length - 1]">重置缩放</Button>
  </div>
</template>

<style scoped>
.zoom, .slider { display:flex; align-items:center; height:26px; }
.zoom { gap:10px; }
.slider { position:relative; flex:1; min-width:0; touch-action:none; user-select:none; cursor:pointer; }
.rail { position:relative; width:100%; height:5px; border-radius:6px; background:var(--line); }
.selection { position:absolute; height:100%; background:#9ecfd8; }
.handle { display:block; width:12px; height:17px; border-radius:5px; background:white; border:1px solid var(--accent); cursor:ew-resize; }
.handle::after { content:''; position:absolute; inset:-4px; }
.zoom button { height:26px; padding-inline:6px; color:var(--accent); }
</style>
