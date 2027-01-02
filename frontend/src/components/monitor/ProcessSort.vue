<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp } from '@/icons'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

const props = defineProps({ columns: Object, sortKey: String, descending: Boolean })
const emit = defineEmits(['sort'])
const open = ref(false)
const arrow = computed(() => props.descending ? ArrowDown : ArrowUp)
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button type="button" variant="outline" size="sm" class="compact-sort"
        :aria-label="'排序，按' + columns[sortKey] + (descending ? '降序' : '升序')">
        {{ columns[sortKey] }} <component :is="arrow" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-40 overflow-y-auto p-1" aria-label="进程排序">
      <button v-for="(label, key) in columns" :key="key" type="button" class="menu-option"
        :aria-pressed="sortKey === key" @click="emit('sort', key); open = false">
        {{ label }} <component v-if="sortKey === key" :is="arrow" class="end" aria-hidden="true" />
      </button>
    </PopoverContent>
  </Popover>
</template>
