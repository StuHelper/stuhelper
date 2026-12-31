<script setup lang="ts">
import { retryPages } from '../../shared/editing'
import { computed, ref, watch } from 'vue'
import { useDebouncedValue } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Button, Select } from 'ant-design-vue'
import { useCatalogAccess, useCatalogPages, type Entry, type Kind, type Schema } from './api'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import CatalogAlert from './CatalogAlert.vue'

const props = defineProps<{
  inputId?: string
  disabled?: boolean
  kind: Kind
  campus?: string
  multiple?: boolean
  exclude?: string
  initial?: Schema['TeacherRef'][]
  structure?: Schema['Structure']
  reviewSchool?: string
}>()
const model = defineModel<string | string[]>()
const emit = defineEmits<{ select: [entry?: Entry]; labels: [labels: Record<string, string>] }>()
const { t } = useI18n()
const { manages } = useCatalogAccess()
const text = ref('')
const department = ref<string>()
const search = useDebouncedValue(() => text.value.trim(), {
  delay: 200, resetOn: () => [props.kind, props.campus, props.structure?.slug, props.reviewSchool, department.value],
})
const { pages, rows } = useCatalogPages({
  kind: () => props.kind,
  reviewSchool: () => props.reviewSchool,
  query: () => ({
    department_id: department.value,
    campus: props.campus || undefined,
    q: search.value || undefined,
    status: 'active',
  }),
})
const departments = computed(() => pages.data.value?.pages[0]?.facets?.departments ?? [])
const known = ref(new Map<string, Schema['TeacherRef'] | Entry>())
watch(
  () => [props.initial, rows.value] as const,
  ([initial, loaded]) => {
    const next = new Map(known.value)
    for (const teacher of initial ?? []) if (!next.has(teacher.id)) next.set(teacher.id, teacher)
    for (const entry of loaded) next.set(entry.id, entry)
    known.value = next
  },
  { immediate: true },
)
const options = computed(() => {
  const entries = new Map<string, Schema['TeacherRef'] | Entry>()
  for (const entry of rows.value) {
    const campus = props.structure?.campuses.find((c) => c.id === entry.campus_id)
    if (entry.id !== props.exclude && (props.reviewSchool || props.multiple || manages(campus?.slug)))
      entries.set(entry.id, entry)
  }
  const selectedIds = Array.isArray(model.value) ? model.value : model.value ? [model.value] : []
  for (const id of selectedIds) {
    const cached = known.value.get(id)
    if (cached && id !== props.exclude) entries.set(id, cached)
  }
  if (!search.value) {
    for (const teacher of props.initial ?? []) {
      if (teacher.id !== props.exclude) entries.set(teacher.id, teacher)
    }
  }
  return [...entries.values()].map((item) => ({
    value: item.id,
    label: [item.name, item.short_code].filter(Boolean).join(' · '),
  }))
})
function scroll(event: UIEvent) {
  const list = event.target as HTMLElement
  if (
    list.scrollTop + list.clientHeight >= list.scrollHeight - 20 &&
    pages.hasNextPage.value &&
    !pages.isFetching.value
  )
    void pages.fetchNextPage()
}
function onChange(value: unknown) {
  const id = typeof value === 'string' ? value : ''
  const item = known.value.get(id)
  if (Array.isArray(value)) {
    emit('labels', Object.fromEntries(value.map(key => [key, known.value.get(key)?.name ?? key])))
  }
  emit('select', item && 'revision' in item ? item : undefined)
}
</script>
<template>
  <div>
    <Select v-if="reviewSchool && kind === 'teacher' && (department || departments.length)"
      v-model:value="department" allow-clear class="mb-2 w-full" :disabled="disabled" :placeholder="t('catalog.department')"
      :options="departments.map(item => ({ value: item.id, label: item.name }))" />
    <Select
      :id="inputId"
      class="w-full"
      :disabled="disabled"
      @keydown.esc="stopExpandedSelectEscape"
      v-model:value="model"
      show-search
      allow-clear
      :filter-option="false"
      :loading="pages.isFetching.value"
      :mode="multiple ? 'multiple' : undefined"
      :options="options"
      :placeholder="t('catalog.choose')"
      @search="text = $event"
      @popup-scroll="scroll"
      @change="onChange"
    />
    <Button v-if="reviewSchool && pages.hasNextPage.value" size="small" :loading="pages.isFetching.value"
      @click="pages.fetchNextPage()">{{ t('page.common.loadMore') }}</Button>
    <CatalogAlert :error="pages.error.value" read @reload="retryPages(pages)" />
  </div>
</template>
