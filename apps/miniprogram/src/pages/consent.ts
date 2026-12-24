import { screen } from '../runtime/page'
import { api, recheck, logout } from '../runtime/http'
import { t } from '../runtime/i18n'
import { go } from '../runtime/routes'

Page(
  screen('consent', ({ set, flags }) => {
    let version = ''
    return {
      async load() {
        const { data } = await api().GET('/api/v1/auth/consents')
        version = data!.version
        set({
          version: t('consent.version', { version }),
          accepted: data!.accepted,
          agreement: t('consent.agree', { name: t('consent.documents.terms') }),
        })
      },
      async agree() {
        if (!flags.agree || !version) return
        await api().POST('/api/v1/auth/consents', { body: { version, document_key: 'terms' } })
        await recheck()
        go('discover')
      },
      async logout() {
        try {
          await logout()
        } finally {
          go('auth', {}, true)
        }
      },
    }
  }),
)
