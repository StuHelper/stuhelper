<script setup lang="ts">
import {
  Building2,
  BookOpen,
  FileText,
  MessagesSquare,
  MessageSquareText,
  GraduationCap,
  History,
  Search,
} from 'lucide-vue-next'
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import { withFilters } from '../../shared/pageFilters'
import { useErrorText } from '@stuhelper/vue-core'
import { useAccess } from '../account/access'
import { searchText, targetRoute, usePalette, type SearchKind, type SearchItem } from './api'
import CourseCardLine from '../academic/CourseCardLine.vue'

// Site search opened with Ctrl+K or the navigation button. With no query it
// offers recently viewed pages; results come from the search service and only
// include what the viewer may currently read.
const { t } = useI18n()
const router = useRouter()
const access = useAccess()
const open = ref(false)
const q = ref('')
const query = computed(() => searchText(q.value))
const active = ref(0)
const debounced = ref('')
const results = usePalette(() => debounced.value)
const icons: Record<SearchKind, Component> = {
  school: Building2,
  course: BookOpen,
  teacher: GraduationCap,
  resource: FileText,
  post: MessagesSquare,
  review: MessageSquareText,
  wiki: BookOpen,
}
const allowed = computed(() => !!access.principal.value && !access.principal.value.consent_required)
// Key names are not translated; they match the keyboard.
const isMac =
  typeof navigator !== 'undefined' &&
  /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent)
const hotkeyLabel = isMac ? '⌘ K' : 'Ctrl K'

interface Hit {
  key: string
  to: RouteLocationRaw
  title: string
  kind: string
  icon: Component
  card?: SearchItem
}
const hits = computed<Hit[]>(() => {
  if (!query.value)
    return access.recent.value.map((page) => ({
      key: page.path,
      to: withFilters(page.path, { school: page.school }),
      title: page.title,
      kind: t('search.recent'),
      icon: History,
    }))
  if (debounced.value !== query.value || results.isFetching.value || results.error.value) return []
  return (results.data.value ?? []).map((item) => ({
    key: item.kind + ':' + item.id,
    to: targetRoute(item),
    title: item.name,
    kind: item.kind === 'wiki' && item.category
      ? [t('search.kinds.wiki'), item.category].join(' · ')
      : t('search.kinds.' + item.kind),
    icon: icons[item.kind],
    card: item.kind === 'course' ? item : undefined,
  }))
})

// The previous hits stop being selectable before the debounce period starts.
watch(
  [query, allowed, open],
  ([text, allowed, showing], _, onCleanup) => {
    active.value = 0
    debounced.value = ''
    if (!text || !allowed || !showing) return
    const timer = setTimeout(() => {
      debounced.value = text
    }, 250)
    onCleanup(() => clearTimeout(timer))
  },
  { flush: 'sync' },
)
watch(open, (showing) => {
  if (!showing) q.value = ''
})

function go(to?: RouteLocationRaw) {
  if (!to) return
  open.value = false
  void router.push(to)
}
function submit(event?: KeyboardEvent) {
  if (event?.isComposing || event?.keyCode === 229) return
  const hit = hits.value[active.value]
  if (hit) return go(hit.to)
  if (query.value && allowed.value) showAll()
}
function showAll() {
  go(withFilters('/search', { q: query.value }))
}
function move(step: number) {
  const count = hits.value.length
  if (!count) return
  active.value = (active.value + step + count) % count
  void nextTick(() => {
    document.getElementById(`palette-${active.value}`)?.scrollIntoView({ block: 'nearest' })
  })
}
function navigateHits(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return
  if (!['Enter', 'ArrowUp', 'ArrowDown'].includes(event.key)) return
  event.preventDefault()
  if (event.key === 'Enter') submit(event)
  else move(event.key === 'ArrowUp' ? -1 : 1)
}
function hotkey(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229 ||
    (event.target instanceof Element && event.target.closest('input, textarea, select, [contenteditable], [role="dialog"]'))) return
  if (event.key.toLowerCase() === 'k' && (event.ctrlKey || event.metaKey)) {
    event.preventDefault()
    open.value = true
  }
}
onMounted(() => window.addEventListener('keydown', hotkey))
onBeforeUnmount(() => window.removeEventListener('keydown', hotkey))
const errorText = useErrorText()
</script>

