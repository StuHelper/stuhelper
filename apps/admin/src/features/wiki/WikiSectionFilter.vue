<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Select } from 'ant-design-vue'
import { queueGrant, wikiSectionName } from '@stuhelper/client-core'
import { useRuntime } from '@stuhelper/vue-core'
import { useWikiSections } from './api'

const props = defineProps<{ school: string; campus?: string; disabled?: boolean }>()
const group = defineModel<string>()
const emit = defineEmits<{ change: [] }>()
const { principal } = useRuntime()
const { locale, t } = useI18n()
const sections = useWikiSections(() => props.school)
const options = computed(() => {
  const grants =
    principal.value?.grants.filter(
      (g) =>
        queueGrant(g) &&
        (g.school === '*' || g.school === props.school) &&
        (!props.campus || g.campus === '*' || g.campus === props.campus) &&
        (g.module === '*' || g.module === 'wiki'),
    ) ?? []
  const all = principal.value?.is_super_admin || grants.some((g) => g.group_id === '*')
  const names = new Map(
    grants.filter((g) => g.group_id !== '*').map((g) => [g.group_id, t('wiki.section')]),
  )
  if (all && group.value?.startsWith('wiki.')) names.set(group.value, t('wiki.section'))
  for (const item of sections.data.value ?? []) {
    const key = 'wiki.' + item.id
    if (all || names.has(key)) names.set(key, wikiSectionName(item, locale.value) || t('wiki.section'))
  }
  return [
    { value: '', label: t('page.common.all') },
    ...Array.from(names, ([value, label]) => ({ value, label })),
  ]
})
</script>

<template>
  <Select
    data-testid="wiki-section-filter"
    class="min-w-48"
    :aria-label="t('wiki.section')"
    :value="group || ''"
    :options="options"
    :loading="sections.isFetching.value"
    :disabled="disabled"
    show-search
    option-filter-prop="label"
    @change="
      (value) => {
        group = String(value)
        emit('change')
      }
    "
  />
</template>
