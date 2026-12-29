import { HttpError, isTerminalDenial, queueGrant } from '@stuhelper/client-core'
import { screen, visibleFavorite } from '../runtime/page'
import { api } from '../runtime/http'
import { session } from '../runtime/session'
import { allowed, slotEntries } from '../runtime/routes'
import { t } from '../runtime/i18n'
import { avatarTone } from '../runtime/shared-display'

function waitingScope(school: string) {
  const p = session.principal
  if (!p || !allowed('triage', school)) return
  if (p.is_super_admin) return { school: school || undefined }
  const grant = p.grants.find(
    (g) =>
      queueGrant(g) &&
      (!school || g.school === '*' || g.school === school),
  )
  if (!grant) return
  const specific = (value: string) => (value === '*' ? undefined : value)
  return {
    school: school || specific(grant.school),
    campus: specific(grant.campus),
    module: specific(grant.module),
    group_id: specific(grant.group_id),
  }
}

async function recoverWaiting({ school, signal }: { school: string; signal: AbortSignal }) {
  const query = waitingScope(school)
  if (!query) return { workbench: false, waiting: '', waitingError: '' }
  const { data } = await api().GET('/api/v1/admin/moderation/summary', {
    params: { query },
    signal,
  })
  signal.throwIfAborted()
  if (!data || !Number.isSafeInteger(data.waiting) || data.waiting < 0)
    throw new TypeError('Invalid moderation count')
  return { workbench: true, waiting: t('me.waiting', { count: data.waiting }), waitingError: '' }
}

const publicModel = () => ({ workbench: !!waitingScope(session.school) })

const initial = () => ({
  form: { section: '' },
  model: {
    name: '',
    username: '',
    initial: '',
    summaries: [],
    sections: [],
    favorites: [],
    reviews: [],
    drafts: [],
    workbench: false,
    waiting: '',
    waitingError: '',
  },
})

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
        v.set({
          favorites: data!.items.map((item) => ({
            ...visibleFavorite(item),
            schoolName: item.school_slug !== v.school
              ? session.schools.find((school) => school.slug === item.school_slug)?.name : '',
          })),
        })
      } else if (section === 'drafts' && allowed('drafts')) {
        const { data } = await api().GET('/api/v1/me/review-drafts', { params, signal })
        v.set({ drafts: data!.items })
      } else if (section === 'published' && allowed('drafts')) {
        const { data } = await api().GET('/api/v1/me/reviews', { params, signal })
        v.set({ reviews: data!.items })
      }
    }
    async function moderation() {
      v.set({ workbench: !!waitingScope(v.school), waiting: '', waitingError: '' })
      try {
        v.set(await recoverWaiting(v))
      } catch (error) {
        if (signal.aborted || isTerminalDenial(error) || !(error instanceof HttpError))
          throw error
        v.set({ waitingError: t('error.' + error.code) })
      }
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
          avatar: avatarTone(name),
          // Slot metadata only. Private account details stay on the protected destination.
          summaries: [
            ...slotEntries('profile.services'),
            ...slotEntries('profile.identity'),
            ...[
              { value: 'schedule', name: t('mobile.today'), icon: 'calendarDays', subtitle: t('home.weekSchedule') },
              { value: 'notifications', name: t('mobile.inbox'), icon: 'bell', subtitle: t('notifications.title') },
              { value: 'resources', name: t('mobile.studyFiles'), icon: 'fileText', subtitle: t('mobile.library') },
              { value: 'settings', name: t('nav.settings'), icon: 'settings', subtitle: t('me.appearanceLanguage') },
              { value: 'profile', name: t('me.edit'), icon: 'userRound', subtitle: t('me.profilePrivacy') },
            ].filter((entry) => allowed(entry.value)),
          ].slice(0, 3),
          sections,
        })
        const section =
          sections.find((s) => s.value === (v.query.section || v.form.section)) ?? sections[0]
        // Both reads publish independently. Keep the load active until both have
        // settled so that an early tab failure cannot race a later workbench retry.
        const results = await Promise.allSettled([
          moderation(),
          section && content(section.value),
        ])
        const failures = results.filter((result) => result.status === 'rejected')
        if (failures.length)
          throw (failures.find((result) => isTerminalDenial(result.reason)) ?? failures[0]).reason
      },
      retryWaiting: moderation,
      select({ value }) {
        v.query.section = value
        return content(value)
      },
    }
  }, { initial, publicModel, recoverWaiting }),
)
