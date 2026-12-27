import { finishAuthentication } from '../runtime/boot'
import { screen } from '../runtime/page'
import { api, recheck, logout } from '../runtime/http'
import { t } from '../runtime/i18n'
import { session } from '../runtime/session'
import { allowed, go, meta, slotEntries } from '../runtime/routes'

Page(
  screen('consent', ({ set, flags, fill, signal }) => {
    let documents: { document_key: string; version: string; title: string; accepted: boolean }[] =
      []
    let choosing = ''
    let schools: { slug: string; name: string }[] = []
    const services = () => session.principal?.consent_required
      ? slotEntries('home.services').filter((entry) => meta(entry.value)?.consentExempt === true)
      : []
    function project() {
      set({ services: services(), choosing, schools })
    }
    function dismiss() {
      choosing = ''
      schools = []
      project()
    }
    async function service({ route, school }: Record<string, string>) {
      const entry = services().find((item) => item.value === route)
      if (!entry || !session.foreground) return
      if (!meta(route)?.requireSchool || session.school) {
        go(route, { ...entry.params, school: session.school })
        return
      }
      if (school) {
        if (route !== choosing || !schools.some((item) => item.slug === school) ||
            !allowed(route, school)) return
        go(route, { ...entry.params, school })
        return
      }
      // Choosing here must never replace the destination that prompted consent.
      const directory = session.schools.length ? session.schools :
        (await api().GET('/api/v1/schools', { signal })).data ?? []
      signal.throwIfAborted()
      if (!services().some((item) => item.value === route)) return
      choosing = route
      schools = directory.filter((item) => item.status === 'active' && item.slug && allowed(route, item.slug))
        .map(({ slug, name }) => ({ slug, name }))
      project()
    }
    async function load() {
      documents = []
      fill({}, { agree: false })
      set({ documents: [], accepted: false })
      dismiss()
      const { data } = await api().GET('/api/v1/auth/consents', { signal })
      signal.throwIfAborted()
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
      project,
      service,
      dismiss,
      async agree() {
        if (!flags.agree || !documents.length || !session.principal?.consent_required) return
        const pending = documents
          .filter((d) => !d.accepted)
          .map((d) => ({ document_key: d.document_key, version: d.version }))
        const payload =
          pending.length > 0
            ? pending
            : documents.map((d) => ({ document_key: d.document_key, version: d.version }))
        await api().POST('/api/v1/auth/consents', { body: { documents: payload }, signal })
        signal.throwIfAborted()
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
