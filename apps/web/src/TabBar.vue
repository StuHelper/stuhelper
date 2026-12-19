<script setup lang="ts">
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { direction } from '@stuhelper/i18n'

const props = defineProps<{
  tabs: { value: string; label: string }[]
  label: string
  modelValue: string
}>()
defineEmits<{ 'update:modelValue': [value: string] }>()
const { locale } = useI18n()
const container = ref<HTMLElement>()
const thumb = ref({ width: 0, offset: 0 })
const sliding = ref(false)
const fadeStart = ref(false)
const fadeEnd = ref(false)
let observer: ResizeObserver | undefined
let slideTimer: ReturnType<typeof setTimeout> | undefined

function measureFade() {
  const el = container.value
  if (!el) return
  const offset = Math.abs(el.scrollLeft)
  fadeStart.value = offset > 2
  fadeEnd.value = offset + el.clientWidth < el.scrollWidth - 2
}

function measure() {
  const root = container.value
  if (!root) return
  const active = root.querySelector<HTMLElement>('[data-state="active"]')
  if (!active || active.offsetWidth === 0) {
    thumb.value = { width: 0, offset: 0 }
    measureFade()
    return
  }
  thumb.value = { width: active.offsetWidth, offset: active.offsetLeft }
  const bar = root.getBoundingClientRect()
  const box = active.getBoundingClientRect()
  if (box.left < bar.left + 24) root.scrollLeft -= bar.left + 24 - box.left
  else if (box.right > bar.right - 24) root.scrollLeft += box.right - (bar.right - 24)
  measureFade()
}

watch(
  () => props.modelValue,
  () => {
    sliding.value = true
    if (slideTimer) clearTimeout(slideTimer)
    slideTimer = setTimeout(() => {
      sliding.value = false
    }, 450)
  },
)
watch([() => props.modelValue, () => props.tabs, locale], () => void nextTick(measure), {
  flush: 'post',
})

onMounted(() => {
  void nextTick(() => {
    measure()
    void document.fonts?.ready.then(measure)
    if (!container.value || typeof ResizeObserver === 'undefined') return
    observer = new ResizeObserver(measure)
    observer.observe(container.value)
    for (const button of container.value.querySelectorAll<HTMLElement>('[role="tab"]')) {
      observer.observe(button)
    }
  })
})
onBeforeUnmount(() => {
  observer?.disconnect()
  if (slideTimer) clearTimeout(slideTimer)
})
</script>
<template>
  <TabsRoot
    :dir="direction(locale)"
    :model-value="modelValue"
    activation-mode="automatic"
    class="tabs-root"
    @update:model-value="$emit('update:modelValue', String($event))"
  >
    <TabsList as-child>
      <div
        ref="container"
        class="tabs"
        :class="{ 'fade-start': fadeStart, 'fade-end': fadeEnd }"
        :aria-label="label"
        @scroll.passive="measureFade"
      >
        <span
          v-show="thumb.width"
          class="tab-thumb"
          aria-hidden="true"
          :style="{
            width: thumb.width + 'px',
            insetInlineStart: 'auto',
            left: 0,
            transform: 'translateX(' + thumb.offset + 'px)',
            transition: sliding ? undefined : 'none',
          }"
        />
        <TabsTrigger v-for="tab in tabs" :key="tab.value" :value="tab.value" class="tab">
          {{ tab.label }}
        </TabsTrigger>
      </div>
    </TabsList>
    <slot name="filters" />
    <TabsContent :value="modelValue" class="stack tab-panel"><slot /></TabsContent>
  </TabsRoot>
</template>
<style scoped>
.tabs-root {
  display: grid;
  justify-items: stretch;
  gap: 1rem;
  min-width: 0;
  max-width: 100%;
}
.tabs-root > .tabs {
  justify-self: start;
}
.tab-panel {
  min-width: 0;
}
.tab-panel[hidden] {
  display: none;
}
</style>
