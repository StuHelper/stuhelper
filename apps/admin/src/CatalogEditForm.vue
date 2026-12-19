<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Checkbox, Input, InputNumber, Select, Textarea } from 'ant-design-vue'
import { useScopedMutation } from '@stuhelper/vue-core'
import { useCatalogAccess, type Schema, type Entry, type Kind } from './catalog'
import ReasonInput from './ReasonInput.vue'
import CatalogAlert from './CatalogAlert.vue'
import CatalogPicker from './CatalogPicker.vue'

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
  credits: course?.credits ?? undefined,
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
  return JSON.stringify({
    name: draft.name,
    aliases: draft.aliases,
    campus: draft.campus,
    department: draft.department,
    category: draft.category,
    nature: draft.nature,
    description: draft.description,
    code: draft.code,
    englishName: draft.englishName,
    credits: draft.credits,
    unknown: unknown.value,
    hours: draft.hours,
    teachers: draft.teachers,
    former_codes: draft.former_codes,
    former_names: draft.former_names,
    title: draft.title,
    avatar: draft.avatar,
    homepage: draft.homepage,
  })
}
const baseline = snapshot()
const dirty = computed(() => !entry || snapshot() !== baseline)
const draftKey = ref(crypto.randomUUID())
const { mutate, isPending, error } = useScopedMutation<void>(async (http) => {
  const api = http.api()
  const school = structure.slug
  const header = { 'Idempotency-Key': draftKey.value }
  const common = {
    name: draft.name.trim(),
    aliases: draft.aliases,
    campus_id: draft.campus ?? null,
    department_id: draft.department ?? null,
    reason: draft.reason.trim() || undefined,
  }
  if (kind === 'course') {
    const body = {
      ...common,
      description: draft.description,
      english_name: draft.englishName,
      course_code: draft.code,
      credits: unknown.value ? null : draft.credits,
      hours: draft.hours ?? null,
      teacher_ids: draft.teachers,
      category_id: draft.category ?? null,
      nature_id: draft.nature ?? null,
      former_codes: draft.former_codes,
      former_names: draft.former_names,
    }
    if (entry)
      await api.PATCH('/api/v1/admin/schools/{school}/courses/{id}', {
        params: { path: { school, id: entry.id } },
        body: { ...body, revision: entry.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/courses', {
        params: { path: { school }, header },
        body: { ...body, status: 'active' },
      })
  } else {
    const body = {
      ...common,
      bio: draft.description,
      title: draft.title,
      avatar_url: draft.avatar,
      homepage_url: draft.homepage,
    }
    if (entry)
      await api.PATCH('/api/v1/admin/schools/{school}/teachers/{id}', {
        params: { path: { school, id: entry.id } },
        body: { ...body, revision: entry.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/teachers', {
        params: { path: { school }, header },
        body: { ...body, status: 'active' },
      })
  }
  draftKey.value = crypto.randomUUID()
  emit('saved')
})
watch(isPending, (value) => emit('busy', value))
function submit() {
  if (isPending.value) return
  if (!draft.name.trim() || (!unknown.value && draft.credits == null) || !dirty.value) return
  mutate()
}
</script>
<template>
  <form class="stack catalog-form" @submit.prevent="submit">
    <label
      >{{ t('catalog.name')
      }}<Input v-model:value="draft.name" name="name" required :maxlength="200"
    /></label>
    <label
      >{{ t('catalog.description')
      }}<Textarea v-model:value="draft.description" name="description" :rows="4" :maxlength="10000"
    /></label>
    <div class="catalog-fields">
      <label
        >{{ t('scope.campus')
        }}<Select
          v-model:value="draft.campus"
          :options="options(campuses)"
          :allow-clear="manages()"
          :placeholder="t('catalog.unassigned')"
      /></label>
      <label
        >{{ t('catalog.department')
        }}<Select
          v-model:value="draft.department"
          :options="options(structure.departments)"
          show-search
          option-filter-prop="label"
          allow-clear
          :placeholder="t('catalog.unassigned')"
      /></label>
      <template v-if="kind === 'course'">
        <label
          >{{ t('catalog.courseCode')
          }}<Input v-model:value="draft.code" name="course_code" :maxlength="100"
        /></label>
        <label
          >{{ t('catalog.englishName')
          }}<Input v-model:value="draft.englishName" name="english_name" :maxlength="300"
        /></label>
        <label
          >{{ t('catalog.category')
          }}<Select
            v-model:value="draft.category"
            allow-clear
            :options="options(structure.categories)"
        /></label>
        <label
          >{{ t('catalog.nature')
          }}<Select v-model:value="draft.nature" allow-clear :options="options(structure.natures)"
        /></label>
        <div class="row">
          <label
            >{{ t('catalog.credits')
            }}<InputNumber
              v-model:value="draft.credits"
              name="credits"
              :disabled="unknown"
              :min="0"
              :max="100"
          /></label>
          <Checkbox v-model:checked="unknown">{{ t('catalog.unknown') }}</Checkbox>
        </div>
        <label
          >{{ t('catalog.hours')
          }}<InputNumber v-model:value="draft.hours" name="hours" :min="0" :max="1000"
        /></label>
      </template>
      <template v-else>
        <label
          >{{ t('catalog.teacherTitle')
          }}<Input v-model:value="draft.title" name="title" :maxlength="120"
        /></label>
        <label
          >{{ t('catalog.avatar')
          }}<Input v-model:value="draft.avatar" name="avatar_url" type="url" :maxlength="2048"
        /></label>
        <label
          >{{ t('catalog.homepage')
          }}<Input v-model:value="draft.homepage" name="homepage_url" type="url" :maxlength="2048"
        /></label>
      </template>
    </div>
    <label v-if="kind === 'course'"
      >{{ t('catalog.instructors') }}
      <CatalogPicker
        v-model="draft.teachers"
        kind="teacher"
        multiple
        :structure="structure"
        :campus="readCampus"
        :initial="course?.teachers"
      />
    </label>
    <label v-for="(key, field) in tags" :key="field"
      >{{ t('catalog.' + key) }}
      <Select
        v-model:value="draft[field]"
        mode="tags"
        :placeholder="t('catalog.tags')"
        :token-separators="[',']"
      />
    </label>
    <ReasonInput v-model="draft.reason" />
    <CatalogAlert :error="error" :can-reload="!!entry" @reload="emit('reload')" />
    <Button
      html-type="submit"
      type="primary"
      :loading="isPending"
      :disabled="!dirty || !draft.name.trim() || (!unknown && draft.credits == null)"
      >{{ t('policies.save') }}</Button
    >
  </form>
</template>
