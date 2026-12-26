import { screen } from '../../runtime/page'
import { api, recheck } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
import { upload } from '../../runtime/files'
import { ui, t } from '../../runtime/i18n'

const privacyKeys = [
  'show_avatar',
  'show_bio',
  'show_school',
  'show_badge',
  'show_department',
  'show_grade',
  'show_reviews',
  'show_resources',
] as const

const groupCardKeys = [
  'school',
  'grade',
  'department',
  'name',
  'student_id',
  'gender',
  'nickname',
] as const

Page(
  screen('profile', (v) => {
    let previous = ''
    let preferred = ''
    let initialAvatarUrl = ''
    let revision: number | undefined
    async function load() {
      revision = undefined
      apply((await api().GET('/api/v1/profile/me', { signal: v.signal })).data!)
      if (v.query.section === 'closure') wx.pageScrollTo({ selector: '#closure', duration: 0 })
    }
    function apply(p: Schema['Profile']) {
      revision = p.profile_revision
      const { username, display_name, bio, preferred_school } = p
      const editableAvatarUrl =
        p.avatar_asset_id || !p.avatar_url || p.avatar_url.startsWith('/') ? '' : p.avatar_url
      previous = username
      preferred = preferred_school
      initialAvatarUrl = editableAvatarUrl
      const gcFlags = Object.fromEntries(
        groupCardKeys.map((k) => ['gc_' + k, !!p.group_card_consent[k]]),
      )
      v.fill(
        { username, display_name, avatar_url: editableAvatarUrl, bio, preferred_school },
        { ...p.privacy_settings, ...gcFlags },
      )
      v.set({
        privacyKeys,
        groupCardKeys,
        avatar_url: p.avatar_url,
        avatar_review_state: p.avatar_review_state,
        display_name_review_state: p.display_name_review_state,
        pending_display_name: p.pending_display_name || '',
        closing: !!p.closure_effective_at,
        hint: t('security.closure.typeToConfirm', { phrase: t('security.closure.phrase') }),
      })
    }
    async function patch(changes: Omit<Schema['ProfileInputBody'], 'expected_revision'>) {
      if (revision === undefined) return load()
      const { data } = await api().PATCH('/api/v1/profile/me', {
        signal: v.signal,
        body: { ...changes, expected_revision: revision },
      })
      apply(data!)
      v.done('profile.saved')
      await recheck()
    }
    return {
      load,
      conflict: load,
      async uploadAvatar() {
        const file = await v.pick(true)
        const assetId = await upload(file, '', 'profile_avatar', v.signal, () => {})
        await patch({ avatar_asset_id: assetId })
      },
      async save() {
        const { username, display_name, avatar_url, bio, preferred_school } = v.form
        const privacy_settings = Object.fromEntries(privacyKeys.map((k) => [k, !!v.flags[k]]))
        const group_card_consent = Object.fromEntries(
          groupCardKeys.map((k) => [k, !!v.flags['gc_' + k]]),
        )
        const trimmedAvatarUrl = (avatar_url ?? '').trim()
        await patch({
          username: previous !== username ? username : undefined,
          display_name,
          avatar_url: trimmedAvatarUrl !== initialAvatarUrl ? trimmedAvatarUrl : undefined,
          bio,
          preferred_school: preferred_school === preferred ? undefined : preferred_school,
          preferred_locale: ui.loadedLocale,
          privacy_settings,
          group_card_consent,
        })
      },
      async close() {
        if (v.form.phrase !== t('security.closure.phrase')) return
        await api().POST('/api/v1/profile/closure')
        await recheck()
        if (!v.signal.aborted) await load()
      },
      async cancelClose() {
        await api().DELETE('/api/v1/profile/closure')
        await recheck()
        if (!v.signal.aborted) await load()
      },
    }
  }),
)
