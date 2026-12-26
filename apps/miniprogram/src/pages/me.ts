import { screen } from '../runtime/page'
import { api, logout } from '../runtime/http'
import { miniProgramExtensions } from '../runtime/extensions'
import { session } from '../runtime/session'
import { allowed, go, menu, meta } from '../runtime/routes'
import { t } from '../runtime/i18n'

Page(
  screen('me', ({ set }) => ({
    async load() {
      const extEntries = miniProgramExtensions()
        .flatMap((ext) => ext.meEntries ?? [])
        .filter(
          (e) =>
            (!e.capability || session.capabilities.includes(e.capability)) &&
            (!meta(e.route) || allowed(e.route)),
        )
        .map((e) => ({ value: e.route, name: t(e.label) }))
      set({
        member: session.principal?.display_name,
        links: [
          ...menu([
            'schedule',
            'profile',
            'devices',
            'notifications',
            'favorites',
            'grants',
            'feedback',
            'recent',
            'compare',
            'votes',
            'drafts',
            'settings',
            'consent',
            'triage',
          ]),
          ...extEntries,
        ],
      })
      if (session.principal) {
        const { data } = await api().GET('/api/v1/notifications/unread-count')
        set({ unread: t('notifications.unreadCount', { count: data!.count }) })
      }
    },
    async logout() {
      try {
        await logout()
      } catch {
        wx.showToast({ title: t('auth.logoutUnconfirmed'), icon: 'none' })
      }
      go('auth', {}, true)
    },
  })),
)
