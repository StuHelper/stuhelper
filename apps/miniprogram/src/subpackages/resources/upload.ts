import { HttpError } from '@stuhelper/client-core'
import { screen, options, type Binding } from '../../runtime/page'
import { deterministic, retryable, api, http } from '../../runtime/http'
import { uploadAsset, type LocalFile } from '../../runtime/files'
import type { Schema } from '../../runtime/session'
import { t } from '../../runtime/i18n'
import { myResource, resourceState } from './owner'
import {
  associations,
  attributes,
  categories,
  label,
  option,
  resourceOptions,
  resourceTags,
  unset,
} from './taxonomy'

type Attachment = { id: string; name: string; sha: string; checked?: string; duplicate?: string }
type Save = { body: Schema['Edit']; submit: boolean }
type Submission = { revision: number; id: string }

// File reuse is optional. The server's final digest always drives duplicate checks.
let loader: Promise<typeof import('../core-wasm/loader')> | undefined
async function reusableDigest(file: LocalFile, signal: AbortSignal) {
  if (file.size > 16 * 1024 ** 2 || typeof WXWebAssembly === 'undefined') return
  loader ??= import('../core-wasm/loader').catch((error) => {
    loader = undefined
    throw error
  })
  const { loadCoreWasm } = await loader
  signal.throwIfAborted()
  const wasm = await loadCoreWasm()
  const fs = wx.getFileSystemManager()
  const digest = await wasm.sha256Chunks(
    file.size,
    (offset, length) => fs.readFileSync(file.path, undefined, offset, length) as ArrayBuffer,
    signal,
  )
  return [...digest].map((x) => x.toString(16).padStart(2, '0')).join('')
}

