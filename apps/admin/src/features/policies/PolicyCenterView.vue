<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Input, Select, TabPane, Tabs, Tag } from 'ant-design-vue'
import { Save } from 'lucide-vue-next'
import { jsonValue, errorCode, useErrorText, useSchoolScope, useRuntime } from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { covers, schoolScope } from '../../shared/scope'
import PolicySaveModal from './PolicySaveModal.vue'
import PolicyValueInput from './PolicyValueInput.vue'
import { usePolicies, type Policy } from './api'
import { usePolicyDrafts } from './usePolicyDrafts'

const { t } = useI18n()
const { principal } = useRuntime()
const school = useSchoolScope()
const { list, save } = usePolicies()
const { data, error, refetch } = list
const { drafts, original, sync, isDirty, boundsError } = usePolicyDrafts(data)
const searchFilter = ref('')
const moduleFilter = ref<string>()
const moduleOf = (p: Policy) => p.key.split('.')[0]
const modules = computed(() => [...new Set(data.value?.map(moduleOf))])
const filteredDescriptors = computed(() => {
  const text = searchFilter.value.trim().toLowerCase()
  return (
    data.value?.filter(
      (p) =>
        (!moduleFilter.value || moduleOf(p) === moduleFilter.value) &&
        [p.key, t(p.title), t(p.description)].some((s) => s.toLowerCase().includes(text)),
    ) ?? []
  )
})
const canReadGlobal = computed(
  () =>
    principal.value?.is_super_admin ||
    principal.value?.grants.some(
      (g) => g.permission === 'platform.policies.read' && covers(g, schoolScope()),
    ),
)
const scope = (desc: Policy) => (desc.school ? school.value : '')
const writable = (desc: Policy) =>
  !!principal.value?.is_super_admin ||
  !!principal.value?.grants.some(
    (g) => g.permission === 'platform.policies.manage' && covers(g, schoolScope(scope(desc))),
  )
const target = ref<Policy | null>(null)
const reason = ref('')
const success = ref('')
const conflict = computed(() => errorCode(save.error.value) === 'conflict')
const busy = computed(() => save.isPending.value || list.isFetching.value)
function openSaveModal(desc: Policy) {
  save.reset()
  reason.value = ''
  success.value = ''
  target.value = original[desc.key]
}
async function reloadAfterConflict() {
  const previous = target.value
  const result = await refetch()
  if (!previous || previous !== target.value || result.error) return
  const latest = result.data?.find((p) => p.key === previous.key)
  if (latest) {
    sync(latest, true)
    target.value = latest
    save.reset()
  }
}
function confirmSave() {
  const desc = target.value
  if (!desc || !writable(desc) || busy.value || conflict.value || boundsError(desc)) return
  const { key, revision } = desc
  save.mutate(
    {
      key,
      body: {
        value: jsonValue(drafts[key]),
        school: scope(desc),
        expected_revision: revision,
        reason: reason.value.trim() || undefined,
      },
    },
    {
      onSuccess: async () => {
        target.value = null
        success.value = key
        const result = await refetch()
        const latest = result.data?.find((p) => p.key === key)
        if (latest && !result.error) sync(latest)
      },
    },
  )
}
watch(error, (value) => {
  if (value) target.value = null
})
const errorText = useErrorText()
</script>
<template>
  <AdminPage :title="t('policyCenter.title')" :description="t('policyCenter.description')">
    <template v-if="school" #extra>
      <div class="flex items-center gap-1.5">
        <Button v-if="canReadGlobal" size="small" :disabled="busy" @click="school = ''">
          {{ t('policyCenter.scope.global') }}
        </Button>
        <Tag color="blue">
          {{ t('policyCenter.scope.school', { school }) }}
        </Tag>
      </div>
    </template>
    <Tabs active-key="policies">
      <TabPane key="policies" :tab="t('policyCenter.tabs.policies')">
        <div class="flex flex-col gap-3">
          <LoadState
            :status="error ? 'error' : data ? 'ready' : 'loading'"
            :error="error ? errorCode(error) : ''"
            @retry="refetch()"
          >
            <div class="flex flex-wrap items-center gap-2">
              <Input
                v-model:value="searchFilter"
                :placeholder="t('policyCenter.searchPlaceholder')"
                allow-clear
                class="sm:w-72!"
              />
              <Select
                v-model:value="moduleFilter"
                allow-clear
                :placeholder="t('policyCenter.moduleFilter')"
                class="w-48"
                :options="modules.map((m) => ({ label: m, value: m }))"
              />
            </div>
            <div class="grid gap-3">
              <Card
                v-for="desc in filteredDescriptors"
                :key="desc.key"
                :bordered="false"
                class="policy-card"
                :data-testid="desc.key"
              >
                <div class="flex flex-wrap items-start justify-between gap-3">
                  <div class="min-w-0 flex-1 basis-72 [overflow-wrap:anywhere]">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="font-medium text-foreground">{{ t(desc.title) }}</span>
                      <Tag>{{ moduleOf(desc) }}</Tag>
                      <Tag :color="scope(desc) ? 'purple' : 'blue'">{{
                        scope(desc) || t('scope.global')
                      }}</Tag>
                      <Tag v-if="scope(desc) && desc.configured == null">{{
                        t('policyCenter.scope.global')
                      }}</Tag>
                      <span class="text-xs text-muted-foreground"
                        >{{ desc.key }} · r{{ original[desc.key].revision }}</span
                      >
                    </div>
                    <p class="mb-2 mt-1 text-xs text-muted-foreground">{{ t(desc.description) }}</p>
                    <PolicyValueInput
                      v-model="drafts[desc.key]"
                      :current="original[desc.key].effective"
                      :desc="desc"
                      :error="boundsError(desc)"
                      :disabled="!writable(desc) || busy"
                      @update:model-value="success = ''"
                    />
                  </div>
                  <div v-if="writable(desc)" class="flex max-w-full flex-wrap items-center gap-2">
                    <span v-if="success === desc.key" role="status">{{ t('policies.saved') }}</span>
                    <Button
                      type="primary"
                      size="small"
                      class="!inline-flex !h-auto min-h-6 max-w-full items-center gap-1 !whitespace-normal"
                      :disabled="!isDirty(desc) || !!boundsError(desc) || busy"
                      :data-testid="'policy-save-' + desc.key"
                      @click="openSaveModal(desc)"
                    >
                      <Save class="size-3.5 shrink-0" aria-hidden="true" /><span>{{
                        t('page.common.save')
                      }}</span>
                    </Button>
                  </div>
                </div>
              </Card>
            </div>
          </LoadState>
        </div>
      </TabPane>
    </Tabs>
    <PolicySaveModal
      v-model:reason="reason"
      :target="target"
      :before="target?.effective"
      :after="target && drafts[target.key]"
      :busy="busy"
      :conflict="conflict"
      :error="
        conflict
          ? t('policyCenter.errors.conflict')
          : save.error.value
            ? errorText(save.error.value)
            : ''
      "
      @reload="reloadAfterConflict"
      @cancel="target = null"
      @confirm="confirmSave"
    />
  </AdminPage>
</template>
