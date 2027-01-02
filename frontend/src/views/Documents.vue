<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, Check, CircleAlert, Copy, FileText, Pencil, Refresh, Search, Spinner, X } from '@/icons'
import Tip from '@/components/Tip.vue'
import MarkdownEditor from '@/components/documents/MarkdownEditor.vue'
import MarkdownPreview from '@/components/documents/MarkdownPreview.vue'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { copyText } from '@/lib/copy'
import { go, navigation, page, routeQuery, signedOut, target, toast } from '@/lib/lab'

const documents = ref([])
const selected = shallowRef(null)
const draft = ref(null)
const query = ref('')
const list = ref(null)
const search = ref(null)
const title = ref(null)
const loadingList = ref(false)
const loadingDocument = ref(false)
const listError = ref('')
const detailError = ref('')
const dialog = ref('')
const dialogError = ref('')
const newTitle = ref('')
const submitting = ref(false)
const uploading = ref(false)
const busy = computed(() => submitting.value || uploading.value)
const dirty = computed(() => draft.value && (
  draft.value.title !== selected.value.title || draft.value.content !== selected.value.content
))
const controller = new AbortController()
const { signal } = controller
let detailRequest
let afterDiscard

// Document IDs come from titles. The hash router exposes the encoded path segment.
const documentId = computed(() => {
  try { return decodeURIComponent(target.value) }
  catch { return target.value }
})
function goDocument(id) {
  go('documents', encodeURIComponent(id))
}

const matches = computed(() => {
  const term = query.value.trim().toLowerCase()
  const results = []
  for (const doc of documents.value) {
    if (!term || doc.title.toLowerCase().includes(term)) {
      results.push({ doc, excerpt: '' })
      continue
    }
    const content = doc.content || ''
    const index = content.toLowerCase().indexOf(term)
    if (index >= 0) {
      const start = Math.max(0, index - 8)
      results.push({ doc, excerpt: (start ? '…' : '') + content.slice(start, index + term.length + 34) })
    }
  }
  return results
})

function clearSearch() {
  query.value = ''
  search.value?.$el.focus()
}

function updateIndex(doc) {
  const index = documents.value.findIndex(item => item.id === doc.id)
  if (index >= 0) documents.value[index] = doc
  else documents.value.push(doc)
}

async function loadList() {
  if (loadingList.value) return
  loadingList.value = true
  listError.value = ''
  try {
    const data = await api('/documents', { signal })
    if (signal.aborted) return
    documents.value = data.documents || []
    if (selected.value) updateIndex(selected.value)
  } catch (error) {
    if (!signal.aborted) listError.value = error.message || '读取文档列表失败'
  } finally {
    loadingList.value = false
  }
}

async function loadDocument(id) {
  detailRequest?.abort()
  detailError.value = ''
  selected.value = null
  loadingDocument.value = Boolean(id)
  if (!id) return
  const request = new AbortController()
  detailRequest = request
  try {
    const doc = await api('/documents/' + encodeURIComponent(id), { signal: request.signal })
    if (request.signal.aborted) return
    if (doc?.id !== id) throw new Error('返回的文档与所选文档不符')
    selected.value = doc
    updateIndex(doc)
  } catch (error) {
    if (!request.signal.aborted) detailError.value = error.message || '读取文档失败'
  } finally {
    if (!request.signal.aborted) loadingDocument.value = false
  }
}

watch(documentId, async (id, previous) => {
  if (page.value !== 'documents' || selected.value?.id === id) return
  const previousEntry = list.value?.querySelector('[aria-current]')
  dialog.value = ''
  draft.value = null
  await loadDocument(id)
  if (id !== documentId.value) return
  await nextTick()
  if (!id && previous) {
    const entry = previousEntry?.isConnected ? previousEntry : list.value?.querySelector('.entry')
    entry?.focus()
  } else if (!list.value?.offsetWidth) {
    title.value?.focus()
  }
}, { immediate: true })

onMounted(loadList)
onBeforeUnmount(() => {
  controller.abort()
  detailRequest?.abort()
})

function openDialog(kind) {
  dialogError.value = ''
  newTitle.value = ''
  dialog.value = kind
}

function closeDialog() {
  if (busy.value) return
  dialog.value = ''
  afterDiscard = null
}

function leaveDraft(next) {
  if (busy.value) return
  if (dirty.value) {
    afterDiscard = next
    openDialog('discard')
    return
  }
  draft.value = null
  next?.()
}

function discard() {
  const next = afterDiscard
  closeDialog()
  draft.value = null
  next?.()
}

function select(id) {
  if (id !== documentId.value) leaveDraft(() => goDocument(id))
}

