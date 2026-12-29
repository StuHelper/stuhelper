// The palette itself lives in app.wxss. Never interpolate arbitrary payloads into class names.
export function hash31(seed: string) {
  let hash = 0
  for (const rune of seed) hash = (Math.imul(hash, 31) + rune.codePointAt(0)!) & 0x7fffffff
  return hash
}
export function avatarTone(seed: string) {
  return (hash31(seed) % 6) + 1
}
const channels = ['course', 'campus', 'resource', 'market', 'team', 'review']
export function coverTone(channel: string) {
  return channels.includes(channel) ? channel : channels[hash31(channel) % channels.length]
}
const heights = [168, 132, 106]
export function coverHeight(id: string) {
  return heights[hash31(id) % heights.length]
}
export function fileTone(ext: string) {
  if (ext === 'PDF') return 'pdf'
  if (['PPT', 'PPTX'].includes(ext)) return 'pptx'
  if (['ZIP', 'RAR', '7Z', 'TAR', 'GZ'].includes(ext)) return 'zip'
  if (['DOC', 'DOCX', 'TXT', 'MD'].includes(ext)) return 'docx'
  return 'other'
}

// Keep one copy of each post in setData. Appending pages must not move live canvases.
export function columns(items: Array<{ height?: number; linked_kind?: string; photoCount?: string }>, mini = false) {
  const heights = [0, 0]
  const result: number[][] = [[], []]
  items.forEach((row, i) => {
    const col = heights[0] <= heights[1] ? 0 : 1
    result[col].push(i)
    heights[col] += mini ? 1 : (row.photoCount ? 164 : row.height ?? 106) + 64 + (row.linked_kind ? 20 : 0)
  })
  return result
}
