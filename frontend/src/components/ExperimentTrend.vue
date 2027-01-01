<script setup>
import { computed } from 'vue'
import { Hash } from 'lucide-vue-next'
import ProgressLine from './ProgressLine.vue'

const props = defineProps({
  job: { type: Object, required: true },
  compact: Boolean,
})
const count = computed(() => {
  const { value, stageTotal, unit } = props.job
  if (!Number.isFinite(value)) return '未上报计数'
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
      <span>总量未知</span>
    </template>
  </span>
  <section v-else class="stage-progress" aria-label="当前阶段进度">
    <header>
      <span>当前阶段</span>
      <span v-if="job.step" class="step">Step {{ job.step }}<template v-if="job.total"> / {{ job.total }}</template></span>
    </header>
    <h3>{{ job.stage || '未上报阶段' }}</h3>
    <div v-if="percent" class="reading">
      <strong>{{ percent.slice(0, -1) }}<small>%</small></strong>
      <span>{{ count }}</span>
    </div>
    <div v-else class="uncounted">
      <strong>{{ count }}</strong>
      <span><Hash :size="13" />本阶段总量未知</span>
    </div>
    <div v-if="percent" :key="job.step" class="track" role="progressbar"
      :aria-label="job.stage + ' 阶段进度'" :aria-valuenow="progress"
      :aria-valuetext="count + '，' + percent" aria-valuemin="0" aria-valuemax="100">
      <span :style="{ width: progress + '%' }"></span>
    </div>
  </section>
</template>

<style scoped>
.compact { display:flex; min-width:0; justify-content:space-between; align-items:center; gap:10px; }
.compact .progress-line { flex:1; min-width:0; }
.compact > span:last-child { font-size:12px; font-weight:520; flex:none; }
.stage-progress {
  min-width:0; min-height:186px; display:flex; flex-direction:column; justify-content:center;
  padding:clamp(16px,3.5cqw,26px); border-radius:12px; border:1px solid #e2e9ed;
  background:radial-gradient(ellipse at 100% 5%,#fcf1e9,transparent 53%),
    radial-gradient(ellipse at 0 100%,#edeafa,transparent 60%),linear-gradient(130deg,#f8f9fd,#eff9fa);
  overflow-wrap:anywhere; container-type:inline-size;
}
header,.reading,.uncounted span { display:flex; align-items:center; gap:8px; }
header,.reading { justify-content:space-between; }
header { color:#5b6270; font-size:12px; font-weight:500; }
.step { background:#ffffffbf; border:1px solid #1721320d; border-radius:20px; padding:2px 9px; }
h3 { font-size:clamp(16px,5.5cqw,21px); letter-spacing:-.02em; margin-top:6px; }
.reading,.uncounted { margin-top:clamp(14px,6cqw,30px); }
.reading { flex-wrap:wrap; align-items:baseline; }
strong { font-size:clamp(32px,12cqw,46px); font-weight:520; letter-spacing:-.055em; line-height:1.14; }
strong small { font-size:.62em; margin-left:3px; }
.reading span,.uncounted span { color:#505968; font-size:13px; }
.uncounted strong { font-size:clamp(24px,9cqw,36px); letter-spacing:-.035em; }
.uncounted span { margin-top:10px; gap:6px; }
.track { margin:18px 3px 6px; height:7px; border-radius:20px; background:#374b6817; }
.track span { position:relative; display:block; height:100%; border-radius:inherit; background:linear-gradient(90deg,#9896d2,var(--stage-color)); transition:width .35s var(--ease); }
.track span::after { content:''; position:absolute; right:0; top:50%; transform:translate(50%,-50%); width:13px; height:13px; border:3px solid var(--stage-color); border-radius:50%; background:#fff; box-shadow:0 0 0 4px color-mix(in srgb,var(--stage-color) 13%,transparent); }
</style>
