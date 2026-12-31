import { formatInstant, HttpError } from '@stuhelper/client-core'
import { screen, type Binding } from '../../runtime/page'
import { api, http, recheck } from '../../runtime/http'
import { session, type Schema } from '../../runtime/session'
import { allowed, has } from '../../runtime/routes'
import { miniProgramExtensions } from '../../runtime/extensions'
import { upload } from '../../runtime/files'
import { languages, ui, t } from '../../runtime/i18n'
import { avatarSource, readPublicProfile, usernamePattern } from './profile.shared'

const privacyKeys = [
  'show_avatar', 'show_bio', 'show_school', 'show_badge', 'show_department', 'show_grade',
  'show_reviews', 'show_resources',
] as const
const groupCardKeys = [
  'school', 'grade', 'department', 'name', 'student_id', 'gender', 'nickname',
] as const
type Profile = Schema['Profile']
type Patch = Omit<Schema['ProfileInputBody'], 'expected_revision'>
function fields(p: Profile) {
  return {
    username: p.username,
    display_name: p.display_name,
    avatar_url: p.avatar_asset_id || p.avatar_url?.startsWith('/') ? '' : p.avatar_url || '',
    bio: p.bio,
    preferred_school: p.preferred_school,
    preferred_locale: p.preferred_locale || '',
  }
}
function settings(p: Profile) {
  return {
    ...p.privacy_settings,
    ...Object.fromEntries(groupCardKeys.map((k) => ['gc_' + k, !!p.group_card_consent[k]])),
  }
}

