import { origin } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { screen } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import { canWrite, privateApi, uncertain, webURL } from './open-platform'

type Decision = Schema['AuthorizeDecisionBody']
type Request = Omit<Decision, 'decision' | 'granted_scopes'>
type Preview = Schema['AuthorizePreview']
const invalid = 'openPlatform.authorize.invalidParams'
const unavailable = 'openPlatform.authorize.callbackUnavailable'
const fields = [
  'client_id',
  'redirect_uri',
  'scope',
  'response_type',
  'state',
  'code_challenge',
  'code_challenge_method',
]
const responseFields = ['state', 'code', 'error', 'error_description', 'error_uri', 'scope', 'iss']

function requestParams(raw: Record<string, string>): Request | undefined {
  const {
    client_id,
    redirect_uri,
    response_type,
    scope,
    state,
    code_challenge,
    code_challenge_method,
  } = raw
  const target = webURL(redirect_uri, true)
  if (
    !target ||
    redirect_uri.length > 512 ||
    ['code', 'error', 'client_secret', 'access_token', 'code_verifier'].some((k) =>
      Object.hasOwn(raw, k),
    ) ||
    responseFields.some((k) => target.searchParams.has(k)) ||
    !client_id ||
    client_id.length < 8 ||
    client_id.length > 80 ||
    response_type !== 'code' ||
    !scope?.trim() ||
    scope.length > 256 ||
    !state ||
    state.length < 8 ||
    state.length > 256 ||
    code_challenge_method !== 'S256' ||
    !/^[A-Za-z0-9_-]{43}$/.test(code_challenge)
  )
    return
  // In particular, state is opaque. Do not trim, re-decode, or regenerate it.
  return {
    client_id,
    redirect_uri,
    response_type,
    scope,
    state,
    code_challenge,
    code_challenge_method,
  }
}

function pastedRequest(text: string) {
  // Parse only the seven parameters. Never load the pasted link or use it as an API origin.
  const url = webURL(text.trim(), true)
  if (
    !url ||
    url.origin !== new URL(origin).origin ||
    url.pathname !== '/oauth/authorize' ||
    [...url.searchParams.keys()].some((k) => !fields.includes(k)) ||
    fields.some((k) => url.searchParams.getAll(k).length !== 1)
  )
    return
  return requestParams(Object.fromEntries(url.searchParams))
}

function matchesRequest(q: Request, preview: Preview) {
  const requested = new Set(q.scope.split(' ').filter(Boolean))
  const scopes = preview.requested_scopes
  return (
    preview.client_id === q.client_id &&
    preview.state === q.state &&
    preview.redirect_uri === q.redirect_uri &&
    !!preview.name &&
    Array.isArray(scopes) &&
    scopes.length > 0 &&
    scopes.length <= 16 &&
    requested.size === scopes.length &&
    new Set(scopes).size === scopes.length &&
    scopes.every((s) => requested.has(s))
  )
}

// The provider may reorder registered query parameters. It may not change
// their values, choose a different endpoint, or mix a denial with a code.
function matchesCallback(q: Request, raw: string, decision: Decision['decision']) {
  const target = webURL(raw)
  const registered = webURL(q.redirect_uri)
  if (
    !target ||
    !registered ||
    raw.split('?')[0] !== q.redirect_uri.split('?')[0] ||
    target.origin !== registered.origin ||
    target.pathname !== registered.pathname
  )
    return false
  const params = target.searchParams
  if (params.get('state') !== q.state) return false
  const allowed =
    decision === 'approve'
      ? ['code', 'state', 'scope', 'iss']
      : ['error', 'error_description', 'error_uri', 'state', 'iss']
  if (decision === 'approve' ? !params.get('code') : params.get('error') !== 'access_denied')
    return false
  for (const key of new Set([...registered.searchParams.keys(), ...params.keys()])) {
    const values = params.getAll(key)
    if (allowed.includes(key)) {
      if (values.length !== 1) return false
    } else {
      const original = registered.searchParams.getAll(key)
      if (values.length !== original.length || values.some((v, i) => v !== original[i]))
        return false
    }
  }
  return true
}

Page(
  screen('oauthAuthorize', (v) => {
    const { signal } = v
    const direct = fields.some((key) => Object.hasOwn(v.query, key))
    let request = direct ? requestParams(v.query) : undefined
    // A hidden page must not replay a one-time request when it becomes visible again.
    for (const key of Object.keys(v.query)) delete v.query[key]
    let preview: Preview | undefined
    let finished = false
    signal.addEventListener('abort', () => {
      request = preview = undefined
    })

    function clear(notice = '', callback = '') {
      preview = request = undefined
      for (const key of Object.keys(v.flags)) delete v.flags[key]
      v.fill({ request: '' })
      v.set({ preview: null, redirect: '', notice, callback, finished })
    }
    function project() {
      if (preview)
        v.set({
          redirect: t('openPlatform.authorize.redirectNotice', { uri: preview.redirect_uri }),
          canApprove: preview.requested_scopes.some((scope) => v.flags[scope] === true),
        })
    }
    const supported = () => wx.canIUse?.('web-view') === true
    async function load() {
      if (finished) return
      if (!request) return clear(direct ? invalid : '')
      if (!canWrite()) return clear('error.forbidden')
      if (!supported() || !webURL(request.redirect_uri)) return clear(unavailable)
      preview = undefined
      v.set({ notice: '', preview: null })
      const { data } = await privateApi().GET('/api/v1/oauth/authorize/preview', {
        params: { query: request },
        signal,
      })
      signal.throwIfAborted()
      if (!request || !data || !matchesRequest(request, data)) return clear(invalid)
      preview = data
      const { name, description, client_id, requested_scopes, already_granted_scopes } = data
      v.fill({}, Object.fromEntries(requested_scopes.map((scope) => [scope, true])))
      v.set({ preview: { name, description, client_id, requested_scopes, already_granted_scopes } })
      project()
    }
    async function decide(decision: Decision['decision']) {
      if (!request || !preview || finished) return
      if (!canWrite()) return clear('error.forbidden')
      if (!supported()) return clear(unavailable)
      const selected = preview.requested_scopes.filter((scope) => v.flags[scope] === true)
      if (decision === 'approve' && !selected.length) return v.done('error.invalid')
      const body = {
        ...request,
        decision,
        granted_scopes: decision === 'approve' ? selected : undefined,
      }
      try {
        const { data } = await privateApi().POST('/api/v1/oauth/authorize', { body, signal })
        signal.throwIfAborted()
        finished = true
        if (
          !canWrite() ||
          !request ||
          !data ||
          !matchesCallback(request, data.redirect_to, decision)
        )
          return clear(invalid)
        clear('', data.redirect_to)
      } catch (error) {
        if (signal.aborted || !uncertain(error)) throw error
        finished = true
        clear('openPlatform.authorize.uncertainHint')
      }
    }
    return {
      load,
      project,
      preview() {
        if (finished || preview) return
        request = pastedRequest(v.form.request || '')
        v.fill({ request: '' })
        if (!request) return clear(invalid)
        return load()
      },
      cancel: () => clear(),
      approve: () => decide('approve'),
      deny: () => decide('deny'),
      callbackError() {
        if (finished) clear(unavailable)
      },
    }
  }),
)
