import { options, screen, violations, type Binding } from '../../runtime/page'
import { api, retryable } from '../../runtime/http'
import { upload } from '../../runtime/files'
import { session, type Schema } from '../../runtime/session'
const textFields = [
  'name',
  'position',
  'education',
  'degree',
  'discipline',
  'hire_date',
  'fields',
  'sections',
  'biography',
  'research',
  'email',
  'phone',
  'office_location',
] as const
const kinds = ['correction', 'supplement', 'hide'] as const

Page({
  ...screen('homepage', (v) => {
    let transfer: AbortController | undefined
    const path = { school: v.school, short_code: v.query.code }
    let manage = false,
      visible = false
    const canWrite = () => manage && !session.principal?.closure_effective_at
    const submit = retryable(v.signal), complain = retryable(v.signal)
    let photo = ''
    const rules: Schema['HomepageFieldRule'][] = []
    async function load() {
      manage = visible = false
      v.set({ manage: false, visible: null, requests: [], schools: [], rules: [], photo: false })
      if (!path.short_code && v.query.id) {
        const teachers = path.school
          ? await api().GET('/api/v1/schools/{school}/teachers', {
              signal: v.signal,
              params: { path: { school: path.school }, query: { id: v.query.id } },
            })
          : undefined
        const found = teachers?.data?.items.find((t) => t.id === v.query.id)
        if (!found) {
          const schools = (await api().GET('/api/v1/schools', { signal: v.signal })).data ?? []
          v.set({ schools: schools.map(({ slug, name }) => ({ slug, name })) })
          return
        }
        path.short_code = found.short_code
      }
      if (!path.school || !path.short_code) return v.done('error.invalid')
      const hp = (
        await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage', {
          signal: v.signal,
          params: { path },
        })
      ).data!
      manage = hp.can_manage
      visible = !!hp.profile && hp.page_visibility === 'visible'
      if (!canWrite()) {
        photo = ''
        rules.length = 0
      }
      if (!v.form.kind) v.fill({
        kind: 'correction',
        field: 'position',
        reason: '',
        note: '',
        value: '',
        label: '',
        complaint: '',
        category: 'wrong_info',
      })
      v.set({
        manage,
        visible,
        stopped: hp.page_visibility === 'stopped',
        categories: violations(),
        fields: options('teacherHomepage.fields.', textFields),
        kinds: options('teacherHomepage.kinds.', kinds),
        photo: !!photo,
        rules,
        schools: [],
      })
      if (manage)
        v.set({
          requests:
            (
              await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage/requests', {
                signal: v.signal,
                params: { path },
              })
            ).data ?? [],
        })
    }
    return {
      load,
      async school({ slug }) {
        if (path.short_code || !slug) return
        path.school = slug
        await load()
      },
      add() {
        if (!canWrite()) return
        const field = textFields.find((x) => x === v.form.field)
        const text = v.form.value?.trim()
        if (!field || (!v.flags.hidden && !text)) return v.done('error.invalid')
        const dynamic = field === 'fields' || field === 'sections'
        const label = dynamic ? v.form.label?.trim() : undefined
        const key = (value = '') => value.normalize('NFKC').trim().replace(/:+$/, '').trim().replace(/\s+/g, ' ').toLowerCase()
        if ((dynamic && (!label || !key(label) || [...label].length > 160)) ||
          (!v.flags.hidden && [...text].length > 32000)) return v.done('error.invalid')
        const rule = {
          field: { field, label },
          hidden: !!v.flags.hidden,
          override: v.flags.hidden ? undefined : { text },
        }
        const index = rules.findIndex((r) => r.field.field === field && key(r.field.label) === key(label))
        if (index < 0) rules.push(rule)
        else rules[index] = rule
        v.fill({ value: '', label: '' }, { hidden: false })
        v.set({ rules })
      },
      remove({ index }) {
        if (!canWrite() || !rules[Number(index)]) return
        rules.splice(Number(index), 1)
        v.set({ rules })
      },
      async photo() {
        if (!canWrite()) return
        const file = await v.pick(true)
        v.signal.throwIfAborted()
        if (!file) return
        if (!/\.(png|jpe?g)$/i.test(file.name)) return v.done('error.unsupported_media_type')
        if (!Number.isSafeInteger(file.size) || file.size <= 0 || file.size > 2 * 1024 * 1024)
          return v.done('error.payload_too_large')
        transfer = new AbortController()
        const signal = AbortSignal.any([v.signal, transfer.signal])
        v.set({ uploading: true })
        try {
          photo = await upload(file, path.school, 'teacher_homepage_image', signal, () => {})
          v.set({ photo: true })
        } catch (error) {
          if (!transfer.signal.aborted) throw error
        } finally {
          transfer = undefined
          if (!v.signal.aborted) v.set({ uploading: false })
        }
      },
      cancelPhoto() { transfer?.abort() },
      async apply() {
        const kind = kinds.find((k) => k === v.form.kind)
        const reason = v.form.reason?.trim()
        if (!canWrite() || !kind || !reason || [...reason].length > 500 || [...v.form.note].length > 1000 || (kind !== 'hide' && !rules.length && !photo))
          return v.done('error.invalid')
        const body = {
            kind,
            reason,
            note: v.form.note || undefined,
            ...(kind === 'hide' ? {} : { rules, photo_asset_id: photo || undefined }),
        }
        await submit([path, body], (params) => api().POST('/api/v1/schools/{school}/teachers/{short_code}/homepage/requests', {
          signal: v.signal, params: { path, ...params }, body,
        }))
        v.fill({ reason: '', note: '' })
        rules.length = 0
        photo = ''
        v.done('teacherHomepage.requestSubmitted')
        await load()
      },
      async complain() {
        if (!visible || session.principal?.closure_effective_at) return
        if (!v.form.complaint?.trim()) return v.done('error.invalid')
        const body = { category: v.form.category, reason: v.form.complaint.trim() }
        await complain([path, body], (params) => api().POST('/api/v1/schools/{school}/teachers/{short_code}/homepage/complaints', {
          signal: v.signal, params: { path, ...params }, body,
        }))
        v.fill({ complaint: '' })
        v.done('teacherHomepage.complaintSent')
      },
    }
  }),
  cancelUpload(this: Binding) { this.handlers?.cancelPhoto({}) },
})
