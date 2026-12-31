import { t } from '../../runtime/i18n'
import { screen, options, type Binding } from '../../runtime/page'
import { api } from '../../runtime/http'
import { go } from '../../runtime/routes'
import { myPost, editable, type Post } from './owner'
import { upload } from '../../runtime/files'
import { publishSession, session, type Schema } from '../../runtime/session'
import { channels, zones, targetPicker } from '../../pages/feed.targets'
import { campuses, schoolChoices, tags, writes } from './fields'

const warn = () => wx.enableAlertBeforeUnload?.({ message: t('common.leaveUnsaved') })
const editor = screen('publish', (v) => {
  const path = { short_code: v.query.code },
    { school, signal } = v
  const write = writes(v)
  let original: Post | undefined,
    meta: Schema['CommunityMeta'] | undefined,
    prepared = false
  let transfer: AbortController | undefined
  const files: { id: string; name: string }[] = []
  let stale = false
  signal.addEventListener(
    'abort',
    () => {
      transfer?.abort()
      original = meta = undefined
      files.length = 0
      wx.disableAlertBeforeUnload?.({})
    },
    { once: true },
  )
  const picker = targetPicker(v, () => meta?.extension_channels ?? [])
  const writable = () =>
    prepared && !stale && !signal.aborted && !!session.principal && !session.principal.closure_effective_at
  function project() {
    if (!meta) return
    picker.project()
    v.set({
      titleLength: [...v.form.title].length,
      allow: meta.allow_anonymous,
      pending: meta.moderation_mode === 'pending',
      edit: !!original,
      channels: channels(meta.extension_channels ?? [], v.form.zone),
      zones: options('community.', zones),
      campuses: schoolChoices(school),
      images: files.map((f) => f.name),
    })
  }
  async function load() {
    if (prepared) return
    const { data } = await api().GET('/api/v1/schools/{school}/community/meta', {
      params: { path: { school } },
      signal,
    })
    signal.throwIfAborted()
    meta = data!
    if (school === session.school) {
      session.postsEnabled = meta.posts_enabled
      publishSession()
    }
    if (!meta.posts_enabled) return v.set({ disabled: true })
    const p = !path.short_code
      ? undefined
      : v.query.mine === '1'
        ? await myPost(path.short_code, signal)
        : (await api().GET('/api/v1/community/posts/{short_code}', { params: { path }, signal }))
            .data
    signal.throwIfAborted()
    if (path.short_code && (!p || !('body' in p) || !editable(p) || p.school !== school))
      return v.set({ disabled: true })
    original = p && 'body' in p ? p : undefined
    const specs = meta.extension_channels ?? []
    const zone =
      original?.zone ||
      zones.find((z) => z === v.query.zone) ||
      zones.find((z) => channels(specs, z).some((c) => c.value === v.query.channel)) ||
      'square'
    const choices = channels(specs, zone)
    const channel =
      original?.channel ||
      choices.find((c) => c.value === v.query.channel)?.value ||
      choices[0].value
    if (!choices.some((c) => c.value === channel)) return v.set({ disabled: true })
    const linkedKind = original ? original.linked_kind : v.query.linked_kind
    const linkedId = original ? original.linked_id : v.query.linked_id
    if (
      !original &&
      (!!linkedKind !== !!linkedId || (v.query.channel && channel !== v.query.channel))
    )
      return v.set({ disabled: true })
    v.fill(
      {
        title: original?.title ?? '',
        body: original?.body ?? '',
        tags: original?.tags.join(', ') ?? '',
        zone,
        channel,
        campusId: campuses(school).find((c) => c.slug === v.query.campus)?.id ?? '',
        location: original?.mutual_aid?.location ?? '',
        time: original?.mutual_aid?.time_hint ?? '',
        contact: original?.mutual_aid?.contact_hint ?? '',
      },
      { anonymous: !!original?.anonymous },
    )
    if (linkedKind && !original && !picker.allowed(linkedKind)) return v.set({ disabled: true })
    await picker.restore(
      linkedKind || '',
      linkedId || '',
      original?.linked_title || original?.linked_card?.title,
    )
    signal.throwIfAborted()
    files.length = 0
    for (const image of original?.images ?? [])
      files.push({ id: image.media_asset_id, name: (files.length + 1) + ' · ' + image.mime_type })
    stale = false
    prepared = true
    v.set({ disabled: false, conflict: false })
    project()
  }
  return {
    load,
    project,
    ...picker.actions,
    async restored() {
      if (!prepared) return
      warn()
      await picker.restore(v.form.linkedKind || '', v.form.linkedId || '')
      project()
    },
    conflict() {
      if (original) { stale = true; v.set({ conflict: true }) }
    },
    reload() {
      prepared = false
      return load()
    },
    cancel() {
      wx.disableAlertBeforeUnload?.({})
      v.back()
    },
    zone() {
      if (!meta || original || !writable()) return
      if (!zones.some((z) => z === v.form.zone)) return
      v.fill({ channel: channels(meta.extension_channels, v.form.zone)[0].value })
      if (!picker.allowed(v.form.linkedKind)) picker.reset()
      project()
    },
    cancelUpload() {
      transfer?.abort()
    },
    async image() {
      if (!writable() || files.length >= 9) return
      const controller = new AbortController()
      transfer = controller
      try {
        const f = await v.pick(true)
        controller.signal.throwIfAborted()
        if (!f) return
        if (!Number.isSafeInteger(f.size) || f.size < 1 || f.size > 10 * 1024 * 1024)
          return v.done('error.payload_too_large')
        if (!/\.(png|jpe?g|webp|gif)$/i.test(f.name)) return v.done('error.unsupported_media_type')
        v.set({ uploading: true, progress: 0 })
        warn()
        const id = await upload(f, school, 'community_image', controller.signal, (n) => {
          if (!controller.signal.aborted) v.set({ progress: Math.round((n * 100) / f.size) })
        })
        if (controller.signal.aborted || !writable()) return
        if (id && !files.some((x) => x.id === id)) files.push({ id, name: f.name })
        project()
      } catch (error) {
        if (!controller.signal.aborted) throw error
      } finally {
        transfer = undefined
        if (!signal.aborted) v.set({ uploading: false, progress: 0 })
      }
    },
    removeImage({ index }) {
      if (!writable() || !/^\d+$/.test(index) || Number(index) >= files.length) return
      warn()
      files.splice(Number(index), 1)
      project()
    },
    async submit() {
      if (!writable() || !meta?.posts_enabled || (!!path.short_code && !original)) return
      const { title, body, channel, campusId, linkedKind, linkedId, location, time, contact } =
        v.form
      const zone = zones.find((z) => z === v.form.zone),
        values = tags(v.form.tags, 4, 64)
      if (
        !zone ||
        !channels(meta.extension_channels ?? [], zone).some((o) => o.value === channel) ||
        !title.trim() ||
        [...title].length > 120 ||
        !body.trim() ||
        [...body].length > 8000 ||
        !values ||
        !!linkedKind !== !!linkedId ||
        (linkedKind && !picker.allowed(linkedKind)) ||
        (v.flags.anonymous && !meta.allow_anonymous) ||
        (!original && campusId && !campuses(school).some((c) => c.id === campusId)) ||
        (zone === 'mutual_aid' && [location, time, contact].some((x) => [...x].length > 200))
      )
        return v.done('error.invalid')
      const fields = {
        title,
        body,
        tags: values,
        anonymous: !!v.flags.anonymous,
        linked_kind: linkedKind,
        linked_id: linkedId || undefined,
        media_asset_ids: files.map((f) => f.id),
        mutual_aid:
          zone === 'mutual_aid' ? { location, time_hint: time, contact_hint: contact } : undefined,
      }
      const { data } = original
        ? await write(['edit', path, original.revision, fields], (headers) =>
            api().PATCH('/api/v1/community/posts/{short_code}', {
              signal,
              params: { path, ...headers },
              body: { ...fields, expected_revision: original!.revision },
            }),
          )
        : await write(['create', school, zone, channel, campusId, fields], (headers) =>
            api().POST('/api/v1/schools/{school}/community/posts', {
              signal,
              params: { path: { school }, ...headers },
              body: { ...fields, zone, channel, campus_id: campusId || undefined },
            }),
          )
      prepared = false
      v.saved()
      if (data?.state === 'pending') {
        v.done('resources.pending')
        go('feed', { section: 'posts', mine: '1' })
      } else if (!original && data?.short_code) go('post', { school, code: data.short_code }, 'replace')
      else v.back()
    },
  }
}, { keepDraft: true })
Page({
  ...editor,
  change(this: Binding, e: Parameters<typeof editor.change>[0]) {
    if (!this.context || this.busy) return
    if (e.currentTarget.dataset.field !== 'targetQuery') warn()
    editor.change.call(this, e)
    if (e.currentTarget.dataset.field === 'title')
      this.context.set({ titleLength: [...this.context.form.title].length })
  },
  act(this: Binding, e: Parameters<typeof editor.act>[0]) {
    if (!this.context || this.busy) return
    if (['linkKind', 'chooseTarget'].includes(e.currentTarget.dataset.action)) warn()
    editor.act.call(this, e)
  },
  cancelUpload(this: Binding) {
    void this.handlers?.cancelUpload?.({})
  },
})
