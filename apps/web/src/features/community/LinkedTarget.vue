<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { HttpClient } from '@stuhelper/client-core'
import { useI18n } from 'vue-i18n'
import { useScopedQuery, errorCode } from '@stuhelper/vue-core'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { kinds } from './api'
const props = defineProps<{ school: string; kind: string; id: string; label?: string }>()
const emit = defineEmits<{ change: [kind: string, id: string] }>()
const { t } = useI18n()
const q = ref<string>()
const selected = ref<{ id: string; name: string }>()
watch(
  () => [props.school, props.kind],
  () => {
    selected.value = undefined
    q.value = undefined
  },
)
async function targets(
  api: ReturnType<HttpClient['forQuery']>,
  query: { q?: string; id?: string },
) {
  const path = { school: props.school }
  const kind = kinds.find((k) => k === props.kind)
  if (!path.school || !kind) return []
  const params = { path, query: { ...query, limit: query.id ? 1 : 20 } }
  if (kind === 'course')
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!.items
  if (kind === 'teacher')
    return (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!.items
  return (await api().GET('/api/v1/schools/{school}/resources', { params })).data!.items.map(
    (i) => ({ id: i.id, name: i.version.title }),
  )
}
const { data, error, refetch } = useScopedQuery(
  'community-targets',
  async (api) => (q.value === undefined ? [] : targets(api, { q: q.value || undefined })),
  () => [props.school, props.kind, q.value],
)
const known = computed(
  () => props.label || (selected.value?.id === props.id ? selected.value.name : ''),
)
const lookupID = computed(() => (known.value ? '' : props.id))
const lookup = useScopedQuery(
  'community-target',
  async (api) =>
    lookupID.value ? ((await targets(api, { id: lookupID.value }))[0]?.name ?? null) : null,
  () => [props.school, props.kind, lookupID.value],
)
function choose(id: string) {
  selected.value = data.value?.find((r) => r.id === id)
  emit('change', props.kind, id)
}
</script>
<template>
  <div class="fields">
    <label class="field"
      >{{ t('community.link') }}
      <AppSelect
        class="select"
        name="linked-kind"
        :model-value="kind"
        @update:model-value="emit('change', $event, '')"
      >
        <option value="">{{ t('common.notSpecified') }}</option>
        <option v-for="k in kinds" :key="k" :value="k">{{ t('search.kinds.' + k) }}</option>
      </AppSelect></label
    >
    <label v-if="kind" class="field"
      >{{ t('search.kinds.' + kind) }}
      <AppSelect
        remote
        class="select"
        name="linked-id"
        :model-value="id"
        :selected-label="
          known ||
          lookup.data.value ||
          t(lookup.isPending.value ? 'common.loading' : 'common.unknown')
        "
        @search="q = $event"
        @update:model-value="choose"
      >
        <option value="">{{ t('common.choose') }}</option>
        <option v-for="r in data" :key="r.id" :value="r.id">{{ r.name }}</option>
      </AppSelect></label
    >
    <ErrorNotice
      v-if="lookup.error.value"
      :code="errorCode(lookup.error.value)"
      @retry="lookup.refetch()"
    />
    <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
  </div>
</template>
