import { screen } from '../../runtime/page'
import { api, recheck } from '../../runtime/http'
import { ui, t } from '../../runtime/i18n'
Page(
  screen('profile', (v) => {
    let previous = ''
    async function load() {
      const p = (await api().GET('/api/v1/profile/me')).data!
      const { username, display_name, avatar_url, bio, preferred_school } = p
      previous = username
      v.fill({ username, display_name, avatar_url, bio, preferred_school }, p.privacy_settings)
      v.set({
        closing: !!p.closure_effective_at,
        hint: t('security.closure.typeToConfirm', { phrase: t('security.closure.phrase') }),
      })
    }
    return {
      load,
      async save() {
        const { username, display_name, avatar_url, bio, preferred_school } = v.form
        await api().PATCH('/api/v1/profile/me', {
          body: {
            username: previous !== username ? username : undefined,
            display_name,
            avatar_url,
            bio,
            preferred_school,
            preferred_locale: ui.loadedLocale,
            privacy_settings: v.flags,
          },
        })
        v.done('profile.saved')
        await recheck()
        await load()
      },
      async close() {
        if (v.form.phrase !== t('security.closure.phrase')) return
        await api().POST('/api/v1/profile/closure')
        await load()
      },
      async cancelClose() {
        await api().DELETE('/api/v1/profile/closure')
        await load()
      },
    }
  }),
)