<template>
  <button
    class="btn btn-icon trigger"
    data-testid="search-trigger"
    type="button"
    :aria-label="t('search.open')"
    :title="t('search.hotkey')"
    @click="open = true"
  >
    <Search aria-hidden="true" />
    <span class="trigger-field">
      <span class="truncate">{{ t('search.placeholderShort') }}</span>
      <kbd>{{ hotkeyLabel }}</kbd>
    </span>
  </button>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="palette-overlay" />
      <DialogContent class="palette" :aria-describedby="undefined">
        <DialogTitle class="visually-hidden">
          {{ t('search.title') }}
        </DialogTitle>
        <div class="field-row">
          <Search aria-hidden="true" />
          <input
            v-model="q"
            type="search"
            :placeholder="t('search.placeholder')"
            :aria-label="t('search.title')"
            role="combobox"
            :aria-expanded="!!hits.length"
            :aria-controls="hits.length ? 'palette-list' : undefined"
            :aria-activedescendant="hits.length ? `palette-${active}` : undefined"
            maxlength="128"
            @keydown="navigateHits"
          />
        </div>
        <p v-if="query && !allowed && !access.loading.value" class="hint">
          {{ t('account.signInRequired') }}
          <button class="btn btn-sm" type="button" @click="showAll">{{ t('account.signIn') }}</button>
        </p>
        <div v-else-if="results.error.value" class="hint row" role="alert">
          <span>{{ errorText(results.error.value) }}</span>
          <button class="btn btn-sm" type="button" @click="results.refetch()">
            {{ t('common.retry') }}
          </button>
        </div>
        <ul v-else-if="hits.length" id="palette-list" role="listbox" :aria-label="t('search.results')">
          <li
            v-for="(hit, index) in hits"
            :id="`palette-${index}`"
            :key="hit.key"
            role="option"
            :aria-selected="index === active"
            :class="{ on: index === active }"
            @mousemove="active = index"
            @click="go(hit.to)"
          >
            <component :is="hit.icon" aria-hidden="true" />
            <CourseCardLine v-if="hit.card" :card="hit.card" />
            <span v-else class="group-body">
              <span class="truncate">{{ hit.title }}</span>
            </span>
            <span class="subtle">{{ hit.kind }}</span>
          </li>
        </ul>
        <p v-else class="hint" role="status">
          {{
            !query
              ? t('search.typeToSearch')
              : debounced && results.isSuccess.value && !results.isFetching.value
                ? t('search.noMatch')
                : t('search.searching')
          }}
        </p>
        <button v-if="query && allowed" class="all" type="button" @click="showAll">
          {{ t('search.allResults') }}
        </button>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
<style scoped>
.trigger { background: transparent; color: var(--label-2); }
.trigger:hover { background: var(--fill); }
.trigger-field { display: none; }
/* Wide screens show a field; it narrows, then becomes an icon. Phones use the tab bar. */
@media (min-width: 761px) {
  @container nav-tools (min-width: 28rem) {
    .btn.trigger { flex: 1 1 28rem; justify-content: flex-start; gap: .5rem; width: auto; min-width: 14rem; max-width: 28rem; min-height: 36px; margin-inline: auto; padding-inline: .75rem .5rem; border-radius: var(--pill); background: var(--fill); font-size: .875rem; font-weight: 400; }
    .trigger:hover { background: var(--fill-strong); }
    .trigger:active:not(:disabled) { transform: none; }
    .trigger-field { display: flex; flex: 1; align-items: center; justify-content: space-between; gap: .5rem; min-width: 0; color: var(--label-3); }
    .trigger-field kbd { flex: none; padding: .0625rem .375rem; border-radius: .375rem; background: var(--fill); color: var(--label-3); font: inherit; font-size: .6875rem; }
  }
}
</style>

<style>
.palette-overlay { position: fixed; inset: 0; z-index: 100; background: rgb(0 0 0 / .22); -webkit-backdrop-filter: blur(3px); backdrop-filter: blur(3px); }
.palette { position: fixed; inset-block-start: 12vh; inset-inline: 0; z-index: 101; width: min(calc(100% - 1.5rem), 44rem); margin-inline: auto; overflow: hidden; border-radius: var(--radius-lg); background: var(--glass-strong); box-shadow: var(--glass-edge), var(--shadow-float); -webkit-backdrop-filter: var(--glass-filter); backdrop-filter: var(--glass-filter); }
.palette .field-row { display: flex; align-items: center; gap: .625rem; padding-inline: 1rem; border-block-end: .5px solid var(--separator); }
.palette .field-row svg { flex: none; width: 1.125rem; height: 1.125rem; color: var(--label-3); }
.palette input:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.palette input { flex: 1; min-width: 0; height: 48px; border: 0; outline: 0; background: transparent; color: var(--label); font: inherit; }
.palette ul { max-height: 50vh; overflow-y: auto; padding: .375rem; }
.palette li { display: flex; align-items: center; gap: .75rem; padding: .5rem .625rem; border-radius: var(--radius-sm); cursor: pointer; }
.palette li.on { background: var(--accent-soft); }
.palette li > svg { flex: none; width: 1.125rem; height: 1.125rem; color: var(--label-3); }
.palette .hint { padding: 2rem 1rem; color: var(--label-2); text-align: center; }
.palette .all { display: block; width: 100%; padding: .75rem 1rem; border: 0; border-block-start: .5px solid var(--separator); background: transparent; color: var(--accent); font: inherit; text-align: start; cursor: pointer; }
.palette .all:hover { background: var(--fill); }
</style>
