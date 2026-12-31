<script setup lang="ts">
import { h, nextTick, ref, shallowRef, watch, type VNodeChild } from 'vue'
import type { WikiStructureIndex } from '@stuhelper/client-core'
import WikiWorker from './wiki.worker?worker'
import AsyncState from '../../shared/ui/AsyncState.vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import type { Schema } from '../../shared/school'
import { wikiPath } from './paths'
import WikiImage from './WikiImage.vue'

type Node = Schema['WikiNode']
type Body = Pick<Schema['WikiPage'], 'school' | 'short_code' | 'nodes' | 'resolved_links'> & {
  revision: { id: string }
  images: (Schema['WikiImage'] | Schema['WikiPreviewImage'])[]
}
const props = defineProps<{ page: Body; draft?: string; submission?: string; uploads?: Map<string, string> }>()
const { t } = useI18n()
const route = useRoute()
const emit = defineEmits<{ ready: [] }>()
const structure = shallowRef<WikiStructureIndex | null>()
const retry = ref(0)
const preview = shallowRef<Body>()

watch([
  () => props.page.nodes, () => props.page.school, () => props.page.short_code,
  () => props.page.revision.id, retry,
], ([nodes, school, code, revision], [, oldSchool, oldCode, oldRevision], onCleanup) => {
  // Only an in-place editor preview may retain its last indexed snapshot.
  if (!props.uploads || school !== oldSchool || code !== oldCode || revision !== oldRevision) {
    structure.value = undefined
    preview.value = undefined
  } else if (structure.value && preview.value?.nodes.length === nodes.length &&
    preview.value.nodes.every((n, i) => n.index === nodes[i].index && n.parent_index === nodes[i].parent_index &&
      n.type === nodes[i].type && n.level === nodes[i].level && n.anchor === nodes[i].anchor)) {
    preview.value = props.page
    return
  }
  let active = true
  let worker: Worker | undefined
  const finish = (result: WikiStructureIndex | null) => {
    if (!active) return
    worker?.terminate()
    if (props.uploads) preview.value = result ? props.page : undefined
    structure.value = result
    if (result) void nextTick(() => { if (active) emit('ready') })
  }
  onCleanup(() => {
    active = false
    worker?.terminate()
  })
  try {
    worker = new WikiWorker()
    worker.onmessage = ({ data }) => finish(data)
    worker.onerror = worker.onmessageerror = () => finish(null)
    // Project only the wire fields. Vue proxies and authorized body text stay here.
    worker.postMessage(nodes.map(({ index, parent_index, type, level, anchor }) =>
      ({ index, parent_index, type, level, anchor })))
  } catch {
    finish(null)
  }
}, { immediate: true })

function external(raw?: string) {
  if (!raw || /[\s\\<>\p{Cc}]/u.test(raw)) return
  try {
    const url = new URL(raw)
    if (url.protocol === 'mailto:' && url.pathname && !/%0[ad]/i.test(raw)) return url.href
    if (['https:', 'http:'].includes(url.protocol) && url.hostname && !url.username && !url.password)
      return url.href
  } catch {
    return
  }
}

