import { HttpError } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { screen } from '../../runtime/page'
import { session, type Schema } from '../../runtime/session'

type Document = Schema['PublicLegalDocument']

Page(
  screen('legalReading', (v) => {
    const { slug } = v.query
    const locale = ui.loadedLocale
    const signal = v.signal
    let doc: Document | undefined
    let deadline = Infinity
    let scrolled = false
    let timer: ReturnType<typeof setInterval> | undefined

    function stop() {
      if (timer !== undefined) clearInterval(timer)
      timer = undefined
    }
    signal.addEventListener('abort', stop)

    function update() {
      if (signal.aborted || !Number.isFinite(deadline)) return
      const seconds = Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
      if (!seconds) stop()
      // Send only the changing controls across the bridge, not the whole document.
      v.fill(
        {
          label: seconds
            ? t('legal.readingGate.waitSeconds', { seconds })
            : t('legal.readingGate.confirm'),
        },
        { scrolled, ready: scrolled && !seconds },
      )
    }

    function measure() {
      const current = doc
      if (!current?.requires_reading || scrolled || signal.aborted) return
      const query = v.select()
      query.select('#reading-box').boundingClientRect()
      query.select('#reading-body').boundingClientRect()
      query.exec(([box, body]) => {
        if (signal.aborted || doc !== current || !box?.height || !body?.height) return
        if (body.bottom <= box.bottom + 1) {
          scrolled = true
          update()
        }
      })
    }

    async function start(current: Document, retry = false) {
      const { data } = await api().POST('/api/v1/legal/reading/{slug}/start', {
        params: { path: { slug } },
        body: { locale },
        signal,
      })
      signal.throwIfAborted()
      if (data?.slug !== slug || data.version !== current.version || data.digest !== current.digest)
        throw new HttpError(409, 'conflict')
      const available = Date.parse(data.available_at ?? '')
      if (!Number.isFinite(available)) throw new HttpError(422, 'invalid')
      deadline = retry ? Math.max(Date.now() + 1000, available) : available
      timer = setInterval(update, 1000)
      update()
    }

    async function load() {
      stop()
      doc = undefined
      deadline = Infinity
      scrolled = false
      v.set({ doc: null })
      v.fill({ label: '', notice: '' }, { ready: false, scrolled: false })
      if (!/^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(slug ?? '')) throw new HttpError(422, 'invalid')
      const { data } = await api().GET('/api/v1/legal/documents/{slug}', {
        params: { path: { slug }, query: { locale } },
        signal,
      })
      if (data?.slug !== slug || !data.html?.trim() || data.status !== 'published')
        throw new HttpError(422, 'invalid')
      signal.throwIfAborted()
      if (data.requires_reading && session.principal) await start(data)
      doc = data
      v.set(
        {
          doc,
          version: t('consent.version', { version: doc.version }),
          effective: t('legal.effectiveDate', { date: doc.effective_date }),
        },
        measure,
      )
    }

    return {
      load,
      conflict: load,
      measure,
      back: v.back,
      async confirmReading() {
        if (!doc?.requires_reading || !scrolled || Date.now() < deadline) return
        try {
          const { data } = await api().PUT('/api/v1/legal/reading/{slug}/confirm', {
            params: { path: { slug } },
            body: { locale, version: doc.version, digest: doc.digest, scrolled_to_end: scrolled },
            signal,
          })
          if (!data?.confirmed) throw new HttpError(422, 'invalid')
        } catch (error) {
          if (!(error instanceof HttpError) || error.status !== 422) throw error
          // Same-version starts return the original attempt and authoritative deadline.
          deadline = Infinity
          v.fill({ notice: t('legal.readingGate.description') }, { ready: false })
          await start(doc, true)
          return
        }
        deadline = Infinity
        v.done('legal.readingGate.confirmed')
        v.back()
      },
    }
  }),
)
