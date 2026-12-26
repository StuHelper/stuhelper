import { options, screen, violations } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { upload } from '../../runtime/files'
import type { Schema } from '../../runtime/session'
const textFields = [
  'name',
  'position',
  'education',
  'degree',
  'discipline',
  'biography',
  'research',
  'email',
  'phone',
  'office_location',
] as const
const kinds = ['correction', 'supplement', 'hide'] as const

Page(
  screen('homepage', (v) => {
    const path = { school: v.school, short_code: v.query.code }
    let manage = false
    let photo = ''
    const rules: Schema['HomepageFieldRule'][] = []
    async function load() {
      if (!path.short_code && v.query.id) {
        const teachers = path.school
          ? await api().GET('/api/v1/schools/{school}/teachers', {
              params: { path: { school: path.school }, query: { id: v.query.id } },
            })
          : undefined
        const found = teachers?.data?.items.find((t) => t.id === v.query.id)
        if (!found) {
          const schools = (await api().GET('/api/v1/schools')).data ?? []
          v.set({ schools: schools.map(({ slug, name }) => ({ slug, name })) })
          return
        }
        path.short_code = found.short_code
      }
      const hp = (
        await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage', {
          params: { path },
        })
      ).data!
      manage = hp.can_manage
      v.fill({
        kind: 'correction',
        field: 'position',
        reason: '',
        note: '',
        category: 'wrong_info',
      })
      v.set({
        manage,
        visible: hp.page_visibility === 'visible',
        categories: violations(),
        fields: options('teacherHomepage.fields.', textFields),
        kinds: options('teacherHomepage.kinds.', kinds),
        photo: false,
        rules,
        schools: [],
      })
      if (manage)
        v.set({
          requests:
            (
              await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage/requests', {
                params: { path },
              })
            ).data ?? [],
        })
    }
    return {
      load,
      async school({ slug }) {
        path.school = slug
        await load()
      },
      add() {
        const field = textFields.find((x) => x === v.form.field)
        const text = v.form.value?.trim()
        if (!field || (!v.flags.hidden && !text)) return v.done('error.invalid')
        const rule = {
          field: { field },
          hidden: !!v.flags.hidden,
          override: v.flags.hidden ? undefined : { text },
        }
        const index = rules.findIndex((r) => r.field.field === field)
        if (index < 0) rules.push(rule)
        else rules[index] = rule
        v.fill({ value: '' }, { hidden: false })
        v.set({ rules })
      },
      remove({ index }) {
        rules.splice(Number(index), 1)
        v.set({ rules })
      },
      async photo() {
        const file = await v.pick(true)
        if (file.size > 2 * 1024 * 1024) return v.done('error.payload_too_large')
        photo = await upload(file, path.school, 'teacher_homepage_image', v.signal, () => {})
        v.set({ photo: true })
      },
      async apply() {
        const kind = kinds.find((k) => k === v.form.kind)
        const reason = v.form.reason?.trim()
        if (!manage || !kind || !reason || (kind !== 'hide' && !rules.length && !photo))
          return v.done('error.invalid')
        await api().POST('/api/v1/schools/{school}/teachers/{short_code}/homepage/requests', {
          params: { path, ...mutation() },
          body: {
            kind,
            reason,
            note: v.form.note || undefined,
            ...(kind === 'hide' ? {} : { rules, photo_asset_id: photo || undefined }),
          },
        })
        rules.length = 0
        photo = ''
        v.done('teacherHomepage.requestSubmitted')
        await load()
      },
      async complain() {
        if (!v.form.complaint?.trim()) return v.done('error.invalid')
        await api().POST('/api/v1/schools/{school}/teachers/{short_code}/homepage/complaints', {
          params: { path, ...mutation() },
          body: { category: v.form.category, reason: v.form.complaint.trim() },
        })
        v.fill({ complaint: '' })
        v.done('teacherHomepage.complaintSent')
      },
    }
  }),
)
