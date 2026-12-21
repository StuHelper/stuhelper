/** Fixed violation categories in the moderation contract order. */
export const VIOLATION_CATEGORIES = [
  'illegal_content',
  'pornography',
  'gambling_drugs',
  'fraud',
  'violence_threat',
  'minors_harm',
  'personal_attack',
  'harassment_discrimination',
  'defamation_rumor',
  'privacy_leak',
  'impersonation',
  'copyright',
  'other_ip',
  'academic_integrity',
  'leaked_exam',
  'fake_review',
  'wrong_teacher',
  'wrong_info',
  'spam',
  'malware',
  'duplicate',
  'low_quality',
  'author_update',
  'other',
] as const

export const PREVIEW_MAX_BYTES = 50 * 1024 * 1024
export function isPreviewableMime(mime: string) {
  return /^(application\/pdf|image\/(png|gif|jpeg|webp)|text\/(plain|markdown))$/.test(mime)
}
