<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { Eye, Pencil, Spinner } from '@/icons'
import Tip from '@/components/Tip.vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { toast } from '@/lib/lab'
import MarkdownPreview from './MarkdownPreview.vue'

const content = defineModel({ type: String, required: true })
const uploading = defineModel('uploading', { type: Boolean, required: true })
const props = defineProps({ disabled: Boolean })
const editor = ref(null)
const picker = ref(null)
const preview = ref(false)
const controller = new AbortController()
const { signal } = controller

onMounted(() => editor.value.$el.focus())
onBeforeUnmount(() => controller.abort())

async function togglePreview() {
  preview.value = !preview.value
  await nextTick()
  if (!preview.value) editor.value?.$el.focus()
}

const extensions = {
  'image/png': 'png', 'image/jpeg': 'jpg', 'image/jpg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp',
}
const imageExtension = /\.(jpe?g|png|gif|webp)$/i

function uploadName(file) {
  if (file.size > 16 * 1024 * 1024) throw new Error('单张图片最大为 16 MiB')
  const extension = file.name.match(imageExtension)
  const clipboardType = extensions[file.type]
  if (extension && (!file.type || clipboardType)) {
    // The Go handler checks the filename extension case-sensitively.
    return file.name.slice(0, -extension[0].length) + extension[0].toLowerCase()
  }
  if (clipboardType && !file.name.includes('.')) return (file.name || 'image') + '.' + clipboardType
  throw new Error('仅支持 JPG、PNG、GIF 和 WebP 图片')
}

function imageMarkdown(name, url) {
  const prefix = '/api/uploads/'
  const filename = typeof url === 'string' && url.startsWith(prefix) ? url.slice(prefix.length) : ''
  if (!filename || /[/\\\u0000-\u001f]/.test(filename) || filename === '.' || filename === '..') {
    throw new Error('上传服务返回的图片地址无效')
  }
  // The handler returns a raw filename. Encode URL delimiters and Markdown parentheses once.
  const path = encodeURIComponent(filename).replaceAll('(', '%28').replaceAll(')', '%29')
  const alt = name.replace(/[\r\n]/g, ' ').replace(/[\\[\]<>]/g, '\\$&')
  return '\n![' + alt + '](' + prefix + path + ')\n'
}

async function insertImages(files) {
  if (!files.length || props.disabled || uploading.value || preview.value) return
  const area = editor.value.$el
  // Selection offsets refer to the textarea's normalized line endings.
  let text = area.value
  let start = area.selectionStart
  let end = area.selectionEnd
  uploading.value = true
  try {
    const names = files.map(uploadName)
    for (const [index, file] of files.entries()) {
      const formData = new FormData()
      formData.append('file', file, names[index])
      const result = await api('/upload/image', { method: 'POST', body: formData, signal, timeoutMs: 120000 })
      if (signal.aborted) return
      const markdown = imageMarkdown(names[index], result?.url)
      text = text.slice(0, start) + markdown + text.slice(end)
      content.value = text
      start += markdown.length
      end = start
      await nextTick()
    }
  } catch (error) {
    if (!signal.aborted) toast(error.message || '上传图片失败', true)
  } finally {
    if (!signal.aborted) {
      uploading.value = false
      await nextTick()
      area.focus()
      area.setSelectionRange(start, end)
    }
  }
}

function pickFiles(event) {
  const files = Array.from(event.target.files)
  event.target.value = ''
  insertImages(files)
}

function paste(event) {
  const data = event.clipboardData
  if (!data) return
  const images = Array.from(data.files || []).filter(file => file.type.startsWith('image/') || imageExtension.test(file.name))
  if (!images.length) {
    for (const item of data.items || []) {
      if (!item.type.startsWith('image/')) continue
      const file = item.getAsFile()
      if (file) images.push(file)
    }
  }
  if (!images.length) return
  event.preventDefault()
  insertImages(images)
}
</script>

<template>
  <div class="markdown-editor">
    <div class="toolbar">
      <label for="markdown-source">Markdown</label>
      <Tip v-if="!preview" text="可选择或粘贴 JPG、PNG、GIF、WebP 图片，每张最大 16 MiB">
        <Button type="button" variant="outline" size="sm" :disabled="disabled || uploading" @click="picker.click()">
          <Spinner v-if="uploading" class="animate-spin" />{{ uploading ? '上传中…' : '插入图片' }}
        </Button>
      </Tip>
      <Button type="button" variant="outline" size="sm" :disabled="disabled || uploading"
        :aria-pressed="preview" @click="togglePreview">
        <Pencil v-if="preview" /><Eye v-else />{{ preview ? '继续编辑' : '预览' }}
      </Button>
      <input ref="picker" type="file" hidden multiple accept=".jpg,.jpeg,.png,.gif,.webp"
        aria-label="选择图片" @change="pickFiles" />
    </div>
    <Textarea v-show="!preview" id="markdown-source" ref="editor" v-model="content" class="source"
      aria-label="Markdown 内容" placeholder="输入 Markdown，可直接粘贴图片" :spellcheck="false"
      :readonly="disabled || uploading" :aria-busy="uploading" @paste="paste" />
    <div v-if="preview" class="preview">
      <MarkdownPreview v-if="content.trim()" :content="content" />
      <p v-else class="muted">暂无内容</p>
    </div>
  </div>
</template>

<style scoped>
.markdown-editor { min-width: 0; }
.toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 7px; margin-bottom: 9px; }
.toolbar label { margin-right: auto; font-size: 13px; font-weight: 530; }
.source, .preview {
  width: 100%; height: clamp(280px, calc(100dvh - 356px), 850px); max-height: none;
  padding: 14px; overflow: auto;
}
.source { field-sizing: fixed; line-height: 1.75; font-family: var(--font-mono); tab-size: 4; }
.preview { border: 1px solid var(--line); border-radius: var(--control-radius); }
@media (max-width: 640px) {
  .source, .preview { height: max(256px, calc(100dvh - 374px)); padding: 10px; }
}
</style>
