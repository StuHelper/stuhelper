import { shIcons, shIconSvg, type ShIconName } from '../../runtime/sh-icons.gen'

const base64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'

// The generated SVG contains only ASCII. Neither a browser nor a wx bridge is required.
function svgMask(svg: string) {
  let encoded = ''
  for (let i = 0; i < svg.length; i += 3) {
    const a = svg.charCodeAt(i)
    const b = svg.charCodeAt(i + 1) || 0
    const c = svg.charCodeAt(i + 2) || 0
    encoded += base64[a >> 2] + base64[((a & 3) << 4) | (b >> 4)]
    encoded += i + 1 < svg.length ? base64[((b & 15) << 2) | (c >> 6)] : '='
    encoded += i + 2 < svg.length ? base64[c & 63] : '='
  }
  return "url('data:image/svg+xml;base64," + encoded + "')"
}

Component({
  properties: {
    name: { type: String, value: '' },
    size: { type: Number, value: 20 },
    color: { type: String, value: '' },
    filled: { type: Boolean, value: false },
    dir: { type: String, value: 'inherit' },
  },
  data: { mask: 'none', directional: false },
  observers: {
    'name, filled'(name: string, filled: boolean) {
      this.setData({
        mask: Object.hasOwn(shIcons, name) ? svgMask(shIconSvg(name as ShIconName, filled)) : 'none',
        directional: name === 'logOut' || name === 'chevronLeft' || name === 'chevronRight',
      })
    },
  },
})