function Content() {
  const index = structure.value
  if (!index) return null
  const page = preview.value ?? props.page
  const children = new Map<number, Node[]>()
  const links = new Map(page.resolved_links.map((item) => [item.short_code, item]))
  const images = new Map(page.images.map((item) => [item.asset_id, item]))
  for (const node of page.nodes) {
    const siblings = children.get(node.parent_index) ?? []
    siblings.push(node)
    children.set(node.parent_index, siblings)
  }

  // Labels may contain formatting, images or inline code. A hidden destination
  // must leave only the author's visible words, with no nested controls.
  function plainLabel(node: Node): string {
    if (node.type === 'line_break') return ' '
    return node.text ?? node.alt ?? (children.get(node.index) ?? []).map(plainLabel).join('')
  }

  function render(node: Node, header = false): VNodeChild {
    const nested = children.get(node.index) ?? []
    const body = () => nested.map((child) => render(child, node.type === 'table_header'))
    switch (node.type) {
      case 'heading': {
        const tag = ['h1', 'h2', 'h3', 'h4', 'h5', 'h6'][(node.level ?? 1) - 1] ?? 'h2'
        return h(tag, { id: node.anchor }, [
          ...body(),
          h(RouterLink, { to: { path: route.path, query: route.query, hash: '#' + node.anchor }, class: 'anchor', 'aria-label': t('wiki.anchor') }, () => '#'),
        ])
      }
      case 'text': return node.text
      case 'paragraph': return h('p', body())
      case 'line_break': return h('br')
      case 'emphasis': return h('em', body())
      case 'strong': return h('strong', body())
      case 'strikethrough': return h('del', body())
      case 'blockquote': return h('blockquote', body())
      case 'list': return node.ordered ? h('ol', { start: node.start }, body()) : h('ul', body())
      case 'list_item': return h('li', body())
      case 'task': return h('input', { type: 'checkbox', disabled: true, checked: !!node.checked })
      case 'code': return h('code', node.text ?? '')
      case 'code_block': return h('pre', [
        node.language && h('small', { class: 'subtle' }, node.language),
        h('code', node.text ?? ''),
      ])
      case 'rule': return h('hr')
      case 'table': return h('div', { class: 'wide' }, [h('table', [
        ...nested.filter((n) => n.type === 'table_header').map((n) => render(n)),
        h('tbody', nested.filter((n) => n.type === 'table_row').map((n) => render(n))),
      ])])
      case 'table_header': return h('thead', [h('tr', body())])
      case 'table_row': return h('tr', body())
      case 'table_cell': {
        const align = node.align?.toLowerCase()
        const textAlign = align === 'left' || align === 'center' || align === 'right' ? align : 'start'
        return h(header ? 'th' : 'td', { style: { textAlign } }, body())
      }
      case 'link': {
        const href = external(node.href)
        const label = nested.length ? body() : node.text ?? ''
        return href ? h('a', { href, target: '_blank', rel: 'noopener noreferrer' }, label) : label
      }
      case 'wiki_link': {
        const target = links.get(node.short_code ?? '')
        if (!target?.available) return plainLabel(node) || t('wiki.unavailable')
        const path = wikiPath(page.school, target.short_code, target.slug)
        const hash = node.fragment ? '#' + node.fragment : ''
        return h(RouterLink, { to: { path, hash } }, () => nested.length ? body() : target.title)
      }
      case 'image': {
        const asset = images.get(node.asset_id ?? '')
        if (!asset) return node.alt
        const size = { width: asset.width, height: asset.height }
        const local = props.uploads?.get(asset.asset_id)
        if (local) return h('img', { ...size, src: local, alt: node.alt ?? '' })
        const privateId = props.submission || props.draft
        if (privateId && /^[a-f0-9-]{36}$/.test(privateId) && /^[a-f0-9-]{36}$/.test(asset.asset_id)) {
          const kind = props.submission ? 'submissions' : 'drafts'
          return h(WikiImage, { ...size, path: '/api/v1/schools/' + page.school + '/wiki/me/' + kind + '/' + privateId +
            '/images/' + asset.asset_id, alt: node.alt ?? '' })
        }
        const expected = `/api/v1/schools/${page.school}/wiki/pages/${page.short_code}/revisions/${page.revision.id}/images/${node.asset_id}`
        const path = (!('url' in asset) || asset.url === expected) && /^\/api\/v1\/schools\/[a-z0-9-]+\/wiki\/pages\/[1-9]\d{9}\/revisions\/[a-f0-9-]{36}\/images\/[a-f0-9-]{36}$/.test(expected)
          ? expected : undefined
        return h(WikiImage, { ...size, path, alt: node.alt ?? '' })
      }
    }
  }
  return h('div', { class: 'wiki-body' }, index.blocks.map((block) => render(page.nodes[block.rootNodeIndex])))
}
</script>

<template>
  <AsyncState
    :status="structure === undefined ? 'loading' : structure ? 'ready' : 'error'"
    skeleton="detail" error="internal" @retry="retry++"
  >
    <Content />
  </AsyncState>
</template>

<style scoped>
.wiki-body :deep(img) { max-width: 100%; height: auto; }
.wiki-body { overflow-wrap: anywhere; line-height: 1.8; }
.wiki-body :deep(:is(h1, h2, h3, h4, h5, h6)) { margin-block: 1.6em .65em; line-height: 1.35; }
.wiki-body :deep(:first-child) { margin-block-start: 0; }
.wiki-body :deep(.anchor) { margin-inline-start: .5em; color: var(--label-3); font-size: .85em; }
.wiki-body :deep(:is(p, ol, ul, pre, .wide)) { margin-block-end: 1em; }
.wiki-body :deep(ol) { padding-inline-start: 1.6em; list-style: decimal; }
.wiki-body :deep(ul) { padding-inline-start: 1.6em; list-style: disc; }
.wiki-body :deep(li p) { margin-block-end: .3em; }
.wiki-body :deep(blockquote) { margin-inline: 0; padding-inline-start: 1em; color: var(--label-2); border-inline-start: .2rem solid var(--accent); }
.wiki-body :deep(hr) { border: 0; border-block-start: 1px solid var(--separator); margin-block: 2em; }
.wiki-body :deep(:is(pre, code)) { border-radius: var(--radius-sm); padding: .12em .3em; background: var(--fill); }
.wiki-body :deep(pre) { padding: 1em; direction: ltr; }
.wiki-body :deep(pre code) { display: block; padding: 0; background: none; }
.wiki-body :deep(:is(.wide, pre)) { max-width: 100%; overflow-x: auto; }
.wiki-body :deep(table) { border-collapse: collapse; min-width: 100%; font-size: .9375rem; }
.wiki-body :deep(th) { background: var(--fill); }
.wiki-body :deep(:is(th, td)) { border: 1px solid var(--separator); padding: .5em .75em; min-width: 6em; }
</style>
