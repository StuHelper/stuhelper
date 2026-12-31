<script setup lang="ts">
import { ExternalLink, Eye, EyeOff, Flag, Settings2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { errorCode, useFormat } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import ViolationSelect from '../moderation/ViolationSelect.vue'
import type { ViolationCategory } from '../moderation/categories'
import AuthImage from './AuthImage.vue'
import { useTeacherHomepage, useTeacherHomepageMutations } from './scheduleApi'

const props = defineProps<{
  school: string
  shortCode: string
}>()
const { t, te } = useI18n()
const format = useFormat()

// Revealed contacts live strictly in local component state and reset on teacher switch.
const revealContacts = ref(false)
watch(
  () => [props.school, props.shortCode],
  () => {
    revealContacts.value = false
  },
  { flush: 'sync' },
)

const homepageQuery = useTeacherHomepage(
  () => props.school,
  () => props.shortCode,
  () => false,
)
// Keep the masked response mounted. Hiding detaches the no-store contact query immediately.
const contacts = useTeacherHomepage(
  () => revealContacts.value ? props.school : undefined,
  () => props.shortCode,
  () => true,
)
const data = computed(() => revealContacts.value && contacts.data.value
  ? contacts.data.value : homepageQuery.data.value)
const profile = computed(() => data.value?.profile)

const richSections = computed(() => {
  const p = profile.value
  if (!p) return []
  const list: { key: string; title: string; html: string }[] = []
  if (p.biography_html) {
    list.push({
      key: 'biography',
      title: t('teacherHomepage.fields.biography'),
      html: p.biography_html,
    })
  }
  if (p.research_html) {
    list.push({
      key: 'research',
      title: t('teacherHomepage.fields.research'),
      html: p.research_html,
    })
  }
  for (const sec of p.sections) {
    if (sec.html) {
      list.push({ key: `sec:${sec.title}`, title: sec.title, html: sec.html })
    }
  }
  return list
})

const { complain } = useTeacherHomepageMutations()
const complaintOpen = ref(false)
const complaintCategory = ref<ViolationCategory | ''>('')
const complaintReason = ref('')
const complaintSuccess = ref('')
const complaintError = ref('')

function openComplaint() {
  complaintCategory.value = ''
  complaintReason.value = ''
  complaintError.value = ''
  complaintOpen.value = true
}

async function submitComplaint() {
  if (!complaintCategory.value || !complaintReason.value.trim()) return
  complaintError.value = ''
  try {
    await complain.mutateAsync({
      school: props.school,
      shortCode: props.shortCode,
      category: complaintCategory.value,
      reason: complaintReason.value.trim(),
    })
    complaintOpen.value = false
    complaintSuccess.value = t('teacherHomepage.complaintSent')
  } catch (err) {
    complaintError.value = errorCode(err)
  }
}
</script>

<template>
  <ErrorNotice v-if="homepageQuery.error.value" :code="errorCode(homepageQuery.error.value)" @retry="homepageQuery.refetch()" />
  <section
    v-if="data && (profile || data.page_visibility !== 'visible' || data.can_manage)"
    class="card stack homepage-panel"
  >
    <div class="homepage-head">
      <div class="homepage-title-row">
        <h2>{{ t('teacherHomepage.title') }}</h2>
        <span v-if="profile?.fetched_at" class="subtle small">
          {{ t('teacherHomepage.fetchedAt', { time: format.dateTime(profile.fetched_at) }) }}
        </span>
      </div>
      <div class="homepage-actions">
        <a
          v-if="profile?.source_url"
          class="btn btn-sm"
          :href="profile.source_url"
          target="_blank"
          rel="noopener noreferrer"
        >
          <ExternalLink aria-hidden="true" />
          {{ t('teacherHomepage.source') }}
        </a>
        <RouterLink
          v-if="data.can_manage"
          class="btn btn-sm btn-primary"
          :to="`/me/teacher-homepage/${encodeURIComponent(shortCode)}`"
        >
          <Settings2 aria-hidden="true" />
          {{ t('teacherHomepage.manageSelf') }}
        </RouterLink>
        <button
          v-if="profile && data.page_visibility === 'visible'"
          type="button"
          class="btn btn-sm btn-ghost"
          @click="openComplaint"
        >
          <Flag aria-hidden="true" />
          {{ t('teacherHomepage.complaint') }}
        </button>
      </div>
    </div>

    <p v-if="complaintSuccess" class="notice notice-success" role="status">
      {{ complaintSuccess }}
    </p>

    <p v-if="data.page_visibility === 'hidden'" class="notice notice-warning">
      {{ t('teacherHomepage.hiddenNotice') }}
    </p>
    <p v-else-if="data.page_visibility === 'stopped'" class="notice notice-warning">
      {{ t('teacherHomepage.stoppedNotice') }}
    </p>

    <template v-if="profile">
      <div class="homepage-hero">
        <div v-if="profile.photo?.url" class="homepage-portrait">
          <AuthImage
            :url="profile.photo.url"
            :alt="profile.name || ''"
            :width="profile.photo.width"
            :height="profile.photo.height"
          />
        </div>
        <div class="homepage-meta stack-sm">
          <dl class="facts">
            <div v-if="profile.unit">
              <dt>{{ t('teacherHomepage.fields.unit') }}</dt>
              <dd dir="auto">{{ profile.unit }}</dd>
            </div>
            <div v-if="profile.position">
              <dt>{{ t('teacherHomepage.fields.position') }}</dt>
              <dd dir="auto">{{ profile.position }}</dd>
            </div>
            <div v-if="profile.education">
              <dt>{{ t('teacherHomepage.fields.education') }}</dt>
              <dd dir="auto">{{ profile.education }}</dd>
            </div>
            <div v-if="profile.degree">
              <dt>{{ t('teacherHomepage.fields.degree') }}</dt>
              <dd dir="auto">{{ profile.degree }}</dd>
            </div>
            <div v-if="profile.discipline">
              <dt>{{ t('teacherHomepage.fields.discipline') }}</dt>
              <dd dir="auto">{{ profile.discipline }}</dd>
            </div>
            <div v-if="profile.hire_date">
              <dt>{{ t('teacherHomepage.fields.hire_date') }}</dt>
              <dd dir="auto">{{ profile.hire_date }}</dd>
            </div>
            <div v-for="extra in profile.extra_fields" :key="extra.label">
              <dt dir="auto">{{ extra.label }}</dt>
              <dd dir="auto">{{ extra.value }}</dd>
            </div>
            <div v-if="profile.supervisors.length">
              <dt>{{ t('teacherHomepage.fields.supervisors') }}</dt>
              <dd class="supervisor-tags">
                <StatusTag v-for="sup in profile.supervisors" :key="sup" tone="info">
                  {{ te(`teacherHomepage.supervisors.${sup}`) ? t(`teacherHomepage.supervisors.${sup}`) : sup }}
                </StatusTag>
              </dd>
            </div>
          </dl>

          <div
            v-if="profile.email || profile.phone || profile.office_location || data.contacts_available"
            class="contacts-box stack-sm"
          >
            <dl
              v-if="profile.email || profile.phone || profile.office_location"
              class="facts"
            >
              <div v-if="profile.email">
                <dt>{{ t('teacherHomepage.fields.email') }}</dt>
                <dd dir="ltr">{{ profile.email }}</dd>
              </div>
              <div v-if="profile.phone">
                <dt>{{ t('teacherHomepage.fields.phone') }}</dt>
                <dd dir="ltr">{{ profile.phone }}</dd>
              </div>
              <div v-if="profile.office_location">
                <dt>{{ t('teacherHomepage.fields.office_location') }}</dt>
                <dd dir="auto">{{ profile.office_location }}</dd>
              </div>
            </dl>
            <ErrorNotice v-if="contacts.error.value" :code="errorCode(contacts.error.value)" @retry="contacts.refetch()" />
            <div v-if="data.contacts_available" class="contacts-bar">
              <button
                type="button"
                class="btn btn-sm"
                :disabled="contacts.isFetching.value"
                :aria-busy="contacts.isFetching.value || undefined"
                @click="revealContacts = !revealContacts"
              >
                <EyeOff v-if="revealContacts" aria-hidden="true" />
                <Eye v-else aria-hidden="true" />
                {{
                  t(
                    revealContacts
                      ? 'teacherHomepage.hideContacts'
                      : 'teacherHomepage.revealContacts',
                  )
                }}
              </button>
              <span v-if="!revealContacts" class="subtle small">
                {{ t('teacherHomepage.maskedHint') }}
              </span>
            </div>
          </div>
        </div>
      </div>

      <div v-for="sec in richSections" :key="sec.key" class="rich-section stack-sm">
        <h3 dir="auto">{{ sec.title }}</h3>
        <!-- HTML is strictly sanitized on the backend via bluemonday UGCPolicy -->
        <div class="homepage-rich" dir="auto" v-html="sec.html" />
      </div>

      <div v-if="profile.body_media.length" class="stack-sm">
        <h3>{{ t('teacherHomepage.mediaTitle') }}</h3>
        <div class="media-grid">
          <figure v-for="media in profile.body_media" :key="media.id" class="media-item">
            <AuthImage
              v-if="media.asset_url"
              :url="media.asset_url"
              :alt="media.title || ''"
              :width="media.width"
              :height="media.height"
            />
            <a
              v-else-if="media.link_url"
              :href="media.link_url"
              target="_blank"
              rel="noopener noreferrer"
            >
              {{ media.title || media.link_url }}
            </a>
            <figcaption v-if="media.title && media.asset_url" class="small muted">
              {{ media.title }}
            </figcaption>
          </figure>
        </div>
      </div>
    </template>

    <SheetDialog
      :open="complaintOpen"
      :title="t('teacherHomepage.complaintTitle')"
      @close="complaintOpen = false"
    >
      <form class="stack" @submit.prevent="submitComplaint">
        <ViolationSelect v-model="complaintCategory" :disabled="complain.isPending.value" />
        <label class="field">
          <span class="field-label">{{ t('teacherHomepage.reason') }}</span>
          <textarea
            v-model="complaintReason"
            class="textarea"
            rows="4"
            maxlength="500"
            required
            :disabled="complain.isPending.value"
          />
        </label>
        <MutationNotice
          :busy="complain.isPending.value"
          :error="complaintError"
          :uncertain="false"
        />
        <div class="form-actions">
          <button type="button" class="btn" @click="complaintOpen = false">
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            class="btn btn-primary"
            :disabled="!complaintCategory || !complaintReason.trim() || complain.isPending.value"
          >
            {{ t('common.submit') }}
          </button>
        </div>
      </form>
    </SheetDialog>
  </section>
</template>

<style scoped>
.homepage-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: .75rem; }
.homepage-title-row { display: flex; flex-wrap: wrap; align-items: baseline; gap: .5rem; }
.homepage-actions { display: flex; flex-wrap: wrap; gap: .5rem; }
.homepage-hero { display: flex; flex-wrap: wrap; gap: 1rem; align-items: flex-start; }
.homepage-portrait { flex: none; width: 120px; border-radius: var(--radius-sm); overflow: hidden; border: 1px solid var(--separator); }
.homepage-portrait :deep(img) { display: block; width: 100%; height: auto; object-fit: cover; }
.homepage-meta { flex: 1 1 16rem; min-width: 0; }
.supervisor-tags { display: flex; flex-wrap: wrap; gap: .375rem; }
.contacts-box { padding: .625rem .75rem; border-radius: var(--radius-sm); background: var(--fill); }
.contacts-bar { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.homepage-rich :deep(p) { margin-block: 0 .5rem; }
.links-list { margin: 0; padding-inline-start: 1.25rem; display: grid; gap: .25rem; }
.media-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); gap: .75rem; }
.media-item { margin: 0; display: grid; gap: .25rem; }
.media-item :deep(img) { width: 100%; height: auto; border-radius: var(--radius-sm); border: 1px solid var(--separator); }
</style>
