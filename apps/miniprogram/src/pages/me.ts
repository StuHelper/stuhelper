import { screen } from '../runtime/page'
import { api } from '../runtime/http'
import { session } from '../runtime/session'
import { allowed, slotEntries } from '../runtime/routes'
import { t } from '../runtime/i18n'

Page(
  screen('me', (v) => {
    const { signal } = v
    const sections = [
      ...(allowed('favorites') ? [{ value: 'favorites', name: t('browse.favorites') }] : []),
      ...(['drafts', 'post', 'resources'].some((route) => allowed(route))
        ? [{ value: 'published', name: t('me.published') }]
        : []),
      ...(allowed('drafts') || allowed('resources')
        ? [{ value: 'drafts', name: t('me.draftNormal') }]
        : []),
    ]
    async function content(section: string) {
      v.fill({ section })
      const params = { query: { limit: 4 } }
      if (section === 'favorites') {
        const { data } = await api().GET('/api/v1/favorites/items', { params, signal })
        v.set({ favorites: data!.items })
      } else if (section === 'drafts' && allowed('drafts')) {
        const { data } = await api().GET('/api/v1/me/review-drafts', { params, signal })
        v.set({ drafts: data!.items })
      } else if (section === 'published' && allowed('drafts')) {
        const { data } = await api().GET('/api/v1/me/reviews', { params, signal })
        v.set({ reviews: data!.items })
      }
    }
    async function moderation() {
      if (!allowed('triage')) return
      const { data } = await api().GET('/api/v1/admin/moderation/summary', {
        params: { query: { school: v.school || undefined } },
        signal,
      })
      v.set({ waiting: t('me.waiting', { count: data!.waiting }) })
    }
    return {
      async load() {
        const p = session.principal
        if (!p) return
        const name = p.display_name || p.username || t('browse.studentFallback')
        v.set({
          name,
          username: p.username,
          initial: Array.from(name)[0],
          identity: slotEntries('profile.identity'),
          services: slotEntries('profile.services'),
          sections,
          workbench: allowed('triage'),
        })
        const section =
          sections.find((s) => s.value === (v.query.section || v.form.section)) ?? sections[0]
        await Promise.all([moderation(), section && content(section.value)])
      },
      select({ value }) {
        v.query.section = value
        return content(value)
      },
    }
  }),
)
