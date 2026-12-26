import { compareText, type Comparison } from './textDiff'

self.onmessage = ({ data }: MessageEvent<Comparison & { id: number }>) => {
  self.postMessage({ id: data.id, blocks: compareText(data) })
}
