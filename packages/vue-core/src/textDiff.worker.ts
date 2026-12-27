import { compareText, type Comparison } from '@stuhelper/client-core/text-diff'

self.onmessage = ({ data }: MessageEvent<Comparison & { id: number }>) => {
  self.postMessage({ id: data.id, blocks: compareText(data) })
}
