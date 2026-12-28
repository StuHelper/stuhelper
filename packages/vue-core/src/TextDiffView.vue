<script setup lang="ts">
import { onBeforeUnmount, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { compareText, type Comparison, type DiffBlock } from '@stuhelper/client-core/text-diff'
import { useDebouncedValue } from './index'

const props = defineProps<Comparison & { editing?: boolean }>()
const input = useDebouncedValue(() => [props.before, props.after] as const, {
  delay: 250,
  immediate: () => !props.editing,
  resetOn: () => props.before,
})
const { t } = useI18n()
const blocks = shallowRef<DiffBlock[]>()
let worker: Worker | undefined
let sequence = 0
function stop() {
  worker?.terminate()
  worker = undefined
}
watch(
  input,
  ([before, after], previous) => {
    const id = ++sequence
    if (!props.editing || previous?.[0] !== before) blocks.value = undefined
    const fallback = () => {
      if (id !== sequence) return
      stop()
      blocks.value = compareText({ before, after })
    }
    if (typeof Worker === 'undefined') return fallback()
    try {
      worker ??= new Worker(new URL('./textDiff.worker.ts', import.meta.url), { type: 'module' })
      worker.onmessage = ({ data }) => {
        if (data.id === sequence) blocks.value = data.blocks
      }
      worker.onerror = fallback
      worker.onmessageerror = fallback
      worker.postMessage({ before, after, id })
    } catch {
      fallback()
    }
  },
  { immediate: true, flush: 'sync' },
)
onBeforeUnmount(() => {
  sequence++
  stop()
})
</script>

<template>
  <div class="text-diff" data-testid="text-diff" :aria-busy="!blocks">
    <span v-if="!blocks">{{ t('wiki.comparing') }}</span>
    <span v-else-if="!blocks.length">—</span>
    <template v-for="(block, i) in blocks" :key="`${sequence}-${i}`">
      <details v-if="block.kind === 'context' && block.hidden">
        <summary>{{ t('wiki.unchanged', { count: block.hidden }) }}</summary>
        <pre>{{ block.text }}</pre>
      </details>
      <pre v-else-if="block.kind === 'context'">{{ block.text }}</pre>
      <div v-else class="change">
        <pre
          class="before"
        ><del><span v-for="(part, j) of block.left" :key="j" :class="{ highlight: part.changed }">{{ part.text }}</span></del></pre>
        <pre
          class="after"
        ><ins><span v-for="(part, j) of block.right" :key="j" :class="{ highlight: part.changed }">{{ part.text }}</span></ins></pre>
      </div>
    </template>
  </div>
</template>

<style scoped>
.text-diff {
  container-type: inline-size;
  min-inline-size: 0;
  border: 1px solid var(--separator, var(--border));
}
pre {
  margin: 0;
  padding-inline: 0.75em;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font:
    0.875rem/1.65 ui-monospace,
    monospace;
  unicode-bidi: plaintext;
}
summary {
  cursor: pointer;
  text-align: center;
  padding: 0.4em;
  background: var(--fill, var(--muted));
}
.change {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.change pre {
  background: color-mix(in srgb, var(--tone) 10%, transparent);
}
.before {
  --tone: var(--danger, var(--destructive));
}
.after {
  --tone: var(--success, var(--primary));
}
ins,
del {
  text-decoration: none;
}
.before .highlight {
  text-decoration: line-through;
}
.after .highlight {
  text-decoration: underline;
}
.highlight {
  background: color-mix(in srgb, var(--tone) 22%, transparent);
}
@container (width < 42rem) {
  .change {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
