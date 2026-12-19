<script setup lang="ts">
import { Building2, BookOpen, GraduationCap, Search } from 'lucide-vue-next'
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useScopedQuery, useSession } from '@stuhelper/vue-core'
import { errorKey } from '@stuhelper/vue-core'
import CourseCardLine from './CourseCardLine.vue'
import type { Schema } from './catalog'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { principal } = useSession()
const open = ref(false)
const q = ref('')
const query = ref('')
const active = ref(0)
const canSearch = computed(() => Boolean(principal.value && !principal.value.consent_required))
const isMac =
  typeof navigator !== 'undefined' &&
  /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent)
const hotkeyLabel = isMac ? '\u2318 K' : 'Ctrl K'
const icons: Record<Schema['SearchHit']['kind'], Component> = {
  school: Building2,
  course: BookOpen,
  teacher: GraduationCap,
}
watch([q, open], ([value, showing], _, onCleanup) => {
  active.value = 0
  if (!showing || !value.trim()) {
    query.value = ''
    return
  }
  const timer = setTimeout(() => {
    query.value = value.trim()
  }, 220)
  onCleanup(() => clearTimeout(timer))
})
watch(open, (showing) => {
  if (!showing) {
    q.value = ''
    query.value = ''
  }
})
const results = useScopedQuery(
  'search-palette',
  async (api) => {
    if (!query.value || !canSearch.value) return []
    const res = await api().GET('/api/v1/search', {
      params: { query: { q: query.value, limit: 8 } },
    })
    return res.data?.items ?? []
  },
  () => (open.value && canSearch.value && query.value ? query.value : null),
)
const hits = computed(() => results.data.value ?? [])
function link(hit: Schema['SearchHit']): RouteLocationRaw {
  if (hit.kind === 'school') return { path: '/courses', query: { school: hit.school } }
  return (hit.kind === 'course' ? '/courses/' : '/teachers/') + hit.short_code
}
function go(to?: RouteLocationRaw) {
  if (!to) return
  open.value = false
  void router.push(to)
}
function showAll() {
  const school = typeof route.query.school === 'string' ? route.query.school : undefined
  const text = q.value.trim()
  go({ path: '/search', query: { q: text || undefined, school } })
}
function submit(event?: KeyboardEvent) {
  if (event?.isComposing || event?.keyCode === 229) return
  const hit = hits.value[active.value]
  if (hit) {
    go(link(hit))
    return
  }
  if (q.value.trim() && canSearch.value) showAll()
}
function move(step: number) {
  const count = hits.value.length
  if (!count) return
  active.value = (active.value + step + count) % count
  void nextTick(() => {
    document.getElementById('palette-' + active.value)?.scrollIntoView({ block: 'nearest' })
  })
}
function hotkey(event: KeyboardEvent) {
  if (event.key.toLowerCase() === 'k' && (event.ctrlKey || event.metaKey)) {
    event.preventDefault()
    open.value = true
  }
}
onMounted(() => window.addEventListener('keydown', hotkey))
onBeforeUnmount(() => window.removeEventListener('keydown', hotkey))
</script>
<template>
  <button
    class="btn btn-icon trigger"
    type="button"
    data-testid="search-trigger"
    :aria-label="t('catalog.openSearch')"
    :title="hotkeyLabel"
    @click="open = true"
  >
    <Search aria-hidden="true" />
    <span class="trigger-field">
      <span class="truncate">{{ t('catalog.placeholderShort') }}</span>
      <kbd>{{ hotkeyLabel }}</kbd>
    </span>
  </button>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="palette-overlay" />
      <DialogContent class="palette" :aria-describedby="undefined">
        <DialogTitle class="visually-hidden">{{ t('catalog.global') }}</DialogTitle>
        <div class="field-row">
          <Search aria-hidden="true" />
          <input
            v-model="q"
            type="search"
            maxlength="128"
            :placeholder="t('catalog.placeholder')"
            :aria-label="t('catalog.global')"
            role="combobox"
            :aria-expanded="!!hits.length"
            :aria-controls="hits.length ? 'palette-list' : undefined"
            :aria-activedescendant="hits.length ? 'palette-' + active : undefined"
            @keydown.down.prevent="move(1)"
            @keydown.up.prevent="move(-1)"
            @keydown.enter.prevent="submit($event)"
          />
        </div>
        <p v-if="q.trim() && !canSearch" class="hint">{{ t('account.signInRequired') }}</p>
        <div v-else-if="results.error.value" class="hint row" role="alert">
          <span>{{ t(errorKey(results.error.value)) }}</span>
          <button class="btn btn-sm" type="button" @click="results.refetch()">
            {{ t('catalog.retry') }}
          </button>
        </div>
        <ul
          v-else-if="hits.length"
          id="palette-list"
          role="listbox"
          :aria-label="t('catalog.global')"
        >
          <li
            v-for="(hit, index) in hits"
            :id="'palette-' + index"
            :key="hit.kind + ':' + hit.id"
            role="option"
            :aria-selected="index === active"
            :class="{ on: index === active }"
            @mousemove="active = index"
            @click="go(link(hit))"
          >
            <component :is="icons[hit.kind]" aria-hidden="true" />
            <CourseCardLine
              v-if="hit.kind === 'course'"
              :name="hit.name"
              :code="hit.code"
              :credits="hit.credits"
              :department="hit.department"
              :category-id="hit.category_id"
              :category="hit.category"
            />
            <span v-else class="group-body">
              <span class="truncate">{{ hit.name }}</span>
              <span v-if="hit.department || hit.title" class="subtle truncate">{{
                [hit.department, hit.title].filter(Boolean).join(' \u00b7 ')
              }}</span>
            </span>
            <span class="subtle">{{ t('catalog.' + hit.kind) }}</span>
          </li>
        </ul>
        <p v-else class="hint" role="status">
          {{
            !q.trim()
              ? t('catalog.typeToSearch')
              : results.isFetching.value || query !== q.trim()
                ? t('catalog.searching')
                : t('catalog.noMatch')
          }}
        </p>
        <button v-if="q.trim() && canSearch" class="all" type="button" @click="showAll">
          {{ t('catalog.allResults') }}
        </button>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
