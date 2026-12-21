export { VIOLATION_CATEGORIES } from './generated/moderation.gen'

export const PREVIEW_MAX_BYTES = 50 * 1024 * 1024
export function isPreviewableMime(mime: string) {
  return /^(application\/pdf|image\/(png|gif|jpeg|webp)|text\/(plain|markdown))$/.test(mime)
}
