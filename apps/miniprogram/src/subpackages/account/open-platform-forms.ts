import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import { webURL } from './open-platform'

export const scopes = [
  'profile:read',
  'catalog:read',
  'groups:read',
  'public_reviews:read',
  'schedule:read',
  'offline_access',
]
export const grantTypes = ['authorization_code', 'refresh_token', 'client_credentials']
export const events = [
  'webhook.test',
  'oauth.grant.revoked',
  'open_platform.app.approved',
  'open_platform.app.suspended',
]

export function selected(v: View, keys: string[]) {
  return keys.filter((key) => v.flags[key] === true)
}
export function checks(keys: string[], values: string[]) {
  return Object.fromEntries(keys.map((key) => [key, values.includes(key)]))
}

export function appFields(
  v: View,
  available: string[],
  clientType: Schema['OAuthApp']['client_type'],
) {
  const name = v.form.name.trim()
  const description = v.form.description.trim()
  const homepage_url = v.form.homepage.trim()
  const redirect_uris = v.form.redirects
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
  const allowed_scopes = selected(v, available)
  const grant_types = selected(v, grantTypes)
  const code = grant_types.includes('authorization_code')
  const refresh = grant_types.includes('refresh_token')
  if (
    name.length < 2 ||
    name.length > 80 ||
    description.length > 500 ||
    homepage_url.length > 512 ||
    (homepage_url && !webURL(homepage_url.split('#')[0])) ||
    !allowed_scopes.length ||
    !grant_types.length ||
    (clientType === 'public' && grant_types.includes('client_credentials')) ||
    (allowed_scopes.includes('offline_access') && !refresh) ||
    (!code &&
      (refresh || allowed_scopes.some((s) => s === 'profile:read' || s === 'schedule:read'))) ||
    (code && !redirect_uris.length) ||
    redirect_uris.length > 10 ||
    new Set(redirect_uris).size !== redirect_uris.length ||
    redirect_uris.some((uri) => uri.length > 512 || !webURL(uri, clientType === 'public'))
  )
    return
  return { name, description, homepage_url, redirect_uris, allowed_scopes, grant_types }
}

type Ack = Schema['AcknowledgeNoticeBody']['acknowledgement']
export function transitions(status: Schema['DeletionNotice']['acknowledgement']): Ack[] {
  switch (status) {
    case 'pending':
      return ['received', 'deleted']
    case 'received':
      return ['retention_exception', 'deleted']
    case 'retention_exception':
      return ['deleted']
    default:
      return []
  }
}
