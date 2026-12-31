<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { routeAllowed, useErrorText, useRuntime } from '@stuhelper/vue-core'
import { useKnownPreferredSchool } from '../../features/account/api'
import { useKnownSchools } from '../school'

const props = withDefaults(
  defineProps<{
    code: string
    retryable?: boolean
    retryLabel?: string
    notFoundRetryMessage?: string
  }>(),
  { retryable: true, retryLabel: '', notFoundRetryMessage: '' },
)
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const errorText = useErrorText()
const route = useRoute()
const {
  school: scopeSchool,
  activeSchool,
  extensions,
  routes,
  principal,
  confirmedCapabilities,
} = useRuntime()
const knownSchools = useKnownSchools()
const preferredSlug = useKnownPreferredSchool()

const currentSlug = computed(() =>
  String(
    route.params.school ||
      route.query.school ||
      scopeSchool.value ||
      activeSchool.value ||
      '',
  )
    .trim()
    .toLowerCase(),
)
const currentSchool = computed(() =>
  props.code === 'eligibility_required'
    ? knownSchools.value.find((item) => item.slug === currentSlug.value)
    : undefined,
)
const preferredSchool = computed(() => {
  if (props.code !== 'eligibility_required') return undefined
  const slug = preferredSlug.value?.trim().toLowerCase()
  if (!slug || slug === currentSlug.value) return undefined
  return knownSchools.value.find((item) => item.slug === slug)
})
const verifyLink = computed(() => {
  if (props.code !== 'eligibility_required') return undefined
  const enabled = confirmedCapabilities.value?.enabled ?? []
  return extensions
    .flatMap((ext) => ext.meNavItems ?? [])
    .find((item) => {
      if (item.capability && !enabled.includes(item.capability)) return false
      const targetRoute = routes.find(({ path }) => path === item.to)
      if (targetRoute && !routeAllowed(targetRoute.meta, principal.value, enabled)) return false
      return (
        /verif|campus|identity/i.test(item.to) ||
        /verif|campus/i.test(item.capability ?? '')
      )
    })
})
const switchTarget = computed(() => {
  const target = preferredSchool.value?.slug
  if (!target) return undefined
  if (route.path.startsWith('/schools/') && typeof route.params.school === 'string') {
    if (route.path.includes('/wiki')) return `/schools/${encodeURIComponent(target)}/wiki`
    return route.path.replace(/^\/schools\/[^/]+/, `/schools/${encodeURIComponent(target)}`)
  }
  return { path: route.path, query: { ...route.query, school: target } }
})
</script>

<template>
  <div
    class="notice notice-error"
    :class="{ 'access-notice': code === 'eligibility_required' }"
    role="alert"
  >
    <span>{{ code === 'not_found' && notFoundRetryMessage ? notFoundRetryMessage : errorText(code) }}</span>
    <template v-if="code === 'eligibility_required'">
      <span>{{
        currentSchool
          ? t('browse.accessSchoolHint', { school: currentSchool.name })
          : t('browse.accessHint')
      }}</span>
      <RouterLink v-if="preferredSchool && switchTarget" class="btn btn-primary" :to="switchTarget">
        {{ t('browse.switchBackSchool', { school: preferredSchool.name }) }}
      </RouterLink>
      <RouterLink
        v-if="verifyLink"
        class="btn"
        :class="{ 'btn-primary': !switchTarget }"
        :to="{ path: verifyLink.to, query: { school: currentSlug || undefined } }"
      >
        {{ t(verifyLink.label) }}
      </RouterLink>
      <RouterLink v-else class="btn" :class="{ 'btn-primary': !switchTarget }" to="/me">
        {{ t('me.title') }}
      </RouterLink>
    </template>
    <RouterLink
      v-if="code === 'not_found'"
      class="btn btn-sm"
      to="/campus"
    >
      {{ t('common.goHome') }}
    </RouterLink>
    <button
      v-if="retryable && (code !== 'not_found' || notFoundRetryMessage)"
      class="btn btn-sm"
      type="button"
      @click="emit('retry')"
    >
      {{ retryLabel || t('common.retry') }}
    </button>
  </div>
</template>
<style scoped>
.access-notice { justify-content: flex-start; gap: .75rem; padding: 1rem; color: var(--label); }
.access-notice > span { flex-basis: 100%; overflow-wrap: anywhere; }
.access-notice > span:first-child { font-weight: 600; }
.access-notice .btn { white-space: normal; overflow-wrap: anywhere; }
.access-notice .btn-primary { background: var(--button-fill); color: var(--on-accent); }
.access-notice a:not(.btn-primary) { background: var(--surface); color: var(--label); border: 1px solid var(--separator); }
.access-notice button.btn { color: var(--label); background: transparent; box-shadow: none; text-decoration: underline; text-underline-offset: .2em; }
</style>
