<script setup>
import { ref } from 'vue'
import { ArrowUpRight, ChevronDown, Menu } from '@/icons'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { go } from '@/lib/lab'

const props = defineProps({
  item: { type: Object, required: true },
  compact: Boolean,
  disabled: Boolean,
  reason: String,
})
const emit = defineEmits(['request'])
const open = ref(false)

function request(kind) {
  open.value = false
  emit('request', kind)
}

function storage(section) {
  open.value = false
  go('storage', section + '?container=' + encodeURIComponent(props.item.name))
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button type="button" :size="compact ? 'icon-sm' : 'sm'" :variant="compact ? 'ghost' : 'outline'"
        :aria-label="item.name + ' 更多操作'">
        <Menu v-if="compact" /><template v-else>更多 <ChevronDown /></template>
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" :collision-padding="10" class="actions w-48 overflow-y-auto p-1" :aria-label="item.name + ' 的操作'">
      <template v-if="compact">
        <button class="menu-option" :disabled="disabled || (item.status === 'running' && !!reason)"
          @click="request(item.status === 'running' ? 'stop' : 'start')">
          {{ item.status === 'running' ? '停止' : '启动' }}
        </button>
        <button class="menu-option" :disabled="disabled" @click="request('config')">容器配置</button>
        <button class="menu-option" :disabled="disabled" @click="request('groups')">分配分组</button>
      </template>
      <button class="menu-option" :disabled="disabled || item.status !== 'running'" @click="request('password')">
        修改密码
        <small v-if="item.status !== 'running'" class="muted ml-auto">需启动</small>
      </button>
      <div class="my-1 border-t"></div>
      <button class="menu-option" @click="storage('mounts')">目录挂载 <ArrowUpRight /></button>
      <button class="menu-option" @click="storage('backups')">备份 <ArrowUpRight /></button>
      <button v-if="item.type === 'container' && item.storagePool" class="menu-option" @click="storage('moves')">
        迁移存储 <ArrowUpRight />
      </button>
      <button class="menu-option" @click="go('frp')">FRP 转发 <ArrowUpRight /></button>
      <div class="my-1 border-t"></div>
      <template v-if="item.status === 'running'">
        <button class="menu-option" :disabled="!!reason" @click="request('restart')">重启</button>
        <button class="menu-option text-destructive" :disabled="!!reason" @click="request('force-stop')">强制关机</button>
      </template>
      <button class="menu-option text-destructive" :disabled="!!reason" @click="request('delete')">删除</button>
      <p v-if="reason" class="muted px-2.5 py-1.5 text-xs">{{ reason }}</p>
    </PopoverContent>
  </Popover>
</template>

<style scoped>
.actions { max-height: var(--reka-popover-content-available-height); }
.menu-option:disabled { opacity: .45; background: none; }
.menu-option svg { margin-left: auto; }
</style>
