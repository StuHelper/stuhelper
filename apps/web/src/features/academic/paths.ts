export interface Addressable {
  short_code: string
}

function subjectPrefix(kind: 'course' | 'teacher'): string {
  return kind === 'course' ? '/courses' : '/teachers'
}

export function subjectAddressPath(kind: 'course' | 'teacher', address: string): string {
  return `${subjectPrefix(kind)}/${encodeURIComponent(address)}`
}

export function subjectPath(kind: 'course' | 'teacher', target: Addressable | string): string {
  return subjectAddressPath(kind, typeof target === 'string' ? target : target.short_code)
}
export const coursePath = (target: Addressable | string) => subjectPath('course', target)
export const teacherPath = (target: Addressable | string) => subjectPath('teacher', target)
