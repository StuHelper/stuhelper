<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useScopedQuery, errorCode } from '@stuhelper/vue-core'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { kinds } from './api'
const props = defineProps<{ school: string; kind: string; id: string; label?: string }>()
const emit = defineEmits<{ change: [kind: string, id: string] }>()
const { t } = useI18n()
const q = ref<string>()
const selected = ref('')
watch(
  () => [props.school, props.kind],
  () => {
    selected.value = ''
    q.value = undefined
  },
)
const { data, error, refetch } = useScopedQuery(
  'community-targets',
  async (api) => {
    const path = { school: props.school }
    const kind = kinds.find((k) => k === props.kind)
    if (!path.school || !kind || q.value === undefined) return []
    const params = { path, query: { q: q.value || undefined, limit: 20 } }
    if (kind === 'course')
      return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!.items
    if (kind === 'teacher')
      return (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!.items
    return (await api().GET('/api/v1/schools/{school}/resources', { params })).data!.items.map(
      (i) => ({ id: i.id, name: i.version.title }),
    )
  },
  () => [props.school, props.kind, q.value],
)
function choose(id: string) {
  selected.value = data.value?.find((r) => r.id === id)?.name ?? ''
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
        :selected-label="selected || label || id"
        @search="q = $event"
        @update:model-value="choose"
      >
        <option value="">{{ t('common.choose') }}</option>
        <option v-for="r in data" :key="r.id" :value="r.id">{{ r.name }}</option>
      </AppSelect></label
    >
    <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
  </div>
</template>