function warn(uncertain = false) {
  wx.enableAlertBeforeUnload?.({
    message: t(uncertain ? 'common.leaveUncertain' : 'common.leaveUnsaved'),
  })
}
const editor = screen('upload', (v) => {
  const school = v.school
  const files: Attachment[] = []
  const assoc = associations(v, true)
  const f = v.form
  let existing: Schema['Resource'] | undefined
  let base: Pick<Schema['Receipt'], 'id' | 'revision' | 'short_code'> | undefined
  let meta: Schema['Meta'] | undefined
  const write = retryable(v.signal)
  let saving: Save | undefined
  let submitting: Submission | undefined
  let terms: Schema['Term'][] = []
  let transfer: AbortController | undefined
  let loading = true
  const locked = () => existing?.state === 'published'
  const course = () => (locked() ? existing!.course_id : f.course)
  const category = () => meta?.categories.find((c) => c.id === f.category && c.status === 'active')
  const schema = () => category()?.fields_schema ?? []
  const writable = () =>
    !loading && !!meta?.upload_enabled && !saving && !submitting && (!v.query.code || !!existing)
  const showFiles = () =>
    v.set({
      files: files.map((x) => x.name),
      duplicates: files.map((x) => (x.checked === course() ? x.duplicate || '' : '')),
      missingChecks: files.some((x) => x.checked !== course()),
    })
  function project() {
    const license = meta?.upload_license
    v.set({
      uploadEnabled: !!meta?.upload_enabled,
      maxFiles: meta?.max_files ?? 0,
      maxBytes: meta?.max_bytes ?? 0,
      locked: locked(),
      categories: categories(meta),
      license: license ?? null,
      agreement: t('consent.agree', { name: t('resources.uploadLicense') }),
      version: license ? t('consent.version', { version: license.version }) : '',
      levels: options('resources.', ['public', 'restricted']),
      origins: options('resources.', ['original', 'known', 'unknown']),
      terms: [unset(), ...terms.map((term) => option(term.id, term.name))],
      fields: schema().map((field) => ({
        field: 'attr_' + field.key,
        type: field.type,
        label: label(field.names),
        choices: [unset(), ...(field.choices ?? []).map((value) => option(value, value))],
      })),
      tagHint: t('tags.hint', { max: 20 }),
      uncertain: !!(saving || submitting),
    })
    assoc.project()
    showFiles()
  }
  async function loadOptions() {
    v.fill({}, { accepted: false })
    meta = undefined
    v.set({ license: null, uploadEnabled: false })
    meta = await resourceOptions(v)
    project()
  }
  function apply(r: Schema['Resource']) {
    for (const key of Object.keys(f)) if (key.startsWith('attr_')) delete f[key]
    files.length = 0
    const version = r.version
    if (version.files.some((file) => !file.media_asset_id)) throw new HttpError(400, 'invalid')
    existing = r
    base = r
    files.push(
      ...version.files.map((file) => ({
        id: file.media_asset_id!,
        name: file.display_name,
        sha: file.sha256,
        checked: r.course_id,
      })),
    )
    v.fill({
      course: r.course_id,
      directory: r.directory_id ?? '',
      teacher: r.teacher_id ?? '',
      term: r.term_id ?? '',
      title: version.title,
      category: version.category_id,
      description: version.description ?? '',
      origin: version.origin_kind,
      author: version.origin_author ?? '',
      license: version.origin_license ?? '',
      source: version.origin_source ?? '',
      access: version.access,
      tags: (version.tags ?? []).join(', '),
      ...Object.fromEntries(
        Object.entries(version.attributes ?? {}).map(([key, value]) => [
          'attr_' + key,
          String(value),
        ]),
      ),
    })
  }
  async function load() {
    if (saving || submitting) return project()
    loading = true
    if (v.query.code && !existing) {
      const r = await myResource(v.query.code, v.signal)
      if (r.school !== school || !resourceState(r).canEdit) throw new HttpError(403, 'forbidden')
      apply(r)
    }
    await loadOptions()
    if (!meta?.upload_enabled) return
    const { data } = await api().GET('/api/v1/schools/{school}/terms', {
      params: { path: { school } },
      signal: v.signal,
    })
    terms = data ?? []
    if (f.course) await assoc.change(true)
    else await assoc.search()
    loading = false
    project()
  }
  async function checkDuplicates(signal: AbortSignal = v.signal) {
    const course_id = course()
    for (const file of files) {
      if (file.checked === course_id) continue
      if (!course_id || !/^[0-9a-f]{64}$/.test(file.sha)) throw new HttpError(400, 'invalid')
      const { data } = await api().GET('/api/v1/schools/{school}/resources/duplicates', {
        params: { path: { school }, query: { course_id, sha256: file.sha } },
        signal,
      })
      signal.throwIfAborted()
      file.duplicate = data?.find(
        (item) => item.school === school && item.short_code !== v.query.code,
      )?.short_code
      file.checked = course_id
      showFiles()
    }
  }
  async function choose() {
    if (!writable() || !meta || !course() || files.length >= meta.max_files)
      return v.done('error.invalid')
    const file = await v.pick()
    v.signal.throwIfAborted()
    if (!file) return
    if (!Number.isSafeInteger(file.size) || file.size <= 0) return v.done('error.invalid')
    if (file.size > meta.max_bytes) return v.done('error.payload_too_large')
    transfer = new AbortController()
    const signal = AbortSignal.any([v.signal, http.binarySignal, transfer.signal])
    v.set({ progress: 0, uploading: true })
    try {
      const digest = await reusableDigest(file, signal).catch(() => {
        signal.throwIfAborted()
        return undefined
      })
      signal.throwIfAborted()
      const result = await uploadAsset(
        file,
        school,
        'resource_file',
        signal,
        (n) => {
          if (!signal.aborted) v.set({ progress: Math.round((n * 100) / file.size) })
        },
        digest,
      )
      signal.throwIfAborted()
      if (!result.sha256 || !result.asset_id || files.some((x) => x.id === result.asset_id))
        return v.done('error.invalid')
      files.push({ id: result.asset_id, name: file.name, sha: result.sha256 })
      warn()
      showFiles()
      await checkDuplicates(signal)
    } catch (e) {
      if (!transfer.signal.aborted) throw e
    } finally {
      transfer = undefined
      if (!v.signal.aborted) v.set({ uploading: false, progress: 0 })
    }
  }
  function body(): Schema['Edit'] {
    const original = f.origin === 'original'
    const license = meta?.upload_license
    if (
      !meta?.upload_enabled ||
      !category() ||
      !course() ||
      !f.title?.trim() ||
      [...f.title].length > 200 ||
      [...(f.description || '')].length > 5000 ||
      [...(f.author || '')].length > 200 ||
      [...(f.license || '')].length > 100 ||
      (f.origin === 'known' && [...(f.source || '')].length > 500) ||
      !files.length ||
      files.length > meta.max_files ||
      !['public', 'restricted'].includes(f.access) ||
      !['original', 'known', 'unknown'].includes(f.origin) ||
      (f.origin === 'known' && !f.source?.trim()) ||
      (original && (!license || !v.flags.accepted))
    )
      throw new HttpError(400, 'invalid')
    return {
      access: f.access as Schema['Edit']['access'],
      course_id: course(),
      category_id: f.category,
      title: f.title.trim(),
      directory_id: locked() ? existing!.directory_id : f.directory || undefined,
      teacher_id: locked() ? existing!.teacher_id : f.teacher || undefined,
      term_id: locked() ? existing!.term_id : f.term || undefined,
      description: f.description || '',
      tags: resourceTags(f.tags || ''),
      attributes: attributes(schema(), f),
      media_asset_ids: files.map((file) => file.id),
      origin_kind: f.origin as Schema['Edit']['origin_kind'],
      upload_license_version: original ? license?.version : undefined,
      upload_license_digest: original ? license?.digest : undefined,
      origin_author: f.author || undefined,
      origin_license: f.license || undefined,
      origin_source: f.origin === 'known' ? f.source : undefined,
    }
  }
  async function persist() {
    if (!saving && !submitting) return
    try {
      if (saving) {
        const { body, submit } = saving
        const saved = await write(['save', base?.id, base?.revision, body], async (key) => {
          const result = base
            ? await api().PUT('/api/v1/resources/{id}', {
                params: { path: { id: base.id }, ...key },
                body: { ...body, expected_revision: base.revision },
                signal: v.signal,
              })
            : await api().POST('/api/v1/schools/{school}/resources', {
                params: { path: { school }, ...key }, body, signal: v.signal,
              })
          if (!result.data?.id || !result.data.revision) throw new HttpError(0, 'internal')
          return result.data
        })
        base = saved
        saving = undefined
        if (submit) submitting = { id: base.id, revision: base.revision }
      }
      if (submitting) {
        const { id, revision } = submitting
        await write(['submit', id, revision], (key) => api().POST('/api/v1/resources/{id}/submit', {
          params: { path: { id }, ...key },
          body: { expected_revision: revision },
          signal: v.signal,
        }))
        submitting = undefined
      }
    } catch (error) {
      v.signal.throwIfAborted()
      if (deterministic(error)) {
        saving = undefined
        submitting = undefined
      } else warn(true)
      v.set({ uncertain: !!(saving || submitting) })
      throw error
    }
    v.saved()
    v.back()
  }
  async function finish(submit: boolean) {
    if (!writable()) return
    const input = body()
    await checkDuplicates()
    v.signal.throwIfAborted()
    saving = { body: input, submit }
    return persist()
  }
  v.fill({
    course: v.query.id || '',
    directory: v.query.directory || '',
    access: 'public',
    origin: 'original',
  })
  v.signal.addEventListener(
    'abort',
    () => {
      transfer?.abort()
      wx.disableAlertBeforeUnload?.({})
    },
    { once: true },
  )
  return {
    load,
    project,
    choose,
    async restored() {
      if (loading || !meta?.upload_enabled) return
      v.fill({}, { accepted: false })
      if (course()) await assoc.change(true)
      warn()
      project()
    },
    async conflict() {
      if (base?.short_code) {
        const fresh = await myResource(base.short_code, v.signal)
        v.signal.throwIfAborted()
        if (fresh.id !== base.id || fresh.school !== school || !resourceState(fresh).canEdit)
          throw new HttpError(409, 'conflict')
        if (fresh.revision !== base.revision) apply(fresh)
      }
      await loadOptions()
      if (f.course) await assoc.change(true)
    },
    moreCourses: assoc.more,
    search: assoc.search,
    cancelUpload() {
      transfer?.abort()
    },
    check: () => checkDuplicates(),
    async course() {
      if (locked()) return
      showFiles()
      await assoc.change()
      await checkDuplicates()
    },
    category() {
      for (const key of Object.keys(f)) if (key.startsWith('attr_')) delete f[key]
      v.fill()
      project()
    },
    changeOrigin() {
      v.fill({}, { accepted: false })
    },
    remove({ index }) {
      const i = Number(index)
      if (!writable() || !Number.isInteger(i) || i < 0 || !files[i]) return
      files.splice(i, 1)
      warn()
      showFiles()
    },
    submit: () => finish(true),
    draft: () => finish(false),
    retryWrite: persist,
  }
}, { keepDraft: true })
Page({
  ...editor,
  change(this: Binding, e: Parameters<typeof editor.change>[0]) {
    if (!this.context || this.busy || this.model?.uncertain) return
    if (e.currentTarget.dataset.field !== 'courseQuery') warn()
    editor.change.call(this, e)
  },
  cancelUpload(this: Binding) {
    void this.handlers?.cancelUpload?.({})
  },
})