<style scoped>
.trigger {
  background: transparent;
  color: var(--label-2);
}
.trigger:hover {
  background: var(--fill);
}
.trigger-field {
  display: none;
}
@media (max-width: 760px) {
  .trigger {
    display: none;
  }
}
@media (min-width: 761px) {
  @container nav-tools (min-width: 23.5rem) {
    .btn.trigger {
      flex: 1 1 28rem;
      justify-content: flex-start;
      gap: 0.5rem;
      width: auto;
      min-width: 14rem;
      max-width: 28rem;
      min-height: 36px;
      margin-inline: auto;
      padding-inline: 0.75rem 0.5rem;
      border-radius: var(--pill);
      background: var(--fill);
      box-shadow: none;
      font-size: 0.875rem;
      font-weight: 400;
    }
    .trigger:hover {
      background: var(--fill-strong);
    }
    .trigger:active:not(:disabled) {
      transform: none;
    }
    .trigger-field {
      display: flex;
      flex: 1;
      align-items: center;
      justify-content: space-between;
      gap: 0.5rem;
      min-width: 0;
      color: var(--label-3);
    }
    .trigger-field kbd {
      flex: none;
      padding: 0.0625rem 0.375rem;
      border-radius: 0.375rem;
      background: var(--fill);
      color: var(--label-3);
      font: inherit;
      font-size: 0.6875rem;
    }
  }
}
</style>
<style>
.palette-overlay {
  position: fixed;
  inset: 0;
  z-index: 100;
  background: rgb(0 0 0 / 22%);
  -webkit-backdrop-filter: blur(3px);
  backdrop-filter: blur(3px);
}
.palette {
  position: fixed;
  inset-block-start: 12vh;
  inset-inline: 0;
  z-index: 101;
  width: min(calc(100% - 1.5rem), 44rem);
  margin-inline: auto;
  overflow: hidden;
  border-radius: var(--radius-lg);
  background: var(--glass-strong);
  box-shadow: var(--glass-edge), var(--shadow-float);
  -webkit-backdrop-filter: var(--glass-filter);
  backdrop-filter: var(--glass-filter);
}
.palette .field-row {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding-inline: 1rem;
  border-block-end: 0.5px solid var(--separator);
}
.palette .field-row svg {
  flex: none;
  width: 1.125rem;
  height: 1.125rem;
  color: var(--label-3);
}
.palette input {
  flex: 1;
  min-width: 0;
  height: 48px;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--label);
  font: inherit;
}
.palette input::-webkit-search-cancel-button {
  appearance: none;
}
.palette ul {
  max-height: 50vh;
  overflow-y: auto;
  padding: 0.375rem;
}
.palette li {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.5rem 0.625rem;
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.palette li.on {
  background: var(--accent-soft);
}
.palette li > svg {
  flex: none;
  width: 1.125rem;
  height: 1.125rem;
  color: var(--label-3);
}
.palette .hint {
  padding: 2rem 1rem;
  color: var(--label-2);
  text-align: center;
}
.palette .all {
  display: block;
  width: 100%;
  padding: 0.75rem 1rem;
  border: 0;
  border-block-start: 0.5px solid var(--separator);
  background: transparent;
  color: var(--accent);
  font: inherit;
  text-align: start;
  cursor: pointer;
}
.palette .all:hover {
  background: var(--fill);
}
</style>