// The shell replaces the view on a page change. Catch history, sidebar and global
// search navigation synchronously, after the router has resolved both page and id.
watch(navigation, () => {
  if (signedOut.value || !draft.value || (!dirty.value && !busy.value)) return
  const key = page.value
  if (key === 'documents' && documentId.value === draft.value.id) return
  const query = routeQuery.value.toString()
  const destination = target.value + (query ? '?' + query : '')
  goDocument(draft.value.id)
  if (busy.value) {
    toast(uploading.value ? '请等待图片上传完成' : '请等待文档操作完成', true)
    return
  }
  leaveDraft(() => go(key, destination))
}, { flush: 'sync' })

function beforeUnload(event) {
  event.preventDefault()
  event.returnValue = true
}

watch(() => Boolean(dirty.value || busy.value), (protect, _, onCleanup) => {
  if (!protect) return
  window.addEventListener('beforeunload', beforeUnload)
  onCleanup(() => window.removeEventListener('beforeunload', beforeUnload))
})

async function createDocument() {
  const name = newTitle.value.trim()
  if (!name || busy.value || dialog.value !== 'create') return
  submitting.value = true
  dialogError.value = ''
  try {
    const doc = await api('/documents', {
      method: 'POST', body: { title: name, content: '', order: documents.value.length }, signal,
    })
    if (signal.aborted) return
    if (!doc?.id) throw new Error('未收到新文档 ID')
    updateIndex(doc)
    if (dialog.value !== 'create') return
    detailRequest?.abort()
    loadingDocument.value = false
    detailError.value = ''
    query.value = ''
    dialog.value = ''
    selected.value = doc
    draft.value = { ...doc }
    goDocument(doc.id)
    toast('文档已创建')
    await nextTick()
    list.value?.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' })
  } catch (error) {
    if (!signal.aborted) dialogError.value = error.message || '创建文档失败'
  } finally {
    submitting.value = false
  }
}

async function saveDocument() {
  if (busy.value || !draft.value || dialog.value) return
  const { id, title, content, order } = draft.value
  if (!title.trim()) {
    toast('请输入文档标题', true)
    return
  }
  const doc = { id, title: title.trim(), content, order }
  submitting.value = true
  try {
    await api('/documents', { method: 'PUT', body: doc, signal })
    if (signal.aborted) return
    updateIndex(doc)
    selected.value = doc
    draft.value = null
    toast('文档已保存')
  } catch (error) {
    if (!signal.aborted) toast(error.message || '保存文档失败', true)
  } finally {
    submitting.value = false
  }
}

async function deleteDocument() {
  if (busy.value || dialog.value !== 'delete' || !selected.value) return
  const { id } = selected.value
  submitting.value = true
  dialogError.value = ''
  try {
    await api('/documents', { method: 'DELETE', body: { id }, signal })
    if (signal.aborted) return
    documents.value = documents.value.filter(doc => doc.id !== id)
    if (selected.value?.id === id) {
      dialog.value = ''
      draft.value = null
      selected.value = null
      go('documents')
    }
    toast('文档已删除')
  } catch (error) {
    if (!signal.aborted) dialogError.value = error.message || '删除文档失败'
  } finally {
    submitting.value = false
  }
}

function saveShortcut(event) {
  if (!draft.value || event.isComposing || !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 's') return
  event.preventDefault()
  if (!event.repeat) saveDocument()
}
</script>

