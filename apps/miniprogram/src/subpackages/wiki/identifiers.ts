import { HttpError } from '@stuhelper/client-core'

export const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/
export const shortCode = /^[1-9]\d{9}$/
export function requirePath(school: string, code?: string) {
  if (!/^[a-z0-9][a-z0-9-]{1,47}$/.test(school) || (code !== undefined && !shortCode.test(code)))
    throw new HttpError(400, 'invalid')
}
