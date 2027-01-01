<script setup>
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
defineProps({ text: String })
</script>
<template>
  <Tooltip v-if="text">
    <TooltipTrigger as-child><slot /></TooltipTrigger>
    <TooltipContent :side-offset="6" :collision-padding="10">{{ text }}</TooltipContent>
  </Tooltip>
  <slot v-else />
</template>
