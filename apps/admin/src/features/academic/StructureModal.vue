<script setup lang="ts">
import { reactive, watch } from 'vue'
import { Alert, Button, Input, InputNumber, Modal, Select, Textarea } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import { saveStructure, type StructureKind, type StructureRow } from './api'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import CatalogAlert from './CatalogAlert.vue'

const props = defineProps<{
  kind: StructureKind
  row?: StructureRow
  school: string
  formKey: number
  missing?: boolean
}>()
const emit = defineEmits<{ close: []; reload: [] }>()
const { t } = useI18n()
const { client } = useRuntime()
const form = reactive({
  name: '',
  slug: '',
  code: '',
  shortName: '',
  englishName: '',
  description: '',
  starts_on: '',
  ends_on: '',
  order: 0,
  status: 'active' as 'active' | 'inactive',
  reason: '',
})
function fill(row?: StructureRow) {
  form.name = row?.name ?? ''
  form.slug = row && 'slug' in row ? row.slug : ''
  form.code = row && 'code' in row ? row.code : ''
  form.shortName = row && 'short_name' in row ? row.short_name : ''
  form.englishName = row && 'english_name' in row ? row.english_name : ''
  form.description = row && 'description' in row ? row.description : ''
  form.starts_on = row && 'starts_on' in row ? row.starts_on : ''
  form.ends_on = row && 'ends_on' in row ? row.ends_on : ''
  form.order = row && 'sort_order' in row ? row.sort_order : 0
  form.status = row?.status === 'inactive' ? 'inactive' : 'active'
  form.reason = ''
}
fill(props.row)
watch(
  () => props.formKey,
  () => {
    reset()
    fill(props.row)
  },
)
const payload = () => ({
  kind: props.kind,
  school: props.school,
  row: props.row,
  form: { ...form },
})
const { mutate, isPending, error, reset } = useScopedMutation<ReturnType<typeof payload>>(
  async (http, input, key) => {
    await saveStructure(http, input.kind, input.school, input.row, input.form, key)
    const queries = input.kind === 'term' ? ['admin-terms'] : ['admin-schools', 'admin-structure']
    await Promise.all(queries.map((name) => client.invalidateQueries({ queryKey: [name] })))
    emit('close')
  },
)
function submit() {
  if (isPending.value || !form.name.trim()) return
  mutate(payload())
}
</script>
<template>
  <Modal
    open
    :footer="null"
    :mask-closable="false"
    :closable="!isPending"
    :keyboard="!isPending"
    :title="t(row ? 'catalog.edit' : 'catalog.create', { kind: t('catalog.' + kind) })"
    @cancel="!isPending && emit('close')"
  >
    <form
      class="flex flex-col gap-3 [&_label]:grid [&_label]:gap-1 [&_label]:text-muted-foreground [&_.ant-select]:w-full"
      @submit.prevent="submit"
    >
      <Alert v-if="missing" type="warning" show-icon :message="t('catalog.entryGone')" />
      <label v-if="kind === 'school' || kind === 'campus'"
        >{{ t('catalog.slug') }}
        <Input
          v-model:value="form.slug"
          name="slug"
          required
          :disabled="!!row"
          :minlength="kind === 'school' ? 2 : 1"
          :maxlength="48"
          pattern="[a-z0-9][a-z0-9\-]*"
        />
      </label>
      <label
        >{{ t('catalog.name')
        }}<Input v-model:value="form.name" name="name" required :maxlength="200"
      /></label>
      <label v-if="kind === 'school' || kind === 'campus'"
        >{{ t('catalog.shortName')
        }}<Input v-model:value="form.shortName" name="short_name" :maxlength="100"
      /></label>
      <label v-if="kind === 'school' || kind === 'department' || kind === 'term'"
        >{{ t('catalog.code')
        }}<Input v-model:value="form.code" name="code" :maxlength="64" :required="kind === 'term'"
      /></label>
      <template v-if="kind === 'term'">
        <label
          >{{ t('catalog.starts_on')
          }}<Input type="date" name="starts_on" required v-model:value="form.starts_on"
        /></label>
        <label
          >{{ t('catalog.ends_on')
          }}<Input
            type="date"
            name="ends_on"
            required
            :min="form.starts_on"
            v-model:value="form.ends_on"
        /></label>
      </template>
      <template v-if="kind === 'school'">
        <label
          >{{ t('catalog.englishName')
          }}<Input v-model:value="form.englishName" name="english_name" :maxlength="300"
        /></label>
        <label
          >{{ t('catalog.description')
          }}<Textarea
            v-model:value="form.description"
            name="description"
            :rows="3"
            :maxlength="10000"
        /></label>
      </template>
      <label v-if="kind === 'category' || kind === 'nature'"
        >{{ t('catalog.order')
        }}<InputNumber v-model:value="form.order" name="sort_order" :precision="0"
      /></label>
      <label
        >{{ t('catalog.status')
        }}<Select
          v-model:value="form.status"
          :options="
            ['active', 'inactive'].map((value) => ({ value, label: t('catalog.' + value) }))
          "
      /></label>
      <ReasonInput v-model="form.reason" />
      <CatalogAlert :error="error" :can-reload="!!row" @reload="emit('reload')" />
      <div class="flex gap-2">
        <Button
          type="primary"
          html-type="submit"
          :loading="isPending"
          :disabled="!form.name.trim()"
          >{{ t('policies.save') }}</Button
        >
        <Button :disabled="isPending" @click="emit('close')">{{ t('common.cancel') }}</Button>
      </div>
    </form>
  </Modal>
</template>
