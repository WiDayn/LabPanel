<script setup>
import { ref, watchEffect } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'

const props = defineProps({ content: { type: String, required: true } })
const root = ref(null)
const failed = ref(false)

function safeUrl(value, image) {
  if (!value || /[\u0000-\u001f\u007f\\]/.test(value) || value.trim().startsWith('//')) return false
  try {
    const url = new URL(value, document.baseURI)
    if (url.username || url.password) return false
    return url.protocol === 'https:' || url.protocol === 'http:' || (!image && url.protocol === 'mailto:')
  } catch {
    return false
  }
}

function render(source) {
  const html = marked.parse(source, { async: false, gfm: true, breaks: true })
  const fragment = DOMPurify.sanitize(html, {
    RETURN_DOM_FRAGMENT: true,
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
    ALLOWED_TAGS: [
      'p', 'br', 'hr', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'strong', 'b', 'em', 'i', 'del', 's',
      'ul', 'ol', 'li', 'blockquote', 'pre', 'code', 'kbd', 'sup', 'sub', 'mark', 'a', 'img',
      'table', 'thead', 'tbody', 'tr', 'th', 'td', 'input', 'div', 'span',
    ],
    ALLOWED_ATTR: ['href', 'src', 'alt', 'title', 'start', 'align', 'type', 'checked'],
  })

  // Restrict URL attributes on the sanitized, detached nodes before displaying them.
  for (const link of fragment.querySelectorAll('a[href]')) {
    const href = link.getAttribute('href')
    if (!safeUrl(href, false)) {
      link.removeAttribute('href')
    } else if (!href.startsWith('#')) {
      link.target = '_blank'
      link.rel = 'noopener noreferrer'
    }
  }
  for (const image of fragment.querySelectorAll('img')) {
    if (!safeUrl(image.getAttribute('src'), true)) {
      image.replaceWith(image.alt)
      continue
    }
    image.loading = 'lazy'
    image.referrerPolicy = 'no-referrer'
  }
  for (const input of fragment.querySelectorAll('input')) {
    if (input.type === 'checkbox') input.replaceWith(input.checked ? '☑' : '☐')
    else input.remove()
  }
  return fragment
}

watchEffect(() => {
  if (!root.value) return
  try {
    root.value.replaceChildren(render(props.content))
    failed.value = false
  } catch {
    failed.value = true
    root.value.textContent = props.content
  }
})
</script>

<template>
  <p v-if="failed" role="alert" class="text-sm text-destructive">预览失败，已显示 Markdown 原文。</p>
  <div ref="root" class="markdown" :class="{ source: failed }"></div>
</template>

<style scoped>
.markdown { min-width: 0; line-height: 1.8; overflow-wrap: anywhere; }
.source { white-space: pre-wrap; }
.markdown :deep(:is(h1, h2, h3, h4, h5, h6)) {
  margin: 1.35em 0 .55em; line-height: 1.4; font-weight: 620; letter-spacing: -.015em;
}
.markdown :deep(h1) { font-size: 1.65em; }
.markdown :deep(h2) { font-size: 1.4em; }
.markdown :deep(h3) { font-size: 1.2em; }
.markdown :deep(h4) { font-size: 1.1em; }
.markdown :deep(h6) { color: var(--muted); }
.markdown :deep(:is(p, ul, ol, blockquote, pre, table, hr)) { margin-block: 1em; }
.markdown :deep(ul) { list-style: disc; }
.markdown :deep(ol) { list-style: decimal; }
.markdown :deep(:is(ul, ol)) { padding-left: 1.6em; }
.markdown :deep(li :is(ul, ol, p)) { margin-block: .25em; }
.markdown :deep(blockquote) { padding-left: 14px; border-left: 3px solid #a2ced8; color: var(--muted); }
.markdown :deep(a[href]) { color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
.markdown :deep(img) { display: block; margin-block: 12px; max-width: 100%; height: auto; border-radius: 7px; }
.markdown :deep(:is(code, kbd)) { background: var(--soft); padding: 2px 5px; border-radius: 5px; font-size: .92em; }
.markdown :deep(pre) { background: var(--soft); padding: 14px; border-radius: 8px; white-space: pre-wrap; line-height: 1.65; }
.markdown :deep(pre code) { padding: 0; }
.markdown :deep(table) { display: block; max-width: 100%; overflow: auto; border-collapse: collapse; font-size: 13px; }
.markdown :deep(:is(th, td)) { border: 1px solid var(--line); padding: 6px 12px; min-width: 5em; }
.markdown :deep(th) { background: var(--soft); font-weight: 550; }
.markdown > :deep(:first-child) { margin-top: 0; }
.markdown > :deep(:last-child) { margin-bottom: 0; }
</style>
