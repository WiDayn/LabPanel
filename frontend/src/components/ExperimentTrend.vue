<script setup>
import { computed } from 'vue'
import ProgressLine from './ProgressLine.vue'

const props = defineProps({
  job: { type: Object, required: true },
  compact: Boolean,
})
const count = computed(() => {
  const { value, stageTotal, unit } = props.job
  if (!Number.isFinite(value)) return '—'
  const total = stageTotal > 0 ? ' / ' + stageTotal.toLocaleString('zh-CN') : ''
  return value.toLocaleString('zh-CN') + total + (unit ? ' ' + unit : '')
})
const progress = computed(() => props.job.stageProgress == null ? null : props.job.stageProgress * 100)
const percent = computed(() => {
  const value = progress.value
  if (!(props.job.stageTotal > 0) || !Number.isFinite(value)) return ''
  if (value > 0 && value < 0.1) return '<0.1%'
  if (value < 100 && value > 99.9) return '>99.9%'
  return Number(value.toFixed(1)) + '%'
})
</script>

<template>
  <span v-if="compact" class="compact">
    <template v-if="percent">
      <ProgressLine :key="job.step" :value="progress" :label="job.name + ' · ' + job.stage + ' 阶段进度'" />
      <span>{{ percent }}</span>
    </template>
    <template v-else>
      <span class="truncate">{{ count }}</span>
    </template>
  </span>
  <section v-else class="stage-progress" aria-label="当前阶段进度">
    <header>
      <span v-if="job.step" class="step">Step {{ job.step }}<template v-if="job.total"> / {{ job.total }}</template></span>
      <slot name="elapsed" />
    </header>
    <h3 v-if="job.stage">{{ job.stage }}</h3>
    <div v-if="percent" class="reading">
      <strong>{{ percent.slice(0, -1) }}<small>%</small></strong>
      <span>{{ count }}</span>
    </div>
    <div v-else class="uncounted">
      <strong>{{ count }}</strong>
    </div>
    <div v-if="percent" :key="job.step" class="track" role="progressbar"
      :aria-label="job.stage + ' 阶段进度'" :aria-valuenow="progress"
      :aria-valuetext="count + '，' + percent" aria-valuemin="0" aria-valuemax="100">
      <span :style="{ width: progress + '%' }"></span>
    </div>
    <slot name="timing" />
  </section>
</template>

<style scoped>
.compact { display:flex; min-width:0; justify-content:space-between; align-items:center; gap:10px; }
.compact .progress-line { flex:1; min-width:0; }
.compact > span:last-child { min-width:0; font-size:12px; font-weight:520; }
.stage-progress {
  min-width:0; display:flex; flex-direction:column;
  padding:clamp(14px,2.4cqw,20px); border-radius:8px;
  background:color-mix(in srgb,var(--stage-color) 5%,white);
  overflow-wrap:anywhere; container-type:inline-size;
}
header,.reading { display:flex; align-items:center; justify-content:space-between; gap:8px; }
header { color:#5b6270; font-size:12px; font-weight:500; }
.step { color:var(--status-ink); font-weight:550; }
h3 { font-size:clamp(16px,5cqw,20px); font-weight:580; line-height:1.35; letter-spacing:-.02em; margin-top:7px; }
.reading,.uncounted { margin-top:auto; padding-top:clamp(12px,2vh,20px); }
.reading { flex-wrap:wrap; align-items:baseline; }
strong { font-size:clamp(32px,11cqw,44px); font-weight:540; letter-spacing:-.05em; line-height:1.1; }
strong small { font-size:.62em; margin-left:3px; }
.reading span { color:#505968; font-size:13px; }
.uncounted strong { font-size:clamp(24px,9cqw,36px); letter-spacing:-.035em; }
.track { margin:12px 0 auto; height:7px; border-radius:20px; background:#374b6817; }
.track span { display:block; height:100%; border-radius:inherit; background:var(--stage-color); transition:width .3s var(--ease); }
</style>
