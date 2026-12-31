<script setup lang="ts">
import { computed, reactive, ref, toRaw, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Button,
  Checkbox,
  Form,
  FormItem,
  Input,
  InputNumber,
  Select,
  Space,
  Textarea,
} from 'ant-design-vue'
import { useScopedMutation } from '@stuhelper/vue-core'
import { saveEntry, useCatalogAccess, type Schema, type Entry, type Kind } from './api'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import NumericDraft from '../../shared/ui/NumericDraft.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import CatalogAlert from './CatalogAlert.vue'
import CatalogObjectSelect from './CatalogObjectSelect.vue'

const props = defineProps<{
  kind: Kind
  entry?: Entry
  structure: Schema['Structure']
  campuses: Schema['Campus'][]
  campus: string
  readCampus?: string
}>()
const emit = defineEmits<{ saved: []; reload: []; busy: [value: boolean] }>()
const { t } = useI18n()
const { manages } = useCatalogAccess()
const { entry, kind, structure, campuses } = props
const course = entry && 'course_code' in entry ? entry : undefined
const teacher = entry && 'title' in entry ? entry : undefined
const initialCampus =
  campuses.find((c) => c.slug === props.campus)?.id ?? (manages() ? undefined : campuses[0]?.id)
const unknown = ref(course?.credits == null)
const draft = reactive({
  name: entry?.name ?? '',
  aliases: [...(entry?.aliases ?? [])],
  campus: entry ? (entry.campus_id ?? undefined) : initialCampus,
  department: entry?.department_id ?? undefined,
  category: course?.category_id ?? undefined,
  nature: course?.nature_id ?? undefined,
  description: course?.description ?? teacher?.bio ?? '',
  code: course?.course_code ?? '',
  englishName: course?.english_name ?? '',
  credits: course?.credits ?? null,
  hours: course?.hours ?? undefined,
  teachers: [...(course?.teacher_ids ?? [])],
  former_codes: [...(course?.former_codes ?? [])],
  former_names: [...(course?.former_names ?? [])],
  title: teacher?.title ?? '',
  avatar: teacher?.avatar_url ?? '',
  homepage: teacher?.homepage_url ?? '',
  reason: '',
})
const tags =
  kind === 'course'
    ? { aliases: 'aliases', former_codes: 'formerCodes', former_names: 'formerNames' }
    : { aliases: 'aliases' }
