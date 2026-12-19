<script setup lang="ts">
import { Check } from 'lucide-vue-next'
import { computed, ref, useId } from 'vue'

// Collapse long lists while keeping checked and marked choices visible.
// Multiple selection uses an array. Single selection uses one value.
// A check and accent fill identify selected items.
// The corner mark stays independent of the selected state.
type Option = { value: string; label: string; marked?: boolean }
const props = defineProps<{ label: string; options: Option[]; disabled?: boolean; limit?: number; moreLabel?: string; compact?: boolean; multiple?: boolean; markLabel?: string; hideLegend?: boolean }>()
const model = defineModel<string | string[]>({ required: true })
const name = useId()
const expanded = ref(false)
const selected = (value: string) => (Array.isArray(model.value) ? model.value.includes(value) : model.value === value)
const collapsed = computed(() => !!props.limit && !expanded.value && props.options.length > props.limit)
const visible = computed(() => {
  if (!collapsed.value) return props.options
  const head = props.options.slice(0, props.limit)
  return [...head, ...props.options.slice(props.limit).filter((item) => selected(item.value) || item.marked)]
})
function toggle(value: string, checked: boolean) {
  if (!props.multiple) {
    model.value = value
    return
  }
  const current = Array.isArray(model.value) ? model.value : []
  // Keep the option order so the saved selection does not depend on click order.
  const next = new Set(checked ? [...current, value] : current.filter((item) => item !== value))
  model.value = props.options.map((item) => item.value).filter((item) => next.has(item)).concat(current.filter((item) => next.has(item) && !props.options.some((o) => o.value === item)))
}
</script>

<template>
  <fieldset
    class="choice-group"
    :class="{ compact }"
    :disabled="disabled"
  >
    <!-- A form row that already shows the label keeps the legend for screen readers only. -->
    <legend :class="{ 'visually-hidden': hideLegend }">
      {{ label }}
    </legend>
    <div class="choice-options">
      <label
        v-for="item in visible"
        :key="item.value"
        class="choice"
        :class="{ chosen: selected(item.value), marked: item.marked }"
      >
        <input
          :type="multiple ? 'checkbox' : 'radio'"
          :name="name"
          :value="item.value"
          :checked="selected(item.value)"
          @change="toggle(item.value, ($event.target as HTMLInputElement).checked)"
        >
        <Check
          v-if="selected(item.value)"
          class="check-icon"
          aria-hidden="true"
        />
        <span>{{ item.label }}</span>
        <span
          v-if="item.marked && markLabel"
          class="mark-tag"
        >{{ markLabel }}</span>
      </label>
      <button
        v-if="collapsed"
        class="choice more"
        type="button"
        @click="expanded = true"
      >
        {{ moreLabel }}
      </button>
    </div>
  </fieldset>
</template>

<style scoped>
.choice-group { display: grid; gap: .5rem; }
.choice-group legend { margin-block-end: .5rem; color: var(--label-2); font-size: .8125rem; font-weight: 500; }
.choice-options { display: flex; flex-wrap: wrap; gap: .375rem; }
/* Reserve room for corner marks between rows. */
.choice-options:has(.mark-tag) { row-gap: .875rem; padding-block-start: .6875rem; }
.choice { position: relative; display: inline-flex; align-items: center; min-height: 36px; padding: .25rem .875rem; border: 0; border-radius: var(--pill); background: var(--fill); color: var(--label); font: inherit; font-size: .875rem; cursor: pointer; transition: transform .25s var(--spring); }
.choice:hover { background: var(--fill-strong); }
.choice:active { transform: scale(.95); }
.choice input { position: absolute; opacity: 0; pointer-events: none; }
.choice:focus-within, .more:focus-visible { outline: 3px solid color-mix(in srgb, var(--accent-fill) 55%, transparent); outline-offset: 2px; }
.choice.chosen { gap: .3125rem; padding-inline-start: .625rem; background: light-dark(var(--accent-fill), color-mix(in srgb, var(--accent-fill) 90%, black)); color: var(--on-accent); font-weight: 550; }
.check-icon { flex: none; width: 1rem; height: 1rem; stroke-width: 2.75; }
.mark-tag { position: absolute; inset-block-start: -.625rem; inset-inline-start: 0; padding: 0 .3125rem; border-radius: var(--pill); background: light-dark(#e3f5e8, #12361f); color: var(--success); box-shadow: inset 0 0 0 .5px currentColor; font-size: .6875rem; font-weight: 600; line-height: 1.4; white-space: nowrap; pointer-events: none; }
.more { background: transparent; color: var(--accent); }
/* Compact filters scroll horizontally with the label on the same row. */
.compact { display: flex; align-items: center; gap: .625rem; min-width: 0; }
.compact legend { float: inline-start; flex: none; margin: 0; }
.compact .choice-options { flex-wrap: nowrap; min-width: 0; overflow-x: auto; scrollbar-width: none; padding-block: 3px; }
.compact .choice { flex: none; min-height: 30px; padding-block: .125rem; font-size: .8125rem; }
fieldset:disabled .choice { opacity: .5; cursor: default; }
@media (pointer: coarse) { .choice { min-height: 42px; } }
</style>
