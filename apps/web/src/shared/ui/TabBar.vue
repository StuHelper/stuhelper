<script setup lang="ts" generic="T extends string">
import { TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { nextTick, onBeforeUnmount, onMounted, ref, useSlots, watch } from 'vue'
import { useEdgeFade } from '../composables/edgeFade'

// Segmented control backed by reka-ui Tabs primitives with sliding thumb indicator and edge fades.
// Callers may either slot `reka-ui` `<TabsContent>` panels directly inside `<TabBar>` (sharing the
// same `<TabsRoot>` for native WAI-ARIA trigger/panel wiring) or use `<TabBar>` standalone with
// `idPrefix` + `panelId` (forwarded onto `<TabsTrigger as-child><button>`).
const props = withDefaults(defineProps<{ tabs: { value: T; label: string }[]; label: string; idPrefix: string; panelId?: string }>(), { panelId: undefined })
const model = defineModel<T>({ required: true })
const slots = useSlots()
const container = ref<HTMLElement>()
const thumb = ref({ width: 0, offset: 0 })
const sliding = ref(false)
const fade = useEdgeFade(container)
let observer: ResizeObserver | undefined

function measure() {
  const root = container.value
  if (!root) return
  const active = root.querySelector<HTMLElement>('[data-state="active"]')
  if (!active) {
    thumb.value = { width: 0, offset: 0 }
    return
  }
  thumb.value = { width: active.offsetWidth, offset: active.offsetLeft }
  const bar = root.getBoundingClientRect()
  const box = active.getBoundingClientRect()
  if (box.left < bar.left + 24) root.scrollLeft -= bar.left + 24 - box.left
  else if (box.right > bar.right - 24) root.scrollLeft += box.right - (bar.right - 24)
  fade.measure()
}

let slideTimer: number | undefined
watch(model, () => {
  sliding.value = true
  window.clearTimeout(slideTimer)
  slideTimer = window.setTimeout(() => { sliding.value = false }, 450)
})
watch([model, () => props.tabs], () => void nextTick(measure))

onMounted(() => {
  void nextTick(() => {
    measure()
    if (!container.value || typeof ResizeObserver === 'undefined') return
    observer = new ResizeObserver(measure)
    observer.observe(container.value)
    for (const button of container.value.querySelectorAll<HTMLElement>('[role="tab"]')) {
      observer.observe(button)
    }
  })
})
onBeforeUnmount(() => {
  window.clearTimeout(slideTimer)
  observer?.disconnect()
})
</script>

<template>
  <TabsRoot
    class="tabs-root"
    :class="{ 'tabs-root-with-panels': !!slots.default }"
    :model-value="model"
    activation-mode="automatic"
    @update:model-value="(val) => { model = String(val) as T }"
  >
    <TabsList as-child>
      <div
        ref="container"
        class="tabs"
        :class="{ 'fade-start': fade.start.value, 'fade-end': fade.end.value }"
        :aria-label="label"
        @scroll.passive="fade.measure"
      >
        <span
          v-show="thumb.width"
          class="tab-thumb"
          aria-hidden="true"
          :style="{ width: `${thumb.width}px`, insetInlineStart: 'auto', left: 0, transform: `translateX(${thumb.offset}px)`, transition: sliding ? undefined : 'none' }"
        />
        <template v-if="slots.default">
          <TabsTrigger
            v-for="tab in tabs"
            :key="tab.value"
            :value="tab.value"
            class="tab"
            @click="model = tab.value"
          >
            {{ tab.label }}
          </TabsTrigger>
        </template>
        <template v-else>
          <TabsTrigger
            v-for="tab in tabs"
            :key="tab.value"
            :value="tab.value"
            as-child
          >
            <button
              :id="`${idPrefix}-tab-${tab.value}`"
              type="button"
              class="tab"
              :aria-controls="panelId ?? `${idPrefix}-panel`"
              @click="model = tab.value"
            >
              {{ tab.label }}
            </button>
          </TabsTrigger>
        </template>
      </div>
    </TabsList>
    <slot />
  </TabsRoot>
</template>

<style scoped>
.tabs-root { display: grid; justify-items: start; min-width: 0; max-width: 100%; }
.tabs-root-with-panels { justify-items: stretch; gap: 1rem; }
.tabs-root-with-panels > .tabs { justify-self: start; }
</style>
