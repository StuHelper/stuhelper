<script setup lang="ts">
import QuickModeration from '../moderation/QuickModeration.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { KeyRound, Plus, Users } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useDebouncedValue } from '@stuhelper/vue-core'
import { useActiveSchool } from '../../shared/school'
import { usePageFilters } from '../../shared/pageFilters'
import { useToast } from '../../shared/ui/toast'
import PageHeader from '../../shared/ui/PageHeader.vue'
import SchoolPicker from '../academic/SchoolPicker.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import TagInput from '../../shared/ui/TagInput.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import {
  groupKinds,
  groupPath,
  joinModes,
  useCreateGroup,
  useJoinByInvite,
  useMyGroups,
  useSchoolGroups,
  visibilities,
  type Group,
} from './api'
import './groups.css'

const { t } = useI18n()
const router = useRouter()
const toast = useToast()
const { school, schools, profile } = useActiveSchool()
const slug = computed(() => school.value?.slug ?? '')

const viewTab = ref<'school' | 'mine'>('school')
const tabs = computed(() => [
  { value: 'school' as const, label: t('groups.tabs.directory') },
  { value: 'mine' as const, label: t('groups.tabs.mine') },
])

const { values: f, replace } = usePageFilters(['campus', 'kind', 'q'] as const)
const searchQuery = useDebouncedValue(() => f.value.q, {
  resetOn: () => [slug.value, f.value.campus, f.value.kind],
})
const selectedKind = computed<Group['kind'] | undefined>(() =>
  groupKinds.find((k) => k === f.value.kind),
)

const browse = useSchoolGroups(
  () => (viewTab.value === 'school' ? slug.value : ''),
  () => ({
    campus: f.value.campus || undefined,
    kind: selectedKind.value,
    q: searchQuery.value || undefined,
  }),
)
const mine = useMyGroups(() => viewTab.value === 'mine')

const activeFeed = computed(() => (viewTab.value === 'school' ? browse : mine))
const rows = computed(() => activeFeed.value.data.value?.pages.flatMap((p) => p.items) ?? [])
const nextCursor = computed(() => {
  const pages = activeFeed.value.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})
const listStatus = computed(() => {
  if (activeFeed.value.error.value) return 'error' as const
  if (activeFeed.value.isPending.value) return 'loading' as const
  return 'ready' as const
})

const createOpen = ref(false)
const inviteOpen = ref(false)
const form = ref({
  campus_id: '',
  kind: 'study' as Group['kind'],
  name: '',
  description: '',
  tags: [] as string[],
  join_mode: 'open' as Group['join_mode'],
  visibility: 'school' as Group['visibility'],
  member_limit: 200,
})
const inviteCode = ref('')

const createGroup = useCreateGroup()
const joinByInvite = useJoinByInvite()

watch(slug, () => {
  createOpen.value = false
  createGroup.reset()
})
watch(
  () => form.value.visibility,
  (vis) => {
    if (vis === 'members_only') form.value.join_mode = 'invite_only'
  },
)

function openCreate() {
  createGroup.reset()
  form.value = {
    campus_id: '',
    kind: 'study',
    name: '',
    description: '',
    tags: [],
    join_mode: 'open',
    visibility: 'school',
    member_limit: 200,
  }
  createOpen.value = true
}

function openInvite() {
  joinByInvite.reset()
  inviteCode.value = ''
  inviteOpen.value = true
}

const onCreated = (rec: { short_code: string }) => {
  createOpen.value = false
  toast(t('groups.created'))
  void router.push(groupPath(rec.short_code))
}

function submitCreate() {
  if (!slug.value || createGroup.isPending.value || !Number.isInteger(form.value.member_limit) ||
    form.value.member_limit < 2 || form.value.member_limit > 2000) return
  createGroup.mutate(
    {
      school: slug.value,
      body: {
        campus_id: form.value.campus_id || undefined,
        kind: form.value.kind,
        name: form.value.name.trim(),
        description: form.value.description.trim() || undefined,
        tags: [...form.value.tags],
        join_mode: form.value.visibility === 'members_only' ? 'invite_only' : form.value.join_mode,
        visibility: form.value.visibility,
        member_limit: form.value.member_limit,
      },
    },
    { onSuccess: onCreated },
  )
}

function retryCreate() {
  const vars = createGroup.variables.value
  if (vars && !createGroup.isPending.value) createGroup.mutate(vars, { onSuccess: onCreated })
}

const onJoined = (res: { short_code: string }) => {
  inviteOpen.value = false
  inviteCode.value = ''
  toast(t('groups.joined'))
  void router.push(groupPath(res.short_code))
}

function submitInvite() {
  const code = inviteCode.value.trim()
  if (!code || joinByInvite.isPending.value) return
  joinByInvite.mutate({ code }, { onSuccess: onJoined })
}

