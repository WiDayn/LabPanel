<script setup>
import { ref } from 'vue'
import { LoaderCircle } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { appTitle, login, versionInfo } from '@/lib/lab'

const name = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  if (!name.value.trim() || !password.value) {
    error.value = '请输入用户名和密码'
    return
  }
  error.value = ''
  busy.value = true
  try {
    error.value = await login(name.value.trim(), password.value) || ''
    if (!error.value) password.value = ''
  } catch (err) {
    error.value = err.message || '登录失败，请稍后重试'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="entry">
    <form class="panel login" novalidate :aria-busy="busy" @submit.prevent="submit" @input="error = ''">
      <header>
        <h1>{{ appTitle }}</h1>
        <span v-if="versionInfo.branch">{{ versionInfo.branch }}</span>
      </header>
      <label>用户名
        <Input v-model="name" name="username" autocomplete="username" autocapitalize="off"
          :spellcheck="false" :disabled="busy" required />
      </label>
      <label>密码
        <Input v-model="password" type="password" name="password" autocomplete="current-password"
          :disabled="busy" required />
      </label>
      <p v-if="error" role="alert">{{ error }}</p>
      <Button type="submit" :disabled="busy">
        <LoaderCircle v-if="busy" class="animate-spin" />{{ busy ? '登录中…' : '登录' }}
      </Button>
    </form>
  </div>
</template>

<style scoped>
.entry { min-height:100dvh; display:grid; place-items:center; padding:16px; }
.login { width:min(100%,370px); min-width:0; padding:26px; display:grid; gap:17px; font-size:13px; }
header { display:flex; align-items:center; gap:10px; flex-wrap:wrap; }
header span { padding:3px 8px; border-radius:7px; font-size:12px; font-weight:550; color:#096f81; background:var(--mint); }
header, p { overflow-wrap:anywhere; }
label { display:grid; gap:6px; }
p { color:var(--danger); }
</style>