<template>
  <div class="documents-view" :class="{ 'has-target': documentId }" @keydown="saveShortcut">
    <header class="page-head">
      <div class="heading">
        <Button type="button" size="icon-sm" variant="outline" class="back" aria-label="返回文档列表"
          :disabled="busy" @click="select('')"><ArrowLeft /></Button>
        <h1>文档</h1>
      </div>
      <Button type="button" size="sm" aria-haspopup="dialog" :disabled="busy || loadingList || !!listError"
        @click="leaveDraft(() => openDialog('create'))">
        <FileText />新增文档
      </Button>
    </header>

    <div class="workspace">
      <section ref="list" class="panel library" aria-label="文档列表">
        <div class="search">
          <Search :size="15" />
          <Input ref="search" v-model="query" type="search" placeholder="搜索标题或正文" aria-label="搜索标题或正文"
            @keydown.esc.stop="clearSearch" @keydown.enter.prevent="!$event.isComposing && matches.length && select(matches[0].doc.id)" />
          <Button v-if="query" type="button" size="icon-xs" variant="ghost" aria-label="清空搜索"
            @click="clearSearch"><X /></Button>
        </div>
        <div v-if="loadingList" class="empty" role="status"><Spinner class="animate-spin" />正在读取文档…</div>
        <div v-else-if="listError" role="alert" class="empty error">
          <CircleAlert />{{ listError }}
          <Button type="button" variant="outline" size="sm" @click="loadList"><Refresh />重试</Button>
        </div>
        <div v-else-if="matches.length" class="entries">
          <button v-for="{ doc, excerpt } in matches" :key="doc.id" type="button"
            class="entry" aria-controls="document-content" :aria-current="doc.id === documentId ? 'page' : undefined"
            :disabled="busy" @click="select(doc.id)">
            <FileText :size="15" />
            <span>
              <span class="entry-title">{{ doc.title }}</span>
              <small v-if="excerpt" class="truncate">{{ excerpt }}</small>
            </span>
          </button>
        </div>
        <div v-else class="empty" role="status">
          <template v-if="query.trim()">
            没有匹配的文档
            <Button type="button" size="sm" variant="outline" @click="clearSearch">显示全部</Button>
          </template>
          <template v-else>暂无文档</template>
        </div>
      </section>

      <section id="document-content" class="panel detail" aria-label="文档内容">
        <div v-if="loadingDocument" class="empty" role="status">
          <Spinner class="animate-spin" />正在读取正文…
        </div>
        <div v-else-if="detailError" role="alert" class="empty error">
          <CircleAlert />{{ detailError }}
          <Button type="button" size="sm" variant="outline" @click="loadDocument(documentId)"><Refresh />重试</Button>
        </div>
        <div v-else-if="!selected" class="empty">
          <FileText :size="26" />选择一篇文档查看内容
        </div>

        <template v-else>
          <header class="document-head">
            <span v-if="draft" class="edit-status" role="status">{{ dirty ? '有未保存的更改' : '编辑文档' }}</span>
            <h2 v-else ref="title" tabindex="-1">{{ selected.title }}</h2>
            <div class="actions">
              <template v-if="draft">
                <Button type="button" size="sm" variant="ghost" :disabled="busy" @click="leaveDraft()">取消</Button>
                <Tip text="保存文档（⌘ / Ctrl + S）">
                  <Button type="button" size="sm" :disabled="busy || !draft.title.trim()" @click="saveDocument">
                    <Spinner v-if="submitting && !dialog" class="animate-spin" /><Check v-else />
                    {{ submitting && !dialog ? '保存中…' : '保存' }}
                  </Button>
                </Tip>
              </template>
              <template v-else>
                <Tip v-if="selected.content" text="复制 Markdown">
                  <Button type="button" size="icon-sm" variant="ghost" aria-label="复制 Markdown"
                    @click="copyText(selected.content, 'Markdown')"><Copy /></Button>
                </Tip>
                <Button type="button" size="sm" variant="outline" @click="draft = { ...selected }">
                  <Pencil />编辑
                </Button>
              </template>
              <Button type="button" size="sm" variant="ghost" class="remove" aria-haspopup="dialog"
                :disabled="busy || loadingList" @click="openDialog('delete')">删除</Button>
            </div>
          </header>

          <div v-if="draft" class="editor">
            <label for="document-title">标题</label>
            <Input id="document-title" v-model="draft.title" aria-label="文档标题" :readonly="submitting"
              placeholder="输入文档标题" :aria-invalid="!draft.title.trim()" />
            <MarkdownEditor v-model="draft.content" v-model:uploading="uploading" :disabled="submitting" />
          </div>
          <div v-else class="reader">
            <MarkdownPreview v-if="selected.content?.trim()" :content="selected.content" />
            <p v-else class="muted">暂无内容</p>
          </div>
        </template>
      </section>
    </div>

    <Dialog :open="!!dialog" @update:open="open => { if (!open) closeDialog() }">
      <DialogContent v-if="dialog" :show-close-button="false" class="sm:max-w-md">
        <form v-if="dialog === 'create'" class="grid gap-4" @submit.prevent="createDocument">
          <DialogHeader>
            <DialogTitle>新增文档</DialogTitle>
            <DialogDescription class="sr-only">输入标题后创建并编辑 Markdown 文档。</DialogDescription>
          </DialogHeader>
          <div>
            <label for="new-document-title">标题</label>
            <Input id="new-document-title" v-model="newTitle" aria-label="文档标题"
              placeholder="输入文档标题" :disabled="submitting" />
          </div>
          <p v-if="dialogError" role="alert" class="text-sm text-destructive [overflow-wrap:anywhere]">{{ dialogError }}</p>
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="submitting" @click="closeDialog">取消</Button>
            <Button type="submit" :disabled="submitting || !newTitle.trim()">{{ submitting ? '创建中…' : '创建' }}</Button>
          </DialogFooter>
        </form>

        <template v-else-if="dialog === 'delete'">
          <DialogHeader>
            <DialogTitle>删除文档？</DialogTitle>
            <DialogDescription class="leading-relaxed [overflow-wrap:anywhere]">
              将永久删除《{{ selected.title }}》<template v-if="dirty">及未保存的更改</template>。此操作无法撤销。
            </DialogDescription>
          </DialogHeader>
          <p v-if="dialogError" role="alert" class="text-sm text-destructive [overflow-wrap:anywhere]">{{ dialogError }}</p>
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="submitting" @click="closeDialog">取消</Button>
            <Button type="button" variant="destructive" :disabled="submitting" @click="deleteDocument">
              {{ submitting ? '删除中…' : '确认删除' }}
            </Button>
          </DialogFooter>
        </template>

        <template v-else>
          <DialogHeader>
            <DialogTitle>放弃未保存的更改？</DialogTitle>
            <DialogDescription class="[overflow-wrap:anywhere]">
              《{{ draft.title.trim() || selected.title }}》的修改尚未保存。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" @click="closeDialog">继续编辑</Button>
            <Button type="button" variant="destructive" @click="discard">放弃更改</Button>
          </DialogFooter>
        </template>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.documents-view { container: documents / inline-size; }