const profile = screen('profile', (v) => {
  const { signal, form } = v
  const section = v.query.section
  const accountOnly = section === 'account' || section === 'closure'
  let saved: Profile | undefined
  let coolingDays = 0
  let warned = false
  let transfer: AbortController | undefined
  const showGroupCard = () =>
    miniProgramExtensions().some((ext) => !!ext.groupCardCapability && has(ext.groupCardCapability))
  function guard(dirty: boolean) {
    if (warned === dirty) return
    warned = dirty
    if (dirty) wx.enableAlertBeforeUnload?.({ message: t('common.leaveUnsaved') })
    else wx.disableAlertBeforeUnload?.()
  }
  signal.addEventListener('abort', () => guard(false))

  function changes(p: Profile) {
    return Object.fromEntries(Object.entries(fields(p)).flatMap(([key, original]) => {
      const value = key === 'bio' ? form[key] : form[key].trim()
      return value === original ? [] : [[key, value]]
    })) as Partial<ReturnType<typeof fields>>
  }
  function edited() {
    if (!saved) return
    const dirty = !!Object.keys(changes(saved)).length
    guard(dirty)
    v.set({ dirty, notice: '', phraseMatch: (form.phrase || '').trim() === t('security.closure.phrase') })
  }
  function project() {
    if (!saved) return
    const instant = (date: string) => formatInstant(date, ui.loadedLocale)
    const phrase = t('security.closure.phrase')
    v.set({
      changed: saved.username_changed_at ? t('profile.changed', { time: instant(saved.username_changed_at) }) : '',
      effective: saved.closure_effective_at ? t('profile.effective', { time: instant(saved.closure_effective_at) }) : '',
      grace: coolingDays
        ? t('security.closure.coolingDays', { days: coolingDays })
        : t('profile.grace'),
      hint: t('security.closure.typeToConfirm', { phrase }),
      typeHint: t('security.closure.typeHint', { phrase }),
      phraseMatch: (form.phrase || '').trim() === phrase,
      showGroupCard: showGroupCard(),
      languages: languages.map(({ value, name }) => ({ label: name, value })),
      schools: session.schools.filter((s) => s.status === 'active').map((s) => ({ value: s.slug, label: s.name })),
      grants: allowed('grants'),
    })
  }
  function apply(p: Profile, keepDraft = false) {
    if (!p || !Number.isSafeInteger(p.profile_revision)) throw new HttpError(422, 'invalid')
    const draft = keepDraft && saved ? changes(saved) : {}
    saved = p
    v.fill({ ...fields(p), ...draft }, settings(p))
    v.set({
      accountOnly, privacyKeys, groupCardKeys, username: p.username,
      initial: Array.from(p.display_name || p.username)[0],
      avatar: avatarSource(p.username, p.avatar_url),
      canClear: !!(p.avatar_url || p.avatar_asset_id || p.pending_avatar_asset_id),
      avatar_review_state: p.avatar_review_state,
      display_name_review_state: p.display_name_review_state,
      pending_display_name: p.pending_display_name || '',
      closing: !!p.closure_effective_at,
      preview: null,
    })
    project()
    edited()
  }
  async function load(keepDraft = false) {
    const [{ data }, closureStatus] = await Promise.all([
      api().GET('/api/v1/profile/me', { signal }),
      api().GET('/api/v1/profile/closure', { signal }).catch((error) => {
        if (signal.aborted || (error instanceof HttpError && [401, 403].includes(error.status))) throw error
        return undefined
      }),
    ])
    signal.throwIfAborted()
    coolingDays = closureStatus?.data?.cooling_days ?? 0
    apply(data!, keepDraft)
    v.fill({ phrase: '' }, { acknowledge: false })
    v.set({ phraseMatch: false })
  }
  async function patch(changes: Patch, keepDraft = true) {
    if (!saved || saved.closure_effective_at || session.principal?.closure_effective_at) return
    const revision = saved.profile_revision
    try {
      const { data } = await api().PATCH('/api/v1/profile/me', {
        signal,
        body: { ...changes, expected_revision: revision },
      })
      signal.throwIfAborted()
      apply(data!, keepDraft)
    } catch (error) {
      if (error instanceof HttpError && error.status === 409) {
        await load(keepDraft)
        if (changes.username && saved.profile_revision === revision) {
          v.set({ notice: t('profile.taken') })
          return
        }
      }
      if (changes.username && error instanceof HttpError && error.status === 429) {
        v.set({ notice: t('profile.cooldown') })
        return
      }
      throw error
    }
    v.done('profile.saved')
    if (changes.username || changes.display_name) await recheck()
  }
  async function closure(cancel: boolean) {
    if (!saved || !!saved.closure_effective_at !== cancel) return
    if (cancel) await api().DELETE('/api/v1/profile/closure', { signal })
    else {
      if (!v.flags.acknowledge || form.phrase.trim() !== t('security.closure.phrase')) return
      await api().POST('/api/v1/profile/closure', { signal })
    }
    signal.throwIfAborted()
    v.done(cancel ? 'security.closure.cancelled' : 'security.closure.requested')
    await recheck()
    if (!signal.aborted) await load()
  }
  return {
    load: () => load(!!saved),
    project,
    edited,
    async preview() {
      if (!saved) return
      v.set({ previewAvatarFailed: false, preview: await readPublicProfile(saved.username, signal) })
    },
    dismissPreview: () => v.set({ preview: null }),
    avatarFailed: () => v.set({ avatar: '' }),
    previewFailed: () => v.set({ previewAvatarFailed: true }),
    async uploadAvatar() {
      if (!saved || saved.closure_effective_at || !has('media')) return
      const file = await v.pick(true)
      signal.throwIfAborted()
      if (!has('media') || session.principal?.closure_effective_at) return
      if (!file) return
      if (!Number.isSafeInteger(file.size) || file.size <= 0)
        throw new HttpError(422, 'invalid')
      if (file.size > 5 * 1024 * 1024) throw new HttpError(413, 'payload_too_large')
      transfer = new AbortController()
      const uploading = AbortSignal.any([signal, http.binarySignal, transfer.signal])
      let id: string
      v.set({ uploading: true, progress: 0 })
      try {
        id = await upload(file, '', 'profile_avatar', uploading, (n) => {
          if (!uploading.aborted) v.set({ progress: Math.round((n * 100) / file.size) })
        })
        uploading.throwIfAborted()
      } catch (error) {
        if (transfer.signal.aborted) return
        throw error
      } finally {
        transfer = undefined
        if (!signal.aborted) v.set({ uploading: false, progress: 0 })
      }
      if (has('media')) await patch({ avatar_asset_id: id })
    },
    cancelUpload() {
      transfer?.abort()
    },
    clearAvatar: () => patch({ clear_avatar: true }),
    async privacy({ field, value }) {
      if (!saved) return
      // Revert the control immediately. Only a successful receipt can change it.
      v.fill({}, settings(saved))
      if (value !== 'true' && value !== 'false') return
      const enabled = value === 'true'
      if (privacyKeys.some((k) => k === field))
        await patch({ privacy_settings: { [field]: enabled } })
      else if (showGroupCard() && groupCardKeys.some((k) => 'gc_' + k === field))
        await patch({ group_card_consent: { [field.slice(3)]: enabled } })
    },
    async save() {
      if (!saved) return
      const patchBody = changes(saved) as Patch
      if ((patchBody.username !== undefined && !usernamePattern.test(patchBody.username)) ||
          (patchBody.display_name !== undefined && (!patchBody.display_name || Array.from(patchBody.display_name).length > 80)) ||
          (patchBody.avatar_url && (!patchBody.avatar_url.startsWith('https://') || !avatarSource(saved.username, patchBody.avatar_url))) ||
          (patchBody.preferred_locale !== undefined && !languages.some((l) => l.value === patchBody.preferred_locale)) ||
          Array.from(form.bio).length > 500 || Array.from(form.preferred_school).length > 100)
        throw new HttpError(422, 'invalid')
      await patch(patchBody, false)
    },
    close: () => closure(false),
    cancelClose: () => closure(true),
  }
})
Page({
  ...profile,
  cancelUpload(this: Binding) {
    void this.handlers?.cancelUpload?.({})
  },
  change(this: Binding, event: Parameters<typeof profile.change>[0]) {
    if (!this.context || this.busy) return
    profile.change.call(this, event)
    // Local typing must not lock the form or show a loading indicator.
    if (event.currentTarget.dataset.edit) void this.handlers?.edited?.({})
  },
})
