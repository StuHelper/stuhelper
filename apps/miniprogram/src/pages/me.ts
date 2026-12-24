import { screen } from '../runtime/page'
import { api, logout } from '../runtime/http'
import { session } from '../runtime/session'
import { menu, go } from '../runtime/routes'
import { t } from '../runtime/i18n'

Page(
  screen('me', ({ set }) => ({
    async load() {
      set({
        member: session.principal?.display_name,
        links: menu([
          'profile',
          'devices',
          'notifications',
          'favorites',
          'drafts',
          'settings',
          'consent',
          'triage',
        ]),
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
