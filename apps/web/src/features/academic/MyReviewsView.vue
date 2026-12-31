<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useScopedMutation, useFormat, errorCode } from '@stuhelper/vue-core'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import MeLayout from '../account/MeLayout.vue'
import { useReviewAPI, useDrafts, useMyReviews, useSchools, type Draft, type Review } from './api'
import RowMore from '../../shared/ui/RowMore.vue'
import { ChevronRight, Trash2 } from 'lucide-vue-next'
import { stateTone } from './presentation'
import ReviewEditor from './ReviewEditor.vue'
import { useDraftExpiry } from './draftExpiry'

const { t } = useI18n()
const format = useFormat()
const route = useRoute()
const router = useRouter()
const { remaining } = useDraftExpiry()
const api = useReviewAPI()
const { data: schools } = useSchools()
const schoolNames = computed(() => new Map(schools.value?.map((s) => [s.slug, s.name])))
const drafts = useDrafts()
const entries = useMyReviews()
const editing = shallowRef<Draft>()
const removing = shallowRef<Draft>()
const success = ref('')
const tab = computed({
  get: () => (route.query.tab === 'drafts' ? 'drafts' : 'entries'),
  set: (tab: string) =>
    void router.replace({ query: { ...route.query, tab: tab === 'drafts' ? tab : undefined } }),
})
watch(tab, () => {
  editing.value = undefined
})
const tabs = computed(() => [
  { value: 'entries', label: t('me.reviewTabs.entries') },
  { value: 'drafts', label: t('me.reviewTabs.drafts') },
])
const shownRows = computed(() =>
  tab.value === 'drafts'
    ? (drafts.data.value?.pages.flatMap((page) => page.items) ?? []).map((draft) => ({
        kind: 'draft' as const,
        draft,
        target: draft.target_name.trim(),
      }))
    : (entries.data.value?.pages.flatMap((page) => page.items) ?? []).map((review) => ({
        kind: 'review' as const,
        review,
      })),
)
const rows = computed(() => (tab.value === 'drafts' ? drafts : entries))
const write = useScopedMutation<string>(async (_, id) => {
  await api.removeDraft(id)
  removing.value = undefined
  await api.invalidate()
})
function replyPreview(body: string) {
  const text = body.replace(/\s+/g, ' ').trim()
  return text.length > 80 ? text.slice(0, 80) + '…' : text
}
function edited(review: Review) {
  editing.value = undefined
  success.value = t(
    review.state === 'published' ? 'academic.editor.published' : 'academic.editor.pending',
  )
  tab.value = 'entries'
}
</script>

