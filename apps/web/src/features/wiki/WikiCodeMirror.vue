<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { EditorView, keymap } from '@codemirror/view'
import { EditorState } from '@codemirror/state'
import { autocompletion, type CompletionContext } from '@codemirror/autocomplete'
import { markdown } from '@codemirror/lang-markdown'
import { syntaxHighlighting, defaultHighlightStyle } from '@codemirror/language'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { useRuntime } from '@stuhelper/vue-core'

const props = defineProps<{ school: string }>()
const model = defineModel<string>({ required: true })
const { http } = useRuntime()
const host = ref<HTMLElement>()
let view: EditorView | undefined

async function complete(context: CompletionContext) {
  const match = context.matchBefore(/\[\[[^\]\n[]{0,150}$/)
  if (!match) return null
  const q = match.text.slice(2).trim()
  const controller = new AbortController()
  context.addEventListener('abort', () => controller.abort(), { onDocChange: true })
  try {
    const path = { school: props.school }
    const { data } = q
      ? await http.api().GET('/api/v1/schools/{school}/wiki/search', {
          params: { path, query: { q, limit: 12 } },
          signal: controller.signal,
        })
      : await http.api().GET('/api/v1/schools/{school}/wiki/recent', {
          params: { path, query: { limit: 12 } },
          signal: controller.signal,
        })
    if (context.aborted) return null
    return {
      from: match.from,
      filter: false,
      options: data!.items.map((item) => ({
        label: item.title,
        detail: item.short_code,
        apply: '[' + item.title.replace(/[\\[\]]/g, '\\$&') + '](wiki://' + item.short_code + ')',
      })),
    }
  } catch {
    // Search is optional. The editor remains usable offline.
    return null
  }
}
onMounted(() => {
  view = new EditorView({
    parent: host.value,
    state: EditorState.create({
      doc: model.value,
      extensions: [
        markdown(),
        history(),
        syntaxHighlighting(defaultHighlightStyle),
        autocompletion({ override: [complete] }),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ 'aria-label': 'Markdown' }),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) model.value = update.state.doc.toString()
        }),
      ],
    }),
  })
})
watch(model, (value) => {
  if (view && view.state.doc.toString() !== value)
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } })
})
onBeforeUnmount(() => view?.destroy())

function insert(prefix: string, suffix: string) {
  if (!view) return
  const { from, to } = view.state.selection.main
  view.dispatch({
    changes: { from, to, insert: prefix + view.state.sliceDoc(from, to) + suffix },
    selection: { anchor: from + prefix.length, head: to + prefix.length },
    scrollIntoView: true,
  })
  view.focus()
}
defineExpose({ insert })
</script>

<template><div ref="host" class="source" /></template>

<style scoped>
.source {
  border: 1px solid var(--separator);
  border-radius: var(--radius-sm);
}
.source :deep(.cm-editor) {
  min-height: 22rem;
  max-height: 65vh;
}
.source :deep(.cm-content) {
  padding: 1rem;
  caret-color: currentColor;
}
.source :deep(.cm-focused) {
  outline: 2px solid var(--accent);
}
.source :deep(.cm-tooltip) {
  background: var(--bg);
  color: var(--label);
  border-color: var(--separator);
}
.source :deep(.cm-tooltip-autocomplete [aria-selected]) {
  background: var(--accent);
  color: var(--on-accent);
}
</style>
