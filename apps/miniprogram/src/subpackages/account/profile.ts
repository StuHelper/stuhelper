import { screen } from '../../runtime/page'
import { api, recheck } from '../../runtime/http'
import { choose, upload } from '../../runtime/files'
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
    let initialAvatarUrl = ''
    async function load() {
      const p = (await api().GET('/api/v1/profile/me')).data!
      const { username, display_name, bio, preferred_school } = p
      const editableAvatarUrl =
        p.avatar_asset_id || !p.avatar_url || p.avatar_url.startsWith('/') ? '' : p.avatar_url
      previous = username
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
    return {
      load,
      async uploadAvatar() {
        const file = await choose(true)
        const ac = new AbortController()
        const assetId = await upload(file, '', 'profile_avatar', ac.signal, () => {})
        await api().PATCH('/api/v1/profile/me', { body: { avatar_asset_id: assetId } })
        v.done('profile.saved')
        await recheck()
        await load()
      },
      async save() {
        const { username, display_name, avatar_url, bio, preferred_school } = v.form
        const privacy_settings = Object.fromEntries(
          privacyKeys.map((k) => [k, !!v.flags[k]]),
        )
        const group_card_consent = Object.fromEntries(
          groupCardKeys.map((k) => [k, !!v.flags['gc_' + k]]),
        )
        const trimmedAvatarUrl = (avatar_url ?? '').trim()
        await api().PATCH('/api/v1/profile/me', {
          body: {
            username: previous !== username ? username : undefined,
            display_name,
            avatar_url: trimmedAvatarUrl !== initialAvatarUrl ? trimmedAvatarUrl : undefined,
            bio,
            preferred_school,
            preferred_locale: ui.loadedLocale,
            privacy_settings,
            group_card_consent,
          },
        })
        v.done('profile.saved')
        await recheck()
        await load()
      },
      async close() {
        if (v.form.phrase !== t('security.closure.phrase')) return
        await api().POST('/api/v1/profile/closure')
        await load()
      },
      async cancelClose() {
        await api().DELETE('/api/v1/profile/closure')
        await load()
      },
    }
  }),
)
