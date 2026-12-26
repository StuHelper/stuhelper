<script setup lang="ts">
import AppSelect from '../../shared/ui/AppSelect.vue'
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { allowsModeration, HttpError, wikiGroup } from '@stuhelper/client-core'
import { useRuntime, useErrorText, useScopedMutation } from '@stuhelper/vue-core'
import TextDiffView from '@stuhelper/vue-core/diff'
import PageHeader from '../../shared/ui/PageHeader.vue'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import { useToast } from '../../shared/ui/toast'
import type { Schema } from '../../shared/school'
import { useDirectory, useWorkspace } from './api'
import { wikiPath } from './paths'
import WikiMarkdown from './WikiMarkdown.vue'
import WikiProposal from './WikiProposal.vue'

const props = defineProps<{ school: string; code: string }>()
const { t } = useI18n()
const { http, principal, denialEpoch, client } = useRuntime()
const router = useRouter()
const toast = useToast()
const errorText = useErrorText()
const { tree, sections, label, campuses } = useDirectory()
const work = useWorkspace(() => props.school)
const hasDraft = computed(() =>
  work.data.value?.items.find((item) => item.short_code === code.value && item.draft_id),
)
const section = ref('')
const campus = ref('')
const parent = ref('')
const code = ref(props.code)
const path = () => ({ school: props.school, short_code: code.value })
const context = shallowRef<Schema['WikiEditContext']>()
const draft = shallowRef<Schema['WikiDraft']>()
const form = reactive({ title: '', slug: '', markdown: '', summary: '' })
const busy = ref(false)
const uploading = ref(false)
const review = ref(false)
const conflict = ref(false)
const staleDraft = ref(false)
const editorVersion = ref(0)
const deleting = ref(false)
const failure = ref('')
const lifetime = new AbortController()
const { signal } = lifetime
onBeforeUnmount(() => lifetime.abort())
const mode = computed(() => (code.value ? context.value?.edit_mode : work.data.value?.edit_mode))
const editable = computed(
  () =>
    !principal.value?.closure_effective_at &&
    (code.value ? context.value?.can_edit : mode.value && mode.value !== 'read_only'),
)
const direct = computed(() =>
  code.value
    ? context.value?.can_direct_publish
    : mode.value === 'trusted_publish' &&
      !!section.value &&
      allowsModeration(
        principal.value,
        'wiki.edit.trusted',
        {
          school: props.school,
          campus: campuses.value.find((c) => c.id === campus.value)?.slug,
          module: 'wiki',
        },
        wikiGroup(section.value),
      ),
)
const canSubmit = computed(
  () =>
    !busy.value &&
    !uploading.value &&
    !staleDraft.value &&
    !!form.title.trim() &&
    !!form.markdown.trim() &&
    !!form.summary.trim() &&
    (code.value ? context.value?.can_submit_review || (direct.value && !review.value) : !!section.value),
)
const route = useRoute()
const proposal = computed(() => {
  const items = work.data.value?.items.filter((item) => item.short_code === code.value && item.submission_id)
  return (
    items?.find((item) => item.submission_id === route.query.proposal)?.submission_id ??
    context.value?.pending?.id ??
    items?.[0]?.submission_id
  )
})
const locked = computed(() => busy.value || uploading.value || staleDraft.value)
watch(
  sections,
  (items) => {
    if (!section.value) section.value = items[0]?.id || ''
  },
  { immediate: true },
)
watch(direct, () => {
  review.value = false
})
watch(
  denialEpoch,
  () => {
    context.value = draft.value = undefined
    failure.value = errorText('forbidden')
  },
  { flush: 'sync' },
)

async function load(keepText = false, afterWithdrawal = false) {
  const { data } = await http.api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/edit-context', {
    params: { path: path() },
    signal,
  })
  signal.throwIfAborted()
  const latest = data!
  const previous = context.value
  context.value = latest
  if (keepText) {
    conflict.value =
      !afterWithdrawal ||
      conflict.value ||
      latest.revision?.id !== previous?.revision?.id ||
      latest.page_revision !== previous?.page_revision
    if (
      draft.value &&
      (draft.value.id !== latest.draft?.id || draft.value.revision !== latest.draft.revision)
    )
      throw new HttpError(409, 'wiki_draft_changed')
    return
  }
  editorVersion.value++
  draft.value = latest.draft
  const source = latest.draft || latest.revision
  Object.assign(form, {
    title: source?.title ?? '',
    slug: source?.slug ?? '',
    markdown: latest.draft ? (latest.draft.markdown ?? '') : latest.markdown,
    summary: latest.draft?.summary ?? '',
  })
  conflict.value = !!latest.draft && latest.draft.base_revision_id !== (latest.revision?.id ?? null)
  staleDraft.value = false
}