.heading, .actions, .document-head, .entry, .empty { display: flex; align-items: center; gap: 8px; }
.heading .back { display: none; }
.workspace { display: grid; grid-template-columns: clamp(218px, 24%, 292px) minmax(0, 1fr); gap: 16px; align-items: start; }
.library {
  position: sticky; top: 12px; display: flex; flex-direction: column;
  max-height: max(280px, calc(100dvh - 144px)); padding: 8px;
}
.search { margin: 4px 4px 10px; position: relative; }
.search :deep(input) { padding-inline: 30px; font-size: 13px; height: 34px; }
.search > svg, .search button { color: var(--muted); position: absolute; top: 50%; translate: 0 -50%; }
.search > svg { left: 10px; }
.search button { right: 5px; }
.entries { overflow: auto; min-height: 0; padding: 3px; }
.entry {
  text-align: left; width: 100%; align-items: flex-start; gap: 9px; font-size: 13px;
  border-radius: var(--control-radius); padding: 10px; overflow-wrap: anywhere;
}
.entry + .entry { margin-top: 2px; }
.entry > svg { margin-top: 2px; color: var(--muted); }
.entry > span { min-width: 0; }
.entry-title { display: block; }
.entry small { display: block; margin-top: 2px; font-size: 12px; color: var(--muted); font-weight: 400; }
.entry:hover { background: var(--soft); }
.entry[aria-current] { font-weight: 550; color: var(--accent); background: var(--mint); }
.entry[aria-current] svg { color: inherit; }
.detail { --gutter: clamp(14px, 2cqi, 26px); min-height: 300px; overflow-wrap: anywhere; }
.empty { flex-direction: column; justify-content: center; color: var(--muted); padding: 24px 12px; font-size: 13px; }
.detail .empty { min-height: 298px; }
.error { color: var(--danger); text-align: center; overflow-wrap: anywhere; }
.error button { margin-top: 4px; color: var(--text); }
.document-head { padding: 15px var(--gutter); border-bottom: 1px solid var(--line); flex-wrap: wrap; gap: 6px; }
.document-head h2 { font-size: 19px; line-height: 1.45; letter-spacing: -.02em; flex: 1 1 150px; min-width: 0; }
.document-head h2:focus { outline: none; }
.actions { margin-left: auto; }
.edit-status { color: var(--muted); font-size: 13px; }
.remove { color: var(--danger); }
.remove:hover { background: #fff1f1; }
.reader, .editor { padding: var(--gutter); }
.editor { display: grid; grid-template-columns: minmax(0, 1fr); }
label { display: block; margin-bottom: 7px; font-weight: 530; font-size: 13px; }
.editor > :deep(input) { margin-bottom: 16px; }
@container documents (max-width: 740px) {
  .workspace { display: block; }
  .library { position: static; max-height: none; }
  .entry { font-size: 14px; padding-block: 12px; }
  .entry > svg { margin-top: 3px; }
  .search :deep(input) { height: 38px; font-size: 16px; }
  .detail, .has-target .library { display: none; }
  .has-target .detail { display: block; }
  .has-target .back { display: inline-flex; }
}
@container documents (max-width: 430px) {
  .document-head { padding-block: 12px; }
  .document-head h2, .edit-status { flex-basis: 100%; }
  .actions { margin-left: 0; }
}
</style>
