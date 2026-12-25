import type { ChallengeHandler } from '@stuhelper/client-core'

export interface MiniProgramRouteMeta {
  path: string
  title: string
  member?: boolean
  capability?: string
  permission?: string
}

export interface MiniProgramMeEntry {
  route: string
  label: string
  capability?: string
}

export interface MiniProgramExtension {
  id: string
  routes?: Record<string, MiniProgramRouteMeta>
  meEntries?: MiniProgramMeEntry[]
  guardChallengeHandler?: ChallengeHandler
  i18nBundles?: Record<string, Record<string, string>>
}

const registered: MiniProgramExtension[] = []

export function registerMiniProgramExtensions(extensions: readonly MiniProgramExtension[] = []) {
  registered.length = 0
  let guardHandlers = 0
  for (const ext of extensions) {
    if (ext.guardChallengeHandler) {
      guardHandlers++
      if (guardHandlers > 1) {
        throw new Error('Duplicate guardChallengeHandler extension registration')
      }
    }
    registered.push(ext)
  }
}

export function miniProgramExtensions(): readonly MiniProgramExtension[] {
  return registered
}

export function extensionGuardChallengeHandler(): ChallengeHandler | undefined {
  return registered.find((ext) => ext.guardChallengeHandler)?.guardChallengeHandler
}