async function run(fn: () => Promise<void>) {
  if (busy.value || uploading.value) return
  busy.value = true
  failure.value = ''
  try {
    await fn()
  } catch (err) {
    if (signal.aborted) return
    if (err instanceof HttpError && ['wiki_base_changed', 'wiki_page_changed'].includes(err.code)) {
      try {
        await load(true)
        return
      } catch (refreshError) {
        err = refreshError
      }
    }
    staleDraft.value = err instanceof HttpError && err.code === 'wiki_draft_changed'
    failure.value = errorText(err)
  } finally {
    busy.value = false
  }
}
if (code.value && !principal.value?.closure_effective_at) void run(() => load())
function retry() {
  if (work.error.value || !code.value || principal.value?.closure_effective_at) void work.refetch()
  else void run(() => load())
}
const create = useScopedMutation<Schema['CreatePageInputBody'], Schema['WikiCreated']>(
  async (http, body, key) =>
    (
      await http.api().POST('/api/v1/schools/{school}/wiki/pages', {
        params: { path: { school: props.school }, header: { 'Idempotency-Key': key } },
        body,
        signal,
      })
    ).data!,
)
const startDraft = useScopedMutation<string, Schema['WikiDraft']>(
  async (http, short_code, key) =>
    (
      await http.api().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/drafts', {
        params: { path: { school: props.school, short_code }, header: { 'Idempotency-Key': key } },
        signal,
      })
    ).data!,
)
const submit = useScopedMutation<Schema['SubmitInputBody'], Schema['WikiChange']>(
  async (http, body, key) =>
    (
      await http.api().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/submissions', {
        params: { path: path(), header: { 'Idempotency-Key': key } },
        body,
        signal,
      })
    ).data!,
)
function invalidate() {
  for (const name of ['wiki-workspace', 'wiki-tree', 'wiki-page', 'wiki-entries', 'wiki-history'])
    void client.invalidateQueries({ queryKey: [name] })
}
function afterWithdraw() {
  invalidate()
  if (!principal.value?.closure_effective_at) void run(() => load(true, true))
}
async function persist() {
  if (!code.value) {
    const result = await create.mutateAsync({
      ...form,
      section_id: section.value,
      campus_id: campus.value || undefined,
      parent_id: parent.value || undefined,
    })
    signal.throwIfAborted()
    code.value = result.page.short_code
    draft.value = result.draft
    await load()
    return
  }
  let current = draft.value
  if (!current) {
    const result = await startDraft.mutateAsync(code.value)
    signal.throwIfAborted()
    if (result.revision !== 1) throw new HttpError(409, 'wiki_draft_changed')
    current = result
    if (result.base_revision_id !== (context.value?.revision?.id ?? null)) {
      draft.value = result
      throw new HttpError(409, 'wiki_base_changed')
    }
  }
  const rebase = conflict.value ? context.value?.revision?.id : undefined
  if (
    !rebase &&
    Object.entries(form).every(([k, value]) => (current[k as keyof typeof form] ?? '') === value)
  ) {
    draft.value = current
    return
  }
  const { data } = await http.api().PUT('/api/v1/schools/{school}/wiki/me/drafts/{id}', {
    params: { path: { school: props.school, id: current.id } },
    body: { ...form, expected_draft_revision: current.revision, rebase_revision_id: rebase },
    signal,
  })
  signal.throwIfAborted()
  draft.value = data
}
async function save() {
  await persist()
  invalidate()
  conflict.value = false
  toast(t('wiki.saved'))
  if (!props.code) await router.replace(wikiPath(props.school, code.value) + '/edit')
}
async function send() {
  const request_review = !direct.value || review.value
  if (!code.value || draft.value) await persist()
  const latest = context.value!
  const result = await submit.mutateAsync({
    base_revision_id: latest.revision?.id ?? null,
    expected_page_revision: latest.page_revision,
    request_review,
    ...(draft.value ? { draft_id: draft.value.id, expected_draft_revision: draft.value.revision } : form),
  })
  signal.throwIfAborted()
  invalidate()
  draft.value = undefined
  if (result.state === 'published') await router.replace(wikiPath(props.school, code.value))
  else {
    toast(t('academic.editor.pending'))
    if (!props.code) await router.replace(wikiPath(props.school, code.value) + '/edit')
    else await load()
  }
}
async function remove() {
  deleting.value = false
  const id = draft.value?.id ?? hasDraft.value?.draft_id
  if (!id) return
  await http.api().DELETE('/api/v1/schools/{school}/wiki/me/drafts/{id}', {
    params: { path: { school: props.school, id } },
    signal,
  })
  signal.throwIfAborted()
  invalidate()
  await router.replace(wikiPath(props.school, context.value?.revision ? code.value : undefined))
}
</script>

