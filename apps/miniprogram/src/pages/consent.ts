import { finishAuthentication } from '../runtime/boot'
import { screen } from '../runtime/page'
import { api, recheck, logout } from '../runtime/http'
import { t } from '../runtime/i18n'
import { go } from '../runtime/routes'

Page(
  screen('consent', ({ set, flags, fill }) => {
    let documents: { document_key: string; version: string; title: string; accepted: boolean }[] =
      []
    async function load() {
      documents = []
      fill({}, { agree: false })
      const { data } = await api().GET('/api/v1/auth/consents')
      documents = data!.documents
      set({
        documents: documents.map((d) => ({
          document_key: d.document_key,
          title: d.title || t('consent.documents.' + d.document_key),
          version: t('consent.version', { version: d.version }),
          accepted: d.accepted,
        })),
        version: t('consent.version', { version: data!.version }),
        accepted: data!.accepted,
        agreement: t('consent.agree', { name: t('consent.documents.terms') }),
      })
    }
    return {
      load,
      conflict: load,
      async agree() {
        if (!flags.agree || !documents.length) return
        const pending = documents
          .filter((d) => !d.accepted)
          .map((d) => ({ document_key: d.document_key, version: d.version }))
        const payload =
          pending.length > 0
            ? pending
            : documents.map((d) => ({ document_key: d.document_key, version: d.version }))
        await api().POST('/api/v1/auth/consents', { body: { documents: payload } })
        await recheck()
        await finishAuthentication()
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
