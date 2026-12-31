<script setup lang="ts">
import CampusSelect from '../../shared/ui/CampusSelect.vue'
import WikiSectionFilter from '../wiki/WikiSectionFilter.vue'
import { useSchoolScope } from '@stuhelper/vue-core'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Form, FormItem, Input, Select } from 'ant-design-vue'
import { violationCategories } from './violationCategories'
import { taskStates } from './moderationRows'
import { useDirectModeration, type Schema, type ModerationFilter } from './api'
const school = useSchoolScope()
const adapter = useDirectModeration()

const props = defineProps<{
  mode: 'queue' | 'content'
  campus?: string
  ready: boolean
  locked: boolean
  kinds: Schema['KindSpec'][]
  modules: string[]
}>()
const filters = defineModel<ModerationFilter>('filters', { required: true })
const emit = defineEmits<{ submit: [] }>()
const { t, te } = useI18n()
const moduleOptions = computed(() =>
  props.modules.map((value) => {
    const key = `page.moderation.modules.${value}`
    return { value, label: te(key) ? t(key) : value }
  }),
)
const stateOptions = computed(() =>
  (props.mode === 'queue' ? taskStates : adapter.states).map((value) => ({
    value,
    label: t(
      props.mode === 'queue'
        ? `page.moderation.taskState.${value}`
        : `page.moderation.state.${value}`,
    ),
  })),
)
const contentKindOptions = computed(() =>
  (props.mode === 'queue'
    ? props.kinds
        .filter((k) => !filters.value.module || filters.value.module === k.module)
        .map((k) => k.kind)
    : adapter.kinds
  ).map((value) => ({
    value,
    label: t(
      props.mode === 'queue'
        ? `page.moderation.taskKind.${value}`
        : `page.moderation.kind.${value}`,
    ),
  })),
)
</script>

<template>
  <Card :bordered="false">
    <Form
      layout="inline"
      class="moderation-filters flex flex-wrap gap-y-3"
      @submit.prevent="!locked && emit('submit')"
    >
      <CampusSelect :campus="campus" :module="mode === 'queue' ? filters.module : adapter.module" :disabled="locked" />
      <FormItem
        v-if="mode === 'queue' && moduleOptions.length > 0"
        :label="t('page.moderation.module')"
        html-for="moderationview-field-module"
      >
        <Select
          id="moderationview-field-module"
          v-model:value="filters.module"
          @change="
            () => {
              filters.content_kind = ''
              filters.group_id = ''
              emit('submit')
            }
          "
          class="w-full md:w-40"
          :disabled="locked"
          :options="[{ value: '', label: t('page.common.all') }, ...moduleOptions]"
        />
      </FormItem>
      <FormItem v-if="mode === 'queue' && filters.module === 'wiki' && school" :label="t('wiki.section')">
        <WikiSectionFilter v-model="filters.group_id" :school="school" :campus="campus" :disabled="locked" @change="emit('submit')" />
      </FormItem>
      <FormItem :label="t('page.common.status')" html-for="moderationview-field-1">
        <Select
          id="moderationview-field-1"
          v-model:value="filters.state"
          @change="emit('submit')"
          class="w-full md:w-40"
          :disabled="locked"
          :options="[{ value: '', label: t('page.common.all') }, ...stateOptions]"
        />
      </FormItem>
      <FormItem :label="t('page.moderation.contentKind')" html-for="moderationview-field-2">
        <Select
          id="moderationview-field-2"
          v-model:value="filters.content_kind"
          @change="emit('submit')"
          class="w-full md:w-36"
          :disabled="locked"
          :options="[{ value: '', label: t('page.common.all') }, ...contentKindOptions]"
        />
      </FormItem>
      <FormItem
        v-if="mode === 'queue'"
        :label="t('page.moderation.category')"
        html-for="moderationview-field-category"
      >
        <Select
          id="moderationview-field-category"
          v-model:value="filters.category"
          @change="emit('submit')"
          class="w-full md:w-44"
          show-search
          option-filter-prop="label"
          :disabled="locked"
          :options="[
            { value: '', label: t('page.common.all') },
            ...violationCategories.map((value) => ({
              value,
              label: t(`page.moderation.categories.${value}`),
            })),
          ]"
        />
      </FormItem>
      <FormItem :label="t('page.common.keyword')" html-for="moderationview-field-4">
        <Input
          id="moderationview-field-4"
          name="q"
          v-model:value="filters.q"
          allow-clear
          :maxlength="160"
          :disabled="locked"
        />
      </FormItem>
      <FormItem class="moderation-filters-wide">
        <Button type="primary" html-type="submit" :disabled="locked || !ready">
          {{ t('page.common.search') }}
        </Button>
      </FormItem>
    </Form>
  </Card>
</template>

<style scoped>
.moderation-filters-wide :deep(.ant-form-item-control) {
  min-inline-size: 0;
}

@media (max-width: 767px) {
  .moderation-filters {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr));
    gap: 0.75rem;
  }

  .moderation-filters > :deep(.ant-form-item) {
    min-inline-size: 0;
    margin-block-end: 0;
  }

  .moderation-filters-wide {
    grid-column: 1 / -1;
  }
}
</style>
