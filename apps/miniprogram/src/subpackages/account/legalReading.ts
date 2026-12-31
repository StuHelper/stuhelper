import { formatInstant, HttpError } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { screen } from '../../runtime/page'
import { session, type Schema } from '../../runtime/session'

type Document = Schema['PublicLegalDocument']
type Summary = Schema['PublicLegalVersionSummary']
const validVersion = (v: string) => /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(v || '')
const published = (status: string) => status === 'archived' || status === 'published'

Page(
  screen('legalReading', (v) => {
    const { slug, section, version, digest } = v.query
    const { signal } = v
    let mode: 'history' | 'current' | 'version' = version !== undefined ? 'version' : section === 'history' ? 'history' : 'current'
    let selected: { version: string; digest?: string } | undefined = version !== undefined ? { version, digest } : undefined
    let versions: Summary[] = []
    let count = 20
    let doc: Document | undefined
    let locale = ui.loadedLocale
    let confirmed = false
    const performance = wx.getPerformance?.()
    const clock: () => number = performance && 'now' in performance && typeof performance.now === 'function'
      ? performance.now.bind(performance) : () => Date.now()
    let deadline = Infinity
    let scrolled = false
    let timer: ReturnType<typeof setInterval> | undefined
    const owner = session.principal?.id
    const epoch = session.sessionEpoch
    const canRead = () => mode === 'current' && !!owner && session.principal?.id === owner &&
      epoch === session.sessionEpoch && session.foreground && locale === ui.loadedLocale

    function stop() {
      if (timer !== undefined) clearInterval(timer)
      timer = undefined
    }
    signal.addEventListener('abort', stop)
    function reset() {
      stop()
      doc = undefined
      confirmed = scrolled = false
      deadline = Infinity
      v.set({ doc: null, mode, versions: [], more: false, confirmed: false, readOnly: true })
      v.fill({ label: '', notice: '' }, { ready: false, scrolled: false })
    }
    function update() {
      if (signal.aborted || !canRead() || !Number.isFinite(deadline)) return stop()
      const seconds = Math.max(0, Math.ceil((deadline - clock()) / 1000))
      if (!seconds) stop()
      v.fill({
        label: seconds ? t('legal.readingGate.waitSeconds', { seconds }) : t('legal.readingGate.confirm'),
      }, { scrolled, ready: scrolled && !seconds })
    }
    function measure() {
      const current = doc
      if (!current?.requires_reading || confirmed || !canRead() || scrolled || signal.aborted) return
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
    function project() {
      if (mode === 'history') {
        v.set({
          versions: versions.slice(0, count).map((item) => ({
            version: item.version,
            status: item.status,
            digest: item.digest.slice(0, 16),
            effective: item.effective_date ? t('legal.effectiveDate', { date: item.effective_date }) : '',
            published: item.published_at ? formatInstant(item.published_at, ui.loadedLocale) : '',
          })),
          more: versions.length > count,
        })
      } else if (locale !== ui.loadedLocale) {
        reset()
        v.fill({ notice: t('common.refresh') })
      } else if (doc) {
        v.set({
          doc,
          confirmed,
          readOnly: confirmed || !canRead() || !doc.requires_reading,
          version: t('consent.version', { version: doc.version }),
          effective: doc.effective_date ? t('legal.effectiveDate', { date: doc.effective_date }) : '',
          published: doc.published_at ? formatInstant(doc.published_at, locale) : '',
        }, measure)
      }
    }

    async function sync(current: Document, statusOnly = false, retry = false): Promise<void> {
      if (!canRead() || !current.requires_reading) return
      const { data, response } = statusOnly
        ? await api().GET('/api/v1/legal/reading/{slug}', {
            params: { path: { slug }, query: { locale } }, signal,
          })
        : await api().POST('/api/v1/legal/reading/{slug}/start', {
            params: { path: { slug } }, body: { locale }, signal,
          })
      signal.throwIfAborted()
      if (!canRead()) return
      if (data?.slug !== slug || data.version !== current.version || data.digest !== current.digest)
        throw new HttpError(409, 'conflict')
      if (statusOnly && !data.confirmed && !data.available_at) return sync(current)
      stop()
      confirmed = data.confirmed === true
      deadline = Infinity
      if (confirmed) {
        v.fill({ notice: '' }, { ready: false })
        return
      }
      const available = Date.parse(data.available_at ?? '')
      if (!Number.isFinite(available)) throw new HttpError(422, 'invalid')
      const serverTime = Date.parse(response.headers.get('Date') ?? '')
      const remaining = available - (Number.isFinite(serverTime) ? serverTime : Date.now())
      deadline = clock() + Math.max(retry ? 1000 : 0, Math.min(remaining, (data.min_read_seconds + 1) * 1000 || remaining))
      timer = setInterval(update, 1000)
      update()
    }

    async function load(checkStatus = false) {
      reset()
      locale = ui.loadedLocale
      if (!/^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(slug ?? '')) throw new HttpError(422, 'invalid')
      if (mode === 'history') {
        versions = []
        const { data } = await api().GET('/api/v1/legal/documents/{slug}/versions', {
          params: { path: { slug } }, signal,
        })
        signal.throwIfAborted()
        if (data?.some((item) => !validVersion(item.version) || !published(item.status) || !item.digest))
          throw new HttpError(422, 'invalid')
        versions = data ?? []
        project()
        return
      }
      const pinned = mode === 'version' ? selected : undefined
      if (mode === 'version' && (!pinned || !validVersion(pinned.version))) throw new HttpError(422, 'invalid')
      const { data } = pinned
        ? await api().GET('/api/v1/legal/documents/{slug}/versions/{version}', {
            params: { path: { slug, version: pinned.version }, query: { locale } }, signal,
          })
        : await api().GET('/api/v1/legal/documents/{slug}', {
            params: { path: { slug }, query: { locale } }, signal,
          })
      signal.throwIfAborted()
      if (data?.slug !== slug || !data.html?.trim() || !data.digest || !validVersion(data.version) ||
        !published(data.status) || (pinned ? data.version !== pinned.version || (pinned.digest !== undefined && data.digest !== pinned.digest)
          : data.status !== 'published')) throw new HttpError(422, 'invalid')
      if (data.requires_reading && canRead()) await sync(data, checkStatus)
      doc = data
      project()
    }

    return {
      load: () => load(mode === 'current' && (section === 'status' || !!doc)),
      conflict: () => load(),
      measure,
      project,
      back: v.back,
      history() {
        mode = 'history'
        selected = undefined
        return load()
      },
      more() {
        if (mode !== 'history') return
        count += 20
        project()
      },
      version({ version }) {
        if (mode !== 'history' || !validVersion(version)) throw new HttpError(422, 'invalid')
        selected = versions.find((item) => item.version === version)
        if (!selected) throw new HttpError(422, 'invalid')
        mode = 'version'
        return load()
      },
      current() {
        mode = 'current'
        selected = undefined
        return load(true)
      },
      async refreshStatus() {
        if (!doc?.requires_reading || !canRead()) return
        await sync(doc, true)
        project()
      },
      async confirmReading() {
        const current = doc
        if (!current?.requires_reading || !canRead() || confirmed || !scrolled || clock() < deadline) return
        try {
          const { data } = await api().PUT('/api/v1/legal/reading/{slug}/confirm', {
            params: { path: { slug } },
            body: { locale, version: current.version, digest: current.digest, scrolled_to_end: scrolled },
            signal,
          })
          signal.throwIfAborted()
          if (current !== doc || !canRead()) return
          if (!data?.confirmed) throw new HttpError(422, 'invalid')
          if ((data.slug && data.slug !== slug) || (data.version && data.version !== current.version)
            || (data.digest && data.digest !== current.digest)) throw new HttpError(409, 'conflict')
        } catch (error) {
          if (!(error instanceof HttpError) || error.status !== 422) throw error
          deadline = Infinity
          v.fill({ notice: t('legal.readingGate.description') }, { ready: false })
          await sync(current, false, true)
          project()
          return
        }
        deadline = Infinity
        confirmed = true
        project()
        v.done('legal.readingGate.confirmed')
        v.back()
      },
    }
  }),
)
