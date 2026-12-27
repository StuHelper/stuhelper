import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useScopedQuery } from '@stuhelper/vue-core'
import { useSchools, type Schema } from '../../shared/school'

type Entry = Schema['WikiEntry']
export type Branch = { page: Entry; children: Branch[] }
export function wikiTree(pages: Entry[]) {
  const roots: Branch[] = []
  const branches = new Map<string, Branch>()
  for (const page of pages) branches.set(page.id, { page, children: [] })
  for (const branch of branches.values()) {
    const parent = branches.get(branch.page.parent_id ?? '')
    if (parent) parent.children.push(branch)
    else roots.push(branch)
  }
  return roots
}

export function useDirectory() {
  const route = useRoute()
  const { locale, t } = useI18n()
  const school = computed(() => String(route.params.school))
  const section = ref('')
  const campus = ref('')
  const schools = useSchools()
  const current = computed(() => schools.data.value?.find((s) => s.slug === school.value))
  const campuses = computed(() => current.value?.campuses ?? [])
  const campusName = (slug: string) =>
    slug ? campuses.value.find((c) => c.slug === slug)?.name ?? slug : t('wiki.schoolWide')
  watch(school, () => {
    section.value = campus.value = ''
  }, { flush: 'sync' })

  const tree = useScopedQuery(
    'wiki-tree',
    async (api) => (await api().GET('/api/v1/schools/{school}/wiki/tree', {
      params: { path: { school: school.value }, query: { campus: campus.value || undefined } },
    })).data!,
    () => [school.value, campus.value],
  )
  const sections = computed(() => tree.data.value?.sections ?? [])
  const label = (s: Schema['WikiSection']) => s.names[locale.value] || s.names['zh-CN']
  const branches = computed(() => wikiTree((tree.data.value?.pages ?? [])
    .filter((p) => !section.value || p.section_id === section.value)))
  const filters = computed(() => ({
    section_id: section.value || undefined,
    campus: campus.value || undefined,
  }))
  return { school, current, schools, sections, campuses, campus, section, tree, branches, filters, label, campusName }
}

export function useWorkspace(school: () => string) {
  return useScopedQuery('wiki-workspace', async api =>
    (await api().GET('/api/v1/schools/{school}/wiki/me/workspace', {
      params: { path: { school: school() } },
    })).data!, school, { recoverAfterDenial: () => false })
}
export function workState(item: { draft_id?: string; decision_action: string; state?: string }) {
  if (item.draft_id) return 'wiki.draft'
  switch (item.decision_action) {
    case 'superseded': return 'wiki.superseded'
    case 'approve': return 'wiki.approved'
    case 'reject': return 'resources.rejected'
    case 'hide': return 'wiki.hidden'
    case 'withdrawn': return 'wiki.withdrawn'
    default: return item.decision_action || item.state === 'failed' ? 'wiki.closed' : 'resources.pending'
  }
}