function retryInvite() {
  const vars = joinByInvite.variables.value
  if (vars && !joinByInvite.isPending.value) joinByInvite.mutate(vars, { onSuccess: onJoined })
}

function stateTone(state: Group['state']) {
  if (state === 'published') return 'success' as const
  if (state === 'pending') return 'warning' as const
  if (state === 'hidden' || state === 'removed') return 'danger' as const
  return 'neutral' as const
}
</script>

<template>
  <div class="groups-page appear">
    <PageHeader :title="t('groups.title')">
      <template #actions>
        <SchoolPicker v-if="school" :school="school" :options="schools.data.value ?? []" />
        <button class="btn" type="button" @click="openInvite">
          <KeyRound aria-hidden="true" />{{ t('groups.joinByInvite') }}
        </button>
        <button v-if="school" class="btn btn-primary" type="button" @click="openCreate">
          <Plus aria-hidden="true" />{{ t('groups.new') }}
        </button>
      </template>
    </PageHeader>

    <ErrorNotice
      v-if="schools.error.value || profile.error.value"
      :code="errorCode(schools.error.value || profile.error.value)"
      @retry="
        () => {
          schools.refetch()
          profile.refetch()
        }
      "
    />

    <TabBar v-model="viewTab" :tabs="tabs" :label="t('groups.title')" id-prefix="groups-view" />

    <div
      id="groups-view-panel"
      role="tabpanel"
      :aria-labelledby="'groups-view-tab-' + viewTab"
      class="list-stack"
    >
      <div v-if="viewTab === 'school' && school" class="tools">
        <ChipScroller :label="t('groups.kind')" :active="f.kind">
          <button
            v-for="k in ['', ...groupKinds]"
            :key="k"
            class="d-chip"
            type="button"
            :aria-pressed="f.kind === k"
            @click="replace({ kind: k })"
          >
            {{ k ? t('groups.kinds.' + k) : t('common.all') }}
          </button>
        </ChipScroller>
        <SearchField
          :model-value="f.q"
          :aria-label="t('common.search')"
          :placeholder="t('groups.searchPlaceholder')"
          maxlength="128"
          @update:model-value="replace({ q: $event })"
        />
        <AppSelect
          class="select"
          :aria-label="t('catalog.campus')"
          :model-value="f.campus"
          @update:model-value="replace({ campus: $event })"
        >
          <option value="">{{ t('catalog.campus') }} · {{ t('common.all') }}</option>
          <option v-for="c in school.campuses" :key="c.id" :value="c.slug">{{ c.name }}</option>
        </AppSelect>
      </div>

      <PagedState
        :status="listStatus"
        :error="activeFeed.error.value ? errorCode(activeFeed.error.value) : ''"
        :count="rows.length"
        :next="nextCursor"
        :appending="activeFeed.isFetchingNextPage.value"
        :append-error="activeFeed.isFetchNextPageError.value"
        :empty-text="viewTab === 'mine' ? t('groups.emptyMine') : t('groups.empty')"
        :filtered="viewTab === 'school' && Boolean(f.q || f.kind || f.campus)"
        @retry="activeFeed.refetch()"
        @more="activeFeed.fetchNextPage()"
      >
        <div class="grid-cards">
          <article v-for="g in rows" :key="g.id" class="card group-card">
            <div class="group-card-head">
              <h2 class="group-title">
                <RouterLink :to="groupPath(g.short_code)">{{ g.name }}</RouterLink>
              </h2>
              <QuickModeration module="groups" :target="g" />
              <StatusTag v-if="g.state !== 'published'" :tone="stateTone(g.state)">
                {{ t('groups.states.' + g.state) }}
              </StatusTag>
            </div>
            <div class="group-meta small muted">
              <StatusTag tone="info">{{ t('groups.kinds.' + g.kind) }}</StatusTag>
              <StatusTag>{{
                t('groups.joinModes.' + (g.visibility === 'members_only' ? 'invite_only' : g.join_mode))
              }}</StatusTag>
              <span v-if="g.my_role" class="tag tag-success">{{
                t('groups.roles.' + g.my_role)
              }}</span>
              <span
                v-else-if="g.join_mode === 'approval' && g.my_request_state === 'pending'"
                class="tag tag-warning"
                >{{ t('groups.requestPending') }}</span
              >
            </div>
            <p v-if="g.description" class="excerpt muted">{{ g.description }}</p>
            <div v-if="g.tags.length" class="group-meta">
              <span v-for="tag in g.tags" :key="tag" class="tag">#{{ tag }}</span>
            </div>
            <div class="group-meta small muted">
              <span><Users aria-hidden="true" /> {{ g.member_count }} / {{ g.member_limit }}</span>
              <span>#{{ g.short_code }}</span>
            </div>
          </article>
        </div>
      </PagedState>
    </div>

    <SheetDialog
      :open="createOpen"
      :title="t('groups.new')"
      wide
      @close="!createGroup.isPending.value && (createOpen = false)"
    >
      <form class="group-form-stack" @submit.prevent="submitCreate">
        <fieldset class="group-form-stack" :disabled="createGroup.isPending.value">
          <label class="field">
            <span class="field-label">{{ t('groups.fields.name') }}</span>
            <input
              v-model="form.name"
              class="input"
              name="group-name"
              required
              minlength="2"
              maxlength="80"
            />
          </label>
          <div class="group-form-row">
            <label class="field">
              <span class="field-label">{{ t('groups.kind') }}</span>
              <AppSelect v-model="form.kind" :disabled="createGroup.isPending.value">
                <option v-for="k in groupKinds" :key="k" :value="k">
                  {{ t('groups.kinds.' + k) }}
                </option>
              </AppSelect>
            </label>
            <label v-if="school?.campuses.length" class="field">
              <span class="field-label">{{ t('catalog.campus') }}</span>
              <AppSelect v-model="form.campus_id" :disabled="createGroup.isPending.value">
                <option value="">{{ t('common.all') }}</option>
                <option v-for="c in school.campuses" :key="c.id" :value="c.id">{{ c.name }}</option>
              </AppSelect>
            </label>
          </div>
          <div class="group-form-row">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.joinMode') }}</span>
              <AppSelect
                v-model="form.join_mode"
                :disabled="createGroup.isPending.value || form.visibility === 'members_only'"
              >
                <option v-for="m in joinModes" :key="m" :value="m">
                  {{ t('groups.joinModes.' + m) }}
                </option>
              </AppSelect>
              <span v-if="form.visibility === 'members_only'" class="field-hint">
                {{ t('groups.membersOnlyInviteHint') }}
              </span>
            </label>
            <label class="field">
              <span class="field-label">{{ t('groups.fields.visibility') }}</span>
              <AppSelect v-model="form.visibility" :disabled="createGroup.isPending.value">
                <option v-for="v in visibilities" :key="v" :value="v">
                  {{ t('groups.visibilities.' + v) }}
                </option>
              </AppSelect>
            </label>
            <label class="field">
              <span class="field-label">{{ t('groups.fields.memberLimit') }}</span>
              <input
                v-model.number="form.member_limit"
                class="input"
                type="number" required
                min="2"
                max="2000"
              />
            </label>
          </div>
          <label class="field">
            <span class="field-label">{{ t('groups.fields.description') }}</span>
            <textarea
              v-model="form.description"
              class="input"
              name="group-description"
              rows="3"
              maxlength="2000"
            />
          </label>
          <TagInput
            v-model="form.tags"
            :label="t('groups.fields.tags')"
            :max="6"
            :max-length="32"
            :disabled="createGroup.isPending.value"
          />
        </fieldset>
        <MutationNotice
          :busy="createGroup.isPending.value"
          :error="createGroup.error.value ? errorCode(createGroup.error.value) : ''"
          :uncertain="Boolean(createGroup.error.value) && isUncertainMutation(createGroup.error.value)"
          @retry="retryCreate"
        />
        <div class="tools">
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="createGroup.isPending.value || form.name.trim().length < 2"
          >
            {{ t('groups.createAction') }}
          </button>
        </div>
      </form>
    </SheetDialog>

    <SheetDialog
      :open="inviteOpen"
      :title="t('groups.joinByInvite')"
      @close="!joinByInvite.isPending.value && (inviteOpen = false)"
    >
      <form class="group-form-stack" @submit.prevent="submitInvite">
        <fieldset class="group-form-stack" :disabled="joinByInvite.isPending.value">
          <label class="field">
            <span class="field-label">{{ t('groups.fields.inviteCode') }}</span>
            <input
              v-model="inviteCode"
              class="input"
              name="invite-code"
              required
              minlength="12"
              maxlength="128"
            />
          </label>
        </fieldset>
        <p v-if="errorCode(joinByInvite.error.value) === 'conflict'" role="alert">{{ t('groups.inviteUnavailable') }}</p>
        <MutationNotice v-else
          :busy="joinByInvite.isPending.value"
          :error="joinByInvite.error.value ? errorCode(joinByInvite.error.value) : ''"
          :uncertain="Boolean(joinByInvite.error.value) && isUncertainMutation(joinByInvite.error.value)"
          @retry="retryInvite"
        />
        <div class="tools">
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="joinByInvite.isPending.value || inviteCode.trim().length < 12"
          >
            {{ t('groups.joinAction') }}
          </button>
        </div>
      </form>
    </SheetDialog>
  </div>
</template>