<template>
  <div class="stack-lg">
    <PageHeader
      :title="t(code ? 'wiki.edit' : 'wiki.new')"
      :back="wikiPath(school, context?.revision ? code : undefined)"
      :back-label="t('wiki.title')"
    >
      <p v-if="mode" class="subtle">
        {{ t('wiki.' + mode) }} · {{ t('wiki.' + (context?.protection || 'open')) }}
      </p>
    </PageHeader>
    <p v-if="failure || work.error.value" role="alert">
      {{ failure || errorText(work.error.value) }}
      <button type="button" class="btn" @click="retry">
        {{ t('wiki.reload') }}
      </button>
    </p>
    <WikiProposal
      v-if="proposal"
      :key="proposal"
      :school="school"
      :id="proposal"
      @changed="afterWithdraw"
    />
    <p v-if="busy && !mode" role="status">{{ t('common.loading') }}</p>
    <p v-if="mode && !editable">{{ t('wiki.read_only') }}</p>
    <form v-if="editable" class="stack" :inert="busy" @submit.prevent="canSubmit && run(send)">
      <div v-if="!code" class="fields">
        <label class="field"
          >{{ t('wiki.section') }}
          <AppSelect v-model="section" class="input" name="section" required>
            <option v-for="s in sections" :key="s.id" :value="s.id">{{ label(s) }}</option>
          </AppSelect>
        </label>
        <label class="field"
          >{{ t('catalog.campus') }}
          <AppSelect v-model="campus" class="input" name="campus">
            <option value="">{{ t('wiki.schoolWide') }}</option>
            <option v-for="c in campuses" :key="c.id" :value="c.id">{{ c.name }}</option>
          </AppSelect>
        </label>
        <label class="field"
          >{{ t('wiki.parent') }}
          <AppSelect v-model="parent" class="input" name="parent">
            <option value="">—</option>
            <option v-for="p in tree.data.value?.pages" :key="p.id" :value="p.id">{{ p.title }}</option>
          </AppSelect>
        </label>
      </div>
      <div class="fields">
        <label class="field"
          >{{ t('wiki.article')
          }}<input v-model="form.title" class="input" name="title" maxlength="200" required
        /></label>
        <label class="field"
          >{{ t('wiki.slug')
          }}<input v-model="form.slug" class="input" name="slug" maxlength="96" pattern="[a-z0-9][a-z0-9\-]*"
        /></label>
      </div>
      <div :class="{ merging: conflict }">
        <section v-if="conflict && context" class="stack-sm" data-testid="wiki-conflict">
          <h2>{{ t('wiki.merge') }}</h2>
          <p>
            {{ context.revision?.title }} · {{ context.revision?.slug }} ·
            {{ t('wiki.' + context.protection) }}
          </p>
          <TextDiffView :before="context.markdown" :after="form.markdown" />
        </section>
        <WikiMarkdown
          :key="editorVersion"
          v-model="form.markdown"
          v-model:uploading="uploading"
          :school="school"
          :code="code"
          :busy="busy"
          :base="context?.revision?.id"
          :draft="draft"
        />
      </div>
      <label class="field"
        >{{ t('wiki.summary')
        }}<input v-model="form.summary" class="input" maxlength="300" name="summary" required
      /></label>
      <template v-if="direct">
        <p role="status">{{ t('wiki.hold') }}</p>
        <label
          ><input v-model="review" type="checkbox" name="request_review" />
          {{ t('wiki.requestReview') }}</label
        >
      </template>
      <div class="row">
        <button type="button" class="btn" :disabled="locked || (!code && !section)" @click="run(save)">
          {{ t('academic.editor.saveDraft') }}
        </button>
        <button type="submit" class="btn btn-primary" :disabled="!canSubmit">
          {{ t(conflict ? 'common.retryOriginal' : direct && !review ? 'wiki.publish' : 'wiki.review') }}
        </button>
      </div>
    </form>
    <button
      v-if="draft || (!context && hasDraft)"
      type="button"
      class="btn btn-danger"
      :disabled="locked"
      @click="deleting = true"
    >
      {{ t('me.deleteDraft') }}
    </button>
    <ConfirmDialog
      :open="deleting"
      :title="t('me.deleteDraft')"
      danger
      @cancel="deleting = false"
      @confirm="run(remove)"
    />
  </div>
</template>

<style scoped>
.fields {
  display: grid;
  gap: 1rem;
  grid-template-columns: repeat(auto-fit, minmax(min(15rem, 100%), 1fr));
}
.fields > *,
.merging > * {
  min-inline-size: 0;
}
.merging {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 1rem;
}
.merging section {
  overflow: auto;
  max-height: 70vh;
}
@media (max-width: 1100px) {
  .merging {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