<template>
  <MeLayout :title="t('me.reviews')">
    <div class="stack">
      <TabBar v-model="tab" :tabs="tabs" :label="t('me.reviews')" id-prefix="my-reviews" />
      <div
        id="my-reviews-panel"
        role="tabpanel"
        :aria-labelledby="`my-reviews-tab-${tab}`"
        class="stack"
      >
        <p v-if="success" class="notice notice-success" role="status">
          {{ success }}
        </p>
        <ReviewEditor
          v-if="editing"
          :key="editing.id"
          :kind="editing.kind"
          :target-id="editing.target_id"
          :school-id="editing.school"
          :parent-id="editing.parent_id"
          :target-kind="editing.target_kind"
          :draft="editing"
          :leave-query="['tab']"
          @submitted="edited"
          @cancel="editing = undefined"
        />

        <template v-else>
          <PagedState
            :status="rows.isError.value ? 'error' : rows.isPending.value ? 'loading' : 'ready'"
            :error="errorCode(rows.error.value)"
            :count="shownRows.length"
            :next="rows.data.value?.pages.at(-1)?.next_cursor ?? ''"
            :appending="rows.isFetchingNextPage.value"
            :append-error="rows.isFetchNextPageError.value"
            :empty-text="t(`me.reviewEmpty.${tab}`)"
            @retry="rows.refetch()"
            @more="rows.fetchNextPage()"
          >
            <ul class="rows own-rows">
              <li v-for="row in shownRows" :key="row.kind === 'review' ? row.review.id : row.draft.id">
                <div v-if="row.kind === 'review'" class="row-item">
                  <div class="row-main">
                    <div class="row-heading">
                      <StatusTag v-if="row.review.kind === 'reply'" tone="info">
                        {{ t('academic.kind.reply') }}
                      </StatusTag>
                      <RouterLink
                        class="row-title ugc"
                        dir="auto"
                        :to="`/me/reviews/${encodeURIComponent(row.review.id)}`"
                      >
                        {{
                          row.review.title ||
                          (row.review.kind === 'reply' ? replyPreview(row.review.body) : '') ||
                          t('academic.editor.untitled')
                        }}
                      </RouterLink>
                    </div>
                    <p class="row-meta">
                      <bdi class="wrap">{{ row.review.target_name }}</bdi>
                      <bdi v-if="row.review.term_name">{{ row.review.term_name }}</bdi>
                      <span v-if="row.review.published_at" class="optional">
                        {{ format.date(row.review.published_at) }}
                      </span>
                      <span>
                        <StatusTag :tone="stateTone(row.review.state)">
                          {{ t(`academic.state.${row.review.state}`) }}
                        </StatusTag>
                      </span>
                    </p>
                  </div>
                  <ChevronRight class="chevron" aria-hidden="true" />
                </div>
                <div v-else-if="row.kind === 'draft'" class="row-item">
                  <div class="row-main">
                    <span class="row-title ugc" dir="auto">
                      {{ row.draft.payload.title || t('academic.editor.untitled') }}
                    </span>
                    <p class="row-meta">
                      <bdi class="wrap">{{
                        t('academic.draft.context', {
                          school: schoolNames.get(row.draft.school) ?? row.draft.school,
                          target: row.target || t('academic.draft.targetUnavailable'),
                        })
                      }}</bdi>
                    </p>
                    <details v-if="!row.target && row.draft.payload.body" class="small">
                      <summary>{{ t('academic.editor.body') }}</summary>
                      <p class="prewrap ugc" dir="auto">{{ row.draft.payload.body }}</p>
                    </details>
                    <p class="row-meta">
                      <span>{{ t(`academic.kind.${row.draft.kind}`) }}</span>
                      <span :class="{ urgent: row.draft.withdrawn }">
                        {{ t(row.draft.withdrawn ? 'me.draftWithdrawn' : 'me.draftNormal') }}
                      </span>
                      <span v-if="row.draft.withdrawn && row.draft.expires_at" class="urgent wrap">
                        {{ remaining(row.draft.expires_at) }}
                      </span>
                    </p>
                  </div>
                  <div class="row-end">
                    <button
                      v-if="row.target"
                      class="btn btn-sm btn-primary"
                      type="button"
                      :disabled="write.isPending.value"
                      @click="editing = row.draft"
                    >
                      {{ t('me.continueEditing') }}
                    </button>
                    <RowMore
                      v-if="!row.draft.withdrawn"
                      :label="
                        t('browse.moreActionsFor', {
                          p0: row.draft.payload.title || t('academic.editor.untitled'),
                        })
                      "
                      :items="[
                        {
                          label: t('me.deleteDraft'),
                          icon: Trash2,
                          action: () => {
                            if (!write.isPending.value) removing = row.draft
                          },
                        },
                      ]"
                    />
                  </div>
                </div>
              </li>
            </ul>
          </PagedState>
        </template>
      </div>
    </div>

    <ConfirmDialog
      :open="!!removing"
      :title="t('me.deleteDraft')"
      :message="t('me.deleteDraftConfirm')"
      danger
      :busy="write.isPending.value"
      :error="write.error.value ? errorCode(write.error.value) : ''"
      :uncertain="false"
      @confirm="removing && write.mutate(removing.id)"
      @cancel="removing = undefined"
    />
  </MeLayout>
</template>
<style scoped>
.row-heading { display: flex; flex-wrap: wrap; align-items: baseline; gap: .375rem; min-width: 0; }
.urgent { color: var(--warning); font-weight: 550; }
</style>