function options(items: { id: string; name: string }[]) {
  return items.map((item) => ({ value: item.id, label: item.name }))
}
function snapshot() {
  return JSON.stringify({ ...draft, reason: undefined, unknown: unknown.value })
}
const validCredits = computed(
  () => unknown.value || (draft.credits != null && draft.credits >= 0 && draft.credits <= 100),
)
const baseline = snapshot()
const dirty = computed(() => !entry || snapshot() !== baseline)
const payload = () => ({
  kind,
  school: structure.slug,
  entry,
  draft: structuredClone(toRaw(draft)),
  unknown: unknown.value,
})
const { mutate, isPending, error } = useScopedMutation<ReturnType<typeof payload>>(
  async (http, input, key) => {
    await saveEntry(http, input.kind, input.school, input.entry, input.draft, input.unknown, key)
    emit('saved')
  },
)
watch(isPending, (value) => emit('busy', value))
function submit() {
  if (isPending.value) return
  if (!draft.name.trim() || !validCredits.value || !dirty.value) return
  mutate(payload())
}
</script>
<template>
  <Form layout="vertical" @submit.prevent="submit">
    <FormItem :label="t('page.catalog.name')" required html-for="entry-name">
      <Input
        id="entry-name"
        v-model:value="draft.name"
        name="name"
        required
        :maxlength="200"
        :disabled="isPending"
      />
    </FormItem>
    <FormItem :label="t('page.catalog.biography')" html-for="entry-description">
      <Textarea
        id="entry-description"
        v-model:value="draft.description"
        name="description"
        :rows="5"
        :maxlength="10000"
        :disabled="isPending"
      />
    </FormItem>
    <div class="grid gap-x-4 md:grid-cols-2">
      <FormItem :label="t('scope.campus')" html-for="entry-campus">
        <Select
          id="entry-campus"
          v-model:value="draft.campus"
          :options="options(campuses)"
          :allow-clear="manages()"
          :placeholder="t('catalog.unassigned')"
          :disabled="isPending"
          @keydown.esc="stopExpandedSelectEscape"
        />
      </FormItem>
      <FormItem :label="t('catalog.department')" html-for="entry-department">
        <Select
          id="entry-department"
          v-model:value="draft.department"
          :options="options(structure.departments)"
          show-search
          option-filter-prop="label"
          allow-clear
          :placeholder="t('catalog.unassigned')"
          :disabled="isPending"
          @keydown.esc="stopExpandedSelectEscape"
        />
      </FormItem>
      <template v-if="kind === 'course'">
        <FormItem :label="t('page.catalog.code')" html-for="entry-code">
          <Input
            id="entry-code"
            v-model:value="draft.code"
            name="course_code"
            :maxlength="100"
            :disabled="isPending"
          />
        </FormItem>
        <FormItem :label="t('catalog.englishName')" html-for="entry-english">
          <Input
            id="entry-english"
            v-model:value="draft.englishName"
            name="english_name"
            :maxlength="300"
            :disabled="isPending"
          />
        </FormItem>
        <FormItem :label="t('page.catalog.credits')" class="credits-field">
          <Space wrap>
            <NumericDraft
              :before="course?.credits"
              decimal
              :optional="unknown"
              id="entry-credits" aria-describedby="credits-hint"
              name="credits"
              :aria-label="t('page.catalog.credits')"
              v-model:value="draft.credits"
              :minimum="0"
              :maximum="100"
              :disabled="isPending || unknown"
            />
            <Checkbox v-model:checked="unknown" :disabled="isPending">{{
              t('page.catalog.creditsUnknown')
            }}</Checkbox>
          </Space>
          <p id="credits-hint" class="mt-2 mb-0 text-sm text-muted-foreground">{{ t('page.catalog.creditsHint') }}</p>
        </FormItem>
        <FormItem :label="t('catalog.hours')" html-for="entry-hours">
          <InputNumber
            id="entry-hours"
            v-model:value="draft.hours"
            name="hours"
            :min="0"
            :max="1000"
            :disabled="isPending"
          />
        </FormItem>
        <FormItem :label="t('catalog.category')" html-for="entry-category">
          <Select
            id="entry-category"
            v-model:value="draft.category"
            allow-clear
            :options="options(structure.categories)"
            :disabled="isPending"
            @keydown.esc="stopExpandedSelectEscape"
          />
        </FormItem>
        <FormItem :label="t('catalog.nature')" html-for="entry-nature">
          <Select
            id="entry-nature"
            v-model:value="draft.nature"
            allow-clear
            :options="options(structure.natures)"
            :disabled="isPending"
            @keydown.esc="stopExpandedSelectEscape"
          />
        </FormItem>
      </template>
      <template v-else>
        <FormItem :label="t('catalog.teacherTitle')" html-for="entry-title">
          <Input
            id="entry-title"
            v-model:value="draft.title"
            name="title"
            :maxlength="120"
            :disabled="isPending"
          />
        </FormItem>
        <FormItem :label="t('catalog.avatar')" html-for="entry-avatar">
          <Input
            id="entry-avatar"
            v-model:value="draft.avatar"
            name="avatar_url"
            type="url"
            :maxlength="2048"
            :disabled="isPending"
          />
        </FormItem>
        <FormItem :label="t('catalog.homepage')" html-for="entry-homepage">
          <Input
            id="entry-homepage"
            v-model:value="draft.homepage"
            name="homepage_url"
            type="url"
            :maxlength="2048"
            :disabled="isPending"
          />
        </FormItem>
      </template>
    </div>
    <FormItem v-if="kind === 'course'" :label="t('catalog.instructors')" html-for="entry-teachers">
      <CatalogObjectSelect
        input-id="entry-teachers"
        v-model="draft.teachers"
        kind="teacher"
        multiple
        :structure="structure"
        :campus="readCampus"
        :initial="course?.teachers"
        :disabled="isPending"
      />
    </FormItem>
    <FormItem
      v-for="(key, field) in tags"
      :key="field"
      :label="t('catalog.' + key)"
      :html-for="'entry-' + field"
    >
      <Select
        :id="'entry-' + field"
        v-model:value="draft[field]"
        mode="tags"
        :placeholder="t('catalog.tags')"
        :token-separators="[',']"
        :disabled="isPending"
        @keydown.esc="stopExpandedSelectEscape"
      />
    </FormItem>
    <ReasonInput v-model="draft.reason" />
    <CatalogAlert :error="error" :can-reload="!!entry" @reload="emit('reload')" />
    <Button
      class="mt-4"
      html-type="submit"
      type="primary"
      :loading="isPending"
      :disabled="!dirty || !draft.name.trim() || !validCredits"
      >{{ t('policies.save') }}</Button
    >
  </Form>
</template>
