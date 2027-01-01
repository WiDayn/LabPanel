<script setup>
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
defineOptions({ inheritAttrs:false })
defineProps({ options:{ type:Array, required:true }, label:String, placeholder:String, small:Boolean, disabled:Boolean })
const model = defineModel()
</script>

<template>
  <Select v-model="model" :disabled="disabled || !options.length">
    <SelectTrigger v-bind="$attrs" :size="small?'sm':'default'" :aria-label="label">
      <slot />
      <SelectValue :placeholder="placeholder" />
    </SelectTrigger>
    <SelectContent :collision-padding="10" align="start">
      <SelectItem v-for="item in options" :key="item.value" :value="item.value" :disabled="item.disabled">
        {{ item.label }}
      </SelectItem>
    </SelectContent>
  </Select>
</template>
